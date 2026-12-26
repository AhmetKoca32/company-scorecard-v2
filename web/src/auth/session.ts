import * as api from "../api/auth";
import type { RefreshResult, Session } from "../api/auth";

/** Oturumdan ayrı, giriş ekranından önce ya da üstünde gösterilen durum. */
export type Notice = "expired" | "logout-failed" | null;

/** Erişim belirteci yalnız bellekte durur (localStorage/sessionStorage yok): XSS ile çalınması zorlaşır. */
let current: Session | null = null;
let notice: Notice = null;
/** Sunucuda kapatılamayan oturumun belirteci; yalnız "Tekrar dene" için, o da bellekte. */
let unclosed: string | null = null;
let inflight: Promise<RefreshResult> | null = null;
/** Her giriş, çıkış ve oturum bitişinde artar: önceki nesilden kalan bir yanıt yeni duruma dokunmaz. */
let generation = 0;
const listeners = new Set<() => void>();

function change(session: Session | null, next: Notice, token: string | null = null): void {
  generation++;
  inflight = null;
  current = session;
  notice = next;
  unclosed = token;
  listeners.forEach((l) => l());
}

export function getSession(): Session | null {
  return current;
}

export function getNotice(): Notice {
  return notice;
}

export function setSession(s: Session | null): void {
  change(s, null);
}

export function subscribe(l: () => void): () => void {
  listeners.add(l);
  return () => listeners.delete(l);
}

/**
 * Oturumu çerezle yeniler ve sonucu bildirir; reddedilse de oturumu kendisi silmez, buna çağıran
 * karar verir. Aynı anda birden çok çağrı tek istek paylaşır: yenileme belirteci tek kullanımlık
 * olduğundan ikinci eşzamanlı istek sunucuda "yeniden kullanım" sayılıp oturumu iptal ederdi.
 */
export function tryRefresh(requestId?: string): Promise<RefreshResult> {
  if (inflight) return inflight;
  const started = generation;
  const call = api.refresh(requestId).then((r): RefreshResult => {
    if (started !== generation) {
      // Bu arada çıkış ya da yeni giriş oldu: geç gelen yanıt oturumu geri getirmez.
      return current ? { kind: "ok", session: current } : { kind: "rejected" };
    }
    inflight = null;
    if (r.kind === "ok") {
      current = r.session;
      listeners.forEach((l) => l());
    }
    return r;
  });
  inflight = call;
  return call;
}

/** Açılıştaki geri yükleme: yenilenen oturum ya da null. */
export async function refreshSession(): Promise<Session | null> {
  const r = await tryRefresh();
  if (r.kind === "ok") return r.session;
  if (r.kind === "rejected" && current) setSession(null);
  return null;
}

/** Karne isteği oturumun bittiğini öğrendi: "Tekrar giriş yapın" ekranı açılır. */
export function expireSession(): void {
  change(null, "expired");
}

export function dismissNotice(): void {
  change(current, null);
}

/** Yerel oturum hemen silinir; sunucu kapatamadıysa giriş ekranında uyarı kalır. */
export async function signOut(): Promise<void> {
  const token = current?.accessToken ?? null;
  change(null, null);
  await close(token);
}

/** Tamamlanamayan çıkışı yineler. */
export async function retrySignOut(): Promise<void> {
  await close(unclosed);
}

async function close(token: string | null): Promise<void> {
  const started = generation;
  const closed = await api.logout(token);
  if (started !== generation) return;
  if (closed) change(null, null);
  else change(null, "logout-failed", token);
}
