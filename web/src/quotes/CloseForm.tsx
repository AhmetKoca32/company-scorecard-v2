import { useRef, useState, type FormEvent } from "react";
import type { Errors, PlanInput, PlanLine } from "../api/jobs";
import { lossReasons, outcomes, type CloseInput, type LossReason, type Outcome, type QuoteDetail } from "../api/quoteLifecycle";
import type { FieldErrors } from "../api/quotes";
import { texts as jobTexts, willOpenJob } from "../jobs/labels";
import { firstMonths, newDraft, type PlanDraft } from "../jobs/plan";
import PlanForm, { type Refusal } from "../jobs/PlanForm";
import { fullAmount } from "../money";
import Field, { Failed, StepTitle, useFocusFirstInvalid } from "./Field";
import { closeError, limits, notSentYet, reasons, statuses, texts, willClose } from "./labels";

interface Props {
  quote: QuoteDetail;
  busy: boolean;
  onSave: (input: CloseInput) => Promise<Refusal>;
  /** Kazanıldı: teklif ve işi birlikte kaydedilir. */
  onWin: (input: { note: string; plan: PlanInput }) => Promise<Refusal>;
  onCancel: () => void;
  onAnnounce: (text: string) => void;
}

type CloseErrors = FieldErrors<CloseInput>;
/** Onayı beklenen kayıt; kazanmada planın satırları da gösterilir. */
type Ready = CloseInput | { outcome: "won"; note: string; plan: PlanInput; lines: PlanLine[] };
type Step = "outcome" | "plan" | { confirming: Ready };

/** Sonuç, neden ve not; kazanmada gelir planı; ardından onay. Yazılanlar onaydan dönünce ve kayıt başarısız olunca kalır. */
export default function CloseForm({ quote, busy, onSave, onWin, onCancel, onAnnounce }: Props) {
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const [reason, setReason] = useState<LossReason | "">("");
  const [note, setNote] = useState("");
  const [draft, setDraft] = useState(() => newDraft(quote.today));
  const [step, setStep] = useState<Step>("outcome");
  const [errors, setErrors] = useState<CloseErrors>({});
  /** Sunucunun planda reddettiği alanlar. */
  const [planErrors, setPlanErrors] = useState<Errors>({});
  const [refused, setRefused] = useState(0);
  const [failure, setFailure] = useState<string | null>(null);
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, refused);

  function refuse(found: CloseErrors) {
    setErrors(found);
    setRefused((n) => n + 1);
  }

  function proceed(e: FormEvent) {
    e.preventDefault();
    const found = check(outcome, reason, note);
    if (!outcome || Object.keys(found).length > 0) {
      refuse(found);
      return;
    }
    setErrors({});
    setFailure(null);
    // Sonuç sonradan değiştiyse seçilmiş neden gönderilmez.
    if (outcome === "won") toPlan(draft, {});
    else setStep({ confirming: { outcome, note, ...(outcome === "lost" && reason ? { reason } : {}) } });
  }
  function toPlan(written: PlanDraft, refused: Errors) {
    setDraft(written);
    setPlanErrors(refused);
    setFailure(null);
    setStep("plan");
  }

  async function save(input: Ready) {
    if (busy) return;
    setFailure(null);
    const refusal = await (input.outcome === "won" ? onWin({ note: input.note, plan: input.plan }) : onSave(input));
    if (!refusal) return;
    if ("requestId" in refusal) setFailure(refusal.requestId);
    else if (Object.keys(refusal.errors).every((f) => f.startsWith("plan"))) toPlan(draft, refusal.errors);
    else {
      setStep("outcome");
      refuse(refusal.errors);
    }
  }

  if (step === "plan") {
    return (
      <PlanForm
        title={jobTexts.plan}
        initial={draft}
        amount={quote.amount_kurus}
        rev={quote.rev}
        range={firstMonths(quote.today)}
        submit={texts.proceed}
        cancel={texts.goBack}
        busy={busy}
        refusal={planErrors}
        onSubmit={(plan, lines, written) => {
          setDraft(written);
          setStep({ confirming: { outcome: "won", note, plan, lines } });
          return Promise.resolve(null);
        }}
        onCancel={(written) => {
          setDraft(written);
          setStep("outcome");
        }}
        onAnnounce={onAnnounce}
      />
    );
  }

  if (step !== "outcome") {
    const { confirming } = step;
    return (
      <div className="sc-card q-form">
        <StepTitle key="confirm">{texts.confirm}</StepTitle>
        {failure && <Failed title={texts.changeError} requestId={failure} />}
        <div className="q-confirm">
          <p>{willClose(quote.number, confirming.outcome)}</p>
          <p>
            Tutar: <b>{fullAmount(quote.amount_kurus)}</b> (R{quote.rev}, KDV hariç)
          </p>
          {"reason" in confirming && confirming.reason && (
            <p>
              {texts.lossReason}: {reasons[confirming.reason]}
            </p>
          )}
          {confirming.outcome === "won" && <p>{willOpenJob(confirming.plan.template, confirming.lines)}</p>}
        </div>
        <p className="msg msg-notice">{confirming.outcome === "won" ? texts.winEffect : texts.irreversible}</p>
        <div className="q-actions q-end">
          <button
            type="button"
            className="sc-button sc-primary"
            aria-disabled={busy}
            onClick={(e) => {
              // "Devam et"e çift tıklamanın ikincisi bu düğmeye düşer; kayıt onunla başlamaz.
              if (e.detail < 2) void save(confirming);
            }}
          >
            {texts.confirmClose}
          </button>
          <button type="button" className="sc-button" aria-disabled={busy} onClick={() => !busy && (confirming.outcome === "won" ? toPlan(draft, {}) : setStep("outcome"))}>
            {texts.goBack}
          </button>
        </div>
      </div>
    );
  }

  const message = (field: keyof CloseInput) => {
    const code = errors[field];
    return code === undefined ? undefined : closeError[field](code);
  };
  const clear = (...fields: Array<keyof CloseInput>) => setErrors((now) => ({ ...now, ...Object.fromEntries(fields.map((f) => [f, undefined])) }));
  const outcomeError = message("outcome");
  const blocked = outcomes.some((o) => !quote.actions.outcomes.includes(o));
  const described = [blocked && "q-outcome-why", outcomeError && "q-outcome-not"].filter(Boolean).join(" ") || undefined;
  return (
    <form className="sc-card q-form" ref={form} onSubmit={proceed} noValidate>
      <StepTitle key="form">{texts.closeForm}</StepTitle>
      <fieldset className="q-outcomes" aria-describedby={described}>
        <legend>{texts.outcome}</legend>
        <div className="q-choices">
          {outcomes.map((o) => {
            const allowed = quote.actions.outcomes.includes(o);
            return (
              <label key={o} className={!allowed ? "q-off" : outcome === o ? "q-picked" : undefined}>
                <input
                  type="radio"
                  name="outcome"
                  value={o}
                  checked={outcome === o}
                  disabled={!allowed}
                  aria-invalid={outcomeError && allowed ? true : undefined}
                  aria-describedby={outcomeError && allowed ? "q-outcome-not" : undefined}
                  onChange={() => {
                    setOutcome(o);
                    clear("outcome", "reason", "note");
                  }}
                />
                {statuses[o]}
              </label>
            );
          })}
        </div>
        {outcomeError && (
          <div id="q-outcome-not" className="q-error">
            {outcomeError}
          </div>
        )}
        {blocked && (
          <p id="q-outcome-why" className="sc-sub">
            {notSentYet(quote.rev, quote.status === "draft")}
          </p>
        )}
      </fieldset>
      {outcome === "lost" && (
        <Field
          id="q-reason"
          label={texts.lossReason}
          value={reason}
          onChange={(v) => {
            setReason(lossReasons.find((r) => r === v) ?? "");
            clear("reason", "note");
          }}
          error={message("reason")}
          options={
            <>
              <option value="">{texts.pickReason}</option>
              {lossReasons.map((r) => (
                <option key={r} value={r}>
                  {reasons[r]}
                </option>
              ))}
            </>
          }
        />
      )}
      <Field
        id="q-note"
        label={texts.closingNote}
        optional={!(outcome === "lost" && reason === "other")}
        multiline
        value={note}
        onChange={(v) => {
          setNote(v);
          clear("note");
        }}
        error={message("note")}
      />
      <div className="q-actions q-end">
        <button type="submit" className="sc-button sc-primary">
          {texts.proceed}
        </button>
        <button type="button" className="sc-button" onClick={onCancel}>
          {texts.goBack}
        </button>
      </div>
    </form>
  );
}

function check(outcome: Outcome | null, reason: LossReason | "", note: string): CloseErrors {
  const errors: CloseErrors = {};
  if (!outcome) errors.outcome = "required";
  if (outcome === "lost" && !reason) errors.reason = "required";
  const length = [...note.trim()].length;
  if (length > limits.note) errors.note = "too_long";
  else if (length === 0 && outcome === "lost" && reason === "other") errors.note = "required";
  return errors;
}
