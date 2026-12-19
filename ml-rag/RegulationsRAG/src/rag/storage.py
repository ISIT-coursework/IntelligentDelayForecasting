import os
from pathlib import Path
from uuid import NAMESPACE_URL, uuid5

from .config import Env
from .domain import FIELDS, Snapshot
from .ingestion import settings
from .retrieval import ranked


def point_id(cid):
    return str(uuid5(NAMESPACE_URL, cid))


def atomic(path, text):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(f".{os.getpid()}.tmp")
    tmp.write_text(text, encoding="utf-8")
    tmp.replace(path)


def index_path(cfg):
    return cfg.directory / (cfg.collection + ".json")


def read_index(cfg):
    file = index_path(cfg)
    if not file.exists():
        raise RuntimeError("Выполните индексацию")
    data = Snapshot.model_validate_json(file.read_bytes())
    if data.settings != settings(cfg) or (cfg.retrieval.dense_enabled and not data.dense_ready):
        raise RuntimeError("Нужна повторная индексация с выбранной конфигурацией")
    return data


class Store:
    def __init__(self, cfg, client=None):
        from qdrant_client import QdrantClient, models
        self.api = client or QdrantClient(url=Env().qdrant_url, timeout=30)
        self.name, self.m = cfg.collection, models

    def ensure(self):
        m, api, name = self.m, self.api, self.name
        if not api.collection_exists(name):
            api.create_collection(name, vectors_config={
                "dense": m.VectorParams(size=1024, distance=m.Distance.COSINE)})
        info = api.get_collection(name)
        vectors = info.config.params.vectors
        if (not isinstance(vectors, dict) or "dense" not in vectors
                or vectors["dense"].size != 1024 or vectors["dense"].distance != m.Distance.COSINE):
            raise ValueError("Несовместимая коллекция Qdrant")
        for field in (*FIELDS, "document_id", "status", "effective_from", "effective_to", "snapshot"):
            if field not in (info.payload_schema or {}):
                api.create_payload_index(name, field, field_schema=m.PayloadSchemaType.KEYWORD, wait=True)

    def sync(self, data, embedder):
        if not data.chunks:
            raise ValueError("Пустой снимок не заменяет индекс")
        self.ensure()
        m = self.m
        chunks = list(data.chunks.values())
        for start in range(0, len(chunks), 64):
            batch = chunks[start:start+64]
            texts = [c.retrieval_text for c in batch]
            vectors = getattr(embedder, "index_vectors", embedder.encode)(texts)
            points = []
            for chunk, vec in zip(batch, vectors, strict=True):
                if len(vec) != 1024:
                    raise ValueError("Размерность вектора должна быть 1024")
                payload = chunk.model_dump(mode="json") | chunk.metadata.model_dump(mode="json")
                payload["snapshot"] = data.fingerprint
                payload["owner"] = "regulations-rag"
                points.append(m.PointStruct(id=point_id(chunk.chunk_id), payload=payload,
                                            vector={"dense": vec}))
            self.api.upsert(self.name, points=points, wait=True)
        # Reconcile a complete, dedicated corpus only after all upserts succeeded.
        stale = m.Filter(must=[m.FieldCondition(key="owner", match=m.MatchValue(value="regulations-rag"))],
                         must_not=[m.FieldCondition(key="snapshot", match=m.MatchValue(value=data.fingerprint))])
        self.api.delete(self.name, points_selector=m.FilterSelector(filter=stale), wait=True)
        data.dense_ready = True
        data.vector_revision = getattr(embedder, 'revision', None)

    def get(self, ids):
        return [p.payload for p in self.api.retrieve(self.name, [point_id(cid) for cid in ids],
                                                     with_payload=True)]

    def search(self, vector, limit, allowed, fingerprint):
        if not allowed:
            return []
        m = self.m
        condition = m.Filter(must=[
            m.HasIdCondition(has_id=[point_id(cid) for cid in sorted(allowed)]),
            m.FieldCondition(key="snapshot", match=m.MatchValue(value=fingerprint))])
        points = self.api.query_points(self.name, query=vector, using="dense", query_filter=condition,
                                       limit=limit, with_payload=["chunk_id"]).points
        return ranked([(p.payload["chunk_id"], p.score) for p in points], limit, "dense")
