/**
 * Ortak maketteki ("Şirket Karnesi: Ekranlar", sürüm 1798323480-2af5) renkler; bütün ekranlar bunları kullanır.
 * CSS değişkenleri olarak uygulanır; kontrast testi aynı değerleri sınar.
 */
export const colors = {
  page: "#f3f7f5",
  card: "#ffffff",
  cardBorder: "#dfe8e5",
  text: "#0c2b2a",
  textMuted: "#48605d",
  // Koyu zeminler: yan menü ve üst bant
  side: "#0c2b2a",
  sideLine: "#1f4a47",
  sideText: "#c4dbd4",
  navActive: "#1b4a46",
  band: "#123a38",
  bandLine: "#2f5f5a",
  bandText: "#b9d6cd",
  onDark: "#ffffff",
  mint: "#8fe0c0",
  // Süs çubukları
  barFaint: "#245a54",
  barSoft: "#2f6d63",
  bar: "#4f9c86",
  ghost: "#e4f2ec",
  emptyLow: "#cfe3db",
  emptyMid: "#a9d3c3",
  emptyHigh: "#6fb59f",
  // Kalan süre: grafikte (koyu bant) ve listede (beyaz kart)
  chartLate: "#f2887a",
  chartNear: "#f0bd5a",
  bandStrong: "#e6f2ee",
  late: "#b3261e",
  near: "#875300",
  /** Teklif formundaki "Yeni müşteri" bölümü */
  panel: "#e4f2ec",
  accent: "#146552",
  onAccent: "#ffffff",
  fieldBorder: "#7b948e",
  fieldBorderError: "#b3261e",
  fieldDisabled: "#f3f7f5",
  errorBg: "#fdf0ee",
  errorBorder: "#eba79f",
  errorText: "#8f1d16",
  noticeBg: "#fdf4e0",
  noticeBorder: "#e3bd6e",
  noticeText: "#6b4300",
  okBg: "#e4f2ec",
  okBorder: "#8cc4ae",
  okText: "#0f4c3e",
  // "Gönderildi" etiketi; öteki durumlar yukarıdaki renkleri kullanır
  sentBg: "#e2edf7",
  sentText: "#1d4a73",
  disabledBg: "#cbd8d4",
  onDisabled: "#334b48",
} as const;

export type ColorName = keyof typeof colors;

/** Ekranlarda kullanılan bütün metin / zemin çiftleri: hepsi en az 4.5:1 olmalı (WCAG AA). */
export const textPairs: ReadonlyArray<readonly [ColorName, ColorName]> = [
  ["text", "page"],
  ["text", "card"],
  ["textMuted", "card"], // yer tutucu metin dahil
  ["text", "fieldDisabled"],
  ["textMuted", "fieldDisabled"],
  ["accent", "card"],
  ["onAccent", "accent"],
  ["onDisabled", "disabledBg"],
  ["errorText", "errorBg"],
  ["noticeText", "noticeBg"],
  ["onDark", "side"],
  ["sideText", "side"],
  ["mint", "side"],
  ["onDark", "navActive"],
  ["onDark", "band"],
  ["bandText", "band"],
  ["bandStrong", "band"],
  ["mint", "band"],
  ["chartNear", "band"],
  ["late", "card"],
  ["near", "card"],
  ["text", "panel"],
  ["textMuted", "panel"],
  ["late", "panel"],
  ["okText", "okBg"],
  ["sentText", "sentBg"],
];

export function applyTheme(root: HTMLElement): void {
  for (const [name, value] of Object.entries(colors)) {
    root.style.setProperty(`--c-${name.replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`)}`, value);
  }
}
