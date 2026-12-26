/** Tasarımdaki (mockup 1797760678-5d44) renkler. CSS değişkenleri olarak uygulanır; kontrast testi aynı değerleri sınar. */
export const colors = {
  page: "#f1f5f9",
  card: "#ffffff",
  cardBorder: "#e2e8f0",
  text: "#0f172a",
  textMuted: "#475569",
  brand: "#0f1a2e",
  brandAccent: "#60a5fa",
  brandLabel: "#93c5fd",
  brandText: "#cbd5e1",
  brandMuted: "#94a3b8",
  navActive: "#2563eb",
  accent: "#1d4ed8",
  onAccent: "#ffffff",
  fieldBorder: "#94a3b8",
  fieldBorderError: "#dc2626",
  fieldDisabled: "#f1f5f9",
  errorBg: "#fef2f2",
  errorBorder: "#fca5a5",
  errorText: "#991b1b",
  noticeBg: "#fffbeb",
  noticeBorder: "#fcd34d",
  noticeText: "#92400e",
  disabledBg: "#cbd5e1",
  onDisabled: "#334155",
} as const;

export type ColorName = keyof typeof colors;

/** Metin / zemin çiftleri: hepsi en az 4.5:1 olmalı (WCAG AA, spec 0002 ve 0004 erişilebilirlik). */
export const textPairs: ReadonlyArray<readonly [ColorName, ColorName]> = [
  ["text", "card"],
  ["text", "page"],
  ["textMuted", "page"],
  ["textMuted", "card"],
  ["brand", "page"],
  ["accent", "page"],
  ["onAccent", "accent"],
  ["errorText", "errorBg"],
  ["noticeText", "noticeBg"],
  ["onDisabled", "disabledBg"],
  ["text", "fieldDisabled"],
  // Karne (spec 0004): yan menü, koyu kart ve ikincil düğme
  ["onAccent", "brand"],
  ["brandAccent", "brand"],
  ["brandLabel", "brand"],
  ["brandText", "brand"],
  ["brandMuted", "brand"],
  ["onAccent", "navActive"],
  ["accent", "card"],
];

export function applyTheme(root: HTMLElement): void {
  for (const [name, value] of Object.entries(colors)) {
    root.style.setProperty(`--c-${name.replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`)}`, value);
  }
}
