import styles from "./reports.module.css";
import "@mantine/charts/styles.css";
import { LineChart } from "@mantine/charts";
import { Paper, Stack, Tabs, Text, TextInput, Title } from "@mantine/core";
import { observer } from "mobx-react-lite";
import { Recipient } from "@/entities/recipient";
import { Block, BlockHeader, Rows, StatusBadge } from "@/shared/ui";
import { errors, statuses } from "@/shared/config";
import { stamp, percent, number } from "@/shared/lib";
import { useReports } from "../model/reports";
export const Component = observer(function Reports() {
  const {
    s,
    f,
    tab,
    from,
    to,
    error,
    resource,
    replica,
    overview: o,
    quality,
    items,
    more,
  } = useReports();
  const code = resource.error?.code;
  const invalid = error || (code?.startsWith("period_") ? errors[code] : undefined);
  const empty =
    tab === "overview" ? !o : tab === "records" ? !items.length : !quality?.models?.length;
  return (
    <Stack>
      {error ? (
        <Title order={2}>Аналитика</Title>
      ) : (
        <BlockHeader resource={resource} title="Аналитика" zone={s.zone} />
      )}
      <Tabs value={tab} onChange={f.change("tab")}>
        <Tabs.List>
          <Tabs.Tab value="overview">Задержки</Tabs.Tab>
          <Tabs.Tab value="quality">Качество прогноза</Tabs.Tab>
          <Tabs.Tab value="records">Посещения</Tabs.Tab>
        </Tabs.List>
      </Tabs>
      <div className={styles.filters}>
        <TextInput
          type="date"
          label="Период с"
          value={from}
          onChange={(e) => f.change("from")(e.currentTarget.value)}
        />
        <TextInput
          type="date"
          label="По"
          value={to}
          error={invalid}
          onChange={(e) => f.change("to")(e.currentTarget.value)}
        />
        <Recipient api={s.api} value={f.read("recipient")} onChange={f.change("recipient")} />
        <TextInput
          label="Участок"
          placeholder="ID участка"
          value={f.read("desk") ?? ""}
          onChange={(e) => f.change("desk")(e.currentTarget.value)}
        />
        {tab === "quality" && (
          <>
            <TextInput
              label="Версия модели"
              maxLength={100}
              value={f.read("model") ?? ""}
              onChange={(e) => f.change("model")(e.currentTarget.value)}
            />
            <TextInput
              type="number"
              label="Порог"
              min={0}
              max={1}
              step={0.01}
              value={f.read("threshold") ?? ""}
              onChange={(e) => f.change("threshold")(e.currentTarget.value)}
            />
          </>
        )}
      </div>
      {!error && (
        <Block resource={resource} zone={s.zone} more={more}>
          {replica && (
            <Text c="dimmed" size="xs">
              Данные на {stamp(replica.data_as_of, s.zone)} · Отставание реплики{" "}
              {number(replica.lag_seconds)} с
            </Text>
          )}
          {empty && (
            <Paper withBorder p="lg">
              Нет данных за выбранный период
            </Paper>
          )}
          {tab === "overview" && o && (
            <div className={styles.summary}>
              {Object.entries({
                "Выполнение рейсов": {
                  "Доля задержек": percent(o.delay_rate),
                  Опоздания: number(o.delayed_visits),
                  "С фактом прибытия": number(o.visits_with_arrival_fact),
                  Посещения: number(o.visits),
                  Рейсы: number(o.trips),
                },
                Прогнозирование: {
                  "Средний риск": percent(o.mean_delay_probability),
                  Прогнозы: number(o.predictions),
                  "Не ниже порога": number(o.predictions_above_threshold),
                },
                "Работа диспетчеров": {
                  Рекомендации: number(o.recommendations),
                  Решения: number(o.decisions),
                },
              }).map(([title, values]) => (
                <section key={title}>
                  <Title order={4}>{title}</Title>
                  <dl>
                    {Object.entries(values).map(([k, v]) => (
                      <div key={k}>
                        <dt>{k}</dt>
                        <dd>{v}</dd>
                      </div>
                    ))}
                  </dl>
                </section>
              ))}
            </div>
          )}
          {tab === "quality" &&
            quality?.models?.map((m) => (
              <Paper withBorder p="lg" key={m.model_version}>
                <div className={styles.quality}>
                  <Stack>
                    <Title order={3}>
                      {m.model_version} · Brier {number(m.brier_score)}
                    </Title>
                    <Text>
                      Порог {percent(quality.threshold)} · Наблюдений {number(m.samples)} · Задержек{" "}
                      {number(m.positives)}
                    </Text>
                    <Rows
                      headers={["Матрица ошибок", "Факт задержки", "Без задержки"]}
                      rows={[
                        {
                          cells: [
                            "Прогноз задержки",
                            number(m.true_positives),
                            number(m.false_positives),
                          ],
                        },
                        {
                          cells: [
                            "Без задержки",
                            number(m.false_negatives),
                            number(m.true_negatives),
                          ],
                        },
                      ]}
                    />
                  </Stack>
                  <Stack miw={0}>
                    <Title order={4}>Калибровка прогноза</Title>
                    <div className={styles.chart}>
                      <LineChart
                        miw={Math.max(640, (m.calibration?.length ?? 0) * 62 + 80)}
                        h={240}
                        strokeWidth={2}
                        gridColor="gray.2"
                        textColor="gray.7"
                        yAxisProps={{ domain: [0, 1], width: 68 }}
                        xAxisProps={{
                          interval: 0,
                          padding: { left: 24, right: 36 },
                          tickFormatter: (v: string) => v.replace(/\s%–/, "–").replace(/\s%/, "%"),
                        }}
                        dataKey="range"
                        withLegend
                        curveType="linear"
                        valueFormatter={(n) => percent(n)}
                        data={(m.calibration ?? []).map((b) => ({
                          range: percent(b.lower) + "–" + percent(b.upper),
                          predicted: b.mean_predicted ?? 0,
                          actual: b.observed_rate ?? 0,
                        }))}
                        series={[
                          { name: "predicted", label: "Средний прогноз", color: "blue.7" },
                          { name: "actual", label: "Доля задержек", color: "orange.8" },
                        ]}
                      />
                    </div>
                  </Stack>
                </div>
              </Paper>
            ))}
          {tab === "records" && !!items.length && (
            <Rows
              headers={[
                "Рейс / точка",
                "Получатель",
                "План",
                "Факт",
                "Задержка",
                "Прогноз",
                "Решений",
                "Последняя операция",
              ]}
              rows={items.map((v) => ({
                id: v.visit_id,
                cells: [
                  v.external_trip_id + " · " + v.sequence,
                  v.recipient_code,
                  stamp(v.planned_arrival, s.zone),
                  stamp(v.actual_arrival, s.zone),
                  v.actual_arrival ? (v.delayed ? "Да" : "Нет") : "—",
                  v.last_delay_probability === undefined
                    ? "—"
                    : percent(v.last_delay_probability) + " · " + v.last_model_version,
                  number(v.decisions),
                  v.last_operation_state ? (
                    <StatusBadge
                      value={statuses.OperationState.find((x) => x === v.last_operation_state)}
                    />
                  ) : (
                    "—"
                  ),
                ],
              }))}
            />
          )}
        </Block>
      )}
    </Stack>
  );
});
