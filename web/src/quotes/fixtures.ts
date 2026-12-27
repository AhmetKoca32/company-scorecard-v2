import type { QuoteList, QuoteRow } from "../api/quotes";

/** Yalnız testler için: sunucunun liste yanıtı. */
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
  today: "2026-12-27",
  default_valid_until: "2027-01-26",
  last_valid_until: "2028-12-27",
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
