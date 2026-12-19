import { Button, Group, Paper, Skeleton, Stack, Text, Title } from "@mantine/core";
import type { ReactNode, CSSProperties } from "react";
import { Link } from "react-router";
import { RefreshCw } from "lucide-react";
import { observer } from "mobx-react-lite";
import type { ApiError } from "@idf/api";
import { stamp } from "@/shared/lib";
import { label, type Status } from "@/shared/config";
import { ErrorAlert } from "./feedback";
import styles from "./tables.module.css";
export const choices = (values: readonly Status[]) =>
  values.map((value) => ({ value, label: label(value) }));
type Resource = {
  busy: boolean;
  loadedAt?: string;
  error?: ApiError;
  refresh: () => Promise<void>;
};
export const BlockHeader = observer(function BlockHeader({
  resource,
  zone,
  title,
  action,
  order = 2,
}: {
  resource: Resource;
  zone: string;
  title: string;
  action?: ReactNode;
  order?: 2 | 3;
}) {
  return (
    <Group justify="space-between">
      <Title order={order}>{title}</Title>
      <Group>
        {resource.loadedAt && (
          <Text size="xs" c="dimmed">
            Обновлено в {stamp(resource.loadedAt, zone)}
          </Text>
        )}
        <Button
          variant="default"
          disabled={resource.busy}
          leftSection={<RefreshCw size={14} />}
          onClick={() => void resource.refresh()}
        >
          Обновить
        </Button>
        {action}
      </Group>
    </Group>
  );
});
export const Block = observer(function Block({
  resource,
  zone,
  title,
  children,
  empty,
  more,
  order,
  filters,
  action,
}: {
  resource: Resource;
  zone: string;
  title?: string;
  children?: ReactNode;
  empty?: string;
  more?: () => void;
  order?: 2 | 3;
  filters?: ReactNode;
  action?: ReactNode;
}) {
  const refresh = () => void resource.refresh();
  return (
    <Stack gap="md">
      {title && (
        <BlockHeader resource={resource} title={title} zone={zone} action={action} order={order} />
      )}
      {filters && <div className={styles.filters}>{filters}</div>}
      {resource.error && resource.loadedAt && (
        <Text c="orange.9">Не удалось обновить · {stamp(resource.loadedAt, zone)}</Text>
      )}
      <ErrorAlert error={resource.error} retry={refresh} />
      {resource.loadedAt ? (
        <>
          {empty ? (
            <Paper withBorder p="lg" ta="center" py="xl" c="dimmed">
              {empty}
            </Paper>
          ) : (
            children
          )}
          {more && (
            <Button variant="default" mx="auto" onClick={more} disabled={resource.busy}>
              Показать ещё
            </Button>
          )}
        </>
      ) : (
        !resource.error && <Skeleton height={160} aria-label="Загрузка" />
      )}
    </Stack>
  );
});
export function Rows({
  headers,
  rows,
  columns,
}: {
  headers: string[];
  rows: { id?: string; to?: string; cells: ReactNode[] }[];
  columns?: string;
}) {
  return (
    <div
      className={styles.table}
      style={
        {
          "--width": headers.length * 132 + "px",
          "--cols": columns ?? "repeat(" + headers.length + ",1fr)",
        } as CSSProperties
      }
    >
      <div className={styles.row}>
        {headers.map((h) => (
          <span key={h}>{h}</span>
        ))}
      </div>
      {rows.map(({ id, to, cells }, i) => {
        const content = cells.map((cell, j) => <span key={headers[j]}>{cell ?? "—"}</span>);
        return to ? (
          <Link className={styles.row} to={to} key={id ?? i}>
            {content}
          </Link>
        ) : (
          <div key={id ?? i} className={styles.row}>
            {content}
          </div>
        );
      })}
    </div>
  );
}
