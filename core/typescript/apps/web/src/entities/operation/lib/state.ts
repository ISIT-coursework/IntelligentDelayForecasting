import type { V1TmsOperation, V1OperationState } from "@idf/api";
export const active: V1OperationState[] = [
  "OPERATION_STATE_PREPARED",
  "OPERATION_STATE_SENDING",
  "OPERATION_STATE_ACCEPTED",
  "OPERATION_STATE_PENDING",
  "OPERATION_STATE_UNKNOWN",
];
export const pending = (o: V1TmsOperation) => !!o.state && active.includes(o.state);
export const canReconcile = (o: V1TmsOperation) => !!o.state && active.slice(2).includes(o.state);
export const cardInterval = (ops?: V1TmsOperation[]) => (ops?.some(pending) ? 5000 : 30000);
