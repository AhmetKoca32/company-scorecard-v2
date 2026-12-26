import { useEffect, useRef, useState } from "react";
import { loadScorecard, type Scorecard } from "../api/scorecard";
import Brand from "../Brand";
import { expenses, heroes, roleLabel, texts, title } from "./labels";
import "./scorecard.css";

type State = { kind: "loading" } | { kind: "error"; requestId: string } | { kind: "ok"; scorecard: Scorecard };

/** Duyuru bölgesinin sayfaya girmesi ile metninin yazılması arasındaki süre. */
const announceDelayMs = 100;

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

  // Ekran okuyucu ancak önceden var olan bölgedeki değişikliği duyurur: bölge hep durur, metni sonradan
  // yazılır. Zamanlayıcı şart: eşzamanlı çizimde efekt, bölgenin eklendiği karede çalışır.
  const live = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    const say = (text: string) => {
      if (live.current) live.current.textContent = text;
    };
    if (state.kind !== "loading") {
      say("");
      return;
    }
    const timer = setTimeout(() => say(texts.loading), announceDelayMs);
    return () => clearTimeout(timer);
  }, [state.kind]);

  function retry() {
    setState({ kind: "loading" });
    setAttempt((n) => n + 1);
    main.current?.focus(); // düğme kalkıyor; klavye odağı sayfanın başına düşmesin
  }

  const card = state.kind === "ok" ? state.scorecard : null;
  return (
    <div className="sc-shell">
      <nav className="sc-nav" aria-label={texts.menu}>
        <div className="sc-brand">
          <Brand />
        </div>
        <a href="#karne" aria-current="page">
          <svg aria-hidden="true" width="20" height="20" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.2">
            <rect x="2" y="2" width="5" height="5" rx="1" />
            <rect x="9" y="2" width="5" height="5" rx="1" />
            <rect x="2" y="9" width="5" height="5" rx="1" />
            <rect x="9" y="9" width="5" height="5" rx="1" />
          </svg>
          {texts.scorecard}
        </a>
      </nav>
      <div className="sc-body">
        <header className="sc-bar">
          <div className="sc-title">{card ? title(card.period.year, card.period.quarter) : texts.scorecard}</div>
          {card && (
            <>
              <div className="sc-org">{card.organization.name}</div>
              <div className="sc-user">
                <span className="sc-name">{card.user.name}</span> <span className="sc-role">{roleLabel(card.user.role)}</span>
              </div>
            </>
          )}
          <div className="sc-out">
            <button type="button" onClick={onSignOut}>
              {texts.signOut}
            </button>
          </div>
        </header>
        <p role="status" className="sc-announce" ref={live} />
        <main id="karne" ref={main} tabIndex={-1}>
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
          {state.kind === "error" && (
            <div className="sc-card sc-state">
              <div role="alert">
                <h1>{texts.error}</h1>
                <p className="msg msg-error">{texts.errorBody}</p>
                <p className="sc-sub">
                  {texts.supportCode} <span className="sc-code">{state.requestId}</span>
                </p>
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
      <div className="sc-band">
        <h1>{texts.heading}</h1>
        <p className="sc-sub">{texts.subheading}</p>
        <ul className="sc-heroes">
          {heroes(card.period.quarter).map((h) => (
            <li key={h.label}>
              <div className="sc-label">{h.label}</div>
              <div className="sc-value">{texts.noValue}</div>
              <div className="sc-sub">{h.empty}</div>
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
