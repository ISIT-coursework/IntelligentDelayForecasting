import { useState } from "react";
import { Button, Drawer, Paper, Stack, Text, Title } from "@mantine/core";
import type { V1Citation, V1Recommendation } from "@idf/api";
import { Download } from "@/features/regulation-actions";
import { label, texts } from "@/shared/config";
import { stamp } from "@/shared/lib";
import { StatusBadge } from "@/shared/ui";
const title = (c: V1Citation) =>
  [c.document_title, c.version_label, ...(c.section_path ?? [])].join(" · ");
export function Fragment({ citation: c }: { citation: V1Citation }) {
  return (
    <Stack>
      <Text fw={700}>{title(c)}</Text>
      <Text style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{c.text}</Text>
      {c.document_id && c.version_id && <Download doc={c.document_id} version={c.version_id} />}
    </Stack>
  );
}
export function Answer({ value: v, zone }: { value?: V1Recommendation; zone: string }) {
  const [fragment, set] = useState<V1Citation>();
  if (!v) return <Text>{texts.missing}</Text>;
  const links = (items?: V1Citation[]) =>
    items?.map((t, i) => (
      <Button
        key={t.citation_id ?? i}
        variant="subtle"
        style={{ alignSelf: "start", maxWidth: "100%" }}
        h="auto"
        py="xs"
        styles={{ label: { whiteSpace: "normal", textAlign: "left" } }}
        onClick={() => set(t)}
      >
        {title(t)}
      </Button>
    ));
  const grounded = v.status === "ANSWER_STATUS_GROUNDED" && !!v.citations?.length;
  return (
    <Stack aria-live="polite">
      <StatusBadge value={v.status} />
      {v.question && <Text fw={600}>{v.question}</Text>}
      {grounded && (
        <>
          <Text style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{v.answer}</Text>
          {v.actions?.map((a, i) => (
            <Paper withBorder p="lg" key={i}>
              <Stack>
                <b>{label(a.kind)}</b>
                <Text>{a.description}</Text>
                {a.condition && <Text>Условие · {a.condition}</Text>}
                {links(v.citations?.filter((c) => a.citation_ids?.includes(c.citation_id!)))}
              </Stack>
            </Paper>
          ))}
        </>
      )}
      {!!v.citations?.length && <Title order={5}>Основания</Title>}
      {links(v.citations)}
      {v.missing_information?.map((t, i) => (
        <Text key={i}>Нужны сведения · {t}</Text>
      ))}
      {v.warnings?.map((t, i) => (
        <Text c="orange.9" key={i}>
          {t}
        </Text>
      ))}
      {!!v.discarded_citations && (
        <Text>Отброшено ссылок вне действующих регламентов: {v.discarded_citations}</Text>
      )}
      {v.created_at && (
        <Text c="dimmed" size="sm">
          {v.generator_model} · {stamp(v.created_at, zone)}
        </Text>
      )}
      <Drawer
        position="right"
        title="Фрагмент регламента"
        opened={!!fragment}
        onClose={() => set(undefined)}
      >
        {fragment && <Fragment citation={fragment} />}
      </Drawer>
    </Stack>
  );
}
