"""Профили получателей и правила. Интервалы заданы в целых минутах."""
from operator import eq, ge, gt, le, lt
from typing import Annotated, Literal, Self

from pydantic import BaseModel, ConfigDict, Field, model_validator

Channel = Literal["phone", "email", "portal"]
Category = Literal["acceptance", "notification", "rescheduling"]
ReceiverId = Annotated[str, Field(pattern=r"^[A-Za-z0-9_-]+$")]
OPS = {"=": eq, ">": gt, ">=": ge, "<": lt, "<=": le}


class StrictModel(BaseModel):
    model_config = ConfigDict(strict=True, extra="forbid", frozen=True)


class Acceptance(StrictModel):
    minutes_before_plan: int = Field(ge=0, le=120)
    minutes_after_plan: int = Field(ge=0, le=120)
    early_arrival_action: Literal["wait_until_open", "request_approval"]
    late_arrival_action: Literal["request_approval", "refuse_current_visit"]
    approval_grace_minutes: int | None = Field(default=None, ge=1, le=180)

    @model_validator(mode="after")
    def check_grace(self) -> Self:
        if "approval_grace_minutes" in self.model_fields_set:
            if self.late_arrival_action != "request_approval" or self.approval_grace_minutes is None:
                raise ValueError("Срок согласования допустим только при запросе согласования и должен быть числом")
        return self


class Notification(StrictModel):
    trigger: Literal["expected_after_plan", "expected_after_close"]
    advance_minutes: int = Field(ge=0, le=240)
    channel: Channel
    fallback_channel: Channel
    recipient: Literal["receiving_desk", "warehouse_supervisor"]
    escalate_after_minutes: int = Field(ge=1, le=60)

    @model_validator(mode="after")
    def check_channels(self) -> Self:
        if self.channel == self.fallback_channel:
            raise ValueError("Резервный канал должен отличаться от основного")
        return self


class Rescheduling(StrictModel):
    allowed: bool
    redelivery: Literal["same_day_by_agreement", "next_workday_by_agreement", "new_booking_required"]
    request_channel: Channel | None = None
    max_changes: int | None = Field(default=None, ge=1, le=3)
    min_notice_minutes: int | None = Field(default=None, ge=0, le=240)

    @model_validator(mode="after")
    def check_request(self) -> Self:
        options = self.model_fields_set & {"request_channel", "max_changes", "min_notice_minutes"}
        if not self.allowed and options:
            raise ValueError("При запрете переноса нельзя задавать параметры заявки")
        if self.allowed and (self.request_channel is None or self.min_notice_minutes is None):
            raise ValueError("Для переноса нужны канал и минимальный срок подачи заявки")
        if "max_changes" in options and self.max_changes is None:
            raise ValueError("Лимит переносов должен быть числом")
        return self


class ReceiverProfile(StrictModel):
    schema_version: Literal["1.0"]
    synthetic_policy: Literal[True]
    receiver_id: ReceiverId
    receiver_name: str = Field(pattern=r"\S")
    acceptance: Acceptance
    notification: Notification
    rescheduling: Rescheduling


class Condition(StrictModel):
    field: Literal["actual_offset_minutes", "expected_offset_minutes", "known_offset_minutes",
                   "acknowledged", "repeated", "minutes_since_notice", "confirmed_changes",
                   "request_offset_minutes"]
    operator: Literal["=", ">", ">=", "<", "<="]
    value: int | bool

    @model_validator(mode="after")
    def check_value(self) -> Self:
        flag = self.field in {"acknowledged", "repeated"}
        if flag != isinstance(self.value, bool) or (flag and self.operator != "="):
            raise ValueError("Для флага нужно равенство с bool, для числового поля — целое число")
        return self


class Rule(StrictModel):
    receiver_id: ReceiverId
    document_id: str = Field(min_length=1)
    version: str = Field(min_length=1)
    rule_id: str = Field(min_length=1)
    category: Category
    event: Literal["arrival", "first_forecast", "notice_followup", "change_request",
                   "change_pending", "change_confirmed", "acceptance_refused"]
    conditions: list[Condition]
    action: str = Field(min_length=1)
    parameters: dict[str, str | int]
    priority: int = Field(ge=1, le=2)
    exceptions: list[str]
    synthetic_policy: Literal[True] = True

    def matches(self, event, **facts):
        return self.event == event and all(
            c.field in facts and facts[c.field] is not None
            and OPS[c.operator](facts[c.field], c.value) for c in self.conditions
        )


class Manifest(StrictModel):
    seed: int
    receivers: int = Field(gt=0)
    documents: int = Field(gt=0)
    rules: int = Field(gt=0)
