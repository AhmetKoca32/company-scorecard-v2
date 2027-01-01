import { request, type Failure } from "./request";
import { isTotal, type Total } from "./scorecard";

export interface Customer {
  id: string;
  title: string;
}

/** Yeni müşterinin alanları; boş alan boş metindir. */
export interface CustomerInput {
  title: string;
  contact_name: string;
  phone: string;
  email: string;
  tags: string[];
}

/** Tutar kuruştur; tarih YYYY-MM-DD. */
export interface QuoteInput {
  customer_id: string;
  title: string;
  amount_kurus: number;
  valid_until: string;
}

export interface QuoteRef {
  id: string;
  number: string;
}

export const openStatuses = ["draft", "sent", "revising"] as const;
export type OpenStatus = (typeof openStatuses)[number];

export interface QuoteRow extends QuoteRef {
  rev: number;
  title: string;
  customer: string;
  amount_kurus: number;
  status: OpenStatus;
  valid_until: string;
  /** Son geçerlilik gününe kalan gün; geçmişse eksi. Yaş ile birlikte kurumun takvimindedir. */
  days_left: number;
  age_days: number;
}

/** Sunucunun döndürdüğü sırayla: kalan süre grupları. */
export const expiryGroups = ["expired", "within_7", "from_8_to_14", "from_15"] as const;
export type ExpiryGroup = (typeof expiryGroups)[number];

/** Her ekranın üst bandı. */
export interface Viewer {
  user: { name: string; role: string };
  organization: { name: string };
}

/** Teklif ve revizyon formunun tarihleri, kurumun takviminden. */
export interface FormDates {
  today: string;
  default_valid_until: string;
  last_valid_until: string;
  /** Yanıt hazırlanırken kurumun gününün bitmesine kalan süre. */
  day_ends_in_seconds: number;
}

export interface QuoteList extends Total, Viewer, FormDates {
  /** Kullanıcı yalnız kendi açtıklarını görüyor. */
  own_only: boolean;
  may_open: boolean;
  /** Kullanıcının görebildiği sonuçlanmış teklif var. */
  has_closed: boolean;
  expiry: Array<Total & { group: ExpiryGroup }>;
  quotes: QuoteRow[];
}

export type Field<T> = Extract<keyof T, string>;
/** Sunucunun reddettiği alanlar ve nedenleri. */
export type FieldErrors<T> = Partial<Record<Field<T>, string>>;

/** differs: bu anahtarla daha önce başka içerik kaydedilmiş; saved, o ilk kayıttır. */
export type SaveResult<Input, Saved> =
  | { kind: "ok"; saved: Saved }
  | { kind: "differs"; saved: Saved }
  | { kind: "invalid"; errors: FieldErrors<Input> }
  | Failure;
export type SaveQuoteResult = SaveResult<QuoteInput, QuoteRef>;
export type SaveCustomerResult = SaveResult<CustomerInput, Customer> | { kind: "exists"; saved: Customer };

/**
 * Tarihler alındıktan sonra kurumun günü bitti mi? askedAt, isteğin gönderildiği andaki Date.now()'dır:
 * zamanlayıcı ve performance.now() uyuyan bilgisayarda durur. Saat geri alınmışsa süre bilinemez, bitmiş sayılır.
 */
export function dayPassed(askedAt: number, dates: Pick<FormDates, "day_ends_in_seconds">): boolean {
  const gone = Date.now() - askedAt;
  return gone < 0 || gone >= dates.day_ends_in_seconds * 1000;
}

export const text = (v: unknown) => typeof v === "string";
export const integer = (v: unknown) => Number.isSafeInteger(v);
export const date = (v: unknown) => typeof v === "string" && /^\d{4}-\d{2}-\d{2}$/.test(v);

function isCustomer(v: unknown): v is Customer {
  const c = v as Partial<Customer> | null | undefined;
  return text(c?.id) && text(c?.title);
}

export function isQuoteRef(v: unknown): v is QuoteRef {
  const q = v as Partial<QuoteRef> | null | undefined;
  return text(q?.id) && text(q?.number);
}

function isRow(v: unknown): v is QuoteRow {
  const q = v as Partial<QuoteRow> | null;
  return (
    isQuoteRef(v) &&
    integer(q?.rev) &&
    text(q?.title) &&
    text(q?.customer) &&
    integer(q?.amount_kurus) &&
    openStatuses.some((s) => s === q?.status) &&
    date(q?.valid_until) &&
    integer(q?.days_left) &&
    integer(q?.age_days)
  );
}

export function isViewer(v: unknown): v is Viewer {
  const w = v as Partial<Viewer> | null | undefined;
  return text(w?.user?.name) && text(w?.user?.role) && text(w?.organization?.name);
}

export function isFormDates(v: unknown): v is FormDates {
  const d = v as Partial<FormDates> | null | undefined;
  return date(d?.today) && date(d?.default_valid_until) && date(d?.last_valid_until) && integer(d?.day_ends_in_seconds);
}

function isList(v: unknown): v is QuoteList {
  const l = v as Partial<QuoteList> | null;
  return (
    isViewer(v) &&
    isFormDates(v) &&
    typeof l?.own_only === "boolean" &&
    typeof l.may_open === "boolean" &&
    typeof l.has_closed === "boolean" &&
    Array.isArray(l.expiry) &&
    l.expiry.length === expiryGroups.length &&
    l.expiry.every((g, i) => isTotal(g) && g.group === expiryGroups[i]) &&
    Array.isArray(l.quotes) &&
    l.quotes.every(isRow) &&
    isTotal(l)
  );
}

export function loadQuotes(): Promise<{ kind: "ok"; list: QuoteList } | Failure> {
  return request("/api/v1/quotes", async (res) => {
    if (res.status !== 200) return null;
    const body: unknown = await res.json();
    return isList(body) ? { kind: "ok" as const, list: body } : null;
  });
}

export function loadCustomers(): Promise<{ kind: "ok"; customers: Customer[] } | Failure> {
  return request("/api/v1/customers", async (res) => {
    if (res.status !== 200) return null;
    const list = ((await res.json()) as { customers?: unknown } | null)?.customers;
    return Array.isArray(list) && list.every(isCustomer) ? { kind: "ok" as const, customers: list } : null;
  });
}

export interface Problem {
  type?: unknown;
  errors?: unknown;
  customer?: unknown;
  quote?: unknown;
}

export function fieldErrors<T>(problem: Problem, fields: ReadonlyArray<Field<T>>): FieldErrors<T> | null {
  if (!Array.isArray(problem.errors) || problem.errors.length === 0) return null;
  const out: FieldErrors<T> = {};
  for (const e of problem.errors as Array<{ field?: unknown; code?: unknown } | null>) {
    const field = fields.find((f) => f === e?.field);
    if (!field) return null; // ekranda karşılığı olmayan ret, kayıt hatası olarak gösterilir
    out[field] = String(e?.code);
  }
  return out;
}

const quoteFields: ReadonlyArray<Field<QuoteInput>> = ["customer_id", "title", "amount_kurus", "valid_until"];
const customerFields: ReadonlyArray<Field<CustomerInput>> = ["title", "contact_name", "phone", "email", "tags"];

const stored = (res: Response) => res.status === 200 || res.status === 201;

export function saveQuote(input: QuoteInput, key: string): Promise<SaveQuoteResult> {
  return request(
    "/api/v1/quotes",
    async (res): Promise<SaveQuoteResult | null> => {
      const body: unknown = await res.json();
      if (stored(res)) return isQuoteRef(body) ? { kind: "ok", saved: body } : null;
      const p = body as Problem;
      if (p.type === "/problems/already-saved" && isQuoteRef(p.quote)) return { kind: "differs", saved: p.quote };
      const errors = p.type === "/problems/invalid-fields" ? fieldErrors(p, quoteFields) : null;
      return errors && { kind: "invalid", errors };
    },
    { body: input, key },
  );
}

export function saveCustomer(input: CustomerInput, key: string): Promise<SaveCustomerResult> {
  return request(
    "/api/v1/customers",
    async (res): Promise<SaveCustomerResult | null> => {
      const body: unknown = await res.json();
      if (stored(res)) return isCustomer(body) ? { kind: "ok", saved: body } : null;
      const p = body as Problem;
      if (p.type === "/problems/already-saved" && isCustomer(p.customer)) return { kind: "differs", saved: p.customer };
      if (p.type === "/problems/title-taken" && isCustomer(p.customer)) return { kind: "exists", saved: p.customer };
      const errors = p.type === "/problems/invalid-fields" ? fieldErrors(p, customerFields) : null;
      return errors && { kind: "invalid", errors };
    },
    { body: input, key },
  );
}
