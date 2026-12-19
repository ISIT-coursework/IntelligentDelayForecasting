import { MantineProvider } from "@mantine/core";
import { render } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { demo } from "@idf/api/msw/demo";
import type { ReactNode } from "react";
import type { V1LoginResponse } from "@idf/api";
import { server } from "./server";
export function renderWithProviders(
  ui: ReactNode,
  { session, route = "/" }: { session?: V1LoginResponse; route?: string } = {},
) {
  if (session) localStorage.setItem("idf.session", JSON.stringify(session));
  history.replaceState(null, "", route);
  server.use(...demo());
  return { user: userEvent.setup(), ...render(<MantineProvider env="test">{ui}</MantineProvider>) };
}
