import { createBrowserRouter, RouterProvider } from "react-router";
import { StoreProvider } from "./session/StoreProvider";
import { pages } from "./router/routes";
import "@mantine/core/styles.layer.css";
import "@mantine/notifications/styles.css";
import { MantineProvider } from "@mantine/core";
import { Notifications } from "@mantine/notifications";
import "./styles/layout.module.css";
import { createRoot } from "react-dom/client";
import { theme } from "@/shared/ui";
import { startMocks } from "@/shared/config";
await startMocks();
createRoot(document.getElementById("root")!).render(
  <MantineProvider theme={theme}>
    <Notifications />
    <StoreProvider>
      <RouterProvider router={createBrowserRouter(pages)} />
    </StoreProvider>
  </MantineProvider>,
);
