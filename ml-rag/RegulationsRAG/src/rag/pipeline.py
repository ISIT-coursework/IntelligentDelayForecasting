from contextlib import contextmanager
from time import perf_counter
from uuid import uuid4

from .domain import Embedder, Generator, Request, Reranker, Retriever, Source
from .generation import Failure, Router, messages, size
from .models import CrossReranker, DenseEncoder
from .retrieval import BM25Index, applicable, rrf
from .storage import Store, read_index


@contextmanager
def timed(stats, key):
    start = perf_counter()
    try:
        yield
    finally:
        stats[key] = (perf_counter() - start) * 1000


def expand(data, hits, enabled):
    groups = {}
    for hit in hits:
        c = data.chunks[hit.chunk_id]
        key = c.parent_id if enabled else c.chunk_id
        groups.setdefault(key, []).append(c)
    return [(group, data.parents[group[0].parent_id] if enabled else group[0].text)
            for group in groups.values()]


def assemble(cfg, request, groups):
    sources = []
    for group, text in groups:
        if len(sources) >= cfg.context.max_sources:
            break
        c = group[0]
        meta = c.metadata
        for body, children in [(text, group), (c.text, [c])]:
            source = Source(citation_id=f"S{len(sources)+1}", document_id=meta.document_id,
                            title=meta.title, version=meta.version, section_path=c.section_path,
                            section_id=c.section_id, chunk_ids=[x.chunk_id for x in children],
                            rule_ids=c.rule_ids, metadata=meta, text=body)
            if size(messages(request, sources + [source], cfg.generation.prompt_version)) + cfg.generation.max_tokens <= (
                cfg.context.max_context_tokens
            ):
                sources.append(source)
                break
    return sources


class Pipeline:
    def __init__(self, cfg, data, store=None, embedder: Embedder | None = None,
                 sparse: Retriever | None = None, reranker: Reranker | None = None,
                 generator: Generator | None = None):
        self.cfg, self.data, self.store = cfg, data, store
        self.embedder, self.sparse = embedder, sparse
        self.reranker, self.generator = reranker, generator

    @classmethod
    def open(cls, cfg, generation=False):
        data = read_index(cfg)
        dense = cfg.retrieval.dense_enabled
        encoder = DenseEncoder(cfg) if dense else None
        if encoder and data.vector_revision and encoder.revision != data.vector_revision:
            raise RuntimeError("Ревизия энкодера изменилась. Пересоберите индекс.")
        return cls(cfg, data, Store(cfg) if dense else None, encoder,
                   BM25Index(data.chunks, cfg.bm25) if cfg.retrieval.sparse_enabled else None,
                   CrossReranker(cfg.reranking, data.chunks) if cfg.reranking.enabled else None,
                   Router(cfg, data.fingerprint) if generation and cfg.generation.enabled else None)

    def run(self, req: Request, answer=False, diagnostic=False):
        start = perf_counter()
        cfg, data = self.cfg, self.data
        timings, stages = {}, {}
        uid = str(uuid4())
        with timed(timings, "preparation"):
            query = " ".join(req.query.split())
            if req.shipment_context.description:
                query += "\n" + req.shipment_context.description
            filters = req.effective()
            if cfg.scope == "archived" and not filters.version:
                raise ValueError("Архивный поиск требует явной версии")
            allowed = {cid for cid, c in data.chunks.items()
                       if not cfg.metadata_filtering.enabled or applicable(c.metadata, filters)}
        r = cfg.retrieval
        if r.dense_enabled:
            with timed(timings, "embedding"):
                vector = self.embedder.encode([query])[0] if allowed else []
            with timed(timings, "dense_search"):
                stages["dense"] = self.store.search(vector, r.dense_top_k, allowed,
                                                    data.fingerprint) if allowed else []
        if r.sparse_enabled:
            with timed(timings, "sparse_search"):
                stages["sparse"] = self.sparse.retrieve(query, r.sparse_top_k, allowed)
        if cfg.fusion.enabled:
            with timed(timings, "fusion"):
                stages["fusion"] = rrf(stages["dense"], stages["sparse"], cfg.fusion.k, cfg.fusion.top_k)
        hits = list(stages.values())[-1]
        if cfg.reranking.enabled:
            with timed(timings, "reranking"):
                depth = cfg.reranking.input_top_k
                hits = self.reranker.rerank(query, hits[:depth], depth)
                stages["reranking"] = hits
        hits = hits[:req.top_k or cfg.reranking.output_top_k]
        with timed(timings, "parent_expansion"):
            groups = expand(data, hits, cfg.context.parent_expansion)
        with timed(timings, "context_assembly"):
            sources = assemble(cfg, req, groups)
        if not answer:
            result = dict(hits=[data.chunks[h.chunk_id].model_dump(mode="json") | h.model_dump()
                                for h in hits], sources=[s.model_dump(mode="json") for s in sources])
        elif not sources:
            result = dict(status="insufficient_context", answer="Недостаточно применимых источников.",
                          recommendations=[], missing_information=[], warnings=[
                              "Источники не помещаются в бюджет"] if hits else [], sources=[], model=None)
        elif self.generator is None:
            raise Failure("Генерация отключена", 503)
        else:
            with timed(timings, "generation"):
                result = self.generator.generate(req, sources)
        if diagnostic:
            result["rankings"] = {k: [h.model_dump(exclude_none=True) for h in v] for k, v in stages.items()}
            result["context_bytes"] = sum(len(s.text.encode()) for s in sources)
            result["context_tokens_estimate"] = size(messages(req, sources, cfg.generation.prompt_version))
            result["context_ids"] = [s.section_id for s in sources]
        timings["total"] = (perf_counter() - start) * 1000
        return dict(request_id=uid, timings_ms=timings, **result)
