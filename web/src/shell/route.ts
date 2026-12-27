import { useSyncExternalStore } from "react";

/** Ekranlar; adı hem adresteki # değeri hem de ekranın main öğesinin kimliğidir. */
export type Screen = "karne" | "teklif-hatti";

/** Menüyü ve açılan ekranı belirler; asıl yetki denetimi sunucudadır. Bilinmeyen rol görmez. */
export const seesQuotes = (role: string | undefined) => role === "owner" || role === "sales" || role === "finance";

/** Bilinmeyen adres ve yetkisi olmayan kullanıcı Karne'ye gelir. */
export const screenFor = (hash: string, role: string | undefined): Screen =>
  hash === "#teklif-hatti" && seesQuotes(role) ? "teklif-hatti" : "karne";

function subscribe(l: () => void): () => void {
  window.addEventListener("hashchange", l);
  return () => window.removeEventListener("hashchange", l);
}

export const useHash = () => useSyncExternalStore(subscribe, () => window.location.hash);

/** Basılan düğme ya da bağlantı ekrandan kalkınca klavye odağı sayfanın başına düşmesin. */
export const focusMain = (screen: Screen) => document.getElementById(screen)?.focus();
