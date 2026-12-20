import { Button, SimpleGrid, Group, Paper, Select, Stack, Tabs, Title, Text } from "@mantine/core";
import { Link } from "react-router";
import { observer } from "mobx-react-lite";
import { Visit } from "@/entities/visit";
import { recipient } from "@/entities/recipient";
import { Assessment, Forecast } from "@/entities/forecast";
import { Block, ErrorAlert, Rows, StatusBadge } from "@/shared/ui";
import { path, routes } from "@/shared/config";
import { source, stamp, percent } from "@/shared/lib";
import { useDetail } from "../model/detail";
export const Component = observer(function Trip() {
  const {
    trip,
    forecast,
    queue,
    refresh,
    plans,
    plan,
    positions,
    predictions,
    f,
    tab,
    version,
    visit,
    s,
  } = useDetail();
  const visits = trip.data?.visits ?? [],
    z = s.zone;
  const coordinates = positions.pages.flatMap((p) => p.positions ?? []),
    history = predictions.pages.flatMap((p) => p.predictions ?? []),
    versions = plans.pages.flatMap((p) => p.plan_versions ?? []);
  return (
    <Block resource={trip} title={"Рейс " + (trip.data?.trip?.external_trip_id ?? "")} zone={z}>
      <Group>
        <StatusBadge value={trip.data?.trip?.status} />
        <Text>{trip.data?.trip?.customer_name}</Text>
      </Group>
      <Paper withBorder p="lg">
        <Block
          resource={forecast}
          order={3}
          title="Общая оценка рейса"
          zone={z}
          action={
            s.dispatcher && (
              <Button loading={refresh.state.busy} onClick={() => void refresh.request()}>
                Обновить прогноз
              </Button>
            )
          }
        >
          <Assessment value={forecast.data?.assessment} />
        </Block>
      </Paper>
      <ErrorAlert returnTo={routes.trips} error={refresh.state.error} />
      <Tabs value={tab} onChange={f.change("tab")}>
        <Tabs.List>
          {Object.entries({
            points: "Посещения",
            plans: "Версии плана",
            positions: "Координаты",
            history: "История прогнозов точки",
          }).map(([k, v]) => (
            <Tabs.Tab value={k} key={k}>
              {v}
            </Tabs.Tab>
          ))}
        </Tabs.List>
      </Tabs>
      {tab === "points" && (
        <>
          <ErrorAlert error={queue.resource.error} />
          {!visits.length && "Посещений нет"}
          {visits.map((v) => {
            const x = queue.pages
              .flatMap((p) => p.situations ?? [])
              .find((x) => x.visit_id === v.id);
            return (
              <Paper withBorder p="lg" key={v.id}>
                <SimpleGrid cols={{ base: 1, md: 2 }}>
                  <Stack gap="xs">
                    <Group>
                      <Title order={4}>
                        Точка {v.sequence} · {recipient(v.recipient)}
                      </Title>
                      <StatusBadge value={v.status} />
                    </Group>
                    <Visit v={v} zone={z} />
                    {x && <Link to={path(routes.card, x.id)}>Открыть ситуацию</Link>}
                  </Stack>
                  <Forecast
                    value={forecast.data?.visits?.find((p) => p.visit_id === v.id)}
                    zone={z}
                  />
                </SimpleGrid>
              </Paper>
            );
          })}
        </>
      )}
      {tab === "plans" && (
        <Block {...plans} zone={z} empty={!versions.length ? "Версий плана нет" : undefined}>
          {versions.map((v) => (
            <Button variant="light" key={v.version} onClick={() => f.change("version")(v.version!)}>
              Версия {v.version} · {v.source} · {stamp(v.received_at, z)}
            </Button>
          ))}
          {version && (
            <Block resource={plan} zone={z}>
              {plan.data?.plan_version?.visits?.map((v) => (
                <Paper withBorder p="lg" key={v.id}>
                  Точка {v.sequence} · {recipient(v.recipient)}
                  <Visit v={v} zone={z} />
                </Paper>
              ))}
            </Block>
          )}
        </Block>
      )}
      {tab === "positions" && (
        <Block {...positions} zone={z} empty={!coordinates.length ? "Координат нет" : undefined}>
          <Rows
            headers={["Широта", "Долгота", "Время", "Провайдер"]}
            rows={coordinates.map((p) => ({
              cells: [p.point?.lat ?? 0, p.point?.lon ?? 0, source(p.observed_at, z), p.provider],
            }))}
          />
        </Block>
      )}
      {tab === "history" && (
        <>
          <Select
            label="Точка"
            data={visits.map((v) => ({
              value: v.id!,
              label: v.sequence + " · " + recipient(v.recipient),
            }))}
            value={visit ?? null}
            onChange={f.change("visit")}
          />
          {visit && (
            <Block {...predictions} zone={z} empty={!history.length ? "Прогнозов нет" : undefined}>
              <Rows
                headers={["Рассчитан", "Модель", "Признаки", "Вероятность", "Порог"]}
                rows={history.map((p) => ({
                  id: p.id,
                  cells: [
                    stamp(p.produced_at, z),
                    p.model_version,
                    p.feature_set_version,
                    percent(p.delay_probability),
                    percent(p.risk_threshold),
                  ],
                }))}
              />
            </Block>
          )}
        </>
      )}
    </Block>
  );
});
