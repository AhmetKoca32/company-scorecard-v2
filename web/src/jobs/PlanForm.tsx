import { useRef, useState, type FormEvent } from "react";
import type { Errors, PlanInput, PlanLine } from "../api/jobs";
import { fullAmount } from "../money";
import { Failed, StepTitle, useFocusFirstInvalid } from "../quotes/Field";
import { texts as quoteTexts } from "../quotes/labels";
import { texts } from "./labels";
import { inputOf, spread, type PlanDraft, type Range } from "./plan";
import PlanFields from "./PlanFields";

/** Kaydedilemeyen işlemin formda gösterilecek nedeni; form kapandıysa null. */
export type Refusal = { errors: Errors } | { requestId: string } | null;

export const without = (errors: Errors, stale: (field: string) => boolean): Errors => Object.fromEntries(Object.entries(errors).filter(([f]) => !stale(f)));

interface Props {
  title: string;
  /** Form açılırken yazılı olanlar. */
  initial: PlanDraft;
  amount: number;
  /** Tekliften açılan işte tutarın sürümü; verilirse sözleşme tutarı satırı yazılır. */
  rev?: number;
  range: Range;
  submit: string;
  cancel: string;
  busy: boolean;
  /** Önceki adımda sunucunun reddettiği alanlar. */
  refusal?: Errors;
  onSubmit: (plan: PlanInput, lines: PlanLine[], draft: PlanDraft) => Promise<Refusal>;
  onCancel: (draft: PlanDraft) => void;
  onAnnounce: (text: string) => void;
}

/** Tutarı belli bir işin planı: kazanma adımı, "İş aç" ve "Planı değiştir". */
export default function PlanForm({ title, initial, amount, rev, range, submit, cancel, busy, refusal = {}, onSubmit, onCancel, onAnnounce }: Props) {
  const [draft, setDraft] = useState(initial);
  const [errors, setErrors] = useState(refusal);
  const [refused, setRefused] = useState(Object.keys(refusal).length > 0 ? 1 : 0);
  const [failure, setFailure] = useState<string | null>(null);
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, refused); // başlığın odağından sonra çalışır

  function refuse(found: Errors) {
    setErrors(found);
    setRefused((n) => n + 1);
  }

  async function save(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setFailure(null);
    const plan = inputOf(draft);
    const { lines, errors: found } = spread(plan, amount, range);
    if (!lines) {
      refuse(found);
      return;
    }
    setErrors({});
    const refusal = await onSubmit(plan, lines, draft);
    if (!refusal) return;
    if ("errors" in refusal) refuse(refusal.errors);
    else setFailure(refusal.requestId);
  }

  return (
    <form className="sc-card q-form" ref={form} onSubmit={(e) => void save(e)} noValidate>
      <StepTitle>{title}</StepTitle>
      {failure && <Failed title={quoteTexts.changeError} requestId={failure} />}
      {rev !== undefined && (
        <p>
          {texts.contract}: <b>{fullAmount(amount)}</b> (R{rev}, KDV hariç)
        </p>
      )}
      <PlanFields
        draft={draft}
        onChange={(next, stale) => {
          setDraft(next);
          setErrors((now) => without(now, stale));
        }}
        amount={amount}
        range={range}
        errors={errors}
        onAnnounce={onAnnounce}
      />
      <div className="q-actions q-end">
        <button type="submit" className="sc-button sc-primary" aria-disabled={busy}>
          {submit}
        </button>
        <button type="button" className="sc-button" aria-disabled={busy} onClick={() => !busy && onCancel(draft)}>
          {cancel}
        </button>
      </div>
    </form>
  );
}
