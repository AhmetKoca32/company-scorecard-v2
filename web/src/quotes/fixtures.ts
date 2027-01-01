import type { ClosedList, ClosedRow, QuoteDetail, Revision } from "../api/quoteLifecycle";
import type { QuoteList, QuoteRow } from "../api/quotes";

/** Yalnız testler için: sunucunun liste, ayrıntı ve sonuçlanan yanıtları. */
export const row = (over: Partial<QuoteRow> = {}): QuoteRow => ({
  id: "q6",
  number: "TKF-2026-006",
  rev: 0,
  title: "Depo Otomasyon Sistemi",
  customer: "Vega Lojistik",
  amount_kurus: 39_500_000,
  status: "draft",
  valid_until: "2027-01-26",
  days_left: 30,
  age_days: 0,
  ...over,
});

const empty = { total_kurus: 0, count: 0 };

export const quoteList = (over: Partial<QuoteList> = {}): QuoteList => ({
  user: { name: "Ayşe Yılmaz", role: "owner" },
  organization: { name: "Acme Ltd" },
  own_only: false,
  may_open: true,
  has_closed: false,
  today: "2026-12-27",
  default_valid_until: "2027-01-26",
  last_valid_until: "2028-12-27",
  day_ends_in_seconds: 36_000,
  total_kurus: 166_000_000,
  count: 4,
  expiry: [
    { group: "expired", total_kurus: 72_000_000, count: 1 },
    { group: "within_7", total_kurus: 54_500_000, count: 2 },
    { group: "from_8_to_14", ...empty },
    { group: "from_15", total_kurus: 39_500_000, count: 1 },
  ],
  quotes: [
    row(),
    row({ id: "q3", number: "TKF-2026-003", title: "Saha Veri Toplama", customer: "Meridyen Tarım", amount_kurus: 26_000_000, valid_until: "2026-12-31", days_left: 4, age_days: 12 }),
    row({ id: "q2", number: "TKF-2026-002", title: "Kontrol Paneli", customer: "Liman İşletmesi", amount_kurus: 28_500_000, valid_until: "2026-12-27", days_left: 0, age_days: 19 }),
    row({ id: "q1", number: "TKF-2026-001", title: "Hat Modernizasyonu", customer: "Doruk Gıda", amount_kurus: 72_000_000, valid_until: "2026-12-24", days_left: -3, age_days: 33 }),
  ],
  ...over,
});

export const emptyList = (over: Partial<QuoteList> = {}): QuoteList =>
  quoteList({ total_kurus: 0, count: 0, quotes: [], expiry: quoteList().expiry.map((g) => ({ ...g, ...empty })), ...over });

export const quoteId = "01900000-0000-7000-8000-000000000013";

const revision = (over: Partial<Revision>): Revision => ({
  rev: 0,
  amount_kurus: 52_000_000,
  valid_until: "2027-01-20",
  note: null,
  author: "Aslı Demir",
  added_on: "2026-12-21",
  ...over,
});

const noJobActions = { open_job: false, undo_win: false };

/** Gönderilmiş, bir kez revize edilmiş teklif; bütün işlemler yapılabilir. */
export const detail = (over: Partial<QuoteDetail> = {}): QuoteDetail => ({
  user: { name: "Ayşe Yılmaz", role: "owner" },
  organization: { name: "Acme Ltd" },
  today: "2026-12-27",
  default_valid_until: "2027-01-26",
  last_valid_until: "2028-12-27",
  day_ends_in_seconds: 36_000,
  id: quoteId,
  number: "TKF-2026-013",
  version: 3,
  rev: 1,
  title: "Yıllık Bakım Sözleşmesi",
  customer: "Kuzey Enerji",
  amount_kurus: 49_500_000,
  status: "sent",
  days_left: 24,
  responsible: "Aslı Demir",
  opened_on: "2026-12-21",
  status_since: "2026-12-26",
  revisions: [revision({ rev: 1, amount_kurus: 49_500_000, note: "Bakım ziyareti ayda bire indirildi.", author: "Can Er", added_on: "2026-12-23" }), revision({})],
  closing: null,
  undone: null,
  job: null,
  actions: { ...noJobActions, send: false, revise: true, outcomes: ["won", "lost", "abandoned"] },
  ...over,
});

export const draftDetail = (over: Partial<QuoteDetail> = {}): QuoteDetail =>
  detail({ version: 0, rev: 0, amount_kurus: 52_000_000, status: "draft", status_since: "2026-12-21", revisions: [revision({})], actions: { ...noJobActions, send: true, revise: true, outcomes: ["abandoned"] }, ...over });

export const revisingDetail = (over: Partial<QuoteDetail> = {}): QuoteDetail =>
  detail({ status: "revising", actions: { ...noJobActions, send: true, revise: true, outcomes: ["lost", "abandoned"] }, ...over });

export const lostDetail = (over: Partial<QuoteDetail> = {}): QuoteDetail =>
  detail({
    version: 4,
    status: "lost",
    days_left: null,
    status_since: "2026-12-27",
    closing: { outcome: "lost", on: "2026-12-27", reason: "other", note: "Yatırım ertelendi.", by: "Ayşe Yılmaz" },
    actions: { ...noJobActions, send: false, revise: false, outcomes: [] },
    ...over,
  });

/** İşiyle birlikte kazanılmış teklif, sahibin gözünden. */
export const wonDetail = (over: Partial<QuoteDetail> = {}): QuoteDetail =>
  lostDetail({
    status: "won",
    closing: { outcome: "won", on: "2026-12-27", reason: null, note: null, by: "Can Er" },
    job: { id: "01900000-0000-7000-8000-000000000103", number: "İŞ-003", version: 2 },
    actions: { send: false, revise: false, outcomes: [], open_job: false, undo_win: true },
    ...over,
  });

export const closedRow = (over: Partial<ClosedRow> = {}): ClosedRow => ({
  id: quoteId,
  number: "TKF-2026-009",
  rev: 0,
  title: "Raf Sistemi Kurulumu",
  customer: "Vega Lojistik",
  amount_kurus: 170_000_000,
  outcome: "won",
  closed_on: "2026-12-22",
  ...over,
});

export const closedList = (over: Partial<ClosedList> = {}): ClosedList => ({
  user: { name: "Ayşe Yılmaz", role: "owner" },
  organization: { name: "Acme Ltd" },
  own_only: false,
  quarter: "2026-Q4",
  quarters: ["2026-Q4", "2026-Q3", "2026-Q2"],
  won: { total_kurus: 170_000_000, count: 6 },
  lost: { total_kurus: 80_000_000, count: 2 },
  abandoned: { total_kurus: 15_000_000, count: 1 },
  win_rate: { by_count: 75, by_amount: 68 },
  quotes: [
    closedRow(),
    closedRow({ id: "q8", number: "TKF-2026-008", rev: 2, title: "Kazan Dairesi", customer: "Atlas Tekstil", amount_kurus: 80_000_000, outcome: "lost", closed_on: "2026-12-18" }),
    closedRow({ id: "q5", number: "TKF-2026-005", rev: 1, title: "Rıhtım Aydınlatması", customer: "Liman İşletmesi", amount_kurus: 15_000_000, outcome: "abandoned", closed_on: "2026-11-26" }),
  ],
  ...over,
});

export const emptyClosedList = (over: Partial<ClosedList> = {}): ClosedList =>
  closedList({ won: empty, lost: empty, abandoned: empty, win_rate: null, quotes: [], ...over });
