import * as api from "../api/auth";
import type { Session } from "../api/auth";

/** Erişim belirteci yalnız bellekte durur (localStorage/sessionStorage yok): XSS ile çalınması zorlaşır. */
let current: Session | null = null;
let inflight: Promise<Session | null> | null = null;
const listeners = new Set<() => void>();

function emit(): void {
  listeners.forEach((l) => l());
}

export function getSession(): Session | null {
  return current;
}

export function setSession(s: Session | null): void {
  current = s;
  emit();
}

export function subscribe(l: () => void): () => void {
  listeners.add(l);
  return () => listeners.delete(l);
}

/**
 * Oturumu çerezle yeniler. Aynı anda birden çok çağrı tek istek paylaşır: yenileme belirteci tek
 * kullanımlık olduğundan ikinci eşzamanlı istek sunucuda "yeniden kullanım" sayılıp oturumu
 * iptal ederdi.
 */
export function refreshSession(): Promise<Session | null> {
  inflight ??= api
    .refresh()
    .then((s) => {
      setSession(s);
      return s;
    })
    .finally(() => {
      inflight = null;
    });
  return inflight;
}

export async function signOut(): Promise<void> {
  const token = current?.accessToken ?? null;
  setSession(null);
  await api.logout(token);
}
