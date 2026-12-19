import os
from unittest.mock import Mock

import pytest
import asyncio
import httpx

from rag.config import Config
from rag.domain import Request
from rag.ingestion import snapshot
from rag.main import create_app
from rag.models import CrossReranker, DenseEncoder
from rag.pipeline import Pipeline
from rag.retrieval import BM25Index, ranked
from rag.storage import Store


class Encoder:
    def encode(self, texts):
        return [[float("окно" in t.lower()), 1.] + [0.] * 1022 for t in texts]


class MemoryStore:
    def __init__(self, chunks):
        self.chunks = chunks
        self.api = Mock()

    def search(self, vector, limit, allowed, fingerprint):
        return ranked([(key, float("окно" in self.chunks[key].text.lower())) for key in allowed],
                      limit, "dense")


def make_data(folder, cfg, shorter=False):
    p = folder / "test.jsonl"
    content = "## Время\\nОкно приёмки"
    if not shorter:
        content += "\\n## Перенос\\nУсловия переноса"
    p.write_text('{"document_id":"D","title":"T","recipient_id":"A","text":"' + content +
                 '"}\n{"document_id":"E","title":"T","recipient_id":"B","text":"Окно приёмки"}'
                 '\n{"document_id":"G","title":"T","text":"Общие правила"}', encoding="utf-8")
    return snapshot(p, cfg, len)


def test_api_pipeline(tmp_path, monkeypatch):
    cfg = Config()
    data = make_data(tmp_path, cfg)
    net = Mock()
    net.predict.side_effect = lambda pairs, **kw: [int("переноса" in t) * 5 for q, t in pairs]
    net.model.config._commit_hash = "mock"
    monkeypatch.setattr("rag.models.cross", lambda *args: net)
    model = Mock()
    model.generate.side_effect = lambda req, src: dict(status="answered", answer="Ответ [S1]",
                                                        sources=[src[0].model_dump(mode="json")])
    store = MemoryStore(data.chunks)
    service = Pipeline(cfg, data, store, Encoder(), BM25Index(data.chunks, cfg.bm25),
                       CrossReranker(cfg.reranking, data.chunks), model)
    req = dict(query="окно", shipment_context={"recipient_id": "A", "delay_probability": .8})
    asyncio.run(check_endpoints(create_app(cfg, service), req, store, net, model))


async def check_endpoints(app, req, store, net, model):
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://test") as api:
        # Keep the event loop responsive in environments without thread wakeup sockets.
        async def send(method, url, **kwargs):
            task = asyncio.create_task(api.request(method, url, **kwargs))
            async with asyncio.timeout(10):
                while not task.done():
                    await asyncio.sleep(.01)
            return task.result()

        store.api.collection_exists.return_value = True
        assert (await send("GET", "/health")).json()["qdrant"]
        assert (await send("POST", "/v1/search", json={"query": ""})).status_code == 422
        result = (await send("POST", "/v1/search", json=req)).json()
        assert result["hits"][0]["reranker_score"] == 5
        assert {h["metadata"]["document_id"] for h in result["hits"]} == {"D", "G"}
        assert net.predict.call_args.args[0][0][0] == "окно"
        model.generate.assert_not_called()
        assert (await send("POST", "/v1/answer", json=req)).json()["status"] == "answered"
        assert (await send("POST", "/v1/answer", json=dict(query="q", filters={"version": "8"}))).json()[
            "status"] == "insufficient_context"
        assert model.generate.call_count == 1
        store.api.collection_exists.side_effect = RuntimeError()
        assert (await send("GET", "/health")).status_code == 503
        store.search = Mock(side_effect=RuntimeError())
        assert (await send("POST", "/v1/search", json=req)).status_code == 503


def exercise_store(tmp_path, client):
    cfg = Config(collection="rag_test_" + tmp_path.name.replace("-", "_"))
    data = make_data(tmp_path, cfg)
    store = Store(cfg, client)
    try:
        for _ in range(2):
            store.sync(data, Encoder())
        assert client.count(store.name, exact=True).count == 4
        assert len(store.get(list(data.chunks))) == 4
        new = make_data(tmp_path, cfg, shorter=True)
        store.sync(new, Encoder())
        assert client.count(store.name, exact=True).count == 3
        cfg.reranking.enabled = False
        service = Pipeline(cfg, new, store, Encoder(), BM25Index(new.chunks, cfg.bm25))
        result = service.run(Request(query="окно", filters={"recipient_id": "A"}), diagnostic=True)
        assert result["hits"][0]["metadata"]["document_id"] == "D"
        assert set(result["rankings"]) == {"sparse", "dense", "fusion"}
    finally:
        if client.collection_exists(store.name):
            client.delete_collection(store.name)


def test_local_qdrant(tmp_path):
    qdrant = pytest.importorskip("qdrant_client")
    exercise_store(tmp_path, qdrant.QdrantClient(":memory:"))


@pytest.mark.docker
@pytest.mark.skipif(not os.getenv("RAG_TEST_DOCKER"), reason="explicit Docker test only")
def test_server(tmp_path):
    from qdrant_client import QdrantClient
    exercise_store(tmp_path, QdrantClient(url="http://localhost:6333"))


@pytest.mark.models
@pytest.mark.skipif(not os.getenv("RAG_TEST_MODELS"), reason="explicit model test only")
def test_real_models(tmp_path):
    from rag.domain import Hit
    cfg = Config()
    data = make_data(tmp_path, cfg)
    vector = DenseEncoder(cfg).encode(["окно"])[0]
    assert len(vector) == 1024 and sum(x*x for x in vector) == pytest.approx(1, abs=1e-4)
    reranker = CrossReranker(cfg.reranking, data.chunks)
    assert reranker.rerank("окно", [Hit(chunk_id=k) for k in data.chunks], 1)[0].reranker_score is not None
