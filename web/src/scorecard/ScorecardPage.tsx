import { useEffect, useRef, useState } from "react";
import { loadScorecard, type Scorecard } from "../api/scorecard";
import { shortAmount } from "../money";
import { common } from "../shell/labels";
import { focusMain } from "../shell/route";
import Shell, { LoadError, ShortAmount } from "../shell/Shell";
import { expenses, heroes, texts, title } from "./labels";
import "./scorecard.css";

type State = { kind: "loading" } | { kind: "error"; requestId: string } | { kind: "ok"; scorecard: Scorecard };

interface Props {
  onSignOut: () => void;
  /** Oturum sessizce yenilenemedi. */
  onExpired: () => void;
}

export default function ScorecardPage({ onSignOut, onExpired }: Props) {
  const [state, setState] = useState<State>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0);
  const expired = useRef(onExpired);
  useEffect(() => {
    expired.current = onExpired;
  }, [onExpired]);

  useEffect(() => {
    let live = true;
    void loadScorecard().then((r) => {
      if (!live) return;
      if (r.kind === "expired") expired.current();
      else setState(r);
    });
    return () => {
      live = false;
    };
  }, [attempt]);

  function retry() {
    setState({ kind: "loading" });
    setAttempt((n) => n + 1);
    focusMain("karne");
  }

  const card = state.kind === "ok" ? state.scorecard : null;
  return (
    <Shell
      screen="karne"
      title={card ? title(card.period.year, card.period.quarter) : common.scorecard}
      who={card}
      announcement={state.kind === "loading" ? texts.loading : ""}
      onSignOut={onSignOut}
    >
      {!card && <div className="sc-band" />}
      {state.kind === "loading" && (
        <div className="sc-card sc-state">
          <h1>{texts.heading}</h1>
          <p className="sc-sub" aria-hidden="true">
            {texts.loading}
          </p>
          <div className="sc-skeleton" aria-hidden="true">
            <i />
            <i />
            <i />
            <i />
            <i />
          </div>
        </div>
      )}
      {state.kind === "error" && <LoadError title={texts.error} requestId={state.requestId} onRetry={retry} />}
      {card && <Sections card={card} />}
    </Shell>
  );
}

/** Uzun tutar ("₺1.250,00M") masaüstünde bir boy küçük yazılır. */
const filled = (kurus: number) => (shortAmount(kurus).length > 7 ? "sc-filled sc-long" : "sc-filled");

function Sections({ card }: { card: Scorecard }) {
  const open = card.heroes.open_quotes;
  return (
    <>
      <div className="sc-band">
        <h1>{texts.heading}</h1>
        <p className="sc-sub">{open ? texts.subheadingFilled : texts.subheading}</p>
        <ul className="sc-heroes">
          {heroes(card.period.quarter, open).map((h) => (
            <li key={h.label} className={h.value ? filled(h.value.kurus) : undefined}>
              <div className="sc-label">{h.label}</div>
              <div className="sc-value">{h.value ? <ShortAmount kurus={h.value.kurus} /> : texts.noValue}</div>
              <div className="sc-sub">{h.value ? h.value.sub : h.empty}</div>
            </li>
          ))}
        </ul>
      </div>
      <div className="sc-split">
        <section className="sc-card sc-chart" aria-labelledby="sc-chart">
          <h2 id="sc-chart">{texts.chart}</h2>
          <div className="sc-empty">
            <p className="sc-strong">{texts.chartEmpty}</p>
            <p className="sc-sub">{texts.chartHint}</p>
          </div>
          {/* Eşit boyda: süs olduğu, veri olmadığı belli olsun. */}
          <div className="sc-ghost" aria-hidden="true">
            <i />
            <i />
            <i />
            <i />
            <i />
            <i />
          </div>
        </section>
        <div className="sc-pair">
          <section className="sc-card" aria-labelledby="sc-overdue">
            <h2 id="sc-overdue">{texts.overdue}</h2>
            <p>{texts.overdueEmpty}</p>
          </section>
          <section className="sc-card" aria-labelledby="sc-expenses">
            <h2 id="sc-expenses">{expenses(card.period.month)}</h2>
            <p>{texts.expensesEmpty}</p>
          </section>
        </div>
      </div>
    </>
  );
}
