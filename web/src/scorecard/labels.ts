/** Karne ekranının metinleri (spec 0004, "Metinler (birebir)"; başlıkların yazımı spec 0006, CB-3). */
export const texts = {
  menu: "Ana menü",
  scorecard: "Karne",
  signOut: "Çıkış",
  heading: "Çeyreğin durumu",
  subheading: "Henüz veri yok · tüm tutarlar KDV hariç",
  noValue: "—",
  chart: "Aylık hedef vs gerçekleşme — son 6 ay",
  chartEmpty: "Henüz hedef ya da tahsilat yok",
  chartHint: "Hedefler ve tahsilatlar girildikçe grafik burada görünecek.",
  overdue: "Geciken tahsilatlar",
  overdueEmpty: "Geciken tahsilat yok.",
  expensesEmpty: "Bu ay gider girilmemiş.",
  loading: "Karne yükleniyor…",
  error: "Karne yüklenemedi",
  errorBody: "Bir sorun oluştu. Lütfen tekrar deneyin. Sorun sürerse destek koduyla bize ulaşın.",
  supportCode: "Destek kodu:",
  retry: "Tekrar dene",
  expired: "Tekrar giriş yapın",
  expiredBody: "Oturumunuzun süresi doldu. Güvenliğiniz için tekrar giriş yapmanız gerekiyor.",
  toLogin: "Giriş ekranına git",
  signOutFailed: "Çıkış tamamlanamadı. Bağlantınızı kontrol edip yeniden deneyin.",
} as const;

export const title = (year: number, quarter: number) => `Karne — ${year} Q${quarter}`;

/** Dört kahraman sayı: başlık ve veri yokken alt yazı. */
export const heroes = (quarter: number) =>
  [
    { label: `Q${quarter} hedef → gerçekleşen`, empty: "Hedef girilmedi" },
    { label: "Açık teklif hattı", empty: "Açık teklif yok" },
    { label: "Bu ay gelir − gider", empty: "Gelir ya da gider kaydı yok" },
    { label: "Geciken tahsilat", empty: "Geciken tahsilat yok" },
  ] as const;

const months = ["Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"];

/** month: sunucunun verdiği YYYY-MM. */
export const expenses = (month: string) => `Gider dağılımı — ${months[Number(month.slice(5)) - 1] ?? month}`;

const roles: Readonly<Record<string, string>> = {
  owner: "Sahip",
  sales: "Satış",
  finance: "Finans",
  viewer: "Görüntüleyici",
};

export const roleLabel = (role: string) => roles[role] ?? role;
