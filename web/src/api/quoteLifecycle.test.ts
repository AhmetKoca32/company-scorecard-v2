import { setSession } from "../auth/session";
import { closedList, closedRow, detail, emptyClosedList, lostDetail, quoteId } from "../quotes/fixtures";
import { changeQuoteJob, type QuoteJobChange } from "./jobs";
import { changeQuote, loadClosed, loadQuote, type Change } from "./quoteLifecycle";

function answer(...replies: Array<[status: number, body: unknown]>) {
  const mock = vi.fn<(url: string, init?: RequestInit) => Promise<Response>>(() => {
    const [status, body] = replies.length > 1 ? (replies.shift() ?? [500, {}]) : (replies[0] ?? [500, {}]);
    return Promise.resolve(new Response(JSON.stringify(body), { status }));
  });
  vi.stubGlobal("fetch", mock);
  return mock;
}
const error = { kind: "error", requestId: expect.stringMatching(/^req-/) as string };
const quote = { id: quoteId, version: 3 };
const revise: Change = { operation: "revise", input: { amount_kurus: 100, valid_until: "2027-01-26", note: "n" } };

beforeEach(() => setSession({ accessToken: "t", expiresAt: "x", user: { id: "u", role: "owner", organization: { id: "o" } } }));
afterEach(() => {
  vi.unstubAllGlobals();
  setSession(null);
});

describe("ayrıntı isteği", () => {
  it("açık ve sonuçlanmış teklifi verir", async () => {
    const fetched = answer([200, detail()]);
    expect(await loadQuote(quoteId)).toEqual({ kind: "ok", quote: detail() });
    expect(fetched.mock.calls[0]?.[0]).toBe(`/api/v1/quotes/${quoteId}`);
    answer([200, lostDetail()]);
    expect(await loadQuote(quoteId)).toEqual({ kind: "ok", quote: lostDetail() });
  });

  it("olmayan teklif bulunamadıdır; biçimi bozuk kimlikle istek yapılmaz", async () => {
    answer([404, { type: "/problems/not-found" }]);
    expect(await loadQuote(quoteId)).toEqual({ kind: "missing" });
    answer([404, {}]); // sunucunun kendi yanıtı değil
    expect(await loadQuote(quoteId)).toEqual(error);
    const fetched = answer([200, detail()]);
    for (const id of ["closed", "..", "q1", `${quoteId}/send`]) expect(await loadQuote(id)).toEqual({ kind: "missing" });
    expect(fetched).not.toHaveBeenCalled();
  });

  it.each([
    ["bilinmeyen durum", { status: "archived" }],
    ["açık teklifte kalan süre yok", { days_left: null }],
    ["açık teklifte sonuç var", { closing: lostDetail().closing }],
    ["sonuçlanmışta sonuç yok", { status: "won", days_left: null }],
    ["sürüm yok", { revisions: [] }],
    ["bozuk sürüm", { revisions: [{ rev: 0 }] }],
    ["bilinmeyen işlem", { actions: { send: true, revise: true, outcomes: ["reopened"] } }],
    ["gördüğü hal yok", { version: undefined }],
    ["işin sürümü yok", { job: { id: "j", number: "İŞ-001" } }],
    ["geri alma bilgisi eksik", { undone: { on: "2026-12-28" } }],
    ["iş işlemleri yok", { actions: { send: true, revise: true, outcomes: [] } }],
  ])("%s: hatadır", async (_, over) => {
    answer([200, { ...detail(), ...over }]);
    expect(await loadQuote(quoteId)).toEqual(error);
  });

  it.each([403, 429, 500])("%i hatadır", async (status) => {
    answer([status, { type: "/problems/x" }]);
    expect(await loadQuote(quoteId)).toEqual(error);
  });
});

describe("işlem isteği", () => {
  it.each<[Change, string, Record<string, unknown>]>([
    [{ operation: "send" }, "send", {}],
    [revise, "revisions", { amount_kurus: 100, valid_until: "2027-01-26", note: "n" }],
    [{ operation: "close", input: { outcome: "abandoned", note: "" } }, "close", { outcome: "abandoned", note: "" }],
  ])("%o kendi adresine görülen halle ve anahtarla gider", async (change, path, input) => {
    const fetched = answer([200, { change: { operation: "revise", rev: 1 }, quote: detail() }]);
    expect(await changeQuote(quote, change, "k-1")).toEqual({ kind: "ok", done: { operation: "revise", rev: 1 }, quote: detail() });
    const [url, init] = fetched.mock.calls[0] ?? [];
    expect(url).toBe(`/api/v1/quotes/${quoteId}/${path}`);
    expect(JSON.parse(String(init?.body))).toEqual({ version: 3, ...input });
    expect(init?.headers).toMatchObject({ "Idempotency-Key": "k-1" });
  });

  const plan = { template: "single", start: "2027-01" } as const;
  const job = { id: "01900000-0000-7000-8000-000000000103", number: "İŞ-003" };
  const ref = { id: quoteId, number: "TKF-2026-013" };
  const win: QuoteJobChange = { operation: "win", input: { note: "", plan } };
  it.each<[QuoteJobChange, string, Record<string, unknown>]>([
    [win, "win", { note: "", plan }],
    [{ operation: "open_job", input: { plan } }, "job", { plan }],
    [{ operation: "undo", input: { job: { id: job.id, version: 2 }, reason: "r" } }, "undo-win", { job: { id: job.id, version: 2 }, reason: "r" }],
    [{ operation: "undo", input: { job: null, reason: "r" } }, "undo-win", { job: null, reason: "r" }],
  ])("işle birlikte: %o kendi adresine görülen halle ve anahtarla gider", async (change, path, input) => {
    const fetched = answer([200, { job, quote: ref }]);
    expect(await changeQuoteJob(quote, change, "k-1")).toEqual({ kind: "ok", job, quote: ref });
    const [url, init] = fetched.mock.calls[0] ?? [];
    expect(url).toBe(`/api/v1/quotes/${quoteId}/${path}`);
    expect(JSON.parse(String(init?.body))).toEqual({ version: 3, ...input });
    expect(init?.headers).toMatchObject({ "Idempotency-Key": "k-1" });
  });

  it("işle birlikte: ret nedenleri ayrılır, işsiz kazanma yanıtı hatadır", async () => {
    for (const type of ["job-changed", "quote-changed", "transition-not-allowed", "already-saved"]) {
      answer([409, { type: `/problems/${type}` }]);
      expect(await changeQuoteJob(quote, win, "k")).toEqual({ kind: "changed" });
    }
    answer([409, { type: "/problems/has-collections" }]);
    expect(await changeQuoteJob(quote, win, "k")).toEqual({ kind: "collected" });
    answer([404, { type: "/problems/not-found" }]);
    expect(await changeQuoteJob(quote, win, "k")).toEqual({ kind: "missing" });
    const refused = (field: string): [number, unknown] => [422, { type: "/problems/invalid-fields", errors: [{ field, code: "repeated" }] }];
    answer(refused("plan.lines.1.month"));
    expect(await changeQuoteJob(quote, win, "k")).toEqual({ kind: "invalid", errors: { "plan.lines.1.month": "repeated" } });
    for (const bad of [refused("reason"), refused("plan.lines.x.month"), [200, { job: null, quote: ref }] as [number, unknown], [403, { type: "/problems/forbidden" }] as [number, unknown]]) {
      answer(bad);
      expect(await changeQuoteJob(quote, win, "k")).toEqual(error);
    }
  });

  it("değişmiş, bulunamayan ve alanı reddedilen işlem ayrılır", async () => {
    for (const type of ["/problems/quote-changed", "/problems/transition-not-allowed"]) {
      answer([409, { type }]);
      expect(await changeQuote(quote, revise, "k")).toEqual({ kind: "changed" });
    }
    answer([404, { type: "/problems/not-found" }]);
    expect(await changeQuote(quote, revise, "k")).toEqual({ kind: "missing" });
    answer([422, { type: "/problems/invalid-fields", errors: [{ field: "note", code: "required" }] }]);
    expect(await changeQuote(quote, revise, "k")).toEqual({ kind: "invalid", errors: { note: "required" } });
  });

  it.each<[string, number, unknown]>([
    ["tanınmayan alan", 422, { type: "/problems/invalid-fields", errors: [{ field: "baska", code: "x" }] }],
    ["başka 409", 409, { type: "/problems/already-saved" }],
    ["yetki yok", 403, { type: "/problems/forbidden" }],
    ["hız sınırı", 429, {}],
    ["bozuk başarı", 200, { quote: detail() }],
  ])("%s hatadır", async (_, status, body) => {
    answer([status, body]);
    expect(await changeQuote(quote, revise, "k")).toEqual(error);
  });
});

describe("sonuçlanan listesi isteği", () => {
  it("seçilen dönemi ister; dönem yoksa bu çeyrek gelir", async () => {
    const fetched = answer([200, closedList({ quarter: "2026-Q3" })]);
    expect(await loadClosed("2026-Q3")).toMatchObject({ kind: "ok", list: { quarter: "2026-Q3" } });
    answer([200, emptyClosedList()]);
    expect(await loadClosed(null)).toEqual({ kind: "ok", list: emptyClosedList() });
    expect(fetched.mock.calls.map((c) => c[0])).toEqual(["/api/v1/quotes/closed?quarter=2026-Q3"]);
  });

  it.each<[string, number, unknown]>([
    ["sunucunun reddettiği", 400, {}],
    ["seçilemeyen", 200, emptyClosedList({ quarter: "2031-Q1" })],
  ])("%s dönem yerine bu çeyrek istenir", async (_, status, body) => {
    const fetched = answer([status, body], [200, closedList()]);
    expect(await loadClosed("2031-Q1")).toEqual({ kind: "ok", list: closedList() });
    expect(fetched.mock.calls.map((c) => c[0])).toEqual(["/api/v1/quotes/closed?quarter=2031-Q1", "/api/v1/quotes/closed"]);
  });

  it.each([
    ["oran yok", { win_rate: undefined }],
    ["dönem listesi boş", { quarters: [] }],
    ["bozuk dönem", { quarter: "2026-Q5" }],
    ["toplam yok", { lost: undefined }],
    ["açık durumdaki satır", { quotes: [{ ...closedRow(), outcome: "sent" }] }],
  ])("%s: hatadır", async (_, over) => {
    answer([200, { ...closedList(), ...over }]);
    expect(await loadClosed(null)).toEqual(error);
  });

  it("dönemsiz istekte 400 hatadır, yinelenmez", async () => {
    const fetched = answer([400, {}]);
    expect(await loadClosed(null)).toEqual(error);
    expect(fetched).toHaveBeenCalledTimes(1);
  });
});
