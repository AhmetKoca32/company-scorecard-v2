import { forwardRef, useEffect, useImperativeHandle, useRef, useState, type FormEvent } from "react";
import { saveQuote, type FieldErrors, type QuoteInput, type QuoteRef } from "../api/quotes";
import { newRetryKey } from "../api/request";
import { parseAmount } from "../money";
import CustomerPicker from "./CustomerPicker";
import Field, { Failed, useFocusFirstInvalid } from "./Field";
import { limits, quoteError, texts } from "./labels";

interface Props {
  /** Kurumun takviminden: bugün, hazır gelen tarih ve en geç tarih. */
  dates: { today: string; initial: string; last: string };
  /** differs: ilk deneme kaydedilmişti ve içerik sonradan değişti; quote o ilk kayıttır. */
  onSaved: (quote: QuoteRef, differs: boolean) => void;
  /** stale: gönderilen kayıt yanıtsız kalmış olabilir, liste yeniden istenmeli. */
  onCancel: (stale: boolean) => void;
  onExpired: () => void;
  onAnnounce: (text: string) => void;
}

export interface QuoteFormHandle {
  /** "Vazgeç" ile aynı: kaydetmeden kapatır, kayıt sürerken bir şey yapmaz. */
  leave: () => void;
}

/** Yeni teklif. Kayıt başarısız olursa girilenler ve tekrar anahtarı kalır: yineleme ikinci teklif açmaz. */
export default forwardRef<QuoteFormHandle, Props>(function QuoteForm({ dates, onSaved, onCancel, onExpired, onAnnounce }, ref) {
  const [adding, setAdding] = useState(false);
  const [customer, setCustomer] = useState("");
  const [title, setTitle] = useState("");
  const [amount, setAmount] = useState("");
  const [validUntil, setValidUntil] = useState(dates.initial);
  const [errors, setErrors] = useState<FieldErrors<QuoteInput>>({});
  /** Kaç kez reddedildi: her artışta odak ilk hatalı alana gider. */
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

  function refuse(found: FieldErrors<QuoteInput>) {
    setErrors(found);
    setRefused((n) => n + 1);
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    // Ref, durum güncellenmeden gelen ikinci gönderimi de (çift Enter) engeller.
    if (inFlight.current) return;
    setFailure(null);
    const kurus = parseAmount(amount);
    // Müşteri bölümü açıkken seçim kutusu görünmez; görünmeyen seçimle teklif açılmaz.
    const found = check({ customer: adding ? "" : customer, title, kurus, validUntil }, dates);
    if (kurus === null || Object.keys(found).length > 0) {
      refuse(found);
      return;
    }
    setErrors({});
    sent.current = true;
    inFlight.current = true;
    setSaving(true);
    const r = await saveQuote({ customer_id: customer, title, amount_kurus: kurus, valid_until: validUntil }, key);
    inFlight.current = false;
    if (!mounted.current) return;
    setSaving(false);
    if (r.kind === "expired") callbacks.current.onExpired();
    else if (r.kind === "error") setFailure(r.requestId);
    else if (r.kind === "invalid") refuse(r.errors);
    else callbacks.current.onSaved(r.saved, r.kind === "differs");
  }

  const message = (field: keyof QuoteInput) => {
    const code = errors[field];
    return code === undefined ? undefined : quoteError[field](code);
  };
  const edit = (field: keyof QuoteInput, set: (v: string) => void) => (v: string) => {
    set(v);
    setErrors((now) => ({ ...now, [field]: undefined }));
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
      <Field id="q-title" label={texts.title} value={title} onChange={edit("title", setTitle)} error={message("title")} />
      <div className="q-row">
        <Field
          id="q-amount"
          label={texts.amount}
          value={amount}
          onChange={edit("amount_kurus", setAmount)}
          error={message("amount_kurus")}
          hint={texts.amountHint}
          inputMode="numeric"
        />
        <Field
          id="q-valid-until"
          label={texts.validUntil}
          value={validUntil}
          onChange={edit("valid_until", setValidUntil)}
          error={message("valid_until")}
          hint={texts.validUntilHint}
          type="date"
          min={dates.today}
          max={dates.last}
        />
      </div>
      <div className="q-actions q-end">
        <button type="submit" className="sc-button sc-primary" aria-disabled={saving}>
          {texts.save}
        </button>
        <button type="button" className="sc-button" aria-disabled={saving} onClick={leave}>
          {texts.cancel}
        </button>
      </div>
    </form>
  );
});

function check(v: { customer: string; title: string; kurus: number | null; validUntil: string }, dates: Props["dates"]): FieldErrors<QuoteInput> {
  const errors: FieldErrors<QuoteInput> = {};
  if (!v.customer) errors.customer_id = "required";
  const length = [...v.title.trim()].length;
  if (length === 0) errors.title = "required";
  else if (length > limits.quoteTitle) errors.title = "too_long";
  if (v.kurus === null) errors.amount_kurus = "out_of_range";
  // YYYY-MM-DD metin olarak da tarih sırasındadır; eksik tarih boş metindir.
  if (v.validUntil < dates.today) errors.valid_until = "past";
  else if (v.validUntil > dates.last) errors.valid_until = "too_far";
  return errors;
}
