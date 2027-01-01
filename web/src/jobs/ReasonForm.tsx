import { useRef, useState, type FormEvent, type ReactNode } from "react";
import Field, { Failed, StepTitle, useFocusFirstInvalid } from "../quotes/Field";
import { limits, texts as quoteTexts } from "../quotes/labels";
import { reasonError, reasonHint, texts } from "./labels";
import type { Refusal } from "./PlanForm";

interface Props {
  title: string;
  /** Ne olacağı. */
  children: ReactNode;
  confirm: string;
  busy: boolean;
  onSave: (reason: string) => Promise<Refusal>;
  onCancel: () => void;
}

/** Gerekçe isteyen iki işlem: "Kazanıldı"yı geri alma ve teklifsiz işin iptali. */
export default function ReasonForm({ title, children, confirm, busy, onSave, onCancel }: Props) {
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string>();
  const [refused, setRefused] = useState(0);
  const [failure, setFailure] = useState<string | null>(null);
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, refused);

  function refuse(code: string) {
    setError(reasonError(code));
    setRefused((n) => n + 1);
  }

  async function save(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setFailure(null);
    const length = [...reason.trim()].length;
    if (length === 0 || length > limits.note) {
      refuse(length === 0 ? "required" : "too_long");
      return;
    }
    const refusal = await onSave(reason);
    if (!refusal) return;
    if ("errors" in refusal) refuse(refusal.errors.reason ?? "");
    else setFailure(refusal.requestId);
  }

  return (
    <form className="sc-card q-form" ref={form} onSubmit={(e) => void save(e)} noValidate>
      <StepTitle>{title}</StepTitle>
      {failure && <Failed title={quoteTexts.changeError} requestId={failure} />}
      <div className="q-confirm">{children}</div>
      <Field
        id="j-reason"
        label={texts.reason}
        hint={reasonHint}
        multiline
        value={reason}
        onChange={(v) => {
          setReason(v);
          setError(undefined);
        }}
        error={error}
      />
      <div className="q-actions q-end">
        <button type="submit" className="sc-button sc-primary" aria-disabled={busy}>
          {confirm}
        </button>
        <button type="button" className="sc-button" aria-disabled={busy} onClick={onCancel}>
          {quoteTexts.cancel}
        </button>
      </div>
    </form>
  );
}
