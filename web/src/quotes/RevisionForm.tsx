import { useRef, useState, type FormEvent } from "react";
import type { ChangeErrors, QuoteDetail, RevisionInput } from "../api/quoteLifecycle";
import type { FieldErrors } from "../api/quotes";
import { fullAmount, parseAmount } from "../money";
import Field, { Failed, StepTitle, useFocusFirstInvalid } from "./Field";
import { limits, newRevision, revisionError, revisionKeeps, texts } from "./labels";

/** Kaydedilemeyen işlemin formda gösterilecek nedeni; form kapandıysa null. */
export type Refusal = { errors: ChangeErrors } | { requestId: string } | null;

interface Props {
  quote: QuoteDetail;
  busy: boolean;
  onSave: (input: RevisionInput) => Promise<Refusal>;
  onCancel: () => void;
}

/** Yeni sürüm. Tutar son sürümden, tarih bugünden 30 gün sonrası olarak hazır gelir. */
export default function RevisionForm({ quote, busy, onSave, onCancel }: Props) {
  const [amount, setAmount] = useState(() => fullAmount(quote.amount_kurus).slice(1)); // "₺" etikettedir
  const [validUntil, setValidUntil] = useState(quote.default_valid_until);
  const [note, setNote] = useState("");
  const [errors, setErrors] = useState<FieldErrors<RevisionInput>>({});
  const [refused, setRefused] = useState(0);
  const [failure, setFailure] = useState<string | null>(null);
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, refused);

  function refuse(found: FieldErrors<RevisionInput>) {
    setErrors(found);
    setRefused((n) => n + 1);
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setFailure(null);
    const kurus = parseAmount(amount);
    const found = check({ kurus, validUntil, note }, quote);
    if (kurus === null || Object.keys(found).length > 0) {
      refuse(found);
      return;
    }
    setErrors({});
    const refusal = await onSave({ amount_kurus: kurus, valid_until: validUntil, note });
    if (!refusal) return;
    if ("errors" in refusal) refuse(refusal.errors);
    else setFailure(refusal.requestId);
  }

  const field = (name: keyof RevisionInput, value: string, set: (v: string) => void) => {
    const code = errors[name];
    return {
      value,
      onChange: (v: string) => {
        set(v);
        setErrors((now) => ({ ...now, [name]: undefined }));
      },
      error: code === undefined ? undefined : revisionError[name](code),
    };
  };

  return (
    <form className="sc-card q-form" ref={form} onSubmit={(e) => void submit(e)} noValidate>
      <StepTitle>{newRevision(quote.rev + 1)}</StepTitle>
      {failure && <Failed title={texts.changeError} requestId={failure} />}
      <div className="q-row">
        <Field id="q-amount" label={texts.amount} hint={texts.amountHint} inputMode="numeric" {...field("amount_kurus", amount, setAmount)} />
        <Field
          id="q-valid-until"
          label={texts.validUntil}
          hint={texts.validUntilHint}
          type="date"
          min={quote.today}
          max={quote.last_valid_until}
          {...field("valid_until", validUntil, setValidUntil)}
        />
      </div>
      <Field id="q-note" label={texts.revisionNote} multiline {...field("note", note, setNote)} />
      <p className="sc-sub">{revisionKeeps(quote.rev, quote.status === "draft")}</p>
      <div className="q-actions q-end">
        <button type="submit" className="sc-button sc-primary" aria-disabled={busy}>
          {texts.saveRevision}
        </button>
        <button type="button" className="sc-button" aria-disabled={busy} onClick={onCancel}>
          {texts.cancel}
        </button>
      </div>
    </form>
  );
}

function check(v: { kurus: number | null; validUntil: string; note: string }, dates: QuoteDetail): FieldErrors<RevisionInput> {
  const errors: FieldErrors<RevisionInput> = {};
  if (v.kurus === null) errors.amount_kurus = "out_of_range";
  if (v.validUntil < dates.today) errors.valid_until = "past";
  else if (v.validUntil > dates.last_valid_until) errors.valid_until = "too_far";
  const length = [...v.note.trim()].length;
  if (length === 0) errors.note = "required";
  else if (length > limits.note) errors.note = "too_long";
  return errors;
}
