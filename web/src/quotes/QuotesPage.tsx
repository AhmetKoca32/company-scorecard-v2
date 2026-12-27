import { useEffect, useRef, useState } from "react";
import { loadQuotes, type QuoteList, type QuoteRow } from "../api/quotes";
import { fullAmount } from "../money";
import { common } from "../shell/labels";
import { focusMain } from "../shell/route";
import Shell, { LoadError } from "../shell/Shell";
import ExpiryChart from "./ExpiryChart";
import { age, columns, day, endingSoon, openCount, quoteDiffers, saved, statuses, texts, validity } from "./labels";
import QuoteForm, { type QuoteFormHandle } from "./QuoteForm";
import "./quotes.css";

type State = { kind: "loading" } | { kind: "error"; requestId: string } | { kind: "ok"; list: QuoteList };
/** Son kaydın sonucu; liste yeniden yüklenirken ve yüklenemezse de görünür. */
interface Notice {
  kind: "ok" | "differs";
  text: string;
}

interface Props {
  onSignOut: () => void;
  /** Oturum sessizce yenilenemedi. */
  onExpired: () => void;
}

/** Teklif Hattı: açık tekliflerin listesi; "+ Yeni Teklif" aynı ekranda formu açar. */
export default function QuotesPage({ onSignOut, onExpired }: Props) {
  const [state, setState] = useState<State>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0);
  const [formOpen, setFormOpen] = useState(false);
  const [formSays, setFormSays] = useState("");
  const [notice, setNotice] = useState<Notice | null>(null);
  const formHandle = useRef<QuoteFormHandle>(null);
  const expired = useRef(onExpired);
  useEffect(() => {
    expired.current = onExpired;
  }, [onExpired]);

  useEffect(() => {
    let live = true;
    void loadQuotes().then((r) => {
      if (!live) return;
      if (r.kind === "expired") expired.current();
      else setState(r);
    });
    return () => {
      live = false;
    };
  }, [attempt]);

  function reload() {
    setState({ kind: "loading" });
    setAttempt((n) => n + 1);
    focusMain("teklif-hatti");
  }
  function show(form: boolean) {
    setNotice(null);
    setFormSays("");
    setFormOpen(form);
    focusMain("teklif-hatti");
  }

  const list = state.kind === "ok" ? state.list : null;
  const form = formOpen && list;
  const announcement = form ? formSays : (notice?.text ?? (state.kind === "loading" ? texts.loading : ""));
  return (
    <Shell screen="teklif-hatti" who={list} announcement={announcement} onSignOut={onSignOut} onHome={() => formHandle.current?.leave()}>
      {form ? (
        <>
          <div className="sc-band q-band">
            <h1>{texts.form}</h1>
          </div>
          <QuoteForm
            ref={formHandle}
            dates={{ today: list.today, initial: list.default_valid_until, last: list.last_valid_until }}
            onSaved={(quote, differs) => {
              show(false);
              setNotice(differs ? { kind: "differs", text: quoteDiffers(quote.number) } : { kind: "ok", text: saved(quote.number) });
              reload();
            }}
            onCancel={(stale) => {
              show(false);
              if (stale) reload();
            }}
            onExpired={onExpired}
            onAnnounce={setFormSays}
          />
        </>
      ) : (
        <>
          <div className="sc-band q-band">
            {list && (
              <>
                <div className="q-top">
                  <div>
                    <h1>{common.quotes}</h1>
                    {list.quotes.length === 0 && <p className="sc-sub">{texts.vat}</p>}
                  </div>
                  {list.may_open && (
                    <button type="button" className="sc-button q-open" onClick={() => show(true)}>
                      {texts.open}
                    </button>
                  )}
                </div>
                {list.quotes.length > 0 && <Summary list={list} />}
              </>
            )}
          </div>
          <div className="q-body">
            {notice && <p className={`msg ${notice.kind === "ok" ? "q-saved" : "msg-notice"}`}>{notice.text}</p>}
            {state.kind === "loading" && (
              <div className="sc-card sc-state">
                <h1>{common.quotes}</h1>
                <p className="sc-sub" aria-hidden="true">
                  {texts.loading}
                </p>
                <div className="q-skeleton" aria-hidden="true">
                  <i />
                  <i />
                  <i />
                  <i />
                </div>
              </div>
            )}
            {state.kind === "error" && <LoadError title={texts.error} requestId={state.requestId} onRetry={reload} />}
            {list && (list.quotes.length > 0 ? <Table quotes={list.quotes} /> : <Empty mayOpen={list.may_open} />)}
          </div>
        </>
      )}
    </Shell>
  );
}

function Summary({ list }: { list: QuoteList }) {
  const soon = list.expiry.find((g) => g.group === "within_7");
  const sum = fullAmount(list.total_kurus); // yüz milyon ve üstü masaüstünde küçük yazılır
  return (
    <div className="q-summary">
      <div className="q-total">
        <p className="sc-sub">{list.own_only ? texts.ownTotal : texts.total}</p>
        <p className={sum.length > 11 ? "q-sum q-long" : "q-sum"}>{sum}</p>
        <p className="sc-sub">{openCount(list.count)}</p>
        {soon && soon.count > 0 && (
          <p className="q-soon">
            <b>{fullAmount(soon.total_kurus)}</b>
            {endingSoon(soon.count)}
          </p>
        )}
      </div>
      <ExpiryChart expiry={list.expiry} />
    </div>
  );
}

const tone = (daysLeft: number) => (daysLeft < 0 ? "q-late" : daysLeft <= 7 ? "q-near" : "sc-sub");

function Table({ quotes }: { quotes: QuoteRow[] }) {
  return (
    // Dar ekranda tablo kendi içinde kayar; klavyeyle de kaydırılabilsin diye odaklanır.
    <div className="sc-card q-table" role="region" aria-label={common.quotes} tabIndex={0}>
      <table>
        <thead>
          <tr>
            {columns.map((c) => (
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
                <div className="q-name">{q.title}</div>
                <div className="sc-sub q-small">
                  {q.number} · R{q.rev}
                </div>
              </td>
              <td>{q.customer}</td>
              <td>{fullAmount(q.amount_kurus)}</td>
              <td>{statuses[q.status]}</td>
              <td>
                <div>{day(q.valid_until)}</div>
                <div className={`q-small ${tone(q.days_left)}`}>{validity(q.days_left)}</div>
              </td>
              <td>{age(q.age_days)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Empty({ mayOpen }: { mayOpen: boolean }) {
  return (
    <div className="sc-card q-empty">
      <svg aria-hidden="true" width="64" height="64" viewBox="0 0 26 26">
        <rect width="6" height="12" x="0" y="14" rx="1.5" />
        <rect width="6" height="19" x="10" y="7" rx="1.5" />
        <rect width="6" height="26" x="20" y="0" rx="1.5" />
      </svg>
      <h2>{texts.empty}</h2>
      <p>{mayOpen ? texts.emptyHint : texts.emptyHintReader}</p>
    </div>
  );
}
