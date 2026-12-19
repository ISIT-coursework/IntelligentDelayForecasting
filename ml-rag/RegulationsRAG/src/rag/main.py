import logging
from threading import Lock
from uuid import uuid4

from fastapi import FastAPI, Response
from fastapi.responses import JSONResponse

from .api_models import APIError, AnswerResponse, Health, SearchResponse
from .config import load
from .domain import Request
from .generation import Failure
from .pipeline import Pipeline
from .storage import Store, index_path

log = logging.getLogger(__name__)


def create_app(cfg=None, pipeline=None):
    cfg = cfg or load()
    if not cfg.metadata_filtering.enabled:
        raise ValueError("Для API требуются фильтры применимости. Абляции запускаются через evaluate.py.")
    app = FastAPI(title="Regulations RAG", version="1.0.0",
                  description=f"Поиск и рекомендации для одного визита. Область поиска — {cfg.scope}.")
    lock = Lock()

    @app.get("/health", response_model=Health, responses={503: {"model": Health}})
    def health(response: Response):
        snapshot = pipeline is not None or index_path(cfg).is_file()
        qdrant = collection = None
        if cfg.retrieval.dense_enabled:
            try:
                if pipeline and pipeline.store:
                    collection = pipeline.store.api.collection_exists(cfg.collection)
                else:
                    client = Store(cfg).api
                    try:
                        collection = client.collection_exists(cfg.collection)
                    finally:
                        client.close()
                qdrant = True
            except Exception as exc:
                log.warning("Qdrant unavailable: %s", type(exc).__name__)
                qdrant = False
        ready = snapshot and (not cfg.retrieval.dense_enabled or (qdrant and collection))
        if not ready:
            response.status_code = 503
        return Health(status="ok" if ready else "degraded", qdrant=qdrant,
                      collection=collection, snapshot=snapshot, scope=cfg.scope)

    def execute(request, answer):
        nonlocal pipeline
        if cfg.scope == "archived" and not request.effective().version:
            from fastapi import HTTPException
            raise HTTPException(422, "Для поиска в архиве укажите filters.version")
        try:
            with lock:
                if pipeline is None:
                    pipeline = Pipeline.open(cfg, generation=True)
            result = pipeline.run(request, answer=answer)
            result["scope"] = cfg.scope
            return result
        except Failure as exc:
            code = exc.code
            error = APIError(request_id=uuid4(), status="generation_error", detail=str(exc))
        except Exception as exc:
            log.error("Pipeline unavailable: %s", type(exc).__name__)
            code = 503
            error = APIError(request_id=uuid4(), status="service_unavailable",
                             detail="Проверьте индекс, Qdrant и доступность моделей")
        return JSONResponse(status_code=code, content=error.model_dump(mode="json"))

    @app.post("/v1/search", response_model=SearchResponse, responses={503: {"model": APIError}},
              summary="Поиск применимых положений без вызова LLM")
    def search(request: Request):
        return execute(request, False)

    @app.post("/v1/answer", response_model=AnswerResponse,
              responses={code: {"model": APIError} for code in (429, 502, 503)},
              summary="Рекомендации и проверенные идентификаторы источников")
    def answer(request: Request):
        return execute(request, True)

    return app


app = create_app()
