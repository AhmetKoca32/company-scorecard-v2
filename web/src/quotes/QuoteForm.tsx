import { forwardRef, useEffect, useImperativeHandle, useRef, useState, type FormEvent } from "react";
import { loadCustomers, saveQuote, type Customer, type FieldErrors, type QuoteInput, type QuoteRef } from "../api/quotes";
import { newRetryKey } from "../api/request";
import { parseAmount } from "../money";
import { common } from "../shell/labels";
import CustomerSection from "./CustomerSection";
import Field, { Failed, useFocusFirstInvalid } from "./Field";
import { customerDiffers, limits, quoteError, texts } from "./labels";

type Loading = { kind: "loading" } | { kind: "error"; requestId: string } | { kind: "ok" };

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
  const [customers, setCustomers] = useState<Customer[]>([]);
  const [loading, setLoading] = useState<Loading>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0);
  const [adding, setAdding] = useState(false);
  const [customerNote, setCustomerNote] = useState("");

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

  const callbacks = useRef({ onSaved, onExpired, onAnnounce });
  useEffect(() => {
    callbacks.current = { onSaved, onExpired, onAnnounce };
  }, [onSaved, onExpired, onAnnounce]);
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  useEffect(() => {
    let live = true;
    callbacks.current.onAnnounce(texts.customersLoading);
    void loadCustomers().then((r) => {
      if (!live) return;
      if (r.kind === "expired") {
        callbacks.current.onExpired();
        return;
      }
      callbacks.current.onAnnounce("");
      if (r.kind === "error") {
        setLoading(r);
        return;
      }
      setCustomers((now) => merge(r.customers, now)); // bu arada eklenen müşteri kaybolmasın
      setLoading({ kind: "ok" });
    });
    return () => {
      live = false;
    };
  }, [attempt]);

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

  function pick(c: Customer, differs: boolean) {
    setCustomers((now) => merge(now, [c]));
    setCustomer(c.id);
    setErrors((now) => ({ ...now, customer_id: undefined }));
    setCustomerNote(differs ? customerDiffers(c.title) : "");
    onAnnounce(differs ? customerDiffers(c.title) : "");
    closeSection();
  }
  function closeSection() {
    setAdding(false);
    if (customer) setErrors((now) => ({ ...now, customer_id: undefined })); // seçim yeniden görünür
    setReturned((n) => n + 1);
  }
  // Bölüm kapanınca basılan düğme kalkar; odak müşteri seçimine döner.
  const [returned, setReturned] = useState(0);
  useEffect(() => {
    if (returned > 0) document.getElementById("q-customer")?.focus();
  }, [returned]);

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
      {adding ? (
        <CustomerSection error={message("customer_id")} onPicked={pick} onCancel={closeSection} onExpired={onExpired} />
      ) : (
        <>
          <Field
            id="q-customer"
            label={texts.customer}
            value={customer}
            onChange={edit("customer_id", (id) => {
              setCustomer(id);
              setCustomerNote("");
            })}
            error={message("customer_id")}
            options={
              <>
                <option value="">{loading.kind === "loading" ? texts.customersLoading : ""}</option>
                {customers.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.title}
                  </option>
                ))}
              </>
            }
          />
          {customerNote && <p className="msg msg-notice">{customerNote}</p>}
          {loading.kind === "error" && (
            <>
              <Failed title={texts.customersError} requestId={loading.requestId} />
              <div>
                <button
                  type="button"
                  className="sc-button"
                  onClick={() => {
                    setLoading({ kind: "loading" });
                    setAttempt((n) => n + 1);
                    document.getElementById("q-customer")?.focus();
                  }}
                >
                  {common.retry}
                </button>
              </div>
            </>
          )}
          <div>
            <button type="button" className="sc-button" aria-disabled={saving} onClick={() => !inFlight.current && setAdding(true)}>
              {texts.addCustomer}
            </button>
          </div>
        </>
      )}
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

/** İki listeyi birleştirir (aynı kimlik bir kez) ve ada göre sıralar. */
function merge(a: Customer[], b: Customer[]): Customer[] {
  const known = new Set(a.map((c) => c.id));
  return [...a, ...b.filter((c) => !known.has(c.id))].sort((x, y) => x.title.localeCompare(y.title, "tr"));
}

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
