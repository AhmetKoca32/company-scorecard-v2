import { date, integer, isQuoteRef, isViewer, text, type FormDates, type Problem, type QuoteRef, type Viewer } from "./quotes";
import { isId, isMissing, oneOf, type Missing, type QuoteDetail } from "./quoteLifecycle";
import { request, type Failure } from "./request";

export const templates = ["single", "installments", "monthly", "manual"] as const;
export type Template = (typeof templates)[number];

/** Ay "2027-01" biçimindedir; tutar kuruştur ve hep tam liradır. */
export interface PlanLine {
  month: string;
  amount_kurus: number;
}

/** Gönderilen plan: her şablon yalnız kendi alanlarını taşır, şablonun satırlarını sunucu hesaplar. */
export interface PlanInput {
  template: Template;
  start?: string;
  count?: number;
  end?: string;
  lines?: PlanLine[];
}

/** İşin ya da teklifin kimliği ve numarası. */
export type Ref = QuoteRef;
type Calendar = Pick<FormDates, "today" | "day_ends_in_seconds">;

export interface JobRow extends Ref {
  title: string;
  customer: string;
  amount_kurus: number;
  first_month: string;
  last_month: string;
  lines: number;
  /** Teklifsiz işte null. */
  quote: Ref | null;
}

export interface JobList extends Viewer, Calendar {
  own_only: boolean;
  may_open: boolean;
  total_kurus: number;
  /** Bu ay ve sonraki beş ay. */
  months: Array<{ month: string; total_kurus: number }>;
  /** Yeniden eskiye. */
  jobs: JobRow[];
}

export interface JobDetail extends Ref, Viewer, Calendar {
  /** Her değişiklikte artar; ekranın gördüğü hal budur ve her işlemle geri gönderilir. */
  version: number;
  title: string;
  customer: string;
  amount_kurus: number;
  status: "active" | "cancelled";
  quote: (Ref & { rev: number }) | null;
  plan: { template: Template; lines: PlanLine[] };
  opened_by: string;
  opened_on: string;
  cancelled: { on: string; by: string; reason: string } | null;
  actions: { change_plan: boolean; cancel: boolean };
}

const flag = (v: unknown) => typeof v === "boolean";
const month = (v: unknown) => typeof v === "string" && /^\d{4}-(0[1-9]|1[0-2])$/.test(v);
const isRefOrNull = (v: unknown): v is Ref | null => v === null || isQuoteRef(v);

function isRow(v: unknown): v is JobRow {
  const j = v as Partial<JobRow> | null;
  return (
    isQuoteRef(v) &&
    text(j?.title) &&
    text(j?.customer) &&
    integer(j?.amount_kurus) &&
    month(j?.first_month) &&
    month(j?.last_month) &&
    integer(j?.lines) &&
    isRefOrNull(j?.quote)
  );
}

function isList(v: unknown): v is JobList {
  const l = v as Partial<JobList> | null;
  return (
    isViewer(v) &&
    date(l?.today) &&
    integer(l?.day_ends_in_seconds) &&
    flag(l?.own_only) &&
    flag(l?.may_open) &&
    integer(l?.total_kurus) &&
    Array.isArray(l?.months) &&
    l.months.length === 6 &&
    l.months.every((m) => month(m?.month) && integer(m?.total_kurus)) &&
    Array.isArray(l.jobs) &&
    l.jobs.every(isRow)
  );
}

/** İptal bilgisi yalnız iptal edilmiş işte, orada da mutlaka vardır. */
function hasItsState(j: Partial<JobDetail> | null): boolean {
  if (j?.status === "active") return j.cancelled === null;
  return j?.status === "cancelled" && date(j.cancelled?.on) && text(j.cancelled?.by) && text(j.cancelled?.reason);
}

function isDetail(v: unknown): v is JobDetail {
  const j = v as Partial<JobDetail> | null;
  return (
    isQuoteRef(v) &&
    isViewer(v) &&
    date(j?.today) &&
    integer(j?.day_ends_in_seconds) &&
    integer(j?.version) &&
    text(j?.title) &&
    text(j?.customer) &&
    integer(j?.amount_kurus) &&
    hasItsState(j) &&
    (j?.quote === null || (isQuoteRef(j?.quote) && integer(j.quote.rev))) &&
    oneOf(templates, j.plan?.template) &&
    Array.isArray(j.plan.lines) &&
    j.plan.lines.length > 0 &&
    j.plan.lines.every((l) => month(l?.month) && integer(l?.amount_kurus)) &&
    text(j.opened_by) &&
    date(j.opened_on) &&
    flag(j.actions?.change_plan) &&
    flag(j.actions?.cancel)
  );
}

export function loadJobs(view: JobDetail["status"]): Promise<{ kind: "ok"; list: JobList } | Failure> {
  return request(`/api/v1/jobs?view=${view}`, async (res) => {
    if (res.status !== 200) return null;
    const body: unknown = await res.json();
    return isList(body) ? { kind: "ok" as const, list: body } : null;
  });
}

export type LoadJobResult = { kind: "ok"; job: JobDetail } | Missing | Failure;

export function loadJob(id: string): Promise<LoadJobResult> {
  if (!isId(id)) return Promise.resolve({ kind: "missing" });
  return request(`/api/v1/jobs/${id}`, async (res): Promise<LoadJobResult | null> => {
    const body: unknown = await res.json();
    if (isMissing(res, body)) return { kind: "missing" };
    return res.status === 200 && isDetail(body) ? { kind: "ok", job: body } : null;
  });
}

/** Reddedilen alanlar ve nedenleri; alan adları sunucunundur: "note", "plan.count", "plan.lines.0.month". */
export type Errors = Readonly<Record<string, string | undefined>>;

const planField = /^plan\.(template|start|count|end|lines|lines\.\d+\.(month|amount_kurus))$/;

/** Ekranda karşılığı olmayan bir alan reddedildiyse null: kayıt hatası olarak gösterilir. */
function errorsOf(p: Problem | null, fields: readonly string[]): Errors | null {
  if (p?.type !== "/problems/invalid-fields" || !Array.isArray(p.errors) || p.errors.length === 0) return null;
  const list = (p.errors as Array<{ field?: unknown; code?: unknown } | null>).map((e) => [String(e?.field), String(e?.code)] as const);
  if (!list.every(([field]) => fields.includes(field) || (fields.includes("plan") && planField.test(field)))) return null;
  return Object.fromEntries(list);
}

export type JobChangeResult =
  | { kind: "ok"; job: Ref | null; quote: Ref | null }
  /** İş ya da teklif, ekranın gördüğü halde değil; bu istek hiçbir şey kaydetmedi. */
  | { kind: "changed" }
  /** İşin tahsil edilmiş satırı var. */
  | { kind: "collected" }
  | { kind: "invalid"; errors: Errors }
  | Missing
  | Failure;

const changed = ["/problems/job-changed", "/problems/quote-changed", "/problems/transition-not-allowed", "/problems/already-saved"];

function send(path: string, body: unknown, key: string, fields: readonly string[], needs: "job" | "quote" | "both"): Promise<JobChangeResult> {
  return request(
    path,
    async (res): Promise<JobChangeResult | null> => {
      const answer: unknown = await res.json();
      if (res.status === 200) {
        const { job, quote } = (answer ?? {}) as { job?: unknown; quote?: unknown };
        if (!isRefOrNull(job) || !isRefOrNull(quote)) return null;
        return (needs === "quote" || job) && (needs === "job" || quote) ? { kind: "ok", job, quote } : null;
      }
      if (isMissing(res, answer)) return { kind: "missing" };
      const p = answer as Problem | null;
      if (res.status === 409 && p?.type === "/problems/has-collections") return { kind: "collected" };
      if (res.status === 409 && changed.some((t) => t === p?.type)) return { kind: "changed" };
      const errors = errorsOf(p, fields);
      return errors && { kind: "invalid", errors };
    },
    { body, key },
  );
}

/** Teklifin işiyle birlikte değiştiği işlemler. undo, ekranın gösterdiği işi de geri gönderir. */
export type QuoteJobChange =
  | { operation: "win"; input: { note: string; plan: PlanInput } }
  | { operation: "open_job"; input: { plan: PlanInput } }
  | { operation: "undo"; input: { job: { id: string; version: number } | null; reason: string } };

const quoteChanges = {
  win: { path: "win", fields: ["note", "plan"], needs: "both" },
  open_job: { path: "job", fields: ["plan"], needs: "both" },
  undo: { path: "undo-win", fields: ["reason"], needs: "quote" },
} as const;

export function changeQuoteJob(quote: Pick<QuoteDetail, "id" | "version">, change: QuoteJobChange, key: string): Promise<JobChangeResult> {
  const { path, fields, needs } = quoteChanges[change.operation];
  return send(`/api/v1/quotes/${quote.id}/${path}`, { version: quote.version, ...change.input }, key, fields, needs);
}

export type JobChange = { operation: "plan"; input: { plan: PlanInput } } | { operation: "cancel"; input: { reason: string } };

export function changeJob(job: Pick<JobDetail, "id" | "version">, change: JobChange, key: string): Promise<JobChangeResult> {
  const fields = change.operation === "plan" ? ["plan"] : ["reason"];
  return send(`/api/v1/jobs/${job.id}/${change.operation}`, { version: job.version, ...change.input }, key, fields, "job");
}

/** Teklifsiz iş. "Aylık tekrarlı"da bir ayın tutarı, ötekilerde sözleşme tutarı gönderilir. */
export type JobInput = { customer_id: string; title: string; plan: PlanInput } & ({ amount_kurus: number } | { monthly_amount_kurus: number });

export type SaveJobResult = { kind: "ok" | "differs"; saved: Ref } | { kind: "invalid"; errors: Errors } | Failure;

const jobFields = ["customer_id", "title", "amount_kurus", "monthly_amount_kurus", "plan"];

/** differs: bu anahtarla daha önce başka içerik kaydedilmiş; saved o ilk kayıttır. */
export function saveJob(input: JobInput, key: string): Promise<SaveJobResult> {
  return request(
    "/api/v1/jobs",
    async (res): Promise<SaveJobResult | null> => {
      const body = (await res.json()) as (Problem & { job?: unknown }) | null;
      const saved = body?.job;
      if (res.status === 200 || res.status === 201) return isQuoteRef(saved) ? { kind: "ok", saved } : null;
      if (body?.type === "/problems/already-saved" && isQuoteRef(saved)) return { kind: "differs", saved };
      const errors = errorsOf(body, jobFields);
      return errors && { kind: "invalid", errors };
    },
    { body: input, key },
  );
}
