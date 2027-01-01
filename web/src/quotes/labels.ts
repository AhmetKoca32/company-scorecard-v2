import type { CustomerInput, ExpiryGroup, Field, QuoteInput } from "../api/quotes";
import type { CloseInput, Done, LossReason, Outcome, RevisionInput, Status } from "../api/quoteLifecycle";

/** Teklif Hattı, ayrıntı ve formların metinleri (spec 0005, 0007 ve 0010, "Metinler (birebir)"). */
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
  views: "Görünüm",
  openView: "Açık",
  closedView: "Sonuçlanan",
  noneOpen: "Açık teklif yok",
  noneOpenHint: "Kapanan teklifler “Sonuçlanan” görünümündedir.",
  period: "Dönem",
  winRate: "Kazanma oranı",
  ownWinRate: "Kazanma oranım",
  rateNote: "Oran kazanılan ve kaybedilen tekliflerden hesaplanır · tüm tutarlar KDV hariç",
  noneClosed: "Bu dönemde sonuçlanan teklif yok",
  noneClosedHint: "Başka bir dönem seçebilirsiniz.",
  back: "‹ Teklif Hattı",
  quote: "Teklif",
  quoteLoading: "Teklif yükleniyor…",
  quoteError: "Teklif yüklenemedi",
  missing: "Teklif bulunamadı",
  missingHint: "Bu teklif yok ya da görme yetkiniz yok.",
  toList: "Teklif Hattı’na dön",
  history: "Revizyon geçmişi",
  current: "Geçerli",
  firstRevision: "İlk sürüm",
  info: "Bilgiler",
  responsible: "Sorumlu",
  openedOn: "Açılış",
  status: "Durum",
  outcome: "Sonuç",
  lossReason: "Kayıp nedeni",
  closingNote: "Sonuç notu",
  closedBy: "Sonuçlandıran",
  send: "Gönderildi olarak işaretle",
  revise: "Revizyon ekle",
  close: "Sonuçlandır",
  revisionNote: "Revizyon notu",
  saveRevision: "Revizyonu kaydet",
  closeForm: "Teklifi sonuçlandır",
  pickReason: "Neden seçin",
  proceed: "Devam et",
  goBack: "Geri",
  confirm: "Onaylayın",
  irreversible: "Bu işlem geri alınamaz. Teklif açık toplamdan ve karnedeki “Açık teklif hattı”ndan düşer.",
  winEffect: "Teklif açık toplamdan ve karnedeki “Açık teklif hattı”ndan düşer. Yanlış kapatılan teklifi yalnız şirket sahibi, gerekçe yazarak geri alabilir.",
  confirmClose: "Evet, sonuçlandır",
  job: "İş",
  noJob: "Henüz açılmadı",
  openJob: "İş aç",
  undoWin: "Kazanıldı’yı geri al",
  undone: "Kazanıldı geri alındı",
  undoReason: "Geri alma gerekçesi",
  changeError: "İşlem kaydedilemedi",
  changed: "Bu teklif siz bakarken değişti; son işleminiz kaydedilmedi. Güncel hali aşağıda.",
} as const;

export const columns = ["Teklif", "Müşteri", "Tutar", "Durum", "Geçerlilik", "Yaş"] as const;
export const closedColumns = ["Teklif", "Müşteri", "Tutar", "Sonuç", "Sonuç tarihi"] as const;
export const revisionColumns = ["Sürüm", "Tutar", "Geçerlilik", "Not", "Ekleyen"] as const;
export const statuses: Readonly<Record<Status, string>> = {
  draft: "Taslak",
  sent: "Gönderildi",
  revising: "Revizyonda",
  won: "Kazanıldı",
  lost: "Kaybedildi",
  abandoned: "Vazgeçildi",
};
export const reasons: Readonly<Record<LossReason, string>> = { price: "Fiyat", competitor: "Rakip", timing: "Zamanlama", other: "Diğer" };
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

/** "2026-Q4" → "2026 Q4"; içinde bulunulan çeyrek ayrıca söylenir. */
export const quarterName = (quarter: string, present: boolean) => `${quarter.replace("-", " ")}${present ? " (bu çeyrek)" : ""}`;
export const percent = (rate: number | undefined) => (rate === undefined ? "—" : `%${rate}`);
export const byAmount = (rate: number | undefined) => `tutar bazında ${percent(rate)}`;

export const newRevision = (rev: number) => `Yeni revizyon: R${rev}`;
/** rev: geçmişte kalacak sürüm. */
export const revisionKeeps = (rev: number, draft: boolean) => `${draft ? "" : "Kaydedince teklif “Revizyonda” olur. "}R${rev} silinmez, geçmişte kalır.`;
/** Taslak ve revizyondaki teklifte seçilemeyen sonuçların nedeni. */
export const notSentYet = (rev: number, draft: boolean) =>
  draft
    ? "Teklif henüz gönderilmedi. Kazanıldı ya da Kaybedildi seçmek için önce “Gönderildi olarak işaretle”yi kullanın."
    : `R${rev} henüz gönderilmedi. Kazanıldı seçmek için önce “Gönderildi olarak işaretle”yi kullanın.`;
export const willClose = (number: string, outcome: Outcome) => `${number} “${statuses[outcome]}” olarak kapanacak.`;
export function changeDone(number: string, done: Done): string {
  if (done.operation === "send") return `${number} gönderildi olarak işaretlendi.`;
  if (done.operation === "revise") return `R${done.rev} eklendi.`;
  return `${number} “${statuses[done.operation]}” olarak kapandı.`;
}

/** Metin alanlarının en çok karakter sayısı; sunucu aynısını denetler. */
export const limits = { quoteTitle: 200, title: 200, contact_name: 200, phone: 50, email: 254, tags: 10, tag: 30, note: 500 } as const;
const tooLong = (n: number) => `En çok ${n} karakter olabilir.`;

/** Alan uyarıları: kod sunucunun kodudur, web kendi denetiminde de aynı kodları kullanır. */
export const quoteError: Readonly<Record<Field<QuoteInput>, (code: string) => string>> = {
  customer_id: () => "Müşteri seçin.",
  title: (code) => (code === "too_long" ? tooLong(limits.quoteTitle) : "Başlık girin."),
  amount_kurus: () => "Tutar 1 ile 999.999.999 arasında olmalı.",
  valid_until: (code) => (code === "too_far" ? "Tarih en çok iki yıl sonrası olabilir." : "Tarih bugün ya da sonrası olmalı."),
};

export const revisionError: Readonly<Record<Field<RevisionInput>, (code: string) => string>> = {
  amount_kurus: quoteError.amount_kurus,
  valid_until: quoteError.valid_until,
  note: (code) => (code === "too_long" ? tooLong(limits.note) : "Not girin."),
};

export const closeError: Readonly<Record<Field<CloseInput>, (code: string) => string>> = {
  outcome: () => "Sonuç seçin.",
  reason: () => "Neden seçin.",
  note: (code) => (code === "too_long" ? tooLong(limits.note) : "“Diğer” seçilince not girin."),
};

export const customerError: Readonly<Record<Field<CustomerInput>, (code: string) => string>> = {
  title: (code) => (code === "too_long" ? tooLong(limits.title) : "Unvan girin."),
  contact_name: () => tooLong(limits.contact_name),
  phone: () => tooLong(limits.phone),
  email: (code) => (code === "too_long" ? tooLong(limits.email) : "Geçerli bir e-posta girin."),
  tags: () => `En çok ${limits.tags} etiket girilebilir; her biri en çok ${limits.tag} karakter.`,
};
