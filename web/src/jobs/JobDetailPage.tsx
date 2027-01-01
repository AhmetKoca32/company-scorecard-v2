import { useEffect, useRef, useState } from "react";
import { changeJob, loadJob, type JobChange, type JobDetail } from "../api/jobs";
import { dayPassed } from "../api/quotes";
import { newRetryKey } from "../api/request";
import { fullAmount } from "../money";
import { day, texts as quoteTexts } from "../quotes/labels";
import { InfoCard, InfoLink } from "../quotes/QuoteDetailPage";
import { Loading } from "../quotes/QuotesPage";
import { arrivalText, focusMain, jobsHref, quoteHref } from "../shell/route";
import Shell, { LoadError } from "../shell/Shell";
import { cancelLines, jobCancelled, jobReplanned, monthName, spreadName, texts } from "./labels";
import { draftOf, firstMonths, sum } from "./plan";
import PlanForm, { type Refusal } from "./PlanForm";
import ReasonForm from "./ReasonForm";
import "../quotes/quotes.css";
import "./jobs.css";

type State = { kind: "loading" } | { kind: "error"; requestId: string } | { kind: "missing" } | { kind: "ok"; job: JobDetail; askedAt: number };
type Form = JobChange["operation"];

interface Props {
  id: string;
  onSignOut: () => void;
  onExpired: () => void;
}

/** Bir işin ayrıntısı; plan değiştirme ve teklifsiz işin iptali aynı ekranda yapılır. */
export default function JobDetailPage({ id, onSignOut, onExpired }: Props) {
  const [state, setState] = useState<State>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0);
  const [form, setForm] = useState<Form | null>(null);
  const [formSays, setFormSays] = useState("");
  /** Son işlemin sonucu; iş yeni açıldıysa geldiği ekranın mesajı. Ayrıntı yüklenirken de görünür. */
  const [notice, setNotice] = useState<{ kind: "ok" | "changed"; text: string } | null>(() => {
    const text = arrivalText();
    return text === null ? null : { kind: "ok", text };
  });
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
    void loadJob(id).then((r) => {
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
    focusMain("is");
  }
  function show(next: Form | null) {
    setFormSays("");
    setForm(next);
  }
  function open(next: Form) {
    if (state.kind !== "ok") return;
    setNotice(null);
    show(next);
    // Gün değişmişse ya da son işlemin sonucu bilinmiyorsa form, ayrıntı yeniden gelince açılır.
    if (unanswered.current || dayPassed(state.askedAt, state.job)) reload();
  }
  function leave() {
    if (inFlight.current) return;
    show(null);
    if (unanswered.current) reload();
    else focusMain("is");
  }

  async function run(job: JobDetail, change: JobChange): Promise<Refusal> {
    // Ref, durum güncellenmeden gelen ikinci gönderimi de (çift tıklama) engeller.
    if (inFlight.current) return null;
    inFlight.current = true;
    setBusy(true);
    const name = `${change.operation}/${job.version}`;
    const key = keys.current.get(name) ?? newRetryKey();
    keys.current.set(name, key);
    const r = await changeJob(job, change, key);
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
    show(null);
    if (r.kind === "missing") {
      setState(r);
      focusMain("is");
      return null;
    }
    if (r.kind === "ok") setNotice({ kind: "ok", text: change.operation === "plan" ? jobReplanned(job.number) : jobCancelled(job.number) });
    else setNotice({ kind: "changed", text: r.kind === "changed" ? texts.changed : texts.collected });
    reload();
    return null;
  }

  const job = state.kind === "ok" ? state.job : null;
  const planning = form === "plan" && job?.actions.change_plan;
  const cancelling = form === "cancel" && job?.actions.cancel;
  return (
    <Shell screen="is" who={job} announcement={notice?.text ?? (state.kind === "loading" ? texts.jobLoading : formSays)} onSignOut={onSignOut}>
      <div className="sc-band q-band q-detail">
        <a className="q-back" href={jobsHref}>
          {texts.back}
        </a>
        {job && (
          <>
            <div className="q-top">
              <div>
                <h1>{job.title}</h1>
                <p className="sc-sub">
                  {job.number} · {job.customer}
                </p>
              </div>
              {!planning && !cancelling && (
                <div className="q-actions">
                  {job.actions.change_plan && (
                    <button type="button" className="sc-button q-open" onClick={() => open("plan")}>
                      {texts.replan}
                    </button>
                  )}
                  {job.actions.cancel && (
                    <button type="button" className="sc-button q-ghost" onClick={() => open("cancel")}>
                      {texts.cancelJob}
                    </button>
                  )}
                </div>
              )}
            </div>
            <div className="q-value">
              <p className="q-amount">{fullAmount(job.amount_kurus)}</p>
              <span className={job.status === "active" ? "q-chip q-chip-won" : "q-chip"}>{job.status === "active" ? texts.active : texts.cancelled}</span>
            </div>
            <p className="q-meta">{texts.contractMeta}</p>
          </>
        )}
      </div>
      {job && planning ? (
        <PlanForm
          title={texts.replan}
          initial={draftOf(job.plan)}
          amount={job.amount_kurus}
          rev={job.quote?.rev}
          range={firstMonths(job.today, job.plan.lines[0]?.month)}
          submit={texts.savePlan}
          cancel={quoteTexts.cancel}
          busy={busy}
          onSubmit={(plan) => run(job, { operation: "plan", input: { plan } })}
          onCancel={leave}
          onAnnounce={setFormSays}
        />
      ) : job && cancelling ? (
        <ReasonForm title={texts.cancelJob} confirm={texts.confirmCancel} busy={busy} onSave={(reason) => run(job, { operation: "cancel", input: { reason } })} onCancel={leave}>
          <p>{cancelLines.title(job.number)}</p>
          <p>{cancelLines.kept}</p>
          <p>{cancelLines.effect}</p>
        </ReasonForm>
      ) : (
        <div className="q-body">
          {notice && <p className={`msg ${notice.kind === "ok" ? "q-saved" : "msg-notice"}`}>{notice.text}</p>}
          {state.kind === "loading" && <Loading title={texts.job} text={texts.jobLoading} />}
          {state.kind === "error" && <LoadError title={texts.jobError} requestId={state.requestId} onRetry={reload} />}
          {state.kind === "missing" && <Missing />}
          {job && (
            <div className="q-columns">
              <Plan job={job} />
              <Info job={job} />
            </div>
          )}
        </div>
      )}
    </Shell>
  );
}

function Missing() {
  return (
    <div className="sc-card sc-state">
      <div role="alert">
        <h1>{texts.missing}</h1>
        <p>{texts.missingHint}</p>
      </div>
      <a className="sc-button sc-primary" href={jobsHref}>
        {texts.toList}
      </a>
    </div>
  );
}

function Plan({ job }: { job: JobDetail }) {
  return (
    <section className="sc-card q-history j-plan">
      <h2 className="q-heading" id="j-plan">
        {texts.plan}
      </h2>
      {/* Dar ekranda tablo kendi içinde kayar; klavyeyle de kaydırılabilsin diye odaklanır. */}
      <div className="q-scroll" role="region" aria-labelledby="j-plan" tabIndex={0}>
        <table>
          <thead>
            <tr>
              <th scope="col">{texts.month}</th>
              <th scope="col">{texts.planned}</th>
            </tr>
          </thead>
          <tbody>
            {job.plan.lines.map((l, i) => (
              <tr key={i}>
                <td>{monthName(l.month)}</td>
                <td>{fullAmount(l.amount_kurus)}</td>
              </tr>
            ))}
          </tbody>
          <tfoot>
            <tr>
              <th scope="row">{texts.sum}</th>
              <td>{fullAmount(sum(job.plan.lines.map((l) => l.amount_kurus)))}</td>
            </tr>
          </tfoot>
        </table>
      </div>
    </section>
  );
}

function Info({ job }: { job: JobDetail }) {
  const c = job.cancelled;
  return (
    <InfoCard
      rows={[
        [texts.status, c ? `${texts.cancelled} · ${day(c.on)}` : texts.active],
        ...(c
          ? ([
              [texts.cancelReason, c.reason],
              [texts.cancelledBy, c.by],
            ] as Array<[string, string]>)
          : []),
        job.quote
          ? [
              texts.sourceQuote,
              <InfoLink key="quote" href={quoteHref(job.quote.id)}>
                {job.quote.number} · R{job.quote.rev}
              </InfoLink>,
            ]
          : [texts.source, texts.direct],
        [texts.spread, spreadName(job.plan.template, job.plan.lines)],
        [texts.openedBy, job.opened_by],
        [texts.openedOn, day(job.opened_on)],
      ]}
    />
  );
}
