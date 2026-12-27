import type { CSSProperties } from "react";
import type { QuoteList } from "../api/quotes";
import { ShortAmount } from "../shell/Shell";
import { groups, quoteCount, texts } from "./labels";

/** Açık teklifleri kalan süreye göre böler. Çubuk süstür; ad, tutar ve adet metin olarak okunur. */
export default function ExpiryChart({ expiry }: { expiry: QuoteList["expiry"] }) {
  const highest = Math.max(...expiry.map((g) => g.total_kurus));
  return (
    <section className="q-chart" aria-labelledby="q-chart">
      <h2 id="q-chart">{texts.chart}</h2>
      <ul>
        {expiry.map((g) => (
          <li key={g.group}>
            <b>
              <ShortAmount kurus={g.total_kurus} />
            </b>
            {g.total_kurus > 0 && (
              <i aria-hidden="true" className={`q-bar q-${g.group}`} style={{ "--share": g.total_kurus / highest } as CSSProperties} />
            )}
            <span className="q-group">{groups[g.group]}</span>
            <span className="sc-sub">{quoteCount(g.count)}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}
