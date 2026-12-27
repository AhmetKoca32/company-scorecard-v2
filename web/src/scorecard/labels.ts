import type { Total } from "../api/scorecard";

/** Karne ekranının metinleri (spec 0004, "Metinler (birebir)"; başlıkların yazımı spec 0006, CB-3). */
export const texts = {
  heading: "Çeyreğin durumu",
  subheading: "Henüz veri yok · tüm tutarlar KDV hariç",
  /** Açık teklif varken. */
  subheadingFilled: "Tüm tutarlar KDV hariç",
  noValue: "—",
  chart: "Aylık hedef vs gerçekleşme — son 6 ay",
  chartEmpty: "Henüz hedef ya da tahsilat yok",
  chartHint: "Hedefler ve tahsilatlar girildikçe grafik burada görünecek.",
  overdue: "Geciken tahsilatlar",
  overdueEmpty: "Geciken tahsilat yok.",
  expensesEmpty: "Bu ay gider girilmemiş.",
  loading: "Karne yükleniyor…",
  error: "Karne yüklenemedi",
  expired: "Tekrar giriş yapın",
  expiredBody: "Oturumunuzun süresi doldu. Güvenliğiniz için tekrar giriş yapmanız gerekiyor.",
  toLogin: "Giriş ekranına git",
  signOutFailed: "Çıkış tamamlanamadı. Bağlantınızı kontrol edip yeniden deneyin.",
} as const;

export const title = (year: number, quarter: number) => `Karne — ${year} Q${quarter}`;

/** Dört kahraman sayı: başlık, veri yokken alt yazı; varsa değeri ve onun alt yazısı. */
export const heroes = (quarter: number, open: Total | null) =>
  [
    { label: `Q${quarter} hedef → gerçekleşen`, empty: "Hedef girilmedi", value: null },
    { label: "Açık teklif hattı", empty: "Açık teklif yok", value: open && { kurus: open.total_kurus, sub: `${open.count} açık teklif` } },
    { label: "Bu ay gelir − gider", empty: "Gelir ya da gider kaydı yok", value: null },
    { label: "Geciken tahsilat", empty: "Geciken tahsilat yok", value: null },
  ] as const;

const months = ["Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"];

/** month: sunucunun verdiği YYYY-MM. */
export const expenses = (month: string) => `Gider dağılımı — ${months[Number(month.slice(5)) - 1] ?? month}`;
