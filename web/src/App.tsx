import { useEffect, useSyncExternalStore } from "react";
import { useState } from "react";
import LoginPage from "./LoginPage";
import { getSession, refreshSession, setSession, signOut, subscribe } from "./auth/session";

/**
 * Uygulama kabuğu. Açılışta yenileme çerezi ile oturum geri yüklenmeye çalışılır; o sürece
 * kabuk başlığı görünür. Karne ekranı spec 0004 ile gelir; şimdilik yer tutucu.
 */
export default function App() {
  const session = useSyncExternalStore(subscribe, getSession);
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

  if (restoring && !session) {
    return (
      <main>
        <h1>Şirket Karnesi</h1>
      </main>
    );
  }
  if (!session) return <LoginPage onSuccess={setSession} />;
  return (
    <main>
      <h1>Karne</h1>
      <p>
        {session.user.organization.name ?? "Kurum"} · {session.user.role}
      </p>
      <button type="button" onClick={() => void signOut()}>
        Çıkış yap
      </button>
    </main>
  );
}
