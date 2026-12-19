import { Route } from "lucide-react";
import styles from "./brand.module.css";
export function Brand() {
  return (
    <div className={styles.brand}>
      <Route size={22} aria-hidden />
      <strong>КГП</strong>
      <span>Контроль рейсов</span>
    </div>
  );
}
