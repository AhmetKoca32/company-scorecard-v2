import { useEffect, useRef, useState } from "react";
import { loadClosed, type ClosedList, type ClosedRow, type LoadClosedResult } from "../api/quoteLifecycle";
import type { Total } from "../api/scorecard";
import { fullAmount } from "../money";
import { common } from "../shell/labels";
import { closedHref, focusMain, quoteHref } from "../shell/route";
import Shell, { LoadError } from "../shell/Shell";
import { byAmount, closedColumns, day, percent, quarterName, quoteCount, statuses, texts } from "./labels";
import { Empty, Loading, Views } from "./QuotesPage";
import StatusChip from "./StatusChip";
import "./quotes.css";

interface Props {
  /** Adresteki dönem; null: bu çeyrek. */
  quarter: string | null;
  onSignOut: () => void;
  onExpired: () => void;
}

/** Teklif Hattı'nın "Sonuçlanan" görünümü: bir çeyrekte kapanan teklifler ve kazanma oranı. */
export default function ClosedView({ quarter, onSignOut, onExpired }: Props) {
  const [attempt, setAttempt] = useState(0);
  const wanted = `${quarter ?? ""}/${attempt}`;
  const [answer, setAnswer] = useState<{ to: string; result: Exclude<LoadClosedResult, { kind: "expired" }> } | null>(null);
  /** Son gelen liste: dönem değişirken başlık ve dönem seçimi yerinde, odak seçimde kalır. */
  const [known, setKnown] = useState<ClosedList | null>(null);
  const expired = useRef(onExpired);
  useEffect(() => {
    expired.current = onExpired;
  }, [onExpired]);

  useEffect(() => {
    let live = true;
    void loadClosed(quarter).then((r) => {
      if (!live) return;
      if (r.kind === "expired") {
        expired.current();
        return;
      }
      setAnswer({ to: wanted, result: r });
      if (r.kind === "ok") setKnown(r.list);
    });
    return () => {
      live = false;
    };
  }, [quarter, wanted]);

  const result = answer?.to === wanted ? answer.result : null;
  const list = result?.kind === "ok" ? result.list : null;
  const present = known?.quarters[0];
  return (
    <Shell screen="teklif-hatti" who={known} announcement={result ? "" : texts.loading} onSignOut={onSignOut}>
      <div className="sc-band q-band">
        <div className="q-top">
          <div>
            <h1>{common.quotes}</h1>
            {list?.quotes.length === 0 && <p className="sc-sub">{texts.vat}</p>}
          </div>
          {known && (
            <div className="q-period">
              <label htmlFor="q-period">{texts.period}</label>
              <select
                id="q-period"
                value={list?.quarter ?? quarter ?? present}
                onChange={(e) => {
                  window.location.hash = closedHref(e.target.value === present ? null : e.target.value);
                }}
              >
                {known.quarters.map((q) => (
                  <option key={q} value={q}>
                    {quarterName(q, q === present)}
                  </option>
                ))}
              </select>
            </div>
          )}
        </div>
        <Views current="closed" />
        {list && <Rates list={list} />}
      </div>
      <div className="q-body">
        {!result && <Loading text={texts.loading} />}
        {result?.kind === "error" && (
          <LoadError
            title={texts.error}
            requestId={result.requestId}
            onRetry={() => {
              setAttempt((n) => n + 1);
              focusMain("teklif-hatti");
            }}
          />
        )}
        {list && (list.quotes.length > 0 ? <Table quotes={list.quotes} /> : <Empty title={texts.noneClosed} hint={texts.noneClosedHint} />)}
      </div>
    </Shell>
  );
}

function Rates({ list }: { list: ClosedList }) {
  const name = list.own_only ? texts.ownWinRate : texts.winRate;
  if (list.quotes.length === 0) return <p className="q-note">{`${name}: ${percent(undefined)}`}</p>;
  return (
    <>
      <div className="q-rates">
        <div>
          <p className="sc-sub">{name}</p>
          <p className="q-sum">{percent(list.win_rate?.by_count)}</p>
          <p className="sc-sub">{byAmount(list.win_rate?.by_amount)}</p>
        </div>
        <Part name={statuses.won} sum={list.won} />
        <Part name={statuses.lost} sum={list.lost} />
        <Part name={statuses.abandoned} sum={list.abandoned} />
      </div>
      <p className="q-note">{texts.rateNote}</p>
    </>
  );
}

function Part({ name, sum }: { name: string; sum: Total }) {
  return (
    <div>
      <p className="sc-sub">{name}</p>
      <p className="q-part">{fullAmount(sum.total_kurus)}</p>
      <p className="sc-sub">{quoteCount(sum.count)}</p>
    </div>
  );
}

function Table({ quotes }: { quotes: ClosedRow[] }) {
  return (
    <div className="sc-card q-table q-closed" role="region" aria-label={texts.closedView} tabIndex={0}>
      <table>
        <thead>
          <tr>
            {closedColumns.map((c) => (
              <th key={c} scope="col">
                {c}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {quotes.map((q) => (
            <tr key={q.id}>
              <td>
                <a className="q-name" href={quoteHref(q.id)}>
                  {q.title}
                </a>
                <div className="sc-sub q-small">
                  {q.number} · R{q.rev}
                </div>
              </td>
              <td>{q.customer}</td>
              <td>{fullAmount(q.amount_kurus)}</td>
              <td>
                <StatusChip status={q.outcome} />
              </td>
              <td>{day(q.closed_on)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
