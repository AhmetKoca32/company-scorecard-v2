import { useRef, useState, type FormEvent } from "react";
import { lossReasons, outcomes, type CloseInput, type LossReason, type Outcome, type QuoteDetail } from "../api/quoteLifecycle";
import type { FieldErrors } from "../api/quotes";
import { fullAmount } from "../money";
import Field, { Failed, StepTitle, useFocusFirstInvalid } from "./Field";
import { closeError, limits, notSentYet, reasons, statuses, texts, willClose } from "./labels";
import type { Refusal } from "./RevisionForm";

interface Props {
  quote: QuoteDetail;
  busy: boolean;
  onSave: (input: CloseInput) => Promise<Refusal>;
  onCancel: () => void;
}

/** Sonuç, neden ve not; ardından onay. Yazılanlar onaydan dönünce ve kayıt başarısız olunca kalır. */
export default function CloseForm({ quote, busy, onSave, onCancel }: Props) {
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const [reason, setReason] = useState<LossReason | "">("");
  const [note, setNote] = useState("");
  const [confirming, setConfirming] = useState<CloseInput | null>(null);
  const [errors, setErrors] = useState<FieldErrors<CloseInput>>({});
  const [refused, setRefused] = useState(0);
  const [failure, setFailure] = useState<string | null>(null);
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, refused);

  function refuse(found: FieldErrors<CloseInput>) {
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
    setConfirming({ outcome, note, ...(outcome === "lost" && reason ? { reason } : {}) });
  }

  async function save(input: CloseInput) {
    if (busy) return;
    setFailure(null);
    const refusal = await onSave(input);
    if (!refusal) return;
    if ("errors" in refusal) {
      setConfirming(null);
      refuse(refusal.errors);
    } else setFailure(refusal.requestId);
  }

  if (confirming) {
    return (
      <div className="sc-card q-form">
        <StepTitle key="confirm">{texts.confirm}</StepTitle>
        {failure && <Failed title={texts.changeError} requestId={failure} />}
        <div className="q-confirm">
          <p>{willClose(quote.number, confirming.outcome)}</p>
          <p>
            Tutar: <b>{fullAmount(quote.amount_kurus)}</b> (R{quote.rev}, KDV hariç)
          </p>
          {confirming.reason && (
            <p>
              {texts.lossReason}: {reasons[confirming.reason]}
            </p>
          )}
        </div>
        <p className="msg msg-notice">{texts.irreversible}</p>
        <div className="q-actions q-end">
          <button
            type="button"
            className="sc-button sc-primary"
            aria-disabled={busy}
            onClick={(e) => {
              // "Devam et"e çift tıklamanın ikincisi bu düğmeye düşer; geri alınamayan işlem onunla başlamaz.
              if (e.detail < 2) void save(confirming);
            }}
          >
            {texts.confirmClose}
          </button>
          <button type="button" className="sc-button" aria-disabled={busy} onClick={() => !busy && setConfirming(null)}>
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

function check(outcome: Outcome | null, reason: LossReason | "", note: string): FieldErrors<CloseInput> {
  const errors: FieldErrors<CloseInput> = {};
  if (!outcome) errors.outcome = "required";
  if (outcome === "lost" && !reason) errors.reason = "required";
  const length = [...note.trim()].length;
  if (length > limits.note) errors.note = "too_long";
  else if (length === 0 && outcome === "lost" && reason === "other") errors.note = "required";
  return errors;
}
