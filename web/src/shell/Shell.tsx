import { useEffect, useRef, type MouseEvent, type ReactNode } from "react";
import { getSession } from "../auth/session";
import Brand from "../Brand";
import { fullAmount, shortAmount } from "../money";
import { common, roleLabel } from "./labels";
import { jobsHref, openHref, seesQuotes, type Screen } from "./route";
import "./shell.css";

/** Duyuru bölgesinin sayfaya girmesi ile metninin yazılması arasındaki süre. */
const announceDelayMs = 100;

interface Props {
  screen: Screen;
  /** Başlık bölgesinin üst satırı. */
  title?: string;
  /** Ekranın kendi yanıtından; gelene kadar null. */
  who: { user: { name: string; role: string }; organization: { name: string } } | null;
  /** Ekran okuyucuya duyurulan metin; boşsa bölge susar. */
  announcement: string;
  onSignOut: () => void;
  /** Açık ekranın menüdeki bağlantısına basıldı: adres değişmez, ekran kendi başına döner. */
  onHome?: () => void;
  children: ReactNode;
}

/** Menü, üst bant ve duyuru bölgesi: oturum açıkken bütün ekranlarda aynıdır. */
export default function Shell({ screen, title, who, announcement, onSignOut, onHome, children }: Props) {
  // Ekran okuyucu ancak önceden var olan bölgedeki değişikliği duyurur: bölge hep durur, metni sonradan
  // yazılır. Zamanlayıcı şart: eşzamanlı çizimde efekt, bölgenin eklendiği karede çalışır.
  const live = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    const say = (text: string) => {
      if (live.current) live.current.textContent = text;
    };
    say("");
    if (!announcement) return;
    const timer = setTimeout(() => say(announcement), announceDelayMs);
    return () => clearTimeout(timer);
  }, [announcement]);

  // Teklif ayrıntısı Teklif Hattı'nın, iş ayrıntısı İşler ve Gelir'in içindedir.
  const section = screen === "teklif" ? "teklif-hatti" : screen === "is" ? "isler" : screen;
  const current = (s: Screen) => (s === section ? "page" : undefined);
  const home = (s: Screen) => (e: MouseEvent) => {
    // Yeni sekmede açma bu sekmedeki formu kapatmasın.
    if (s === screen && !e.metaKey && !e.ctrlKey && !e.shiftKey) onHome?.();
  };
  return (
    <div className="sc-shell">
      <nav className="sc-nav" aria-label={common.menu}>
        <div className="sc-brand">
          <Brand />
        </div>
        <div className="sc-links">
          <a href="#karne" aria-current={current("karne")}>
            <svg aria-hidden="true" width="20" height="20" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.2">
              <rect x="2" y="2" width="5" height="5" rx="1" />
              <rect x="9" y="2" width="5" height="5" rx="1" />
              <rect x="2" y="9" width="5" height="5" rx="1" />
              <rect x="9" y="9" width="5" height="5" rx="1" />
            </svg>
            {common.scorecard}
          </a>
          {seesQuotes(getSession()?.user.role) && (
            <>
              <a href={openHref} aria-current={current("teklif-hatti")} onClick={home("teklif-hatti")}>
                <svg aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinejoin="round">
                  <path d="M6 3h9l4 4v14H6z" />
                  <path d="M9.5 12h6M9.5 16h6" />
                </svg>
                {common.quotes}
              </a>
              <a href={jobsHref} aria-current={current("isler")} onClick={home("isler")}>
                <svg aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinejoin="round">
                  <rect x="3" y="7" width="18" height="13" rx="1.5" />
                  <path d="M9 7V4h6v3M3 12.5h18" />
                </svg>
                {common.jobs}
              </a>
            </>
          )}
        </div>
      </nav>
      <div className="sc-body">
        <header className="sc-bar">
          {title && <div className="sc-title">{title}</div>}
          {who && (
            <>
              <div className="sc-org">{who.organization.name}</div>
              <div className="sc-user">
                <span className="sc-name">{who.user.name}</span> <span className="sc-role">{roleLabel(who.user.role)}</span>
              </div>
            </>
          )}
          <div className="sc-out">
            <button type="button" onClick={onSignOut}>
              {common.signOut}
            </button>
          </div>
        </header>
        <p role="status" className="sc-announce" ref={live} />
        <main id={screen} tabIndex={-1}>
          {children}
        </main>
      </div>
    </div>
  );
}

/** Verisi alınamayan ekranın kartı. */
export function LoadError({ title, requestId, onRetry }: { title: string; requestId: string; onRetry: () => void }) {
  return (
    <div className="sc-card sc-state">
      <div role="alert">
        <h1>{title}</h1>
        <p className="msg msg-error">{common.errorBody}</p>
        <p className="sc-sub">
          <SupportCode requestId={requestId} />
        </p>
      </div>
      <button type="button" className="sc-button sc-primary" onClick={onRetry}>
        {common.retry}
      </button>
    </div>
  );
}

export function SupportCode({ requestId }: { requestId: string }) {
  return (
    <>
      {common.supportCode} <span className="sc-code">{requestId}</span>
    </>
  );
}

/** Kısa tutar görünür, tam tutar ekran okuyucuya okunur. */
export function ShortAmount({ kurus }: { kurus: number }) {
  return (
    <>
      <span aria-hidden="true">{shortAmount(kurus)}</span>
      <span className="sc-sr">{fullAmount(kurus)}</span>
    </>
  );
}
