import type { CustomerInput, ExpiryGroup, Field, QuoteInput } from "../api/quotes";

/** Teklif Hattı ve formun metinleri (spec 0005, "Metinler (birebir)"). */
export const texts = {
  total: "Açık teklif toplamı",
  ownTotal: "Açık tekliflerimin toplamı",
  vat: "Tüm tutarlar KDV hariç",
  chart: "Kalan süreye göre tutar",
  open: "+ Yeni Teklif",
  empty: "Henüz teklif yok",
  emptyHint: "İlk teklifinizi açın; tutarı karnedeki “Açık teklif hattı”na yansır.",
  emptyHintReader: "Teklif açıldığında burada görünür.",
  loading: "Teklifler yükleniyor…",
  error: "Teklifler yüklenemedi",
  saveError: "Teklif kaydedilemedi",
  customerSaveError: "Müşteri kaydedilemedi",
  form: "Yeni teklif",
  customer: "Müşteri",
  addCustomer: "+ Yeni müşteri",
  title: "Başlık",
  amount: "Tutar (₺, KDV hariç)",
  amountHint: "Kuruşsuz girin",
  validUntil: "Son geçerlilik tarihi",
  validUntilHint: "Bugünden 30 gün sonrası hazır gelir",
  save: "Teklifi kaydet",
  cancel: "Vazgeç",
  customersLoading: "Müşteriler yükleniyor…",
  customersError: "Müşteriler yüklenemedi",
  newCustomer: "Yeni müşteri",
  customerTitle: "Unvan",
  contact: "İlgili kişi",
  phone: "Telefon",
  email: "E-posta",
  tags: "Etiketler",
  optional: "(isteğe bağlı)",
  tagsHint: "Virgülle ayırın: lojistik, İzmir",
  saveCustomer: "Müşteriyi kaydet",
} as const;

export const columns = ["Teklif", "Müşteri", "Tutar", "Durum", "Geçerlilik", "Yaş"] as const;
export const statuses = { draft: "Taslak" } as const;
export const groups: Readonly<Record<ExpiryGroup, string>> = {
  expired: "Süresi doldu",
  within_7: "7 gün içinde",
  from_8_to_14: "8–14 gün",
  from_15: "15 gün ve üstü",
};

export const openCount = (n: number) => `${n} açık teklif · tüm tutarlar KDV hariç`;
export const quoteCount = (n: number) => `${n} teklif`;
/** Tutardan sonraki bölüm; tutar vurgulu yazılır. */
export const endingSoon = (n: number) => ` tutarında ${n} teklifin süresi 7 gün içinde bitiyor.`;
export const validity = (daysLeft: number) => (daysLeft < 0 ? "Süresi doldu" : daysLeft === 0 ? "Bugün bitiyor" : `${daysLeft} gün kaldı`);
export const age = (days: number) => (days <= 0 ? "Bugün" : `${days} g`);
/** YYYY-MM-DD → GG.AA.YYYY; saat dilimi karışmasın diye Date kullanılmaz. */
export const day = (iso: string) => iso.split("-").reverse().join(".");

export const saved = (number: string) => `${number} kaydedildi.`;
export const quoteDiffers = (number: string) => `Bu teklif ilk denemede kaydedilmiş: ${number}. Son değişiklikleriniz kaydedilmedi.`;
export const customerDiffers = (title: string) => `Bu müşteri ilk denemede kaydedilmiş: ${title}. Son değişiklikleriniz kaydedilmedi.`;
export const titleTaken = (title: string) => `Bu unvanla bir müşteri var: ${title}`;
export const pickExisting = (title: string) => `Var olan “${title}”i seç`;

/** Metin alanlarının en çok karakter sayısı; sunucu aynısını denetler. */
export const limits = { quoteTitle: 200, title: 200, contact_name: 200, phone: 50, email: 254, tags: 10, tag: 30 } as const;
const tooLong = (n: number) => `En çok ${n} karakter olabilir.`;

/** Alan uyarıları: kod sunucunun kodudur, web kendi denetiminde de aynı kodları kullanır. */
export const quoteError: Readonly<Record<Field<QuoteInput>, (code: string) => string>> = {
  customer_id: () => "Müşteri seçin.",
  title: (code) => (code === "too_long" ? tooLong(limits.quoteTitle) : "Başlık girin."),
  amount_kurus: () => "Tutar 1 ile 999.999.999 arasında olmalı.",
  valid_until: (code) => (code === "too_far" ? "Tarih en çok iki yıl sonrası olabilir." : "Tarih bugün ya da sonrası olmalı."),
};

export const customerError: Readonly<Record<Field<CustomerInput>, (code: string) => string>> = {
  title: (code) => (code === "too_long" ? tooLong(limits.title) : "Unvan girin."),
  contact_name: () => tooLong(limits.contact_name),
  phone: () => tooLong(limits.phone),
  email: (code) => (code === "too_long" ? tooLong(limits.email) : "Geçerli bir e-posta girin."),
  tags: () => `En çok ${limits.tags} etiket girilebilir; her biri en çok ${limits.tag} karakter.`,
};
