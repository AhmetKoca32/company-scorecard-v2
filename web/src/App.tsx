import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import LoginPage from "./LoginPage";
import {
  dismissNotice,
  expireSession,
  getNotice,
  getSession,
  refreshSession,
  retrySignOut,
  setSession,
  signOut,
  subscribe,
} from "./auth/session";
import JobDetailPage from "./jobs/JobDetailPage";
import JobsPage from "./jobs/JobsPage";
import ClosedView from "./quotes/ClosedView";
import QuoteDetailPage from "./quotes/QuoteDetailPage";
import QuotesPage from "./quotes/QuotesPage";
import ScorecardPage from "./scorecard/ScorecardPage";
import { texts } from "./scorecard/labels";
import { common } from "./shell/labels";
import { focusMain, useHash, viewFor, type View } from "./shell/route";

/**
 * Uygulama kabuğu. Açılışta yenileme çerezi ile oturum geri yüklenmeye çalışılır; o sürece kabuk
 * başlığı görünür. "Oturum bitti" ve "çıkış tamamlanamadı" durumlarını kabuk çizer, çünkü ikisinde
 * de oturum silinmiş ve ekran kalkmıştır.
 */
export default function App() {
  const session = useSyncExternalStore(subscribe, getSession);
  const notice = useSyncExternalStore(subscribe, getNotice);
  const [restoring, setRestoring] = useState(true);

  useEffect(() => {
    let live = true;
    void refreshSession().finally(() => {
      if (live) setRestoring(false);
    });
    return () => {
      live = false;
    };
  }, []);

  if (session) return <Screens role={session.user.role} />;
  if (notice === "expired") return <SessionExpired />;
  if (restoring) {
    return (
      <main>
        <h1>Şirket Karnesi</h1>
      </main>
    );
  }
  return (
    <>
      {notice === "logout-failed" && <SignOutFailed />}
      <LoginPage onSuccess={setSession} />
    </>
  );
}

/** Ekran adres çubuğundaki # değerinden seçilir: geri tuşu ve yenileme çalışır. */
function Screens({ role }: { role: string }) {
  const view = viewFor(useHash(), role);
  const { screen } = view;
  // Dönem değişince ekran aynıdır: odak dönem seçiminde kalır.
  const place = placeOf(view);
  const shown = useRef(place);
  useEffect(() => {
    if (shown.current === place) return;
    shown.current = place;
    focusMain(screen);
  }, [place, screen]);
  const shell = { onSignOut: () => void signOut(), onExpired: expireSession };
  if (view.screen === "karne") return <ScorecardPage {...shell} />;
  if (view.screen === "teklif") return <QuoteDetailPage key={view.id} id={view.id} {...shell} />;
  if (view.screen === "is") return <JobDetailPage key={view.id} id={view.id} {...shell} />;
  if (view.screen === "isler") return <JobsPage key={place} cancelled={view.cancelled} {...shell} />;
  return view.closed ? <ClosedView quarter={view.quarter} {...shell} /> : <QuotesPage {...shell} />;
}

/** Ekranın içindeki yer: değişince odak yeni içeriğe geçer. */
function placeOf(view: View): string {
  if (view.screen === "teklif" || view.screen === "is") return view.id;
  if (view.screen === "teklif-hatti" && view.closed) return "sonuclanan";
  return view.screen === "isler" && view.cancelled ? "iptal-edilen" : view.screen;
}

function SessionExpired() {
  return (
    <div className="sc-shell sc-center">
      <main>
        <div className="sc-card sc-state">
          <div role="alert">
            <h1>{texts.expired}</h1>
            <p>{texts.expiredBody}</p>
          </div>
          <button type="button" className="sc-button sc-primary" onClick={dismissNotice}>
            {texts.toLogin}
          </button>
        </div>
      </main>
    </div>
  );
}

function SignOutFailed() {
  const [attempt, setAttempt] = useState(0);
  const busy = useRef(false);

  async function retry() {
    if (busy.current) return;
    busy.current = true;
    try {
      await retrySignOut();
    } finally {
      busy.current = false;
      setAttempt((n) => n + 1);
    }
  }

  return (
    <div className="sc-notice">
      {/* key: yeniden deneme de başarısızsa aynı metin yeniden duyurulur */}
      <p key={attempt} role="alert">
        {texts.signOutFailed}
      </p>
      <button type="button" className="sc-button" onClick={() => void retry()}>
        {common.retry}
      </button>
    </div>
  );
}
