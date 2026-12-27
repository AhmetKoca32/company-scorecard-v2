import { setSession } from "../auth/session";
import { closedList, closedRow, detail, emptyClosedList, lostDetail, quoteId } from "../quotes/fixtures";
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
    [{ operation: "close", input: { outcome: "won", note: "" } }, "close", { outcome: "won", note: "" }],
  ])("%o kendi adresine görülen halle ve anahtarla gider", async (change, path, input) => {
    const fetched = answer([200, { change: { operation: "revise", rev: 1 }, quote: detail() }]);
    expect(await changeQuote(quote, change, "k-1")).toEqual({ kind: "ok", done: { operation: "revise", rev: 1 }, quote: detail() });
    const [url, init] = fetched.mock.calls[0] ?? [];
    expect(url).toBe(`/api/v1/quotes/${quoteId}/${path}`);
    expect(JSON.parse(String(init?.body))).toEqual({ version: 3, ...input });
    expect(init?.headers).toMatchObject({ "Idempotency-Key": "k-1" });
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
