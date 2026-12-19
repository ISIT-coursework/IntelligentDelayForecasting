import styles from "./tables.module.css";
import { useEffect } from "react";
import { Navigate } from "react-router";
import { notifications } from "@mantine/notifications";
import { Alert, Button, CopyButton, Group } from "@mantine/core";
import type { ApiError } from "@idf/api";
import { texts, describe, errors, statuses, label, type Status } from "@/shared/config";
export function StatusBadge({ value }: { value?: Status }) {
  const { label, color } = describe(value);
  return (
    <span className={styles.status} data-color={color}>
      {label}
    </span>
  );
}
export function message(e: ApiError) {
  const code = e.code === "dependency_unavailable" ? (e.metadata.dependency ?? e.code) : e.code;
  return e.status === 404
    ? texts.absent
    : (errors[code] || e.message || errors.internal!).replace(/\{(\w+)\}/g, (_, k: string) => {
        const value = e.metadata[k];
        const status = [...statuses.OperationState, ...statuses.VersionStatus].find(
          (v) => v === value,
        );
        return status ? label(status) : (value ?? "—");
      });
}
export function Copy({ value }: { value: string }) {
  return (
    <CopyButton value={value}>
      {({ copied, copy }) => (
        <Button size="compact-xs" variant="subtle" onClick={copy}>
          {copied ? "Скопировано" : "Скопировать"}
        </Button>
      )}
    </CopyButton>
  );
}
export function ErrorAlert({
  error,
  retry,
  returnTo,
}: {
  error?: ApiError;
  retry?: () => void;
  returnTo?: string;
}) {
  const unavailable = error?.status === 404 && returnTo;
  useEffect(() => {
    if (error && (unavailable || error.code === "permission_denied")) {
      notifications.show({
        autoClose: false,
        color: "red",
        message: (
          <>
            {message(error)}
            {error.requestId && (
              <>
                {" "}
                · Код запроса: {error.requestId} <Copy value={error.requestId} />
              </>
            )}
          </>
        ),
      });
    }
  }, [error, unavailable]);
  if (unavailable) return <Navigate to={unavailable} replace />;

  if (!error) return null;
  return (
    <Alert color="red" role="alert">
      {message(error)}
      {error.fields.map((f) => (
        <div key={f.field}>{f.message || errors[f.code]}</div>
      ))}
      <Group>
        {error.requestId && (
          <>
            Код запроса: {error.requestId}
            <Copy value={error.requestId} />
          </>
        )}
        {retry && (
          <Button variant="light" onClick={retry}>
            Повторить
          </Button>
        )}
      </Group>
    </Alert>
  );
}
