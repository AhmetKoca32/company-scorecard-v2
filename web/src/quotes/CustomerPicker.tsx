import { useEffect, useRef, useState } from "react";
import { loadCustomers, type Customer } from "../api/quotes";
import { common } from "../shell/labels";
import CustomerSection from "./CustomerSection";
import Field, { Failed } from "./Field";
import { customerDiffers, texts } from "./labels";

type Loading = { kind: "loading" } | { kind: "error"; requestId: string } | { kind: "ok" };

interface Props {
  /** Seçili müşterinin kimliği; seçilmemişse boş metin. */
  value: string;
  onPick: (id: string) => void;
  /** "Yeni müşteri" bölümü açık: seçim kutusu görünmez. */
  adding: boolean;
  onAdding: (adding: boolean) => void;
  error: string | undefined;
  /** Form kaydedilirken bölüm açılamaz. */
  saving: boolean;
  onExpired: () => void;
  onAnnounce: (text: string) => void;
}

/** Müşteri seçimi ve yerinde müşteri ekleme; teklif ve iş formunda aynıdır. */
export default function CustomerPicker({ value, onPick, adding, onAdding, error, saving, onExpired, onAnnounce }: Props) {
  const [customers, setCustomers] = useState<Customer[]>([]);
  const [loading, setLoading] = useState<Loading>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0);
  const [note, setNote] = useState("");

  const callbacks = useRef({ onExpired, onAnnounce });
  useEffect(() => {
    callbacks.current = { onExpired, onAnnounce };
  }, [onExpired, onAnnounce]);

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

  // Bölüm kapanınca basılan düğme kalkar; odak müşteri seçimine döner.
  const [returned, setReturned] = useState(0);
  useEffect(() => {
    if (returned > 0) document.getElementById("q-customer")?.focus();
  }, [returned]);

  function closeSection() {
    onAdding(false);
    setReturned((n) => n + 1);
  }
  function added(c: Customer, differs: boolean) {
    setCustomers((now) => merge(now, [c]));
    onPick(c.id);
    setNote(differs ? customerDiffers(c.title) : "");
    onAnnounce(differs ? customerDiffers(c.title) : "");
    closeSection();
  }

  if (adding) {
    return (
      <CustomerSection
        error={error}
        onPicked={added}
        onCancel={() => {
          if (value) onPick(value); // seçim yeniden görünür, uyarısı kalkar
          closeSection();
        }}
        onExpired={onExpired}
      />
    );
  }
  return (
    <>
      <Field
        id="q-customer"
        label={texts.customer}
        value={value}
        onChange={(id) => {
          onPick(id);
          setNote("");
        }}
        error={error}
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
      {note && <p className="msg msg-notice">{note}</p>}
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
        <button type="button" className="sc-button" aria-disabled={saving} onClick={() => !saving && onAdding(true)}>
          {texts.addCustomer}
        </button>
      </div>
    </>
  );
}

/** İki listeyi birleştirir (aynı kimlik bir kez) ve ada göre sıralar. */
function merge(a: Customer[], b: Customer[]): Customer[] {
  const known = new Set(a.map((c) => c.id));
  return [...a, ...b.filter((c) => !known.has(c.id))].sort((x, y) => x.title.localeCompare(y.title, "tr"));
}
