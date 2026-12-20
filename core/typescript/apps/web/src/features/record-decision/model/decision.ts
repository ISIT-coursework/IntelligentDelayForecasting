import { makeAutoObservable, runInAction } from "mobx";
import {
  uuid7,
  type Api,
  type V1GetSituationCardResponse,
  type V1DecisionKind,
  type V1RecommendationOutcome,
  type V1VisitPlanChange,
  type DecisionServiceRecordDecisionBody,
  type V1RecordDecisionResponse,
  type V1GetTripResponse,
} from "@idf/api";
import { dayjs, AsyncResource } from "@/shared/lib";
import { errors } from "@/shared/config";
export class DecisionModel {
  kind: V1DecisionKind = "DECISION_KIND_NO_ACTION";
  outcome: V1RecommendationOutcome = "RECOMMENDATION_OUTCOME_NONE";
  basis: string[] = [];
  rationale = "";
  start = "";
  end = "";
  reason = "delay_risk";
  comment = "";
  changes: Record<string, { arrival?: string; order?: string; cancel?: boolean }> = {};
  fields: Record<string, string> = {};
  review = false;
  last = "";
  payload?: DecisionServiceRecordDecisionBody;
  result = new AsyncResource<V1RecordDecisionResponse>();
  trip = new AsyncResource<V1GetTripResponse>();
  constructor(
    readonly api: Api,
    readonly card: V1GetSituationCardResponse,
    readonly zone: string,
  ) {
    makeAutoObservable(this, { api: false, card: false }, { autoBind: true });
  }
  get visits() {
    return this.trip.data?.visits ?? [];
  }
  get linked() {
    return this.outcome !== "RECOMMENDATION_OUTCOME_NONE";
  }
  setKind(value: V1DecisionKind) {
    this.kind = value;
    if (value === "DECISION_KIND_PLAN_CHANGE" && !this.trip.data)
      void this.trip.load((signal) => this.api.getTrip(this.card.trip!.id!, { signal }));
  }
  dispose() {
    this.trip.dispose();
    this.result.dispose();
  }
  prepare() {
    const fields: Record<string, string> = {};
    const version = this.card.trip?.current_plan_version;
    if (!version || !this.card.situation?.id) {
      this.fields = { form: "Не хватает данных плана рейса" };
      return;
    }
    if (!this.rationale.trim()) fields.rationale = errors.required!;
    const body: Omit<DecisionServiceRecordDecisionBody, "idempotency_key"> = {
      kind: this.kind,
      plan_version: version,
      rationale: this.rationale,
      recommendation_outcome: this.outcome,
    };
    if (this.linked) {
      body.recommendation_id = this.card.latest_recommendation?.id;
      body.basis_citation_ids = [...this.basis];
    }
    if (this.kind === "DECISION_KIND_RECEPTION_RESCHEDULE") {
      if (
        !this.start ||
        !this.end ||
        this.start >= this.end ||
        dayjs.tz(this.start, this.zone).valueOf() <= Date.now()
      )
        fields.start = errors.reschedule_window_invalid!;
      else
        body.reschedule = {
          proposed_window: {
            start: dayjs.tz(this.start, this.zone).toISOString(),
            end: dayjs.tz(this.end, this.zone).toISOString(),
          },
          reason_code: this.reason,
          comment: this.comment || undefined,
        };
    }
    if (this.kind === "DECISION_KIND_PLAN_CHANGE") {
      const changes: V1VisitPlanChange[] = [];
      const orders = new Set<number>();
      for (const v of this.visits) {
        const visit_id = v.id!,
          row = this.changes[visit_id] ?? {};
        const order = row.order ? Number(row.order) : v.sequence!;
        if (
          !Number.isInteger(order) ||
          order < 1 ||
          order > this.visits.length ||
          orders.has(order)
        )
          fields[visit_id] = "Нужен уникальный номер от 1 до " + this.visits.length;
        orders.add(order);
        if (row.cancel) changes.push({ visit_id, cancel: true });
        else if (row.arrival)
          changes.push({
            visit_id,
            new_planned_arrival: dayjs
              .tz(row.arrival, v.planned_arrival?.time_zone || this.zone)
              .toISOString(),
          });
        else if (order !== v.sequence) changes.push({ visit_id, new_sequence: order });
      }
      if (!changes.length || changes.length > 50) fields.form = "Измените от 1 до 50 посещений";
      body.plan_change = { changes };
    }
    this.fields = fields;
    if (Object.keys(fields).length) return;
    const fingerprint = JSON.stringify(body);
    if (fingerprint !== this.last) {
      this.payload = { ...body, idempotency_key: uuid7() };
      this.last = fingerprint;
    }
    this.review = true;
  }
  async submit() {
    if (!this.review || !this.payload || this.result.busy || this.result.data) return;
    const body = this.payload;
    const response = await this.result.load((signal) =>
      this.api.recordDecision(this.card.situation!.id!, body, { signal }),
    );
    const e = this.result.error;
    if (e)
      runInAction(() => {
        if (e.code === "idempotency_key_reused") {
          this.last = "";
          this.review = false;
        }
        if (
          e.fields.length ||
          [
            "reschedule_window_invalid",
            "plan_change_invalid",
            "decision_parameters_mismatch",
            "validation_failed",
          ].includes(e.code)
        ) {
          this.review = false;
          if (e.code === "reschedule_window_invalid") this.fields.start = errors[e.code]!;
          for (const f of e.fields) {
            const index = f.field.match(/changes\[(\d+)\]/)?.[1];
            const field = index
              ? body.plan_change?.changes[Number(index)]?.visit_id
              : f.field.includes("window")
                ? "start"
                : f.field.split(".").at(-1);
            this.fields[field ?? "form"] = f.message || errors[f.code] || f.code;
          }
        }
      });
    return response;
  }
}
