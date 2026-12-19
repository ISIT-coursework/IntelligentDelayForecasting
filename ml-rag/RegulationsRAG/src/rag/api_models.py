"""Public response contracts for the backend and generated OpenAPI clients."""
from typing import Literal
from uuid import UUID

from pydantic import BaseModel

from .domain import Chunk, Hit, Source
from .generation import Recommendation


class Health(BaseModel):
    status: Literal["ok", "degraded"]
    qdrant: bool | None
    collection: bool | None
    snapshot: bool
    scope: Literal["published", "offline_draft", "archived"]


class SearchHit(Chunk, Hit):
    pass


class Response(BaseModel):
    request_id: UUID
    timings_ms: dict[str, float]
    scope: Literal["published", "offline_draft", "archived"]
    sources: list[Source]


class SearchResponse(Response):
    hits: list[SearchHit]


class AnswerResponse(Response):
    status: Literal["answered", "insufficient_context", "conflicting_sources"]
    answer: str
    recommendations: list[Recommendation] = []
    missing_information: list[str] = []
    warnings: list[str] = []
    model: str | None = None
    usage: dict = {}
    cache_hit: bool = False


class APIError(BaseModel):
    request_id: UUID
    status: Literal["generation_error", "service_unavailable"]
    detail: str
