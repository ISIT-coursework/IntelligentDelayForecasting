import { useForm } from "@mantine/form";
import { useState } from "react";
import { asError, type ApiError } from "@idf/api";
import { useSessionStore } from "@/entities/session";
import { errors } from "@/shared/config";
export function useLogin() {
  const store = useSessionStore();
  const [error, set] = useState<ApiError>();
  const form = useForm({
    initialValues: { login: "", password: "" },
    validate: {
      login: (v) => (v.trim() ? null : errors.required),
      password: (v) => (v ? null : errors.required),
    },
  });
  const submit = form.onSubmit(async ({ login, password }) => {
    set(undefined);
    try {
      store.save(await store.api.login({ login, password }));
    } catch (e) {
      const failure = asError(e);
      set(failure);
      for (const field of failure.fields)
        form.setFieldError(field.field, field.message || errors[field.code]);
    }
  });
  return { form, submit, error };
}
