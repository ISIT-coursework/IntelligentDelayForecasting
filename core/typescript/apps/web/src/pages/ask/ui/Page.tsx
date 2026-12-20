import { Button, Group, Paper, Stack, Tabs, Textarea, TextInput, Title } from "@mantine/core";
import { observer } from "mobx-react-lite";
import { Answer, Fragment } from "@/widgets/recommendation-panel";
import { Waiting, useQuestion } from "@/features/request-recommendation";
import { Recipient } from "@/entities/recipient";
import { useSessionStore } from "@/entities/session";
import { useFilters } from "@/shared/lib";
const Question = observer(function Question({ search }: { search: boolean }) {
  const { form, submit, action, api } = useQuestion(search);
  const s = useSessionStore(),
    v = action.data;
  const hits = v && "hits" in v ? (v.hits ?? []) : [];
  return (
    <Stack>
      <Paper withBorder p="lg">
        <form onSubmit={submit}>
          <Stack>
            <Group align="start">
              <Recipient
                api={api}
                value={form.values.recipient_id || undefined}
                onChange={(v) => form.setFieldValue("recipient_id", v ?? "")}
                error={
                  typeof form.errors.recipient_id === "string"
                    ? form.errors.recipient_id
                    : undefined
                }
              />
              <TextInput type="date" label="Дата действия" {...form.getInputProps("as_of")} />
              {search && (
                <TextInput
                  type="number"
                  label="Число результатов"
                  min={1}
                  max={20}
                  required
                  value={form.values.top_k}
                  onChange={(e) => form.setFieldValue("top_k", Number(e.currentTarget.value))}
                />
              )}
            </Group>
            <Textarea
              minRows={4}
              autosize
              label={search ? "Запрос" : "Вопрос"}
              maxLength={2000}
              {...form.getInputProps("question")}
            />
            <Waiting action={action} />
            <Button style={{ alignSelf: "start" }} type="submit" disabled={action.busy}>
              {search ? "Найти" : "Получить ответ"}
            </Button>
          </Stack>
        </form>
      </Paper>
      {v &&
        (search ? (
          hits.length ? (
            hits.map((h) => (
              <Paper withBorder p="lg" key={h.rank}>
                Ранг {h.rank}
                {h.citation && <Fragment citation={h.citation} />}
              </Paper>
            ))
          ) : (
            "Фрагментов не найдено"
          )
        ) : (
          <Paper withBorder p="lg">
            <Answer value={"status" in v ? v : undefined} zone={s.zone} />
          </Paper>
        ))}
    </Stack>
  );
});
export function Component() {
  const f = useFilters(),
    tab = f.read("tab") ?? "ask";
  return (
    <Stack maw={900}>
      <Title order={2}>Вопрос по регламентам</Title>
      <Tabs value={tab} onChange={f.change("tab")}>
        <Tabs.List>
          <Tabs.Tab value="ask">Вопрос</Tabs.Tab>
          <Tabs.Tab value="search">Поиск</Tabs.Tab>
        </Tabs.List>
      </Tabs>
      <Question key={tab} search={tab === "search"} />
    </Stack>
  );
}
