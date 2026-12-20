import { Notifications } from "@mantine/notifications";
import { RouterProvider, createMemoryRouter } from "react-router";

import { profile } from "@idf/api/msw/demo";
import { renderWithProviders } from "@/shared/testing";

import { StoreProvider } from "../session/StoreProvider";
import { pages } from "./routes";
export const setup = (route: string, signed = false, analyst = false) => {
  const router = createMemoryRouter(pages, { initialEntries: [route] });
  const { user } = renderWithProviders(
    <StoreProvider>
      <Notifications />
      <RouterProvider router={router} />
    </StoreProvider>,
    {
      session: signed
        ? {
            access_token: analyst ? "demo_analyst" : "demo",
            user: profile(analyst),
            expires_at: new Date(Date.now() + 12 * 3600000).toISOString(),
          }
        : undefined,
    },
  );
  return { user, router };
};
