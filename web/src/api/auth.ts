export interface Session {
  accessToken: string;
  expiresAt: string;
  user: { id: string; role: string; organization: { id: string; name?: string } };
}

export type LoginResult =
  | { kind: "ok"; session: Session }
  | { kind: "invalid" }
  | { kind: "locked"; retryAfterSeconds: number }
  | { kind: "limited"; retryAfterSeconds: number }
  | { kind: "error" };

interface SessionBody {
  access_token: string;
  expires_at: string;
  user: Session["user"];
}

function toSession(b: SessionBody): Session {
  return { accessToken: b.access_token, expiresAt: b.expires_at, user: b.user };
}

function retryAfter(res: Response, fallback: number): number {
  const n = Number(res.headers.get("Retry-After"));
  return Number.isFinite(n) && n > 0 ? n : fallback;
}

const json = { "Content-Type": "application/json" };

export async function login(email: string, password: string): Promise<LoginResult> {
  let res: Response;
  try {
    res = await fetch("/api/v1/auth/login", {
      method: "POST",
      headers: json,
      credentials: "same-origin",
      body: JSON.stringify({ email, password }),
    });
  } catch {
    return { kind: "error" };
  }
  switch (res.status) {
    case 200:
      try {
        return { kind: "ok", session: toSession((await res.json()) as SessionBody) };
      } catch {
        return { kind: "error" };
      }
    case 400:
    case 401:
      return { kind: "invalid" };
    case 423:
      return { kind: "locked", retryAfterSeconds: retryAfter(res, 900) };
    case 429:
      return { kind: "limited", retryAfterSeconds: retryAfter(res, 60) };
    default:
      return { kind: "error" };
  }
}

/** Kullanıcının bir yanıt için en çok beklediği süre (spec 0004). */
export const REQUEST_TIMEOUT_MS = 10_000;

/** run'ı süreyle sınırlar: süre dolunca signal iptal edilir ve dönen söz reddedilir. */
export async function withTimeout<T>(ms: number, run: (signal: AbortSignal) => Promise<T>): Promise<T> {
  const controller = new AbortController();
  let timer: ReturnType<typeof setTimeout> | undefined;
  const expiry = new Promise<never>((_, reject) => {
    timer = setTimeout(() => {
      controller.abort();
      reject(new Error("timeout"));
    }, ms);
  });
  try {
    return await Promise.race([run(controller.signal), expiry]);
  } finally {
    clearTimeout(timer);
  }
}

export type RefreshResult =
  | { kind: "ok"; session: Session }
  /** Sunucu oturumu tanımıyor (401): yeniden giriş gerekir. */
  | { kind: "rejected" }
  /** Yanıt yok ya da sunucu hatası: oturum hâlâ geçerli olabilir. */
  | { kind: "unreachable" };

/**
 * Yenileme çerezi HttpOnly olduğundan gövde boş gider. requestId, yenilemeyi tetikleyen isteğin
 * kimliğidir: ekrandaki destek kodu günlükte yenilemenin hatasını da bulur.
 */
export async function refresh(requestId?: string): Promise<RefreshResult> {
  try {
    const res = await fetch("/api/v1/auth/refresh", {
      method: "POST",
      headers: requestId ? { ...json, "X-Request-Id": requestId } : json,
      credentials: "same-origin",
      body: "{}",
    });
    if (res.status === 401) return { kind: "rejected" };
    if (res.status !== 200) return { kind: "unreachable" };
    return { kind: "ok", session: toSession((await res.json()) as SessionBody) };
  } catch {
    return { kind: "unreachable" };
  }
}

/** Sunucu oturumu kapattıysa true; hata, ağ kesintisi ve 10 sn yanıtsızlıkta false. */
export async function logout(accessToken: string | null): Promise<boolean> {
  try {
    const res = await withTimeout(REQUEST_TIMEOUT_MS, (signal) =>
      fetch("/api/v1/auth/logout", {
        method: "POST",
        headers: accessToken ? { ...json, Authorization: `Bearer ${accessToken}` } : json,
        credentials: "same-origin",
        body: "{}",
        signal,
      }),
    );
    return res.status === 204;
  } catch {
    return false;
  }
}
