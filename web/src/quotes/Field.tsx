import { useEffect, useRef, type ReactNode, type RefObject } from "react";
import { common } from "../shell/labels";
import { SupportCode } from "../shell/Shell";
import { texts } from "./labels";

interface Props {
  id: string;
  label: string;
  value: string;
  onChange: (value: string) => void;
  error?: string | undefined;
  hint?: string;
  optional?: boolean;
  type?: "text" | "tel" | "email" | "date";
  inputMode?: "numeric";
  min?: string;
  max?: string;
  /** Çok satırlı metin alanı. */
  multiline?: boolean;
  /** Verilirse giriş yerine seçim kutusu çizilir. */
  options?: ReactNode;
}

/** Etiketli form alanı: ipucu ve uyarı alanla ilişkilidir (aria-describedby). */
export default function Field({ id, label, value, onChange, error, hint, optional, options, multiline, type = "text", inputMode, min, max }: Props) {
  const note = error ?? hint;
  const shared = {
    id,
    value,
    "aria-invalid": error ? true : undefined,
    "aria-describedby": note ? `${id}-not` : undefined,
  };
  return (
    <div className="field">
      <div>
        <label htmlFor={id}>{label}</label>
        {optional && <span className="q-optional"> {texts.optional}</span>}
      </div>
      {options ? (
        <select {...shared} onChange={(e) => onChange(e.target.value)}>
          {options}
        </select>
      ) : multiline ? (
        <textarea {...shared} rows={3} onChange={(e) => onChange(e.target.value)} />
      ) : (
        <input {...shared} type={type} inputMode={inputMode} min={min} max={max} autoComplete="off" onChange={(e) => onChange(e.target.value)} />
      )}
      {note && (
        <div id={`${id}-not`} className={error ? "q-error" : "q-hint"}>
          {note}
        </div>
      )}
    </div>
  );
}

/** Kaydedilemeyen ya da alınamayan verinin duyurulan kutusu. */
export function Failed({ title, requestId }: { title: string; requestId: string }) {
  return (
    <div role="alert" className="msg msg-error q-failed">
      <b>{title}</b>
      <p>{common.errorBody}</p>
      <p>
        <SupportCode requestId={requestId} />
      </p>
    </div>
  );
}

/** Formun ya da adımın başlığı: açılınca odak buraya gelir, ekran okuyucu yeni içeriği söyler. */
export function StepTitle({ children }: { children: ReactNode }) {
  const title = useRef<HTMLHeadingElement>(null);
  useEffect(() => title.current?.focus(), []);
  return (
    <h2 className="q-heading" ref={title} tabIndex={-1}>
      {children}
    </h2>
  );
}

/** refused her artışında odağı ilk hatalı alana götürür; yazarken değişen uyarılar odağı oynatmaz. */
export function useFocusFirstInvalid(container: RefObject<HTMLElement | null>, refused: number) {
  useEffect(() => {
    if (refused > 0) container.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
  }, [container, refused]);
}
