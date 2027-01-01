import type { Errors, PlanInput, PlanLine, Template } from "../api/jobs";
import { fullAmount, maxAmount, parseAmount } from "../money";

/**
 * Gelir planının hesabı: önizleme burada, kayıt sunucudadır (internal/jobs/domain/plan.go). İki taraf aynı
 * örnek dosyasıyla sınanır. Tutarlar kuruştur ve hep tam liradır; hesap tam sayıyladır.
 */
export const minMonths = 2;
/** Planın en çok satırı; son ay ilk aydan en çok 59 ay sonradır. */
export const maxMonths = 60;
const monthsBack = 12;
const monthsAhead = 24;
const lira = 100;

/** Aylar arası hesap için ay sayısı. */
export const monthNo = (month: string) => Number(month.slice(0, 4)) * 12 + Number(month.slice(5, 7)) - 1;
export const monthAt = (no: number) => `${(no - (no % 12)) / 12}-${String((no % 12) + 1).padStart(2, "0")}`;

/** Planın ilk ayının aralığı, iki uç dahil. */
export interface Range {
  from: number;
  to: number;
}

/** today: kurumun günü. Plan değiştirilirken geçerli planın ilk ayı daha eskiyse ona kadar inilebilir. */
export function firstMonths(today: string, inForce?: string): Range {
  const present = monthNo(today);
  const from = present - monthsBack;
  return { from: inForce ? Math.min(from, monthNo(inForce)) : from, to: present + monthsAhead };
}

const inRange = (kurus: number) => kurus >= lira && kurus <= maxAmount * lira;

type Spread = { lines: PlanLine[]; errors: null } | { lines: null; errors: Errors };
const refuse = (errors: Errors): Spread => ({ lines: null, errors });

/** Planın satırları ya da reddedilen alanlar. amount null: sözleşme tutarı geçersiz; yalnız öteki alanlar denetlenir. */
export function spread(plan: PlanInput, amount: number | null, range: Range): Spread {
  return plan.template === "manual" ? manual(plan.lines ?? [], amount, range) : even(plan, amount, range);
}

function even(plan: PlanInput, amount: number | null, range: Range): Spread {
  const errors: Record<string, string> = {};
  const start = plan.start ? monthNo(plan.start) : null;
  if (start === null) errors["plan.start"] = "required";
  else if (start < range.from || start > range.to) errors["plan.start"] = "out_of_range";
  let n = 1;
  let field = "plan.start";
  if (plan.template === "installments") {
    n = plan.count ?? 0;
    field = "plan.count";
  } else if (plan.template === "monthly") {
    field = "plan.end";
    if (!plan.end) errors[field] = "required";
    else if (start !== null) n = monthNo(plan.end) - start + 1;
  }
  if (plan.template !== "single" && !errors[field] && (start !== null || field === "plan.count") && (n < minMonths || n > maxMonths)) errors[field] = "out_of_range";
  if (start === null || amount === null || Object.keys(errors).length > 0) return refuse(errors);
  if (amount < n * lira) return refuse({ [field]: "too_many_months" });
  return { lines: divide(amount, n).map((a, i) => ({ month: monthAt(start + i), amount_kurus: a })), errors: null };
}

/** Bölünmeyen liralar ilk aydan başlayarak birer birer eklenir. */
function divide(amount: number, n: number): number[] {
  const liras = amount / lira;
  const rest = liras % n;
  return Array.from({ length: n }, (_, i) => ((liras - rest) / n + (i < rest ? 1 : 0)) * lira);
}

function manual(lines: PlanLine[], amount: number | null, range: Range): Spread {
  if (lines.length === 0) return refuse({ "plan.lines": "required" });
  if (lines.length > maxMonths) return refuse({ "plan.lines": "too_many" });
  const errors: Record<string, string> = {};
  const months = lines.map((l) => monthNo(l.month));
  const first = Math.min(...months.filter((m) => m >= range.from));
  months.forEach((m, i) => {
    if (months.indexOf(m) < i) errors[`plan.lines.${i}.month`] = "repeated";
    else if (m < range.from || (m === first && m > range.to) || m >= first + maxMonths) errors[`plan.lines.${i}.month`] = "out_of_range";
  });
  const amounts = lines.map((l) => l.amount_kurus);
  amounts.forEach((a, i) => {
    if (!inRange(a)) errors[`plan.lines.${i}.amount_kurus`] = "out_of_range";
  });
  const total = sum(amounts);
  if (amount !== null && amounts.every(inRange) && total !== amount) errors["plan.lines"] = total < amount ? "below_total" : "above_total";
  if (amount === null || Object.keys(errors).length > 0) return refuse(errors);
  return { lines: [...lines].sort((a, b) => monthNo(a.month) - monthNo(b.month)), errors: null };
}

export const sum = (amounts: number[]) => amounts.reduce((a, b) => a + b, 0);

/** Aylık tutardan sözleşme tutarı ve ay sayısı; aylar geçersizse ya da tutar sınırı aşarsa null. */
export function contractOf(monthly: number | null, start: string, end: string): { amount: number; months: number } | "too_much" | null {
  if (monthly === null || !start || !end) return null;
  const months = monthNo(end) - monthNo(start) + 1;
  if (months < minMonths || months > maxMonths) return null;
  const amount = monthly * months;
  return inRange(amount) ? { amount, months } : "too_much";
}

/** Formda yazılanlar; geçersiz sayı da metin olarak kalır. */
export interface DraftLine {
  /** Formdaki satırın kimliği; satır silinince ötekilerinki değişmez. */
  id: number;
  month: string;
  amount: string;
}
export interface PlanDraft {
  template: Template;
  start: string;
  count: string;
  end: string;
  lines: DraftLine[];
}

export const newDraft = (today: string): PlanDraft => ({ template: "single", start: today.slice(0, 7), count: "", end: "", lines: [] });

const written = (kurus: number) => fullAmount(kurus).slice(1); // "₺" etikettedir
export const draftLines = (lines: PlanLine[]): DraftLine[] => lines.map((l, id) => ({ id, month: l.month, amount: written(l.amount_kurus) }));

/** Geçerli planla açılan form. */
export function draftOf(plan: { template: Template; lines: PlanLine[] }): PlanDraft {
  const months = plan.lines.map((l) => l.month);
  return {
    template: plan.template,
    start: months[0] ?? "",
    count: plan.template === "installments" ? String(months.length) : "",
    end: plan.template === "monthly" ? (months.at(-1) ?? "") : "",
    lines: plan.template === "manual" ? draftLines(plan.lines) : [],
  };
}

export function inputOf({ template, start, count, end, lines }: PlanDraft): PlanInput {
  if (template === "manual") return { template, lines: lines.map((l) => ({ month: l.month, amount_kurus: parseAmount(l.amount) ?? 0 })) };
  if (template === "installments") return { template, start, count: /^\d{1,3}$/.test(count.trim()) ? Number(count) : 0 };
  return template === "monthly" ? { template, start, end } : { template, start };
}

/** Yazılmış satırların toplamı; boş satır sayılmaz, okunamayan tutar varsa null. */
export function manualTotal(lines: DraftLine[]): number | null {
  const amounts = lines.filter((l) => l.amount.trim() !== "").map((l) => parseAmount(l.amount));
  return amounts.every((a) => a !== null) ? sum(amounts) : null;
}
