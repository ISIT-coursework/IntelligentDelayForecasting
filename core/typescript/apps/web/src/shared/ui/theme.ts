import { createTheme } from "@mantine/core";
export const theme = createTheme({
  primaryColor: "blue",
  primaryShade: 8,
  defaultRadius: 4,
  focusRing: "auto",
  colors: {
    blue: [
      "#eff6ff",
      "#dbeafe",
      "#bedaff",
      "#94c0fa",
      "#689fef",
      "#4587db",
      "#306fc8",
      "#245fb3",
      "#1e55a0",
      "#174481",
    ],
  },
  fontFamily: '"Segoe UI", Arial, sans-serif',
  fontSizes: { xs: "12px", sm: "13px", md: "14px", lg: "16px", xl: "18px" },
  spacing: { xs: "6px", sm: "10px", md: "14px", lg: "18px", xl: "24px" },
  headings: {
    fontWeight: "600",
    sizes: {
      h1: { fontSize: "24px" },
      h2: { fontSize: "22px" },
      h3: { fontSize: "17px" },
      h4: { fontSize: "15px" },
    },
  },
  components: {
    Modal: {
      defaultProps: {
        padding: "xl",
        radius: 6,
        shadow: "md",
        centered: true,
        overlayProps: { backgroundOpacity: 0.35 },
      },
    },
    Button: { defaultProps: { fw: 600 } },
    Group: { defaultProps: { gap: "sm" } },
  },
});
