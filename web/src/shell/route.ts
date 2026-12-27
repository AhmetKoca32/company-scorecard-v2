import { useSyncExternalStore } from "react";

/** Ekranlar; adı ekranın main öğesinin kimliğidir, adresteki # değeri de onunla başlar. */
export type Screen = "karne" | "teklif-hatti" | "teklif";

/** Adresin açtığı yer. quarter null: içinde bulunulan çeyrek. */
export type View =
  | { screen: "karne" }
  | { screen: "teklif-hatti"; closed: false }
  | { screen: "teklif-hatti"; closed: true; quarter: string | null }
  | { screen: "teklif"; id: string };

/** Menüyü ve açılan ekranı belirler; asıl yetki denetimi sunucudadır. Bilinmeyen rol görmez. */
export const seesQuotes = (role: string | undefined) => role === "owner" || role === "sales" || role === "finance";

export const openHref = "#teklif-hatti";
export const closedHref = (quarter: string | null = null) => (quarter ? `${openHref}/sonuclanan/${quarter}` : `${openHref}/sonuclanan`);
export const quoteHref = (id: string) => `#teklif/${id}`;

/** Bilinmeyen adres ve yetkisi olmayan kullanıcı Karne'ye gelir; bozuk dönem bu çeyreği açar. */
export function viewFor(hash: string, role: string | undefined): View {
  if (!seesQuotes(role)) return { screen: "karne" };
  if (hash === openHref) return { screen: "teklif-hatti", closed: false };
  const closed = /^#teklif-hatti\/sonuclanan(?:\/(.*))?$/.exec(hash);
  if (closed) return { screen: "teklif-hatti", closed: true, quarter: /^\d{4}-Q[1-4]$/.test(closed[1] ?? "") ? (closed[1] ?? null) : null };
  const id = /^#teklif\/(.+)$/.exec(hash)?.[1];
  return id ? { screen: "teklif", id } : { screen: "karne" };
}

export const screenFor = (hash: string, role: string | undefined): Screen => viewFor(hash, role).screen;

function subscribe(l: () => void): () => void {
  window.addEventListener("hashchange", l);
  return () => window.removeEventListener("hashchange", l);
}

export const useHash = () => useSyncExternalStore(subscribe, () => window.location.hash);

/** Basılan düğme ya da bağlantı ekrandan kalkınca klavye odağı sayfanın başına düşmesin. */
export const focusMain = (screen: Screen) => document.getElementById(screen)?.focus();
