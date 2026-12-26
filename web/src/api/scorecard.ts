import { getSession, tryRefresh } from "../auth/session";
import { REQUEST_TIMEOUT_MS, withTimeout } from "./auth";

/** Sunucunun karne yanıtı. Bu dilimde rakam yoktur: null "veri yok" demektir, 0 değil. */
export interface Scorecard {
  user: { name: string; role: string };
  organization: { name: string };
  /** month: kurumun takviminde YYYY-MM; tarayıcının saati kullanılmaz. */
  period: { year: number; quarter: number; month: string };
}

export type ScorecardResult =
  | { kind: "ok"; scorecard: Scorecard }
  | { kind: "expired" }
  | { kind: "error"; requestId: string };

/** Sunucunun kabul ettiği biçimde istek kimliği; hata ekranındaki destek kodu budur. */
export function newRequestId(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(4));
  return `req-${Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("")}`;
}

function isScorecard(v: unknown): v is Scorecard {
  const s = v as Partial<Scorecard> | null;
  return (
    typeof s?.user?.name === "string" &&
    typeof s.user.role === "string" &&
    typeof s.organization?.name === "string" &&
    typeof s.period?.year === "number" &&
    typeof s.period.quarter === "number" &&
    /^\d{4}-(0[1-9]|1[0-2])$/.test(s.period.month)
  );
}

/**
 * Karneyi ister. 401'de oturum bir kez yenilenir ve istek bir kez yinelenir. 10 saniye bütün zinciri
 * kapsar; süre dolunca karne isteği iptal edilir ama yenileme edilmez, yalnız beklenmez: yarıda
 * kesilen bir yenileme yeni çerezi kaybettirir ve sonraki yenileme oturumu iptal ettirebilirdi.
 */
export async function loadScorecard(): Promise<ScorecardResult> {
  let requestId = newRequestId();
  const get = (signal: AbortSignal) => {
    const token = getSession()?.accessToken;
    return fetch("/api/v1/scorecard", {
      headers: { "X-Request-Id": requestId, ...(token ? { Authorization: `Bearer ${token}` } : {}) },
      credentials: "same-origin",
      signal,
    });
  };
  try {
    return await withTimeout(REQUEST_TIMEOUT_MS, async (signal): Promise<ScorecardResult> => {
      let res = await get(signal);
      if (res.status === 401) {
        const refreshed = await tryRefresh(requestId);
        if (refreshed.kind === "rejected") return { kind: "expired" };
        if (refreshed.kind === "unreachable" || signal.aborted) return { kind: "error", requestId };
        requestId = newRequestId();
        res = await get(signal);
        if (res.status === 401) return { kind: "expired" };
      }
      if (res.status !== 200) return { kind: "error", requestId };
      const body: unknown = await res.json();
      return isScorecard(body) ? { kind: "ok", scorecard: body } : { kind: "error", requestId };
    });
  } catch {
    return { kind: "error", requestId };
  }
}
