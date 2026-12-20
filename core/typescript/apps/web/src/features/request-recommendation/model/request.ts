import { useState, useEffect } from "react";
import { useForm } from "@mantine/form";
import { notifications } from "@mantine/notifications";
import type {
  V1CreateRecommendationResponse,
  V1AskRegulationsResponse,
  V1SearchRegulationsResponse,
} from "@idf/api";
import { useSessionStore } from "@/entities/session";
import { AsyncResource, dayjs, toProtoDate, useList } from "@/shared/lib";
import { errors } from "@/shared/config";
export function useRequest(id: string, zone: string, refresh: () => Promise<void>) {
  const { api } = useSessionStore();
  const [action] = useState(() => new AsyncResource<V1CreateRecommendationResponse>());
  useEffect(() => () => action.dispose(), [action]);
  const form = useForm({ initialValues: { question: "", confirmed_expected_arrival: "" } });
  const submit = form.onSubmit(async (v) => {
    if (action.busy) return;
    const result = await action.load(
      (signal) =>
        api.createRecommendation(
          id,
          {
            question: v.question || undefined,
            confirmed_expected_arrival: v.confirmed_expected_arrival
              ? dayjs.tz(v.confirmed_expected_arrival, zone).toISOString()
              : undefined,
          },
          { signal },
        ),
      true,
    );
    if (result) {
      notifications.show({ message: "Ответ получен" });
      await refresh();
    }
    for (const f of action.error?.fields ?? [])
      form.setFieldError(f.field, f.message || errors[f.code]);
  });
  return { form, submit, action };
}
export function useHistory(id: string, enabled: boolean) {
  const { api } = useSessionStore();
  return useList(id, (page, signal) => api.listRecommendations(id, page, { signal }), enabled);
}
export function useQuestion(search: boolean) {
  const { api } = useSessionStore();
  const [action] = useState(
    () => new AsyncResource<V1AskRegulationsResponse | V1SearchRegulationsResponse>(),
  );
  useEffect(() => () => action.dispose(), [action]);
  const form = useForm({
    initialValues: {
      recipient_id: "",
      question: "",
      as_of: dayjs.utc().format("YYYY-MM-DD"),
      top_k: 5,
    },
    validate: {
      recipient_id: (v) => (v ? null : errors.required),
      question: (v) => (v.trim() ? null : errors.required),
      as_of: (v) => (v ? null : errors.required),
    },
  });
  const submit = form.onSubmit(async (v) => {
    if (action.busy) return;
    const as_of = toProtoDate(dayjs(v.as_of));
    await action.load(
      (signal) =>
        search
          ? api.searchRegulations(
              { query: v.question, recipient_id: v.recipient_id, as_of, top_k: v.top_k },
              { signal },
            )
          : api.askRegulations(
              { question: v.question, recipient_id: v.recipient_id, as_of },
              { signal },
            ),
      true,
    );
    for (const f of action.error?.fields ?? [])
      form.setFieldError(f.field === "query" ? "question" : f.field, f.message || errors[f.code]);
  });
  return { form, submit, action, api };
}
