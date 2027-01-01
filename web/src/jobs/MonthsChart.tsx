import type { CSSProperties } from "react";
import type { JobList } from "../api/jobs";
import { ShortAmount } from "../shell/Shell";
import { monthName, monthTick, texts } from "./labels";

/** Bu ay ve sonraki beş ayın planı. Çubuk süstür; ay ve tutar metin olarak okunur. */
export default function MonthsChart({ months }: { months: JobList["months"] }) {
  const highest = Math.max(...months.map((m) => m.total_kurus));
  return (
    <section className="q-chart j-chart" aria-labelledby="j-chart">
      <h2 id="j-chart">{texts.chart}</h2>
      <ul>
        {months.map((m) => (
          <li key={m.month}>
            <b>
              <ShortAmount kurus={m.total_kurus} />
            </b>
            {m.total_kurus > 0 && <i aria-hidden="true" className="q-bar" style={{ "--share": m.total_kurus / highest } as CSSProperties} />}
            <span className="q-group">
              <span aria-hidden="true">{monthTick(m.month)}</span>
              <span className="sc-sr">{monthName(m.month)}</span>
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
