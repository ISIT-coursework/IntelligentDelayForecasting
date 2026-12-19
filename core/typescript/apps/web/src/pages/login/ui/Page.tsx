import { Paper, Stack, Title, Text, Center } from "@mantine/core";
import { Brand } from "@/shared/ui";
import { Navigate, useSearchParams } from "react-router";
import { observer } from "mobx-react-lite";
import { Login } from "@/features/auth-by-login";
import { useSessionStore } from "@/entities/session";
import { routes, env, safeNext, errors } from "@/shared/config";
export const Component = observer(function LoginPage() {
  const session = useSessionStore();
  const [params] = useSearchParams();
  if (session.user) return <Navigate replace to={safeNext(params.get("next")) ?? routes.root} />;
  return (
    <Center mih="100dvh" p="md">
      <Paper withBorder w="100%" maw={408} p={32}>
        <Stack gap="xl">
          <Text component="div" c="blue.9">
            <Brand />
          </Text>
          <Title order={1}>Вход в систему</Title>
          {session.expired && <Text role="status">{errors.unauthenticated}</Text>}
          <Login />
          {env.mock && (
            <Text size="sm" c="dimmed">
              Деморежим · <b>dispatcher</b> или <b>analyst</b>, любой пароль.
            </Text>
          )}
        </Stack>
      </Paper>
    </Center>
  );
});
