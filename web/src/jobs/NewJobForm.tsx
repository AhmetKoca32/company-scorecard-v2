import { forwardRef, useEffect, useImperativeHandle, useRef, useState, type FormEvent } from "react";
import { saveJob, type Errors, type Ref } from "../api/jobs";
import { newRetryKey } from "../api/request";
import { fullAmount, parseAmount } from "../money";
import CustomerPicker from "../quotes/CustomerPicker";
import Field, { Failed, useFocusFirstInvalid } from "../quotes/Field";
import { limits, quoteError, texts as quoteTexts } from "../quotes/labels";
import { amountError, contractError, texts } from "./labels";
import { contractOf, firstMonths, inputOf, newDraft, spread, type PlanDraft } from "./plan";
import PlanFields from "./PlanFields";
import { without } from "./PlanForm";

interface Props {
  /** Kurumun günü. */
  today: string;
  /** differs: ilk deneme kaydedilmişti ve içerik sonradan değişti; job o ilk kayıttır. */
  onSaved: (job: Ref, differs: boolean) => void;
  /** stale: gönderilen kayıt yanıtsız kalmış olabilir, liste yeniden istenmeli. */
  onCancel: (stale: boolean) => void;
  onExpired: () => void;
  onAnnounce: (text: string) => void;
}

export interface NewJobHandle {
  /** "Vazgeç" ile aynı: kaydetmeden kapatır, kayıt sürerken bir şey yapmaz. */
  leave: () => void;
}

/** Teklifsiz iş. Kayıt başarısız olursa girilenler ve tekrar anahtarı kalır: yineleme ikinci iş açmaz. */
export default forwardRef<NewJobHandle, Props>(function NewJobForm({ today, onSaved, onCancel, onExpired, onAnnounce }, ref) {
  const [adding, setAdding] = useState(false);
  const [customer, setCustomer] = useState("");
  const [title, setTitle] = useState("");
  /** Sözleşme tutarı ve "Aylık tekrarlı"da onun yerine girilen aylık tutar. */
  const [amount, setAmount] = useState("");
  const [monthly, setMonthly] = useState("");
  const [draft, setDraft] = useState(() => newDraft(today));
  const [errors, setErrors] = useState<Errors>({});
  const [refused, setRefused] = useState(0);
  const [failure, setFailure] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const inFlight = useRef(false);
  const [key] = useState(newRetryKey);
  /** Bir kayıt gönderildi: yanıtı kaybolmuş olabilir, liste artık eski olabilir. */
  const sent = useRef(false);
  const form = useRef<HTMLFormElement>(null);
  const callbacks = useRef({ onSaved, onExpired });
  useEffect(() => {
    callbacks.current = { onSaved, onExpired };
  }, [onSaved, onExpired]);
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  useFocusFirstInvalid(form, refused);

  function leave() {
    if (!inFlight.current) onCancel(sent.current);
  }
  useImperativeHandle(ref, () => ({ leave }));

  function refuse(found: Errors) {
    setErrors(found);
    setRefused((n) => n + 1);
  }
  const clear = (stale: (field: string) => boolean) => setErrors((now) => without(now, stale));
  const edit = (field: string, set: (v: string) => void) => (v: string) => {
    set(v);
    // Tutar değişince planın toplam ve ay sayısı uyarıları da eskir.
    clear((f) => f === field || (field.endsWith("amount_kurus") && (f === "plan.lines" || errors[f] === "too_many_months")));
  };

  const range = firstMonths(today);
  const isMonthly = draft.template === "monthly";
  const perMonth = parseAmount(monthly);
  const contract = isMonthly ? contractOf(perMonth, draft.start, draft.end) : null;
  const computed = contract !== null && contract !== "too_much" ? contract : null;
  const kurus = isMonthly ? (computed?.amount ?? null) : parseAmount(amount);

  function plan(next: PlanDraft, stale: (field: string) => boolean) {
    // Aylık tutardan hesaplanan sözleşme tutarı, hazır gelen satırlarla birlikte "Elle"ye taşınır.
    if (isMonthly && computed && next.template !== "monthly" && (next.template === "manual" || !amount.trim())) setAmount(fullAmount(computed.amount).slice(1));
    setDraft(next);
    // Şablon ya da ay değişince hesaplanan tutar da değişir.
    clear((f) => stale(f) || f === "monthly_amount_kurus" || (next.template !== draft.template && f === "amount_kurus"));
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    // Ref, durum güncellenmeden gelen ikinci gönderimi de (çift Enter) engeller.
    if (inFlight.current) return;
    setFailure(null);
    const input = inputOf(draft);
    const found: Record<string, string | undefined> = { ...spread(input, kurus, range).errors };
    // Müşteri bölümü açıkken seçim kutusu görünmez; görünmeyen seçimle iş açılmaz.
    if (adding || !customer) found.customer_id = "required";
    const length = [...title.trim()].length;
    if (length === 0 || length > limits.quoteTitle) found.title = length === 0 ? "required" : "too_long";
    if (isMonthly ? perMonth === null || contract === "too_much" : kurus === null) found[isMonthly ? "monthly_amount_kurus" : "amount_kurus"] = "out_of_range";
    if (Object.keys(found).length > 0) {
      refuse(found);
      return;
    }
    setErrors({});
    sent.current = true;
    inFlight.current = true;
    setSaving(true);
    const money = isMonthly ? { monthly_amount_kurus: perMonth ?? 0 } : { amount_kurus: kurus ?? 0 };
    const r = await saveJob({ customer_id: customer, title, plan: input, ...money }, key);
    inFlight.current = false;
    if (!mounted.current) return;
    setSaving(false);
    if (r.kind === "expired") callbacks.current.onExpired();
    else if (r.kind === "error") setFailure(r.requestId);
    else if (r.kind === "invalid") refuse(r.errors);
    else callbacks.current.onSaved(r.saved, r.kind === "differs");
  }

  const message = (field: "customer_id" | "title") => {
    const code = errors[field];
    return code === undefined ? undefined : quoteError[field](code);
  };
  return (
    <form className="sc-card q-form" ref={form} onSubmit={(e) => void submit(e)} noValidate>
      {failure && <Failed title={texts.saveError} requestId={failure} />}
      <CustomerPicker
        value={customer}
        onPick={edit("customer_id", setCustomer)}
        adding={adding}
        onAdding={setAdding}
        error={message("customer_id")}
        saving={saving}
        onExpired={onExpired}
        onAnnounce={onAnnounce}
      />
      <Field id="q-title" label={quoteTexts.title} value={title} onChange={edit("title", setTitle)} error={message("title")} />
      <PlanFields
        draft={draft}
        onChange={plan}
        amount={kurus}
        range={range}
        errors={errors}
        onAnnounce={onAnnounce}
        contract={
          computed && (
            <p>
              {texts.contract}: <b>{fullAmount(computed.amount)}</b> ({computed.months} ay × {fullAmount(perMonth ?? 0)})
            </p>
          )
        }
      >
        {isMonthly ? (
          <Field
            key="monthly"
            id="j-monthly"
            label={texts.monthly}
            hint={quoteTexts.amountHint}
            inputMode="numeric"
            value={monthly}
            onChange={edit("monthly_amount_kurus", setMonthly)}
            error={errors.monthly_amount_kurus === undefined ? undefined : perMonth === null ? amountError : contractError}
          />
        ) : (
          <Field
            key="amount"
            id="q-amount"
            label={quoteTexts.amount}
            hint={quoteTexts.amountHint}
            inputMode="numeric"
            value={amount}
            onChange={edit("amount_kurus", setAmount)}
            error={errors.amount_kurus === undefined ? undefined : amountError}
          />
        )}
      </PlanFields>
      <div className="q-actions q-end">
        <button type="submit" className="sc-button sc-primary" aria-disabled={saving}>
          {texts.saveJob}
        </button>
        <button type="button" className="sc-button" aria-disabled={saving} onClick={leave}>
          {quoteTexts.cancel}
        </button>
      </div>
    </form>
  );
});
