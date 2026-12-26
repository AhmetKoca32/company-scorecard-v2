/** Karne ekranının metinleri (spec 0004, "Metinler (birebir)"). */
export const texts = {
  menu: "Ana menü",
  scorecard: "Karne",
  signOut: "Çıkış",
  heading: "Çeyreğin durumu",
  subheading: "Henüz veri yok · tüm tutarlar KDV hariç",
  noValue: "—",
  chart: "AYLIK HEDEF VS GERÇEKLEŞME — SON 6 AY",
  chartEmpty: "Henüz hedef ya da tahsilat yok",
  chartHint: "Hedefler ve tahsilatlar girildikçe grafik burada görünecek.",
  overdue: "GECİKEN TAHSİLATLAR",
  overdueEmpty: "Geciken tahsilat yok.",
  expensesEmpty: "Bu ay gider girilmemiş.",
  loading: "Karne yükleniyor…",
  error: "Karne yüklenemedi",
  errorBody: "Bir sorun oluştu. Lütfen tekrar deneyin. Sorun sürerse destek koduyla bize ulaşın.",
  retry: "Tekrar dene",
  expired: "Tekrar giriş yapın",
  expiredBody: "Oturumunuzun süresi doldu. Güvenliğiniz için tekrar giriş yapmanız gerekiyor.",
  toLogin: "Giriş ekranına git",
  signOutFailed: "Çıkış tamamlanamadı. Bağlantınızı kontrol edip yeniden deneyin.",
} as const;

export const title = (year: number, quarter: number) => `Karne — ${year} Q${quarter}`;
export const supportCode = (id: string) => `Destek kodu: ${id}`;

/** Dört kahraman sayı: başlık ve veri yokken alt yazı. */
export const heroes = (quarter: number) =>
  [
    { label: `Q${quarter} HEDEF → GERÇEKLEŞEN`, empty: "Hedef girilmedi" },
    { label: "AÇIK TEKLİF HATTI", empty: "Açık teklif yok" },
    { label: "BU AY GELİR − GİDER", empty: "Gelir ya da gider kaydı yok" },
    { label: "GECİKEN TAHSİLAT", empty: "Geciken tahsilat yok" },
  ] as const;

// Elle yazılı: toUpperCase() Türkçe i/ı ayrımını ortama göre bozabilir.
const months = ["OCAK", "ŞUBAT", "MART", "NİSAN", "MAYIS", "HAZİRAN", "TEMMUZ", "AĞUSTOS", "EYLÜL", "EKİM", "KASIM", "ARALIK"];

/** month: sunucunun verdiği YYYY-MM. */
export const expenses = (month: string) => `GİDER DAĞILIMI — ${months[Number(month.slice(5)) - 1] ?? month}`;

const roles: Readonly<Record<string, string>> = {
  owner: "Sahip",
  sales: "Satış",
  finance: "Finans",
  viewer: "Görüntüleyici",
};

/** Rozet: ilk ve son adın baş harfleri. */
export function initials(name: string): string {
  const words = name.trim().split(/\s+/);
  const picked = words.length > 1 ? [words[0], words.at(-1)] : words;
  return picked.map((w) => Array.from(w ?? "")[0] ?? "").join("").toLocaleUpperCase("tr");
}

export const roleLabel = (role: string) => roles[role] ?? role;
