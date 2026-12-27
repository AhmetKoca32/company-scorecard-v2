import { setSession } from "../auth/session";
import { loadCustomers, loadQuotes, saveCustomer, saveQuote } from "./quotes";
import { quoteList } from "../quotes/fixtures";

const answer = (status: number, body: unknown) =>
  vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(JSON.stringify(body), { status }))));
const error = { kind: "error", requestId: expect.stringMatching(/^req-/) as string };
const quote = { customer_id: "c1", title: "T", amount_kurus: 100, valid_until: "2027-01-26" };
const customer = { title: "T", contact_name: "", phone: "", email: "", tags: [] };

beforeEach(() => setSession({ accessToken: "t", expiresAt: "x", user: { id: "u", role: "owner", organization: { id: "o" } } }));
afterEach(() => {
  vi.unstubAllGlobals();
  setSession(null);
});

describe("teklif istekleri", () => {
  it("listeyi verir", async () => {
    answer(200, quoteList());
    expect(await loadQuotes()).toEqual({ kind: "ok", list: quoteList() });
  });

  it.each([
    ["toplam yok", { total_kurus: undefined }],
    ["grup eksik", { expiry: [] }],
    ["satır bozuk", { quotes: [{ id: "q" }] }],
    ["satırlar yok", { quotes: null }],
    ["tarih yok", { today: "" }],
  ])("%s: hata sayılır, boş liste gibi görünmez", async (_, over) => {
    answer(200, { ...quoteList(), ...over });
    expect(await loadQuotes()).toEqual(error);
  });

  it("bilinmeyen durumdaki teklif hatadır", async () => {
    const list = quoteList();
    answer(200, { ...list, quotes: [{ ...list.quotes[0], status: "sent" }] });
    expect(await loadQuotes()).toEqual(error);
  });

  it("403 hatadır", async () => {
    answer(403, {});
    expect(await loadQuotes()).toEqual(error);
    expect(await loadCustomers()).toEqual(error);
  });

  it("müşterileri verir; bozuk gövde hatadır", async () => {
    answer(200, { customers: [{ id: "c1", title: "Vega" }] });
    expect(await loadCustomers()).toEqual({ kind: "ok", customers: [{ id: "c1", title: "Vega" }] });
    answer(200, {});
    expect(await loadCustomers()).toEqual(error);
  });

  it.each([200, 201])("%i kayıt başarılıdır", async (status) => {
    answer(status, { id: "q1", number: "TKF-2026-001" });
    expect(await saveQuote(quote, "k")).toEqual({ kind: "ok", saved: { id: "q1", number: "TKF-2026-001" } });
    answer(status, { id: "c1", title: "Vega" });
    expect(await saveCustomer(customer, "k")).toEqual({ kind: "ok", saved: { id: "c1", title: "Vega" } });
  });

  it("409: ilk denemede kaydedilen kayıt ve var olan unvan ayrılır", async () => {
    answer(409, { type: "/problems/already-saved", quote: { id: "q1", number: "TKF-2026-001" } });
    expect(await saveQuote(quote, "k")).toMatchObject({ kind: "differs", saved: { number: "TKF-2026-001" } });
    answer(409, { type: "/problems/already-saved", customer: { id: "c1", title: "Vega" } });
    expect(await saveCustomer(customer, "k")).toMatchObject({ kind: "differs" });
    answer(409, { type: "/problems/title-taken", customer: { id: "c1", title: "Vega" } });
    expect(await saveCustomer(customer, "k")).toMatchObject({ kind: "exists", saved: { title: "Vega" } });
  });

  it("422 alanlara dağılır; tanınmayan alan kayıt hatasıdır", async () => {
    answer(422, { type: "/problems/invalid-fields", errors: [{ field: "title", code: "too_long" }] });
    expect(await saveQuote(quote, "k")).toEqual({ kind: "invalid", errors: { title: "too_long" } });
    answer(422, { type: "/problems/invalid-fields", errors: [{ field: "baska", code: "x" }] });
    expect(await saveQuote(quote, "k")).toEqual(error);
    expect(await saveCustomer(customer, "k")).toEqual(error);
  });

  it.each([400, 404, 429, 500])("%i kayıt hatasıdır", async (status) => {
    answer(status, { type: "/problems/x" });
    expect(await saveQuote(quote, "k")).toEqual(error);
    expect(await saveCustomer(customer, "k")).toEqual(error);
  });
});
