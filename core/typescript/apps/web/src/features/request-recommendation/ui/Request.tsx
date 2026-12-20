import { routes } from "@/shared/config";
import { Button, Group, SimpleGrid, Loader, Stack, Text, Textarea, TextInput } from "@mantine/core";
import { observer } from "mobx-react-lite";
import { runInAction } from "mobx";
import type { AsyncResource } from "@/shared/lib";
import { ErrorAlert } from "@/shared/ui";
import { useRequest } from "../model/request";
export const Waiting = observer(function Waiting({
  action,
  returnTo,
}: {
  action: AsyncResource<unknown>;
  returnTo?: string;
}) {
  return action.busy ? (
    <Group aria-live="polite">
      <Loader size="sm" />
      <Text>Подбираем основания по регламентам…</Text>
      <Button
        variant="default"
        onClick={() => {
          action.dispose();
          runInAction(() => {
            action.status = "idle";
          });
        }}
      >
        Отменить ожидание
      </Button>
    </Group>
  ) : (
    <ErrorAlert returnTo={returnTo} error={action.error} />
  );
});
export const Request = observer(function Request({
  id,
  zone,
  refresh,
}: {
  id: string;
  zone: string;
  refresh: () => Promise<void>;
}) {
  const { form, submit, action } = useRequest(id, zone, refresh);
  return (
    <form onSubmit={submit}>
      <Stack>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <Textarea
            label="Вопрос (необязательно)"
            maxLength={2000}
            {...form.getInputProps("question")}
          />
          <TextInput
            type="datetime-local"
            label={"Подтверждённое ожидаемое прибытие · " + zone}
            description="Только подтверждённое значение, не из прогноза"
            {...form.getInputProps("confirmed_expected_arrival")}
          />
        </SimpleGrid>
        <Waiting returnTo={routes.situations} action={action} />
        <Button
          variant="default"
          style={{ alignSelf: "start" }}
          disabled={action.busy}
          type="submit"
        >
          Запросить рекомендацию
        </Button>
      </Stack>
    </form>
  );
});
