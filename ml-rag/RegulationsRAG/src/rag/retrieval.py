import math
import re
from collections import Counter

from .domain import FIELDS, Hit


def applicable(meta, filters):
    for field in FIELDS:
        actual, expected = getattr(meta, field), getattr(filters, field)
        if expected is not None and actual != expected and (actual or field == "version"):
            return False
    if filters.as_of:
        if meta.effective_from and meta.effective_from > filters.as_of:
            return False
        if meta.effective_to and meta.effective_to < filters.as_of:
            return False
    # Inclusive interval intersection for an explicit range.
    if filters.effective_from and meta.effective_to and meta.effective_to < filters.effective_from:
        return False
    if filters.effective_to and meta.effective_from and meta.effective_from > filters.effective_to:
        return False
    return True


def terms(text):
    return re.findall(r"[^\W_]+(?:[-_][^\W_]+)*", text.casefold().replace("ё", "е"))


def ranked(items, k, field):
    order = sorted(items, key=lambda x: (-x[1], x[0]))[:k]
    return [Hit(chunk_id=cid, rank=i, **{field + "_score": score, field + "_rank": i})
            for i, (cid, score) in enumerate(order, 1)]


class BM25Index:
    def __init__(self, chunks, cfg):
        self.docs = {cid: Counter(terms(c.retrieval_text)) for cid, c in chunks.items()}
        df = Counter(term for doc in self.docs.values() for term in doc)
        n = len(self.docs)
        self.idf = {term: math.log1p((n - freq + .5) / (freq + .5)) for term, freq in df.items()}
        avg = sum(c.total() for c in self.docs.values()) / max(n, 1) or 1
        self.norm = {cid: cfg.k1 * (1 - cfg.b + cfg.b * c.total() / avg) for cid, c in self.docs.items()}
        self.k1 = cfg.k1

    def retrieve(self, query, top_k, allowed):
        scores = []
        words = sorted(set(terms(query)))
        for cid in allowed:
            doc = self.docs[cid]
            value = sum(self.idf[t] * doc[t] * (1 + self.k1) / (doc[t] + self.norm[cid])
                        for t in words if t in doc)
            if value:
                scores.append((cid, value))
        return ranked(scores, top_k, "sparse")


def rrf(dense, sparse, k=60, top_k=50):
    hits = {}
    for branch, ranking in (("dense", dense), ("sparse", sparse)):
        seen = set()
        for pos, hit in enumerate(ranking, 1):
            if hit.chunk_id in seen:
                continue
            seen.add(hit.chunk_id)
            item = hits.setdefault(hit.chunk_id, Hit(chunk_id=hit.chunk_id, rrf_score=0))
            setattr(item, branch + "_rank", pos)
            setattr(item, branch + "_score", getattr(hit, branch + "_score"))
            item.rrf_score += 1 / (k + pos)
    result = sorted(hits.values(), key=lambda h: (-h.rrf_score, h.chunk_id))[:top_k]
    return [h.model_copy(update={"rank": i}) for i, h in enumerate(result, 1)]
