from datetime import date, datetime
from typing import Annotated, Literal, Protocol

from pydantic import AliasChoices, Field, model_validator

from .config import Spec

Text = Annotated[str, Field(min_length=1)]
FIELDS = ("recipient_id", "region", "transport_type", "cargo_type", "document_type", "version")


class Applicability(Spec):
    recipient_id: Text | None = Field(None, validation_alias=AliasChoices("recipient_id", "receiver_id"))
    region: Text | None = None
    transport_type: Text | None = None
    cargo_type: Text | None = None
    document_type: Text | None = Field(None, validation_alias=AliasChoices("document_type", "category"))
    version: Text | None = None


class Filters(Applicability):
    effective_from: date | None = None
    effective_to: date | None = None
    as_of: date | None = None

    @model_validator(mode="after")
    def valid(self):
        if self.effective_from and self.effective_to and self.effective_from > self.effective_to:
            raise ValueError("Начало периода позже окончания")
        return self


class Shipment(Applicability):
    planned_eta: datetime | None = None
    shipment_date: date | None = None
    delay_probability: float | None = Field(None, ge=0, le=1)
    expected_arrival: datetime | None = None
    actual_arrival: datetime | None = None
    description: Text | None = None


class Request(Spec):
    query: Text = Field(max_length=4000)
    filters: Filters = Filters()
    shipment_context: Shipment = Shipment()
    top_k: int | None = Field(None, ge=1, le=100)

    def effective(self):
        s = self.shipment_context
        criteria = self.filters.model_dump(exclude_none=True)
        inferred = s.model_dump(include=set(FIELDS), exclude_none=True)
        when = s.shipment_date or (s.planned_eta.date() if s.planned_eta else None)
        if when:
            inferred["as_of"] = when
        for key, value in inferred.items():
            if criteria.setdefault(key, value) != value:
                raise ValueError(f"Фильтр противоречит контексту — {key}")
        return Filters(**criteria)

    @model_validator(mode="after")
    def compatible(self):
        self.effective()
        return self


class Metadata(Applicability):
    document_id: Text
    title: Text
    status: Literal["published", "draft", "archived"] = "published"
    effective_from: date | None = Field(None, validation_alias=AliasChoices("effective_from", "valid_from"))
    effective_to: date | None = Field(None, validation_alias=AliasChoices("effective_to", "valid_to"))
    receiver_name: Text | None = None
    synthetic_policy: bool = False
    source_path: str = ""

    @model_validator(mode="after")
    def dates(self):
        Filters(effective_from=self.effective_from, effective_to=self.effective_to)
        return self


class Document(Metadata):
    text: Text = Field(validation_alias=AliasChoices("text", "content"))
    rule_ids: list[Text] | None = None


class Chunk(Spec):
    chunk_id: str
    parent_id: str
    section_id: str
    rule_ids: list[str]
    chunk_index: int
    section_path: list[str]
    metadata: Metadata
    text: Text
    retrieval_text: Text


class Snapshot(Spec):
    chunks: dict[str, Chunk]
    parents: dict[str, str]
    fingerprint: str
    settings: dict
    dense_ready: bool = False
    vector_revision: str | None = None


class Hit(Spec):
    chunk_id: str
    rank: int = 0
    dense_score: float | None = None
    sparse_score: float | None = None
    dense_rank: int | None = None
    sparse_rank: int | None = None
    rrf_score: float | None = None
    reranker_score: float | None = None


class Source(Spec):
    citation_id: str
    document_id: str
    title: str
    version: str | None
    section_path: list[str]
    section_id: str
    chunk_ids: list[str]
    rule_ids: list[str]
    metadata: Metadata
    text: str


class Embedder(Protocol):
    def encode(self, texts: list[str]) -> list[list[float]]: ...


class Retriever(Protocol):
    def retrieve(self, query: str, top_k: int, allowed: set[str]) -> list[Hit]: ...


class Reranker(Protocol):
    def rerank(self, query: str, candidates: list[Hit], top_k: int) -> list[Hit]: ...


class Generator(Protocol):
    def generate(self, request: Request, sources: list[Source]) -> dict: ...
