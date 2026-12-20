import { Button, PasswordInput, Stack, TextInput } from "@mantine/core";
import { ErrorAlert } from "@/shared/ui";
import { useLogin } from "../model/login";
export function Login() {
  const { form, submit, error } = useLogin();
  return (
    <form onSubmit={submit}>
      <Stack>
        <TextInput
          label="Логин"
          autoComplete="username"
          maxLength={100}
          {...form.getInputProps("login")}
        />
        <PasswordInput
          label="Пароль"
          maxLength={256}
          autoComplete="current-password"
          {...form.getInputProps("password")}
        />
        <ErrorAlert error={error} />
        <Button loading={form.submitting} type="submit">
          Войти
        </Button>
      </Stack>
    </form>
  );
}
