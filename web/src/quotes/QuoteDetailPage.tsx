import { useEffect, useRef, useState, type ReactNode } from "react";
import { changeQuote, loadQuote, type Change, type QuoteDetail } from "../api/quoteLifecycle";
import { dayPassed } from "../api/quotes";
import { newRetryKey } from "../api/request";
import { fullAmount } from "../money";
import { focusMain, openHref } from "../shell/route";
import Shell, { LoadError } from "../shell/Shell";
import CloseForm from "./CloseForm";
import { Failed } from "./Field";
import { changeDone, day, reasons, revisionColumns, statuses, texts, validity } from "./labels";
import { Loading } from "./QuotesPage";
import RevisionForm, { type Refusal } from "./RevisionForm";
import StatusChip from "./StatusChip";
import "./quotes.css";

type State = { kind: "loading" } | { kind: "error"; requestId: string } | { kind: "missing" } | { kind: "ok"; quote: QuoteDetail; askedAt: number };
type Form = "revise" | "close";

interface Props {
  id: string;
  onSignOut: () => void;
  onExpired: () => void;
}

/** Bir teklifin ayrıntısı; işaretleme, revizyon ve sonuçlandırma aynı ekranda yapılır. */
export default function QuoteDetailPage({ id, onSignOut, onExpired }: Props) {
  const [state, setState] = useState<State>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0);
  const [form, setForm] = useState<Form | null>(null);
  /** Son işlemin sonucu; ayrıntı yeniden yüklenirken de görünür. */
  const [notice, setNotice] = useState<{ kind: "ok" | "changed"; text: string } | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const inFlight = useRef(false);
  /** Yanıtı alınamamış bir işlem var: kaydolmuş olabilir, ekrandaki hal eski olabilir. */
  const unanswered = useRef(false);
  /** Tekrar anahtarı işleme ve görülen hale bağlıdır; form kapanıp açılsa da aynı kalır. */
  const keys = useRef(new Map<string, string>());
  const expired = useRef(onExpired);
  useEffect(() => {
    expired.current = onExpired;
  }, [onExpired]);
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  useEffect(() => {
    let live = true;
    const askedAt = Date.now();
    void loadQuote(id).then((r) => {
      if (!live) return;
      if (r.kind === "expired") expired.current();
      else setState(r.kind === "ok" ? { ...r, askedAt } : r);
    });
    return () => {
      live = false;
    };
  }, [id, attempt]);

  function reload() {
    unanswered.current = false;
    setState({ kind: "loading" });
    setAttempt((n) => n + 1);
    focusMain("teklif");
  }

  function open(next: Form) {
    if (inFlight.current || state.kind !== "ok") return;
    setNotice(null);
    setFailure(null);
    setForm(next);
    // Gün değişmişse ya da son işlemin sonucu bilinmiyorsa form, ayrıntı yeniden gelince açılır.
    if (unanswered.current || dayPassed(state.askedAt, state.quote)) reload();
  }

  function leave() {
    if (inFlight.current) return;
    setForm(null);
    if (unanswered.current) reload();
    else focusMain("teklif");
  }

  function keyOf(quote: QuoteDetail, change: Change): string {
    const name = `${change.operation}/${quote.version}`;
    const key = keys.current.get(name) ?? newRetryKey();
    keys.current.set(name, key);
    return key;
  }

  async function run(quote: QuoteDetail, change: Change): Promise<Refusal> {
    // Ref, durum güncellenmeden gelen ikinci gönderimi de (çift tıklama) engeller.
    if (inFlight.current) return null;
    inFlight.current = true;
    setBusy(true);
    setNotice(null);
    setFailure(null);
    const askedAt = Date.now();
    const r = await changeQuote(quote, change, keyOf(quote, change));
    inFlight.current = false;
    if (!mounted.current) return null;
    setBusy(false);
    if (r.kind === "error") {
      unanswered.current = true;
      return { requestId: r.requestId };
    }
    if (r.kind === "invalid") return { errors: r.errors };
    if (r.kind === "expired") {
      expired.current();
      return null;
    }
    setForm(null);
    if (r.kind === "changed") {
      setNotice({ kind: "changed", text: texts.changed });
      reload();
      return null;
    }
    unanswered.current = false;
    if (r.kind === "missing") setState(r);
    else {
      setState({ kind: "ok", quote: r.quote, askedAt });
      setNotice({ kind: "ok", text: changeDone(r.quote.number, r.done) });
    }
    focusMain("teklif");
    return null;
  }

  async function send(quote: QuoteDetail) {
    const refusal = await run(quote, { operation: "send" });
    if (refusal && "requestId" in refusal) setFailure(refusal.requestId);
  }

  const quote = state.kind === "ok" ? state.quote : null;
  const revising = form === "revise" && quote?.actions.revise;
  const closing = form === "close" && quote && quote.actions.outcomes.length > 0;
  return (
    <Shell screen="teklif" who={quote} announcement={notice?.text ?? (state.kind === "loading" ? texts.quoteLoading : "")} onSignOut={onSignOut}>
      <div className="sc-band q-band q-detail">
        <a className="q-back" href={openHref}>
          {texts.back}
        </a>
        {quote && (
          <Heading quote={quote}>
            {!revising && !closing && (
              <div className="q-actions">
                {quote.actions.send && (
                  <button type="button" className="sc-button q-open" aria-disabled={busy} onClick={() => void send(quote)}>
                    {texts.send}
                  </button>
                )}
                {quote.actions.revise && (
                  <button type="button" className="sc-button q-ghost" aria-disabled={busy} onClick={() => open("revise")}>
                    {texts.revise}
                  </button>
                )}
                {quote.actions.outcomes.length > 0 && (
                  <button type="button" className="sc-button q-ghost" aria-disabled={busy} onClick={() => open("close")}>
                    {texts.close}
                  </button>
                )}
              </div>
            )}
          </Heading>
        )}
      </div>
      {quote && revising ? (
        <RevisionForm quote={quote} busy={busy} onSave={(input) => run(quote, { operation: "revise", input })} onCancel={leave} />
      ) : quote && closing ? (
        <CloseForm quote={quote} busy={busy} onSave={(input) => run(quote, { operation: "close", input })} onCancel={leave} />
      ) : (
        <div className="q-body">
          {notice && <p className={`msg ${notice.kind === "ok" ? "q-saved" : "msg-notice"}`}>{notice.text}</p>}
          {failure && <Failed title={texts.changeError} requestId={failure} />}
          {state.kind === "loading" && <Loading title={texts.quote} text={texts.quoteLoading} />}
          {state.kind === "error" && <LoadError title={texts.quoteError} requestId={state.requestId} onRetry={reload} />}
          {state.kind === "missing" && <Missing />}
          {quote && (
            <div className="q-columns">
              <History quote={quote} />
              <Info quote={quote} />
            </div>
          )}
        </div>
      )}
    </Shell>
  );
}

function Heading({ quote, children }: { quote: QuoteDetail; children: ReactNode }) {
  return (
    <>
      <div className="q-top">
        <div>
          <h1>{quote.title}</h1>
          <p className="sc-sub">
            {quote.number} · {quote.customer}
          </p>
        </div>
        {children}
      </div>
      <div className="q-value">
        <p className="q-amount">{fullAmount(quote.amount_kurus)}</p>
        <StatusChip status={quote.status} />
      </div>
      <p className="q-meta">
        R{quote.rev} · KDV hariç
        {quote.days_left !== null && (
          <>
            {" · "}
            <b>{validity(quote.days_left)}</b>
          </>
        )}
      </p>
    </>
  );
}

function Missing() {
  return (
    <div className="sc-card sc-state">
      <div role="alert">
        <h1>{texts.missing}</h1>
        <p>{texts.missingHint}</p>
      </div>
      <a className="sc-button sc-primary" href={openHref}>
        {texts.toList}
      </a>
    </div>
  );
}

function History({ quote }: { quote: QuoteDetail }) {
  return (
    <section className="sc-card q-history">
      <h2 className="q-heading" id="q-history">
        {texts.history}
      </h2>
      {/* Dar ekranda tablo kendi içinde kayar; klavyeyle de kaydırılabilsin diye odaklanır. */}
      <div className="q-scroll" role="region" aria-labelledby="q-history" tabIndex={0}>
        <table>
          <thead>
            <tr>
              {revisionColumns.map((c) => (
                <th key={c} scope="col">
                  {c}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {quote.revisions.map((r) => (
              <tr key={r.rev}>
                <td>
                  <b>R{r.rev}</b>
                  {r.rev === quote.rev && <div className="sc-sub q-small">{texts.current}</div>}
                </td>
                <td>{fullAmount(r.amount_kurus)}</td>
                <td>{day(r.valid_until)}</td>
                <td>{r.note ?? texts.firstRevision}</td>
                <td>
                  {r.author}
                  <div className="sc-sub q-small">{day(r.added_on)}</div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

function Info({ quote }: { quote: QuoteDetail }) {
  const c = quote.closing;
  const opening: Array<[string, string]> = [
    [texts.responsible, quote.responsible],
    [texts.openedOn, day(quote.opened_on)],
  ];
  const rows: Array<[string, string]> = c
    ? [
        [texts.outcome, `${statuses[c.outcome]} · ${day(c.on)}`],
        ...(c.reason ? [[texts.lossReason, reasons[c.reason]] as [string, string]] : []),
        ...(c.note ? [[texts.closingNote, c.note] as [string, string]] : []),
        [texts.closedBy, c.by],
        ...opening,
      ]
    : [...opening, [texts.status, `${statuses[quote.status]} · ${day(quote.status_since)}`]];
  return (
    <section className="sc-card q-info" aria-labelledby="q-info">
      <h2 className="q-heading" id="q-info">
        {texts.info}
      </h2>
      <dl>
        {rows.map(([name, value]) => (
          <div key={name}>
            <dt>{name}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
