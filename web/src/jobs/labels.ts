import type { Errors, PlanLine, Template } from "../api/jobs";
import { fullAmount } from "../money";
import { limits, quoteError } from "../quotes/labels";
import { maxMonths, monthAt, type Range } from "./plan";

/** İşler ve Gelir, iş ayrıntısı, plan ve gerekçe formlarının metinleri (spec 0010, "Metinler (birebir)"). */
export const texts = {
  activeView: "Aktif",
  cancelledView: "İptal edilen",
  open: "+ Yeni iş",
  total: "Aktif işlerin toplamı",
  ownTotal: "Aktif işlerimin toplamı",
  chart: "Bu ay ve sonraki 5 ayın planı",
  direct: "Doğrudan",
  empty: "Henüz iş yok",
  emptyHint: "Bir teklif kazanılınca işi burada görünür. Teklifi olmayan işi “+ Yeni iş” ile açabilirsiniz.",
  emptyHintReader: "Bir teklif kazanılınca işi burada görünür.",
  noneCancelled: "İptal edilen iş yok",
  loading: "İşler yükleniyor…",
  error: "İşler yüklenemedi",
  back: "‹ İşler ve Gelir",
  job: "İş",
  jobLoading: "İş yükleniyor…",
  jobError: "İş yüklenemedi",
  missing: "İş bulunamadı",
  missingHint: "Bu iş yok ya da görme yetkiniz yok.",
  toList: "İşler ve Gelir’e dön",
  contract: "Sözleşme tutarı",
  contractMeta: "Sözleşme tutarı · KDV hariç",
  plan: "Gelir planı",
  month: "Ay",
  planned: "Planlanan",
  sum: "Toplam",
  info: "Bilgiler",
  status: "Durum",
  active: "Aktif",
  cancelled: "İptal",
  sourceQuote: "Kaynak teklif",
  source: "Kaynak",
  spread: "Dağıtım",
  openedBy: "Açan",
  openedOn: "Açılış",
  cancelReason: "İptal gerekçesi",
  cancelledBy: "İptal eden",
  replan: "Planı değiştir",
  cancelJob: "İşi iptal et",
  newJob: "Yeni iş",
  start: "Başlangıç ayı",
  end: "Bitiş ayı",
  count: "Taksit sayısı",
  countHint: "2 ile 60 arasında; her ay bir taksit",
  monthly: "Aylık tutar (₺, KDV hariç)",
  addMonth: "+ Ay ekle",
  removeMonth: "Sil",
  preview: "Önizleme",
  saveJob: "İşi kaydet",
  savePlan: "Planı kaydet",
  reason: "Gerekçe",
  confirmUndo: "Evet, geri al",
  confirmCancel: "Evet, iptal et",
  saveError: "İş kaydedilemedi",
  changed: "Bu iş siz bakarken değişti; son işleminiz kaydedilmedi. Güncel hali aşağıda.",
  collected: "Bu işte tahsilat var; işlem yapılamaz.",
} as const;

export const columns = ["İş", "Müşteri", "Sözleşme tutarı", "Plan", "Kaynak"] as const;
export const templateNames: Readonly<Record<Template, string>> = { single: "Tek seferlik", installments: "Eşit taksit", monthly: "Aylık tekrarlı", manual: "Elle" };

const monthNames = ["Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"] as const;
const nameOf = (month: string) => monthNames[Number(month.slice(5, 7)) - 1] ?? "";
/** "2027-01" → "Ocak 2027" */
export const monthName = (month: string) => `${nameOf(month)} ${month.slice(0, 4)}`;
/** "2027-01" → "Oca" */
export const monthTick = (month: string) => nameOf(month).slice(0, 3);
export const monthShort = (month: string) => `${monthTick(month)} ${month.slice(0, 4)}`;

const span = (first: string, last: string) => (first === last ? first : `${first} – ${last}`);
export const shortSpan = (first: string, last: string) => span(monthShort(first), monthShort(last));
const planSpan = (lines: PlanLine[]) => span(monthName(lines[0]?.month ?? ""), monthName(lines.at(-1)?.month ?? ""));

export const activeCount = (n: number) => `${n} aktif iş · tüm tutarlar KDV hariç`;
export const lineCount = (n: number) => `${n} satır`;
/** "Eşit taksit · 4 ay"; bölünmüş satırlar aynı ayın içindedir. */
export function spreadName(template: Template, lines: PlanLine[]): string {
  const name = templateNames[template];
  if (template === "single") return name;
  return template === "manual" ? `${name} · ${lineCount(lines.length)}` : `${name} · ${new Set(lines.map((l) => l.month)).size} ay`;
}

/** Ardışık ve eşit satırlar önizlemede tek satırdır: "Ocak 2027 – Aralık 2027, her ay". */
export const everyMonth = (lines: PlanLine[]) => (lines.length === 1 ? planSpan(lines) : `${planSpan(lines)}, her ay`);
/** Önizlemenin ekran okuyucuya duyurulan özeti. */
export const previewSays = (lines: PlanLine[], total: number) => `${texts.preview}: ${planSpan(lines)}, ${lineCount(lines.length)}. ${texts.sum}: ${fullAmount(total)}`;
export const lineName = (i: number) => `${i + 1}. satır`;

export const willOpenJob = (template: Template, lines: PlanLine[]) => `Açılacak iş: ${spreadName(template, lines)} · ${planSpan(lines)}`;
export const jobOpened = (number: string) => `${number} açıldı.`;
export const jobReplanned = (number: string) => `${number} planı değişti.`;
export const jobCancelled = (number: string) => `${number} iptal edildi.`;
export const jobDiffers = (number: string) => `Bu iş ilk denemede kaydedilmiş: ${number}. Son değişiklikleriniz kaydedilmedi.`;

/** Kazanıldı'nın geri alınması; işin numarası yoksa o cümle yazılmaz. */
export const undoLines = {
  title: (quote: string) => `${quote} yeniden “Gönderildi” olacak.`,
  job: (job: string) => `${job} iptal edilecek; silinmez, numarası yeniden kullanılmaz.`,
  /** Tutardan sonraki bölüm; tutar vurgulu yazılır. */
  amount: " açık toplama ve karnedeki “Açık teklif hattı”na geri döner.",
  rate: "Kazanma oranı bu teklif hiç kazanılmamış gibi hesaplanır.",
} as const;
export const winUndone = (quote: string, job: string | undefined) => `${quote} yeniden “Gönderildi” oldu.${job ? ` ${jobCancelled(job)}` : ""}`;
export const cancelLines = {
  title: (job: string) => `${job} iptal edilecek.`,
  kept: "Silinmez, “İptal edilen” görünümünde kalır; numarası yeniden kullanılmaz.",
  effect: "Planı toplamlardan ve aylık dağılımdan düşer. Bu işlem geri alınamaz.",
} as const;

export const reasonHint = `En çok ${limits.note} karakter`;
export const reasonError = (code: string) => (code === "too_long" ? `${reasonHint} olabilir.` : "Gerekçe girin.");

const between = (r: Range) => `Ay, ${monthName(monthAt(r.from))} ile ${monthName(monthAt(r.to))} arasında olmalı.`;
export const amountError = quoteError.amount_kurus("");
export const contractError = "Sözleşme tutarı 1 ile 999.999.999 arasında olmalı.";
export const tooManyLines = `En çok ${maxMonths} satır girilebilir.`;
export const totalOff = (total: number, contract: number) =>
  total < contract
    ? `Toplam ${fullAmount(total)}; sözleşme tutarına ulaşmak için ${fullAmount(contract - total)} eksik.`
    : `Toplam ${fullAmount(total)}; sözleşme tutarından ${fullAmount(total - contract)} fazla.`;

const planErrors: Readonly<Record<string, string>> = {
  "plan.count": "Taksit sayısı 2 ile 60 arasında olmalı.",
  "plan.end": "Bitiş ayı başlangıçtan 1 ile 59 ay sonra olmalı.",
};
/** Bir plan alanının uyarısı. months: o alandaki ayın aralığı. */
export function planError(errors: Errors, field: string, months: Range): string | undefined {
  const code = errors[field];
  if (code === undefined) return undefined;
  if (code === "too_many_months") return "Her aya en az ₺1 düşmeli; ay sayısını azaltın.";
  if (code === "repeated") return "Bu ay zaten var.";
  return planErrors[field] ?? between(months);
}
