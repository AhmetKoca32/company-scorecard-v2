/** Tutarlar kuruştur ve hep tam liradır. Bütün hesap tam sayıyladır: (1.855).toFixed(2) "1.85" verir. */

/** Bir teklifin en yüksek tutarı (TL). */
export const maxAmount = 999_999_999;

const divide = (a: number, b: number) => (a - (a % b)) / b;
/** Yarımlar yukarı. */
const round = (a: number, b: number) => divide(a + b / 2, b);
const group = (n: number) => String(n).replace(/\B(?=(\d{3})+$)/g, ".");
const lira = (kurus: number) => divide(kurus, 100);

/** Tam yazım: ₺395.000 */
export const fullAmount = (kurus: number) => `₺${group(lira(kurus))}`;

/** Kısa yazım: ₺750, ₺395K, ₺1,86M, ₺1.250,00M */
export function shortAmount(kurus: number): string {
  const tl = lira(kurus);
  if (tl < 1_000) return `₺${tl}`;
  const thousands = round(tl, 1_000);
  if (thousands < 1_000) return `₺${thousands}K`;
  const hundredths = round(tl, 10_000);
  return `₺${group(divide(hundredths, 100))},${String(hundredths % 100).padStart(2, "0")}M`;
}

/** Kullanıcının yazdığı tutarı kuruşa çevirir: "395000" ya da "395.000". Kuruşlu, bozuk ya da sınır dışıysa null. */
export function parseAmount(text: string): number | null {
  const t = text.trim();
  if (!/^\d+$/.test(t) && !/^[1-9]\d{0,2}(\.\d{3})+$/.test(t)) return null;
  const tl = Number(t.replaceAll(".", ""));
  return tl >= 1 && tl <= maxAmount ? tl * 100 : null;
}
