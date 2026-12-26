import { useEffect, useRef, useState } from "react";
import { loadScorecard, type Scorecard } from "../api/scorecard";
import { expenses, heroes, roleLabel, supportCode, texts, title } from "./labels";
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
  const main = useRef<HTMLElement>(null);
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
    main.current?.focus(); // düğme kalkıyor; klavye odağı sayfanın başına düşmesin
  }

  const card = state.kind === "ok" ? state.scorecard : null;
  return (
    <div className="sc-shell">
      <nav className="sc-nav" aria-label={texts.menu}>
        <div className="sc-brand">ŞİRKET KARNESİ</div>
        <a href="#karne" aria-current="page">
          {texts.scorecard}
        </a>
      </nav>
      <div className="sc-body">
        <header className="sc-bar">
          <div className="sc-title">{card ? title(card.period.year, card.period.quarter) : texts.scorecard}</div>
          <div className="sc-who">
            {card && (
              <>
                <span>{card.organization.name}</span>
                <span className="sc-strong">{card.user.name}</span>
                <span>{roleLabel(card.user.role)}</span>
              </>
            )}
            <button type="button" className="sc-button" onClick={onSignOut}>
              {texts.signOut}
            </button>
          </div>
        </header>
        <main id="karne" ref={main} tabIndex={-1}>
          {state.kind === "loading" && (
            <p role="status" className="sc-card sc-state">
              {texts.loading}
            </p>
          )}
          {state.kind === "error" && (
            <div className="sc-card sc-state">
              <div role="alert">
                <h1>{texts.error}</h1>
                <p>{texts.errorBody}</p>
                <p className="sc-strong">{supportCode(state.requestId)}</p>
              </div>
              <button type="button" className="sc-button sc-primary" onClick={retry}>
                {texts.retry}
              </button>
            </div>
          )}
          {card && <Sections card={card} />}
        </main>
      </div>
    </div>
  );
}

function Sections({ card }: { card: Scorecard }) {
  return (
    <>
      <h1>{texts.heading}</h1>
      <p className="sc-sub">{texts.subheading}</p>
      <ul className="sc-heroes">
        {heroes(card.period.quarter).map((h) => (
          <li key={h.label} className="sc-card">
            <div className="sc-label">{h.label}</div>
            <div className="sc-value">{texts.noValue}</div>
            <div className="sc-sub">{h.empty}</div>
          </li>
        ))}
      </ul>
      <section className="sc-card" aria-labelledby="sc-chart">
        <h2 id="sc-chart">{texts.chart}</h2>
        <div className="sc-empty">
          <p className="sc-strong">{texts.chartEmpty}</p>
          <p>{texts.chartHint}</p>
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
    </>
  );
}
