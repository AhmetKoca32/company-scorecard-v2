import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { saveCustomer, type Customer, type CustomerInput, type FieldErrors } from "../api/quotes";
import { newRetryKey } from "../api/request";
import Field, { Failed, useFocusFirstInvalid } from "./Field";
import { customerError, limits, pickExisting, texts, titleTaken } from "./labels";

interface Props {
  /** Teklif, bölüm açıkken kaydedilmek istenirse: müşteri seçilmedi. */
  error: string | undefined;
  onPicked: (customer: Customer, differs: boolean) => void;
  onCancel: () => void;
  onExpired: () => void;
}

/** Teklif formunun içinde yeni müşteri. Kendi tekrar anahtarı vardır; bölüm her açılışta yeni anahtarla gelir. */
export default function CustomerSection({ error, onPicked, onCancel, onExpired }: Props) {
  const [values, setValues] = useState({ title: "", contact_name: "", phone: "", email: "", tags: "" });
  const [errors, setErrors] = useState<FieldErrors<CustomerInput>>({});
  const [refused, setRefused] = useState(0);
  const [existing, setExisting] = useState<Customer | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const inFlight = useRef(false);
  const [key] = useState(newRetryKey);
  const section = useRef<HTMLFieldSetElement>(null);
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    document.getElementById("q-c-title")?.focus();
    return () => {
      mounted.current = false;
    };
  }, []);

  useFocusFirstInvalid(section, refused);

  function refuse(found: FieldErrors<CustomerInput>) {
    setErrors(found);
    setRefused((n) => n + 1);
  }

  async function save() {
    if (inFlight.current) return;
    setFailure(null);
    setExisting(null);
    const input: CustomerInput = { ...values, tags: [...new Set(values.tags.split(",").map((t) => t.trim()).filter(Boolean))] };
    const found = check(input);
    if (Object.keys(found).length > 0) {
      refuse(found);
      return;
    }
    setErrors({});
    inFlight.current = true;
    setSaving(true);
    const r = await saveCustomer(input, key);
    inFlight.current = false;
    if (!mounted.current) return;
    setSaving(false);
    if (r.kind === "expired") onExpired();
    else if (r.kind === "error") setFailure(r.requestId);
    else if (r.kind === "invalid") refuse(r.errors);
    else if (r.kind === "exists") {
      setExisting(r.saved);
      refuse({ title: "taken" });
    } else onPicked(r.saved, r.kind === "differs");
  }

  function onKeyDown(e: KeyboardEvent) {
    // Enter teklifi değil, içinde bulunulan bölümü kaydeder.
    if (e.key !== "Enter" || !(e.target instanceof HTMLInputElement)) return;
    e.preventDefault();
    void save();
  }

  const field = (name: keyof typeof values) => ({
    value: values[name],
    onChange: (v: string) => {
      setValues((now) => ({ ...now, [name]: v }));
      setErrors((now) => ({ ...now, [name]: undefined }));
      if (name === "title") setExisting(null);
    },
    error: message(name),
  });
  function message(name: keyof typeof values): string | undefined {
    if (name === "title" && existing) return titleTaken(existing.title);
    const code = errors[name];
    if (code !== undefined) return customerError[name](code);
    return name === "title" ? error : undefined;
  }

  return (
    <fieldset className="q-customer" ref={section} onKeyDown={onKeyDown}>
      <legend>{texts.newCustomer}</legend>
      {failure && <Failed title={texts.customerSaveError} requestId={failure} />}
      <Field id="q-c-title" label={texts.customerTitle} {...field("title")} />
      {existing && (
        <div>
          <button type="button" className="sc-button" onClick={() => onPicked(existing, false)}>
            {pickExisting(existing.title)}
          </button>
        </div>
      )}
      <div className="q-row">
        <Field id="q-c-contact" label={texts.contact} optional {...field("contact_name")} />
        <Field id="q-c-phone" label={texts.phone} optional type="tel" {...field("phone")} />
      </div>
      <div className="q-row">
        <Field id="q-c-email" label={texts.email} optional type="email" {...field("email")} />
        <Field id="q-c-tags" label={texts.tags} optional hint={texts.tagsHint} {...field("tags")} />
      </div>
      <div className="q-actions">
        <button type="button" className="sc-button sc-primary" aria-disabled={saving} onClick={() => void save()}>
          {texts.saveCustomer}
        </button>
        <button type="button" className="sc-button" aria-disabled={saving} onClick={() => !inFlight.current && onCancel()}>
          {texts.cancel}
        </button>
      </div>
    </fieldset>
  );
}

const long = (s: string, max: number) => [...s.trim()].length > max;

/** Yalnız belli olanlar; e-postanın biçimini sunucu denetler. */
function check(v: CustomerInput): FieldErrors<CustomerInput> {
  const errors: FieldErrors<CustomerInput> = {};
  if (!v.title.trim()) errors.title = "required";
  else if (long(v.title, limits.title)) errors.title = "too_long";
  for (const f of ["contact_name", "phone", "email"] as const) if (long(v[f], limits[f])) errors[f] = "too_long";
  if (v.tags.length > limits.tags || v.tags.some((t) => long(t, limits.tag))) errors.tags = "too_long";
  return errors;
}
