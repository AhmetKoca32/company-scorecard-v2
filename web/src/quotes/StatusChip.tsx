import type { Status } from "../api/quoteLifecycle";
import { statuses } from "./labels";

export default function StatusChip({ status }: { status: Status }) {
  return <span className={`q-chip q-chip-${status}`}>{statuses[status]}</span>;
}
