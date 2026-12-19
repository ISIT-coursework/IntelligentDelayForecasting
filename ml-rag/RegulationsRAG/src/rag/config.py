from pathlib import Path
from typing import Literal

import yaml
from pydantic import BaseModel, ConfigDict, Field, PositiveInt, SecretStr, model_validator
from pydantic_settings import BaseSettings, SettingsConfigDict


class Env(BaseSettings):
    model_config = SettingsConfigDict(env_file=".env", extra="ignore")
    qdrant_url: str = "http://localhost:6333"
    rag_config: Path = Path("configs/default.yaml")
    openrouter_api_key: SecretStr = SecretStr("")
    openrouter_model: str | None = None
    openrouter_base_url: Literal["https://openrouter.ai/api/v1"] = "https://openrouter.ai/api/v1"
    openrouter_free_only: bool = True


class Spec(BaseModel):
    model_config = ConfigDict(extra="forbid", str_strip_whitespace=True, allow_inf_nan=False)


class Chunking(Spec):
    child_target_tokens: PositiveInt = 300
    child_max_tokens: PositiveInt = 450
    child_overlap_tokens: int = Field(50, ge=0)
    parent_target_tokens: PositiveInt = 1000
    parent_max_tokens: PositiveInt = 1500
    tokenizer: Literal["model", "offline_bytes"] = "model"


class Encoder(Spec):
    model: str = "BAAI/bge-m3"
    revision: str | None = None
    device: Literal["cpu", "cuda"] = "cpu"
    batch_size: PositiveInt = 8
    normalize: Literal[True] = True
    cache: bool = True


class Switch(Spec):
    enabled: bool = True


class Rerank(Switch):
    model: str = "BAAI/bge-reranker-v2-m3"
    revision: str | None = None
    device: Literal["cpu", "cuda"] = "cpu"
    batch_size: PositiveInt = 4
    max_length: PositiveInt = 512
    input_top_k: PositiveInt = 50
    output_top_k: PositiveInt = 5


class Retrieval(Spec):
    dense_enabled: bool = True
    sparse_enabled: bool = True
    dense_top_k: PositiveInt = 50
    sparse_top_k: PositiveInt = 50


class BM25(Spec):
    backend: Literal["local_unicode"] = "local_unicode"
    k1: float = Field(1.2, gt=0)
    b: float = Field(.75, ge=0, le=1)


class Fusion(Switch):
    method: Literal["rrf"] = "rrf"
    k: PositiveInt = 60
    top_k: PositiveInt = 50


class Context(Spec):
    parent_expansion: bool = False
    max_sources: PositiveInt = 5
    max_context_tokens: PositiveInt = 6000


class Generation(Switch):
    provider: Literal["openrouter"] = "openrouter"
    model: str = "openrouter/free"
    free_only: Literal[True] = True
    temperature: float = Field(0, ge=0, le=2)
    max_tokens: PositiveInt = 1200
    timeout_seconds: float = Field(90, gt=0)
    max_retries: int = Field(2, ge=0, le=5)
    max_requests_per_minute: PositiveInt = 10
    daily_request_budget: int = Field(40, ge=0)
    cache: bool = True
    prompt_version: str = "1"


class Config(Spec):
    experiment_id: str = Field("service", pattern=r"^[a-zA-Z0-9_-]+$")
    scope: Literal["published", "offline_draft", "archived"] = "published"
    collection: str = Field("regulation_chunks", pattern=r"^[a-zA-Z0-9_-]+$")
    directory: Path = Path("data/processed")
    seed: int = 42
    warmup: int = Field(1, ge=0)
    chunking: Chunking = Chunking()
    embedding: Encoder = Encoder()
    retrieval: Retrieval = Retrieval()
    bm25: BM25 = BM25()
    fusion: Fusion = Fusion()
    reranking: Rerank = Rerank()
    context: Context = Context()
    metadata_filtering: Switch = Switch()
    generation: Generation = Generation()

    @model_validator(mode="after")
    def consistent(self):
        r, c = self.retrieval, self.chunking
        if not (r.dense_enabled or r.sparse_enabled) or self.fusion.enabled != (
            r.dense_enabled and r.sparse_enabled
        ):
            raise ValueError("RRF требует ровно два активных поиска")
        if not (c.child_overlap_tokens < c.child_target_tokens <= c.child_max_tokens
                <= c.parent_max_tokens and c.parent_target_tokens <= c.parent_max_tokens):
            raise ValueError("Несовместимые размеры чанков")
        if c.tokenizer == "offline_bytes" and r.dense_enabled:
            raise ValueError("Для dense нужен токенизатор модели")
        if self.scope != "offline_draft" and not self.metadata_filtering.enabled:
            raise ValueError("Отключение фильтров доступно только в офлайн-экспериментах")
        if self.reranking.output_top_k > self.reranking.input_top_k:
            raise ValueError("Неверная глубина reranking")
        return self


def load(path=None):
    env = Env()
    if not env.openrouter_free_only:
        raise ValueError("Платные модели отключены")
    data = yaml.safe_load(Path(path or env.rag_config).read_text("utf-8-sig"))
    if env.openrouter_model:
        data.setdefault("generation", {})["model"] = env.openrouter_model
    return Config.model_validate(data)
