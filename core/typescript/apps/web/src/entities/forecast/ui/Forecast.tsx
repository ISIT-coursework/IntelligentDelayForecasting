import { Stack, Text, Title } from "@mantine/core";
import type { V1VisitForecast, V1TripAssessment } from "@idf/api";
import { texts, errors, label } from "@/shared/config";
import { number, percent, stamp } from "@/shared/lib";
import { StatusBadge } from "@/shared/ui";
export function Forecast({ value, zone }: { value?: V1VisitForecast; zone: string }) {
  if (!value) return <Text>{texts.missing}</Text>;
  const p = value.prediction;
  return (
    <Stack gap="xs">
      <StatusBadge value={value.availability} />
      {p && value.availability === "FORECAST_AVAILABILITY_UNAVAILABLE" && (
        <Text c="orange.9">Устаревший прогноз</Text>
      )}
      {(value.reason_code || value.reason_message) && (
        <Text>
          {value.reason_message ||
            errors[value.reason_code!] ||
            "Прогноз недоступен (код " + value.reason_code + ")"}
        </Text>
      )}
      {p && (
        <>
          <Title order={2}>{percent(p.delay_probability)}</Title>
          <Text>
            {p.event?.description} · порог {percent(p.risk_threshold)} ·{" "}
            {p.above_threshold ? "не ниже порога" : "ниже порога"}
          </Text>
          <Text size="xs" c="dimmed">
            Модель {p.model_version} · Признаки {p.feature_set_version} ·{" "}
            {stamp(p.produced_at, zone)}
          </Text>
        </>
      )}
    </Stack>
  );
}
export function Assessment({ value: v }: { value?: V1TripAssessment }) {
  if (v?.status === "TRIP_ASSESSMENT_STATUS_AVAILABLE")
    return (
      <Text>
        {v.event?.description} · {number(v.value)} (метод {v.method})
      </Text>
    );
  return (
    <Text>
      {label(v?.status)
        .replace("{covered_visits}", String(v?.covered_visits ?? 0))
        .replace("{pending_visits}", String(v?.pending_visits ?? 0))}
    </Text>
  );
}
