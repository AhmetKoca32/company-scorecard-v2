import {
  date,
  fieldErrors,
  integer,
  isFormDates,
  isQuoteRef,
  isViewer,
  openStatuses,
  text,
  type Field,
  type FieldErrors,
  type FormDates,
  type OpenStatus,
  type Problem,
  type QuoteRef,
  type Viewer,
} from "./quotes";
import { request, type Failure } from "./request";
import { isTotal, type Total } from "./scorecard";

export const outcomes = ["won", "lost", "abandoned"] as const;
export type Outcome = (typeof outcomes)[number];
export type Status = OpenStatus | Outcome;
export const lossReasons = ["price", "competitor", "timing", "other"] as const;
export type LossReason = (typeof lossReasons)[number];

export interface Revision {
  rev: number;
  amount_kurus: number;
  valid_until: string;
  /** Yalnız R0'da null. */
  note: string | null;
  author: string;
  added_on: string;
}

export interface QuoteDetail extends QuoteRef, Viewer, FormDates {
  /** Her değişiklikte artar; ekranın gördüğü hal budur ve her işlemle geri gönderilir. */
  version: number;
  rev: number;
  title: string;
  customer: string;
  amount_kurus: number;
  status: Status;
  /** Sonuçlanmış teklifte null. */
  days_left: number | null;
  responsible: string;
  opened_on: string;
  status_since: string;
  /** Yeniden eskiye. */
  revisions: Revision[];
  closing: { outcome: Outcome; on: string; reason: LossReason | null; note: string | null; by: string } | null;
  /** "Kazanıldı"nın son geri alınması; teklif yeniden sonuçlanınca null olur. */
  undone: { on: string; by: string; reason: string } | null;
  /** Teklifin aktif işi; version, geri alırken görülen iş olarak geri gönderilir. */
  job: (QuoteRef & { version: number }) | null;
  /** Bu durumda ve bu rolde yapılabilenler. */
  actions: { send: boolean; revise: boolean; outcomes: Outcome[]; open_job: boolean; undo_win: boolean };
}

export interface ClosedRow extends QuoteRef {
  rev: number;
  title: string;
  customer: string;
  amount_kurus: number;
  outcome: Outcome;
  closed_on: string;
}

export interface ClosedList extends Viewer {
  own_only: boolean;
  /** "2026-Q4" */
  quarter: string;
  /** Seçilebilen dönemler; ilki içinde bulunulan çeyrektir. */
  quarters: string[];
  won: Total;
  lost: Total;
  abandoned: Total;
  /** Kazanılan ve kaybedilen yoksa null. */
  win_rate: { by_count: number; by_amount: number } | null;
  quotes: ClosedRow[];
}

export const oneOf = <T extends string>(list: readonly T[], v: unknown): v is T => list.some((x) => x === v);
const textOrNull = (v: unknown) => v === null || text(v);

function isRevision(v: unknown): v is Revision {
  const r = v as Partial<Revision> | null;
  return integer(r?.rev) && integer(r?.amount_kurus) && date(r?.valid_until) && textOrNull(r?.note) && text(r?.author) && date(r?.added_on);
}

function isClosing(v: unknown): v is NonNullable<QuoteDetail["closing"]> {
  const c = v as Partial<NonNullable<QuoteDetail["closing"]>> | null | undefined;
  return oneOf(outcomes, c?.outcome) && date(c?.on) && (c?.reason === null || oneOf(lossReasons, c?.reason)) && textOrNull(c?.note) && text(c?.by);
}

/** Açık teklifin kalan süresi, sonuçlanmışın sonuç bilgisi vardır; ikisi birbirinin yerine geçmez. */
function hasItsState(q: Partial<QuoteDetail> | null): boolean {
  if (oneOf(openStatuses, q?.status)) return integer(q?.days_left) && q?.closing === null;
  return oneOf(outcomes, q?.status) && q?.days_left === null && isClosing(q.closing);
}

const isUndone = (v: Partial<NonNullable<QuoteDetail["undone"]>> | null | undefined) =>
  v === null || (date(v?.on) && text(v?.by) && text(v?.reason));
const isJob = (v: QuoteDetail["job"] | undefined) => v === null || (isQuoteRef(v) && integer(v.version));

function isDetail(v: unknown): v is QuoteDetail {
  const q = v as Partial<QuoteDetail> | null;
  return (
    isQuoteRef(v) &&
    isViewer(v) &&
    isFormDates(v) &&
    integer(q?.version) &&
    integer(q?.rev) &&
    text(q?.title) &&
    text(q?.customer) &&
    integer(q?.amount_kurus) &&
    hasItsState(q) &&
    isUndone(q?.undone) &&
    isJob(q?.job) &&
    text(q?.responsible) &&
    date(q?.opened_on) &&
    date(q?.status_since) &&
    Array.isArray(q?.revisions) &&
    q.revisions.length > 0 &&
    q.revisions.every(isRevision) &&
    typeof q.actions?.send === "boolean" &&
    typeof q.actions.revise === "boolean" &&
    typeof q.actions.open_job === "boolean" &&
    typeof q.actions.undo_win === "boolean" &&
    Array.isArray(q.actions.outcomes) &&
    q.actions.outcomes.every((o) => oneOf(outcomes, o))
  );
}

function isClosedRow(v: unknown): v is ClosedRow {
  const q = v as Partial<ClosedRow> | null;
  return isQuoteRef(v) && integer(q?.rev) && text(q?.title) && text(q?.customer) && integer(q?.amount_kurus) && oneOf(outcomes, q?.outcome) && date(q?.closed_on);
}

const isQuarter = (v: unknown) => typeof v === "string" && /^\d{4}-Q[1-4]$/.test(v);

function isClosedList(v: unknown): v is ClosedList {
  const l = v as Partial<ClosedList> | null;
  return (
    isViewer(v) &&
    typeof l?.own_only === "boolean" &&
    isQuarter(l.quarter) &&
    Array.isArray(l.quarters) &&
    l.quarters.length > 0 &&
    l.quarters.every(isQuarter) &&
    isTotal(l.won) &&
    isTotal(l.lost) &&
    isTotal(l.abandoned) &&
    (l.win_rate === null || (integer(l.win_rate?.by_count) && integer(l.win_rate?.by_amount))) &&
    Array.isArray(l.quotes) &&
    l.quotes.every(isClosedRow)
  );
}

export type Missing = { kind: "missing" };
export const isMissing = (res: Response, body: unknown) => res.status === 404 && (body as Problem | null)?.type === "/problems/not-found";

/** Biçimi bozuk kimlik hiçbir teklifin değildir; "closed" gibi bir metin de başka bir adrese istek olmamalı. */
export const isId = (id: string) => /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(id);

export type LoadQuoteResult = { kind: "ok"; quote: QuoteDetail } | Missing | Failure;

export function loadQuote(id: string): Promise<LoadQuoteResult> {
  if (!isId(id)) return Promise.resolve({ kind: "missing" });
  return request(`/api/v1/quotes/${id}`, async (res): Promise<LoadQuoteResult | null> => {
    const body: unknown = await res.json();
    if (isMissing(res, body)) return { kind: "missing" };
    return res.status === 200 && isDetail(body) ? { kind: "ok", quote: body } : null;
  });
}

export interface RevisionInput {
  amount_kurus: number;
  valid_until: string;
  note: string;
}

/** Neden yalnız "Kaybedildi" ile gider. "Kazanıldı" gelir planıyla kaydedilir (api/jobs.ts). */
export interface CloseInput {
  outcome: Exclude<Outcome, "won">;
  reason?: LossReason;
  note: string;
}

export type Change = { operation: "send" } | { operation: "revise"; input: RevisionInput } | { operation: "close"; input: CloseInput };

/** İsteğin kendi yaptığı değişiklik; teklif bu arada daha ileri gitmiş olabilir. */
export interface Done {
  operation: "send" | "revise" | Outcome;
  rev: number;
}

export type ChangeErrors = FieldErrors<RevisionInput & CloseInput>;
export type ChangeResult =
  | { kind: "ok"; done: Done; quote: QuoteDetail }
  /** Teklif, ekranın gördüğü halde değil; hiçbir şey kaydedilmedi. */
  | { kind: "changed" }
  | { kind: "invalid"; errors: ChangeErrors }
  | Missing
  | Failure;

const paths = { send: "send", revise: "revisions", close: "close" } as const;
const changeFields: ReadonlyArray<Field<RevisionInput & CloseInput>> = ["amount_kurus", "valid_until", "outcome", "reason", "note"];
const refusals = ["/problems/quote-changed", "/problems/transition-not-allowed"];

function isDone(v: unknown): v is Done {
  const d = v as Partial<Done> | null | undefined;
  return (d?.operation === "send" || d?.operation === "revise" || oneOf(outcomes, d?.operation)) && integer(d?.rev);
}

/** key, aynı işlemin yinelendiğini sunucuya söyler; ekranın gördüğü hal değişmedikçe aynı kalmalıdır. */
export function changeQuote(quote: Pick<QuoteDetail, "id" | "version">, change: Change, key: string): Promise<ChangeResult> {
  const input = change.operation === "send" ? {} : change.input;
  return request(
    `/api/v1/quotes/${quote.id}/${paths[change.operation]}`,
    async (res): Promise<ChangeResult | null> => {
      const body: unknown = await res.json();
      if (res.status === 200) {
        const saved = body as { change?: unknown; quote?: unknown } | null;
        return isDone(saved?.change) && isDetail(saved.quote) ? { kind: "ok", done: saved.change, quote: saved.quote } : null;
      }
      if (isMissing(res, body)) return { kind: "missing" };
      const p = body as Problem;
      if (res.status === 409 && refusals.some((t) => t === p.type)) return { kind: "changed" };
      const errors = p.type === "/problems/invalid-fields" ? fieldErrors(p, changeFields) : null;
      return errors && { kind: "invalid", errors };
    },
    { body: { version: quote.version, ...input }, key },
  );
}

export type LoadClosedResult = { kind: "ok"; list: ClosedList } | Failure;

/** Seçilemeyen dönem (gelecek ya da ilk sonuçtan önce) yerine bu çeyrek gelir. */
export async function loadClosed(quarter: string | null): Promise<LoadClosedResult> {
  let noSuchPeriod = false as boolean;
  const result = await request(`/api/v1/quotes/closed${quarter ? `?quarter=${quarter}` : ""}`, async (res) => {
    noSuchPeriod = quarter !== null && res.status === 400;
    if (res.status !== 200) return null;
    const body: unknown = await res.json();
    if (!isClosedList(body)) return null;
    noSuchPeriod = quarter !== null && !body.quarters.includes(quarter);
    return { kind: "ok" as const, list: body };
  });
  return noSuchPeriod ? loadClosed(null) : result;
}
