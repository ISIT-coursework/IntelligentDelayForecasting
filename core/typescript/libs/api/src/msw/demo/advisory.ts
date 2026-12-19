import { mock, HttpResponse, failure } from "..";
import type {
  V1GetSituationCardResponse,
  V1Recommendation,
  V1Citation,
  V1AskRegulationsRequest,
  V1SearchRegulationsRequest,
  AdvisoryServiceCreateRecommendationBody,
} from "../../gen/data-contracts";
import { id, now, recipients } from "../situations";
import { uuid7 } from "../../http/client";
function citation(recipient?: string): V1Citation {
  const i = Math.max(
    0,
    recipients.findIndex((r) => r.id === recipient),
  );
  return {
    citation_id: "basis-1",
    document_id: id(1100 + i),
    version_id: id(1200 + i * 10),
    document_title: "Порядок приёмки · " + recipients[i]?.name,
    version_label: "Редакция 1",
    section_path: ["Приёмка", "Пункт 4.2"],
    text: "При изменении окна согласуйте время с получателем.\nПодтверждённое время укажите в заявке.",
  };
}
export function advisory(cards: V1GetSituationCardResponse[]) {
  const history = new Map<string, V1Recommendation[]>();
  return [
    mock("CreateRecommendation", async ({ request, params }) => {
      const c = cards.find((c) => c.situation?.id === params.situation_id);
      if (!c) return failure(404, "situation_not_found");
      const body = (await request.json()) as AdvisoryServiceCreateRecommendationBody;
      const item: V1Recommendation = {
        id: uuid7(),
        situation_id: c.situation!.id,
        question: body.question,
        status: "ANSWER_STATUS_GROUNDED",
        answer: "Свяжитесь с получателем и согласуйте новое окно приёмки.",
        citations: [citation(c.visit?.recipient?.id)],
        actions: [
          {
            kind: "ACTION_KIND_RECEPTION_RESCHEDULE",
            description: "Запросить новое окно",
            condition: "После согласования времени",
            citation_ids: ["basis-1"],
          },
        ],
        generator_model: "demo",
        created_at: now(),
      };
      c.latest_recommendation = item;
      history.set(item.situation_id!, [item, ...(history.get(item.situation_id!) ?? [])]);
      return HttpResponse.json({ recommendation: item }, { status: 201 });
    }),
    mock("ListRecommendations", ({ params }) =>
      HttpResponse.json({ recommendations: history.get(String(params.situation_id)) ?? [] }),
    ),
    mock("AskRegulations", async ({ request }) => {
      const b = (await request.json()) as V1AskRegulationsRequest;
      return HttpResponse.json({
        status: "ANSWER_STATUS_GROUNDED",
        answer: "Время приёмки согласуется с получателем.",
        citations: [citation(b.recipient_id)],
      });
    }),
    mock("SearchRegulations", async ({ request }) => {
      const b = (await request.json()) as V1SearchRegulationsRequest;
      return HttpResponse.json({ hits: [{ rank: 1, citation: citation(b.recipient_id) }] });
    }),
  ];
}
