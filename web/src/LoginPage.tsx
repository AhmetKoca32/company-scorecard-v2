import { useEffect, useRef, useState, type FormEvent } from "react";
import { login, type Session } from "./api/auth";
import Brand from "./Brand";
import "./login.css";

export const texts = {
  title: "Giriş yap",
  email: "E-posta",
  password: "Parola",
  submit: "Giriş yap",
  submitLocked: "Giriş yap (kilitli)",
  note: "Hesabınız yok mu? Şirket yöneticinizden hesap açmasını isteyin.",
  invalid: "E-posta ya da parola hatalı. Lütfen kontrol edip tekrar deneyin.",
  locked: "Çok fazla başarısız deneme. Hesabınız 15 dakika kilitlendi; sonra tekrar deneyin.",
  limited: "Kısa sürede çok fazla istek gönderildi. Bir dakika bekleyip tekrar deneyin.",
  // Spec'te yok: sunucuya ulaşılamadığında ya da beklenmedik hatada gösterilir.
  failure: "Bir sorun oluştu. Lütfen biraz sonra tekrar deneyin.",
} as const;

type State =
  | { kind: "idle" }
  | { kind: "submitting" }
  | { kind: "invalid" }
  | { kind: "locked" }
  | { kind: "limited" }
  | { kind: "failure" };

interface Props {
  onSuccess: (session: Session) => void;
}

export default function LoginPage({ onSuccess }: Props) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [state, setState] = useState<State>({ kind: "idle" });
  const inFlight = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  useEffect(() => () => clearTimeout(timer.current), []);

  async function submit(e: FormEvent) {
    e.preventDefault();
    // Ref, durum güncellenmeden gelen ikinci gönderimi de (çift Enter) engeller.
    if (inFlight.current || state.kind === "locked") return;
    inFlight.current = true;
    setState({ kind: "submitting" });
    try {
      const res = await login(email, password);
      switch (res.kind) {
        case "ok":
          onSuccess(res.session);
          return;
        case "invalid":
          setState({ kind: "invalid" });
          return;
        case "locked":
          setState({ kind: "locked" });
          timer.current = setTimeout(() => setState({ kind: "idle" }), res.retryAfterSeconds * 1000);
          return;
        case "limited":
          setState({ kind: "limited" });
          return;
        default:
          setState({ kind: "failure" });
      }
    } finally {
      inFlight.current = false;
    }
  }

  const message =
    state.kind === "invalid"
      ? texts.invalid
      : state.kind === "locked"
        ? texts.locked
        : state.kind === "limited"
          ? texts.limited
          : state.kind === "failure"
            ? texts.failure
            : null;
  const invalid = state.kind === "invalid";
  const locked = state.kind === "locked";

  return (
    <div className="login-page">
      <div className="login-brand">
        <Brand />
        <p className="login-tagline">Teklif, gelir ve hedef tek bakışta</p>
        <div className="login-bars" aria-hidden="true">
          <i />
          <i />
          <i />
          <i />
          <i />
        </div>
      </div>
      <main className="login-wrap">
        <form className="login-card" onSubmit={(e) => void submit(e)} noValidate>
          <h1>{texts.title}</h1>
          {message && (
            <div role="alert" id="login-message" className={invalid || state.kind === "failure" ? "msg msg-error" : "msg msg-notice"}>
              {message}
            </div>
          )}
          <div className="field">
            <label htmlFor="eposta">{texts.email}</label>
            <input
              id="eposta"
              type="email"
              autoComplete="username"
              placeholder="ad@sirketiniz.com"
              value={email}
              readOnly={locked}
              aria-invalid={invalid || undefined}
              aria-describedby={message ? "login-message" : undefined}
              onChange={(e) => setEmail(e.target.value)}
            />
          </div>
          <div className="field">
            <label htmlFor="parola">{texts.password}</label>
            <input
              id="parola"
              type="password"
              autoComplete="current-password"
              placeholder="Parolanız"
              value={password}
              readOnly={locked}
              aria-invalid={invalid || undefined}
              aria-describedby={message ? "login-message" : undefined}
              onChange={(e) => setPassword(e.target.value)}
            />
          </div>
          <button type="submit" disabled={locked || state.kind === "submitting"}>
            {locked ? texts.submitLocked : texts.submit}
          </button>
        </form>
        <p className="login-note">{texts.note}</p>
      </main>
    </div>
  );
}
