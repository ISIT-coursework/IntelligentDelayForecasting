import hashlib
import json
import sqlite3
from functools import lru_cache


@lru_cache(maxsize=1)
def tokenizer(name, revision):
    from transformers import AutoTokenizer
    return AutoTokenizer.from_pretrained(name, revision=revision)


def counter(cfg):
    if cfg.chunking.tokenizer == "offline_bytes":
        return lambda text: len(text.encode())
    tok = tokenizer(cfg.embedding.model, cfg.embedding.revision)
    return lambda text: len(tok.encode(text, add_special_tokens=False))


@lru_cache(maxsize=1)
def encoder(name, revision, device):
    from sentence_transformers import SentenceTransformer
    return SentenceTransformer(name, revision=revision, device=device)


class DenseEncoder:
    def __init__(self, cfg):
        self.cfg = cfg.embedding
        self.net = encoder(self.cfg.model, self.cfg.revision, self.cfg.device)
        if self.net.get_sentence_embedding_dimension() != 1024:
            raise ValueError("Ожидается размерность 1024")
        self.revision = getattr(self.net[0].auto_model.config, "_commit_hash", None) or self.cfg.revision
        self.path = cfg.directory / "vectors.sqlite"

    def encode(self, texts):
        return self.net.encode(texts, batch_size=self.cfg.batch_size, normalize_embeddings=True,
                               show_progress_bar=False).tolist()

    def index_vectors(self, texts):
        if not self.cfg.cache or not self.revision:
            return self.encode(texts)
        keys = [hashlib.sha256(json.dumps([self.cfg.model, self.revision, t]).encode()).hexdigest()
                for t in texts]
        with sqlite3.connect(self.path) as db:
            db.execute("CREATE TABLE IF NOT EXISTS vectors (id TEXT PRIMARY KEY, vec TEXT)")
            found = {}
            missing = {}
            for key, text in zip(keys, texts, strict=True):
                row = db.execute("SELECT vec FROM vectors WHERE id=?", (key,)).fetchone()
                if row:
                    found[key] = json.loads(row[0])
                else:
                    missing[key] = text
            if missing:
                for key, vec in zip(missing, self.encode(list(missing.values())), strict=True):
                    db.execute("INSERT OR REPLACE INTO vectors VALUES (?,?)", (key, json.dumps(vec)))
                    found[key] = vec
        return [found[key] for key in keys]


@lru_cache(maxsize=1)
def cross(name, revision, device, length):
    import torch
    from sentence_transformers import CrossEncoder
    return CrossEncoder(name, revision=revision, device=device, max_length=length,
                        activation_fn=torch.nn.Identity())


class CrossReranker:
    def __init__(self, cfg, chunks):
        self.cfg, self.chunks = cfg, chunks
        self.net = cross(cfg.model, cfg.revision, cfg.device, cfg.max_length)
        self.revision = getattr(self.net.model.config, "_commit_hash", None) or cfg.revision

    def rerank(self, query, candidates, top_k):
        if not candidates:
            return []
        pairs = [(query, self.chunks[h.chunk_id].retrieval_text) for h in candidates]
        scores = self.net.predict(pairs, batch_size=self.cfg.batch_size, show_progress_bar=False)
        items = [h.model_copy(update={"reranker_score": float(score)})
                 for h, score in zip(candidates, scores, strict=True)]
        items.sort(key=lambda h: (-h.reranker_score, h.chunk_id))
        return [h.model_copy(update={"rank": i}) for i, h in enumerate(items[:top_k], 1)]
