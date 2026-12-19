import { Answer } from "@/widgets/recommendation-panel";
import { Paper, Group, Title, SimpleGrid } from "@mantine/core";
import { observer } from "mobx-react-lite";
import { OperationsPanel } from "@/widgets/operations-panel";
import { Forecast } from "@/entities/forecast";
import { Visit } from "@/entities/visit";
import { Block, Copy, Rows } from "@/shared/ui";
import { stamp } from "@/shared/lib";
import { useTrace } from "../model/trace";
export const Component = observer(function Trace() {
  const { s, trace } = useTrace(),
    c = trace.data,
    id = c?.decision?.situation_id;
  return (
    <Block
      resource={trace}
      zone={s.zone}
      title="Трассировка решения"
      empty={!c?.decision ? "Решение отсутствует" : undefined}
    >
      <Group>
        Идентификатор ситуации · {id}
        {id && <Copy value={id} />}
      </Group>
      <OperationsPanel
        decisions={c?.decision ? [c.decision] : []}
        operations={c?.operation ? [c.operation] : []}
      />
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Paper withBorder p="lg">
          <Title order={4} mb="sm">
            Рекомендация
          </Title>
          {c?.recommendation ? (
            <Answer value={c.recommendation} zone={s.zone} />
          ) : (
            "Без рекомендации"
          )}
        </Paper>
        <Paper withBorder p="lg">
          <Title order={4} mb="sm">
            Прогноз
          </Title>
          {c?.prediction ? (
            <Forecast
              value={{ prediction: c.prediction, availability: "FORECAST_AVAILABILITY_AVAILABLE" }}
              zone={s.zone}
            />
          ) : (
            "Прогноз на момент решения отсутствовал"
          )}
        </Paper>
        <Paper withBorder p="lg">
          <Title order={4} mb="sm">
            Снимок рейса
          </Title>
          {c?.snapshot?.id} · {stamp(c?.snapshot?.as_of, s.zone)}
          {c?.snapshot?.visits?.map((v) => (
            <Visit v={v} key={v.id} zone={s.zone} />
          ))}
        </Paper>
        <Paper withBorder p="lg">
          <Title order={4} mb="sm">
            Версия плана {c?.plan_version?.version}
          </Title>
          {c?.plan_version?.visits?.map((v) => (
            <Visit v={v} key={v.id} zone={s.zone} />
          ))}
        </Paper>
      </SimpleGrid>
      <Title order={3}>Журнал аудита</Title>
      <Rows
        headers={["Время", "Сотрудник", "Событие"]}
        columns="1fr 1.2fr 3fr"
        rows={(c?.audit ?? []).map((a) => ({
          cells: [stamp(a.at, s.zone), a.actor?.display_name, a.summary || a.action],
        }))}
      />
    </Block>
  );
});
