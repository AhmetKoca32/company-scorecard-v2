import { getSession, tryRefresh } from "../auth/session";
import { REQUEST_TIMEOUT_MS, withTimeout } from "./auth";

/** Her istekte ortak iki kötü son. requestId, ekrandaki destek kodudur. */
export type Failure = { kind: "expired" } | { kind: "error"; requestId: string };

function hex(bytes: number): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(bytes)), (b) => b.toString(16).padStart(2, "0")).join("");
}

/** Sunucunun kabul ettiği biçimde istek kimliği; hata ekranındaki destek kodu budur. */
export function newRequestId(): string {
  return `req-${hex(4)}`;
}

/** Tekrar anahtarı (UUID v4). crypto.randomUUID yalnız https'te vardır; bu her yerde çalışır. */
export function newRetryKey(): string {
  const variant = "89ab"[parseInt(hex(1), 16) % 4] ?? "8";
  return `${hex(4)}-${hex(2)}-4${hex(2).slice(1)}-${variant}${hex(2).slice(1)}-${hex(6)}`;
}

/** Yazan istek: gövde ve aynı kaydın yinelendiğini sunucuya söyleyen anahtar. */
export interface Write {
  body: unknown;
  key: string;
}

/**
 * Oturumla istek gönderir; read yanıtı yorumlar, tanımadığında null döner (hata sayılır). 401'de oturum
 * bir kez yenilenir ve istek bir kez yinelenir. 10 saniye bütün zinciri kapsar; süre dolunca istek
 * iptal edilir ama yenileme edilmez, yalnız beklenmez: yarıda kesilen bir yenileme yeni çerezi
 * kaybettirir ve sonraki yenileme oturumu iptal ettirebilirdi.
 */
export async function request<T>(path: string, read: (res: Response) => Promise<T | null>, write?: Write): Promise<T | Failure> {
  let requestId = newRequestId();
  const send = (signal: AbortSignal) => {
    const token = getSession()?.accessToken;
    return fetch(path, {
      headers: {
        "X-Request-Id": requestId,
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        ...(write ? { "Content-Type": "application/json", "Idempotency-Key": write.key } : {}),
      },
      credentials: "same-origin",
      signal,
      ...(write ? { method: "POST", body: JSON.stringify(write.body) } : {}),
    });
  };
  try {
    return await withTimeout(REQUEST_TIMEOUT_MS, async (signal): Promise<T | Failure> => {
      let res = await send(signal);
      if (res.status === 401) {
        const refreshed = await tryRefresh(requestId);
        if (refreshed.kind === "rejected") return { kind: "expired" };
        if (refreshed.kind === "unreachable" || signal.aborted) return { kind: "error", requestId };
        requestId = newRequestId();
        res = await send(signal);
        if (res.status === 401) return { kind: "expired" };
      }
      return (await read(res)) ?? { kind: "error", requestId };
    });
  } catch {
    return { kind: "error", requestId };
  }
}
