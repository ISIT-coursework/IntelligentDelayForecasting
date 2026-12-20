import {
  Activity,
  Truck,
  ArrowLeftRight,
  Library,
  MessagesSquare,
  ChartColumn,
  FileWarning,
} from "lucide-react";
import { routes as r } from "@/shared/config";
export const menu = [
  { path: r.situations, title: "Ситуации", Icon: Activity },
  { path: r.trips, title: "Рейсы", Icon: Truck },
  { path: r.operations, title: "Операции ТМС", Icon: ArrowLeftRight },
  { path: r.regulations, title: "Регламенты", Icon: Library },
  { path: r.issues, title: "Проблемы регламентов", Icon: FileWarning, analyst: true },
  { path: r.analytics, title: "Аналитика", Icon: ChartColumn, analyst: true },
  { path: r.ask, title: "Вопрос по регламентам", Icon: MessagesSquare },
];
