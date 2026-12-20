import { mock, HttpResponse } from "..";
import type {
  V1GetDelayOverviewResponse,
  V1GetPredictionQualityResponse,
  V1ListVisitRecordsResponse,
  V1GetSituationCardResponse,
} from "../../gen/data-contracts";
import { now } from "../situations";
const replica = () => ({ data_as_of: now(-1), lag_seconds: "60" });
export function analytics(cards: V1GetSituationCardResponse[]) {
  return [
    mock("GetDelayOverview", () =>
      HttpResponse.json<V1GetDelayOverviewResponse>({
        replica: replica(),
        overview: {
          trips: "160",
          visits: "320",
          visits_with_arrival_fact: "300",
          delayed_visits: "90",
          delay_rate: 0.3,
          predictions: "280",
          predictions_above_threshold: "80",
          mean_delay_probability: 0.32,
          recommendations: "56",
          decisions: "48",
        },
      }),
    ),
    mock("GetPredictionQuality", ({ request }) =>
      HttpResponse.json<V1GetPredictionQualityResponse>({
        replica: replica(),
        threshold: Number(new URL(request.url).searchParams.get("threshold")) || 0.53,
        models: [
          {
            model_version: "risk-2.4",
            samples: "280",
            positives: "90",
            brier_score: 0.128,
            true_positives: "60",
            true_negatives: "170",
            false_positives: "20",
            false_negatives: "30",
            calibration: Array.from({ length: 10 }, (_, i) => ({
              lower: i / 10,
              upper: (i + 1) / 10,
              count: "28",
              mean_predicted: (i + 0.5) / 10,
              observed_rate: [0.04, 0.12, 0.19, 0.28, 0.41, 0.58, 0.61, 0.8, 0.9, 0.98][i],
            })),
          },
        ],
      }),
    ),
    mock("ListVisitRecords", () =>
      HttpResponse.json<V1ListVisitRecordsResponse>({
        replica: replica(),
        records: cards.map((c, i) => ({
          trip_id: c.trip?.id,
          external_trip_id: c.trip?.external_trip_id,
          visit_id: c.visit?.id,
          sequence: 1,
          recipient_code: c.visit?.recipient?.code,
          planned_arrival: now(-240),
          actual_arrival: now(i % 3 ? -250 : -220),
          delayed: i % 3 === 0,
          last_delay_probability: c.forecast?.prediction?.delay_probability,
          last_model_version: c.forecast?.prediction?.model_version,
          decisions: c.decisions?.length ?? 0,
          last_operation_state: c.operations?.[0]?.state,
        })),
      }),
    ),
  ];
}
