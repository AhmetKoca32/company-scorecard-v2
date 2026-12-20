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

/** Yenileme çerezi HttpOnly olduğundan gövde boş gider; başarısızlıkta null döner. */
export async function refresh(): Promise<Session | null> {
  try {
    const res = await fetch("/api/v1/auth/refresh", {
      method: "POST",
      headers: json,
      credentials: "same-origin",
      body: "{}",
    });
    if (res.status !== 200) return null;
    return toSession((await res.json()) as SessionBody);
  } catch {
    return null;
  }
}

export async function logout(accessToken: string | null): Promise<void> {
  try {
    await fetch("/api/v1/auth/logout", {
      method: "POST",
      headers: accessToken ? { ...json, Authorization: `Bearer ${accessToken}` } : json,
      credentials: "same-origin",
      body: "{}",
    });
  } catch {
    // Ağ hatasında yerel oturum yine de silinir.
  }
}
