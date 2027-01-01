import type { JobDetail, JobList, JobRow } from "../api/jobs";

/** Yalnız testler için: sunucunun iş listesi ve ayrıntısı (ortak maketin örnekleri). */
export const jobId = "01900000-0000-7000-8000-000000000103";
export const quoteId = "01900000-0000-7000-8000-000000000014";

export const jobRow = (over: Partial<JobRow> = {}): JobRow => ({
  id: jobId,
  number: "İŞ-003",
  title: "Enerji İzleme Yazılımı",
  customer: "Atlas Tekstil",
  amount_kurus: 34_000_000,
  first_month: "2027-01",
  last_month: "2027-04",
  lines: 4,
  quote: { id: quoteId, number: "TKF-2026-014" },
  ...over,
});

export const jobList = (over: Partial<JobList> = {}): JobList => ({
  user: { name: "Ayşe Yılmaz", role: "owner" },
  organization: { name: "Acme Ltd" },
  today: "2026-12-28",
  day_ends_in_seconds: 36_000,
  own_only: false,
  may_open: true,
  total_kurus: 62_000_000,
  months: [
    { month: "2026-12", total_kurus: 0 },
    { month: "2027-01", total_kurus: 13_333_300 },
    { month: "2027-02", total_kurus: 13_333_300 },
    { month: "2027-03", total_kurus: 10_000_000 },
    { month: "2027-04", total_kurus: 10_000_000 },
    { month: "2027-05", total_kurus: 1_500_000 },
  ],
  jobs: [
    jobRow(),
    jobRow({ id: "j2", number: "İŞ-002", title: "Aylık Bakım", customer: "Doruk Gıda", amount_kurus: 18_000_000, last_month: "2027-12", lines: 12, quote: null }),
    jobRow({ id: "j1", number: "İŞ-001", title: "Pano Yenileme", customer: "Vega Lojistik", amount_kurus: 10_000_000, first_month: "2026-12", last_month: "2026-12", lines: 1, quote: { id: "q6", number: "TKF-2026-006" } }),
  ],
  ...over,
});

export const emptyJobs = (over: Partial<JobList> = {}): JobList => jobList({ total_kurus: 0, months: jobList().months.map((m) => ({ ...m, total_kurus: 0 })), jobs: [], ...over });

/** Tekliften açılmış iş, sahibin gözünden. */
export const jobDetail = (over: Partial<JobDetail> = {}): JobDetail => ({
  user: { name: "Ayşe Yılmaz", role: "owner" },
  organization: { name: "Acme Ltd" },
  today: "2026-12-28",
  day_ends_in_seconds: 36_000,
  id: jobId,
  number: "İŞ-003",
  version: 2,
  title: "Enerji İzleme Yazılımı",
  customer: "Atlas Tekstil",
  amount_kurus: 34_000_000,
  status: "active",
  quote: { id: quoteId, number: "TKF-2026-014", rev: 1 },
  plan: { template: "installments", lines: ["2027-01", "2027-02", "2027-03", "2027-04"].map((month) => ({ month, amount_kurus: 8_500_000 })) },
  opened_by: "Aslı Demir",
  opened_on: "2026-12-28",
  cancelled: null,
  actions: { change_plan: true, cancel: false },
  ...over,
});

/** Teklifsiz iş: iptal edilebilir. */
export const directJob = (over: Partial<JobDetail> = {}): JobDetail => jobDetail({ quote: null, actions: { change_plan: true, cancel: true }, ...over });

export const cancelledJob = (over: Partial<JobDetail> = {}): JobDetail =>
  directJob({
    status: "cancelled",
    cancelled: { on: "2026-12-29", by: "Ayşe Yılmaz", reason: "Süre yanlış girildi." },
    actions: { change_plan: false, cancel: false },
    ...over,
  });
