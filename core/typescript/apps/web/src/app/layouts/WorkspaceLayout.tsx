import { Button, Group, Text } from "@mantine/core";
import { LogOut } from "lucide-react";
import { NavLink, Outlet } from "react-router";
import { observer } from "mobx-react-lite";
import { useSessionStore } from "@/entities/session";
import { env, label } from "@/shared/config";
import { Brand } from "@/shared/ui";
import { menu } from "../router/menu";
import styles from "../styles/layout.module.css";
export const WorkspaceLayout = observer(function WorkspaceLayout() {
  const s = useSessionStore();
  const items = s.analyst
    ? [...menu.slice(3, 6), ...menu.slice(0, 3), ...menu.slice(6)]
    : menu.filter((m) => !m.analyst);
  return (
    <>
      <a href="#main" className={styles.skip}>
        Перейти к содержимому
      </a>
      <header className={styles.header}>
        <Group justify="space-between">
          <Brand />
          <Group gap="lg">
            <Group gap="sm">
              <Text size="sm" fw={600}>
                {s.user?.display_name}
              </Text>
              <Text size="xs" c="gray.3">
                {label(s.user?.role)} {s.user?.desks?.map((d) => " · " + d.name)}
              </Text>
            </Group>
            <Button
              variant="transparent"
              size="compact-sm"
              color="white"
              leftSection={<LogOut size={16} />}
              onClick={() => void s.logout()}
            >
              Выйти
            </Button>
          </Group>
        </Group>
      </header>
      <nav className={styles.nav}>
        <div>
          {items.map(({ path, title, Icon }) => (
            <NavLink key={path} to={path}>
              <Icon size={16} />
              {title}
            </NavLink>
          ))}
        </div>
      </nav>
      <main id="main" tabIndex={-1} className={styles.main}>
        <Outlet />
      </main>
      <Text component="footer" size="xs" c="dimmed" ta="center" pb="xl">
        КГП · {env.version} · {env.commit}
      </Text>
    </>
  );
});
