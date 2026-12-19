import styles from "./details.module.css";
import { Recommendation } from "./Recommendation";
import { Record } from "@/features/record-decision";
import { OperationsPanel } from "@/widgets/operations-panel";
import { Group, Stack, Text, Title } from "@mantine/core";
import { Link } from "react-router";
import { observer } from "mobx-react-lite";
import { recipient } from "@/entities/recipient";
import { Freshness, Visit } from "@/entities/visit";
import { Assessment, Forecast } from "@/entities/forecast";
import { Block, StatusBadge } from "@/shared/ui";
import { routes, path, texts } from "@/shared/config";
import { source } from "@/shared/lib";
import { useCard } from "../model/card";
export const Component = observer(function Card() {
  const { session: s, card } = useCard();
  const c = card.data,
    x = c?.situation;
  return (
    <Block
      resource={card}
      title={
        "Рейс " +
        (x?.external_trip_id ?? "") +
        " · точка " +
        (x?.visit_sequence ?? "") +
        " · " +
        recipient(x?.recipient)
      }
      zone={s.zone}
      empty={!x ? texts.absent : undefined}
    >
      {c && x && (
        <Stack>
          <Group justify="space-between">
            <Group>
              <StatusBadge value={x.status} />
              <StatusBadge value={x.priority_level} />
              <b>{x.priority_score ?? 0} баллов</b>
              <Link to={path(routes.trip, x.trip_id)}>Карточка рейса</Link>
            </Group>{" "}
            {s.dispatcher && x.status !== "SITUATION_STATUS_CLOSED" && (
              <Record card={c} refresh={() => card.refresh()} />
            )}
          </Group>
          <div className={styles.details}>
            <div>
              <section>
                <Title order={4} mb="sm">
                  Причины приоритета
                </Title>
                {x.reasons?.map((r, i) => (
                  <Text key={i} title={r.code}>
                    {r.message} · {r.weight ?? 0}
                  </Text>
                ))}
                <Text size="sm" mt="sm" c="dimmed">
                  Подсказки для проверки ситуации
                </Text>
              </section>
              <section>
                <Title order={4} mb="sm">
                  Риск задержки
                </Title>
                <Forecast value={c.forecast} zone={s.zone} />
              </section>
              <section>
                <Title order={4} mb="sm">
                  Актуальность данных
                </Title>
                <Freshness data={c.trip?.freshness} zone={s.zone} />
                <Text>Последняя координата · {source(c.last_position?.observed_at, s.zone)}</Text>
              </section>
            </div>
            <div>
              <section>
                <Title order={4} mb="sm">
                  Посещение
                </Title>
                <Visit v={c.visit} zone={s.zone} />
              </section>
              <section>
                <Title order={4} mb="sm">
                  Общая оценка рейса
                </Title>
                <Assessment value={c.trip_assessment} />
                <Link to={path(routes.trip, x.trip_id)}>Оценки по точкам</Link>
              </section>
            </div>
          </div>
          <Recommendation card={c} refresh={() => card.refresh()} />
          <OperationsPanel
            decisions={c.decisions}
            operations={c.operations}
            refresh={() => card.refresh()}
          />
        </Stack>
      )}
    </Block>
  );
});
