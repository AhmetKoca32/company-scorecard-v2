import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { setSession } from "../auth/session";
import { quoteList } from "./fixtures";
import QuotesPage from "./QuotesPage";

type Answer = () => Promise<Response>;
const reply =
  (status: number, body: unknown = {}): Answer =>
  () =>
    Promise.resolve(new Response(JSON.stringify(body), { status }));
const network: Answer = () => Promise.reject(new TypeError("network"));
const never: Answer = () => new Promise(() => undefined);
const vega = { id: "c1", title: "Vega Lojistik" };
const atlas = { id: "c2", title: "Atlas Tekstil" };
const savedQuote = reply(201, { id: "q9", number: "TKF-2026-009" });

interface Sent {
  path: string;
  key: string;
  body: Record<string, unknown>;
}

/** Yanıtları test sırasında değiştirilebilen sunucu ile formu açar. */
async function openForm(over: Partial<Record<"customers" | "quote" | "customer", Answer>> = {}) {
  const answers = { customers: reply(200, { customers: [vega, atlas] }), quote: savedQuote, customer: reply(201, vega), ...over };
  const sent: Sent[] = [];
  const reads: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init: RequestInit = {}) => {
      const path = url.replace("/api/v1/", "");
      if (init.method !== "POST") {
        reads.push(path);
        return path === "quotes" ? reply(200, quoteList())() : answers.customers();
      }
      const key = (init.headers as Record<string, string>)["Idempotency-Key"] ?? "";
      sent.push({ path, key, body: JSON.parse(String(init.body)) as Record<string, unknown> });
      return path === "quotes" ? answers.quote() : answers.customer();
    }),
  );
  const onExpired = vi.fn();
  render(<QuotesPage onSignOut={vi.fn()} onExpired={onExpired} />);
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "+ Yeni Teklif" }));
  if (!over.customers) await screen.findByRole("option", { name: "Vega Lojistik" });
  return { user, answers, sent, reads, onExpired };
}

const customer = () => screen.getByLabelText<HTMLSelectElement>("Müşteri");
const title = () => screen.getByLabelText<HTMLInputElement>("Başlık");
const amount = () => screen.getByLabelText<HTMLInputElement>("Tutar (₺, KDV hariç)");
const validUntil = () => screen.getByLabelText<HTMLInputElement>("Son geçerlilik tarihi");
const newTitle = () => screen.getByLabelText<HTMLInputElement>("Unvan");
const button = (name: string) => screen.getByRole("button", { name });
const section = () => screen.getByRole("group", { name: "Yeni müşteri" });

async function fill(user: ReturnType<typeof userEvent.setup>) {
  await user.selectOptions(customer(), "c1");
  await user.type(title(), "Depo Otomasyonu");
  await user.type(amount(), "395.000");
}
async function setDate(user: ReturnType<typeof userEvent.setup>, date: string) {
  await user.clear(validUntil());
  if (date) await user.type(validUntil(), date);
}

beforeEach(() => setSession({ accessToken: "t", expiresAt: "x", user: { id: "u", role: "sales", organization: { id: "o" } } }));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
  setSession(null);
});

describe("yeni teklif formu", () => {
  it("müşterileri ada göre listeler; tarih hazır gelir; girilen değerler kuruş olarak gönderilir", async () => {
    const { user, sent } = await openForm();
    expect(screen.getByRole("heading", { level: 1, name: "Yeni teklif" })).toBeInTheDocument();
    expect(Array.from(customer().options, (o) => o.text)).toEqual(["", "Atlas Tekstil", "Vega Lojistik"]);
    expect(validUntil()).toHaveValue("2027-01-26");
    expect(validUntil()).toHaveAccessibleDescription("Bugünden 30 gün sonrası hazır gelir");
    expect(amount()).toHaveAccessibleDescription("Kuruşsuz girin");
    await fill(user);
    await user.click(button("Teklifi kaydet"));
    await screen.findByText("TKF-2026-009 kaydedildi.", { selector: "main *" });
    expect(sent.map((s) => s.body)).toEqual([{ customer_id: "c1", title: "Depo Otomasyonu", amount_kurus: 39_500_000, valid_until: "2027-01-26" }]);
    expect(sent[0]?.key).toMatch(/^[0-9a-f-]{36}$/);
  });

  it("eksik kayıt gönderilmez: her uyarı kendi alanındadır, odak ilk hatalı alana gider, girilenler kalır", async () => {
    const { user, sent } = await openForm();
    await user.type(amount(), "395,50");
    await setDate(user, "2026-12-26");
    await user.click(button("Teklifi kaydet"));
    expect(customer()).toHaveAccessibleDescription("Müşteri seçin.");
    expect(title()).toHaveAccessibleDescription("Başlık girin.");
    expect(amount()).toHaveAccessibleDescription("Tutar 1 ile 999.999.999 arasında olmalı.");
    expect(validUntil()).toHaveAccessibleDescription("Tarih bugün ya da sonrası olmalı.");
    for (const el of [customer(), title(), amount(), validUntil()]) expect(el).toBeInvalid();
    expect(customer()).toHaveFocus();
    expect(amount()).toHaveValue("395,50");
    expect(sent).toEqual([]);

    // yazarken yalnız o alanın uyarısı kalkar, odak yerinde kalır
    await user.type(title(), "De");
    expect(title()).toBeValid();
    expect(title()).toHaveFocus();
    expect(customer()).toBeInvalid();
  });

  it.each([
    ["2026-12-27", null],
    ["2028-12-27", null],
    ["2026-12-26", "Tarih bugün ya da sonrası olmalı."],
    ["2028-12-28", "Tarih en çok iki yıl sonrası olabilir."],
    ["", "Tarih bugün ya da sonrası olmalı."],
  ])("tarih %s: %s", async (date, want) => {
    const { user, sent } = await openForm();
    await fill(user);
    await setDate(user, date);
    await user.click(button("Teklifi kaydet"));
    if (want === null) await waitFor(() => expect(sent).toHaveLength(1));
    else {
      expect(validUntil()).toHaveAccessibleDescription(want);
      expect(validUntil()).toHaveFocus();
      expect(sent).toHaveLength(0);
    }
  });

  it("200 karakterlik başlık kabul edilir, 201 edilmez", async () => {
    const { user, sent } = await openForm();
    await fill(user);
    await user.clear(title());
    await user.click(title());
    await user.paste("ş".repeat(201));
    await user.click(button("Teklifi kaydet"));
    expect(title()).toHaveAccessibleDescription("En çok 200 karakter olabilir.");
    expect(sent).toHaveLength(0);
    await user.type(title(), "{Backspace}");
    await user.click(button("Teklifi kaydet"));
    await waitFor(() => expect(sent).toHaveLength(1));
  });

  it("sunucunun alan reddi aynı metinlerle alanında görünür", async () => {
    const { user } = await openForm({
      customers: reply(200, { customers: [vega] }),
      quote: reply(422, { type: "/problems/invalid-fields", errors: [{ field: "valid_until", code: "past" }] }),
    });
    await screen.findByRole("option", { name: "Vega Lojistik" });
    await fill(user);
    await user.click(button("Teklifi kaydet"));
    await waitFor(() => expect(validUntil()).toHaveFocus());
    expect(validUntil()).toHaveAccessibleDescription("Tarih bugün ya da sonrası olmalı.");
    expect(title()).toHaveValue("Depo Otomasyonu");
  });

  it("kayıt sürerken yeniden gönderilemez ve vazgeçilemez", async () => {
    const { user, sent } = await openForm({ customers: reply(200, { customers: [vega] }), quote: never });
    await screen.findByRole("option", { name: "Vega Lojistik" });
    await fill(user);
    await user.dblClick(button("Teklifi kaydet"));
    expect(button("Teklifi kaydet")).toHaveAttribute("aria-disabled", "true");
    await user.type(title(), "{Enter}");
    await user.click(button("Vazgeç"));
    expect(sent).toHaveLength(1);
    expect(title()).toBeInTheDocument();
  });

  it.each([
    ["sunucu hatası", reply(500)],
    ["ağ hatası", network],
    ["hız sınırı", reply(429)],
  ])("%s: duyurulan hata ve destek kodu; girilenler kalır, yineleme aynı anahtarla gider", async (_, failure) => {
    const { user, sent, answers } = await openForm({ customers: reply(200, { customers: [vega] }), quote: failure });
    await screen.findByRole("option", { name: "Vega Lojistik" });
    await fill(user);
    await user.click(button("Teklifi kaydet"));
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(
      /^Teklif kaydedilemediBir sorun oluştu\. Lütfen tekrar deneyin\. Sorun sürerse destek koduyla bize ulaşın\.Destek kodu: req-[0-9a-f]{8}$/,
    );
    expect([customer().value, title().value, amount().value]).toEqual(["c1", "Depo Otomasyonu", "395.000"]);
    answers.quote = savedQuote;
    await user.click(button("Teklifi kaydet"));
    await screen.findByText("TKF-2026-009 kaydedildi.", { selector: "main *" });
    expect(sent).toHaveLength(2);
    expect(sent[1]).toEqual(sent[0]);
  });

  it("10 saniyede yanıt gelmeyen kayıt hatadır", async () => {
    const { user } = await openForm({ customers: reply(200, { customers: [vega] }), quote: never });
    await screen.findByRole("option", { name: "Vega Lojistik" });
    await fill(user);
    vi.useFakeTimers();
    act(() => button("Teklifi kaydet").click());
    await act(() => vi.advanceTimersByTimeAsync(9_999));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(screen.getByRole("alert")).toHaveTextContent("Teklif kaydedilemedi");
  });

  it("sonraki teklifin anahtarı yenidir", async () => {
    const { user, sent } = await openForm();
    for (const n of [1, 2]) {
      if (n === 2) {
        await user.click(await screen.findByRole("button", { name: "+ Yeni Teklif" }));
        await screen.findByRole("option", { name: "Vega Lojistik" });
      }
      await fill(user);
      await user.click(button("Teklifi kaydet"));
      await screen.findByRole("table");
    }
    expect(sent).toHaveLength(2);
    expect(sent[0]?.key).not.toBe(sent[1]?.key);
  });

  it("Vazgeç kaydetmeden listeye döner; yanıtsız kalan kayıttan sonra liste yeniden istenir", async () => {
    const { user, sent, reads, answers } = await openForm();
    await user.click(button("Vazgeç"));
    expect(screen.getByRole("table")).toBeInTheDocument();
    expect(screen.getByRole("main")).toHaveFocus();
    expect(sent).toEqual([]);
    expect(reads.filter((r) => r === "quotes")).toHaveLength(1);

    answers.quote = network;
    await user.click(button("+ Yeni Teklif"));
    await screen.findByRole("option", { name: "Vega Lojistik" });
    await fill(user);
    await user.click(button("Teklifi kaydet"));
    await screen.findByRole("alert");
    await user.click(button("Vazgeç"));
    await screen.findByRole("table");
    expect(reads.filter((r) => r === "quotes")).toHaveLength(2);
  });

  it("menüdeki Teklif Hattı da Vazgeç gibi listeye döner; kayıt sürerken formu kapatmaz", async () => {
    const { user, sent, reads, answers } = await openForm();
    const menu = screen.getByRole("link", { name: "Teklif Hattı" });
    await user.type(title(), "Depo");
    await user.keyboard("{Meta>}");
    await user.click(menu); // yeni sekmede açar
    await user.keyboard("{/Meta}");
    expect(title()).toHaveValue("Depo");
    await user.click(menu);
    expect(screen.getByRole("table")).toBeInTheDocument();
    expect(screen.getByRole("main")).toHaveFocus();
    expect(sent).toEqual([]);
    expect(reads.filter((r) => r === "quotes")).toHaveLength(1);
    await user.click(menu); // liste açıkken bir şey değişmez
    expect(screen.getByRole("table")).toBeInTheDocument();

    answers.quote = network;
    await user.click(button("+ Yeni Teklif"));
    await screen.findByRole("option", { name: "Vega Lojistik" });
    await fill(user);
    await user.click(button("Teklifi kaydet"));
    await screen.findByRole("alert");
    answers.quote = never;
    await user.click(button("Teklifi kaydet"));
    await user.click(menu);
    expect(title()).toBeInTheDocument();
  });

  it("kayıtta oturum bitmişse kabuğa bildirilir", async () => {
    const { user, onExpired, answers } = await openForm();
    await fill(user);
    answers.quote = reply(401);
    vi.mocked(fetch).mockImplementation((url) => (String(url).endsWith("/refresh") ? reply(401)() : reply(401)()));
    await user.click(button("Teklifi kaydet"));
    await waitFor(() => expect(onExpired).toHaveBeenCalledTimes(1));
  });

  it("bütün alanlara Tab ile sırayla ulaşılır, hepsi etiketlidir", async () => {
    const { user } = await openForm();
    const order = [customer(), button("+ Yeni müşteri"), title(), amount(), validUntil(), button("Teklifi kaydet"), button("Vazgeç")];
    expect(screen.getByRole("main")).toHaveFocus();
    // Tarih alanı tek öğe olarak sayılır; tarayıcıda gün, ay ve yıl arasında da Tab gezer.
    for (const el of order) {
      await user.tab();
      expect(el).toHaveFocus();
    }
    expect(screen.getByRole("main").querySelectorAll("a, button, input, select, textarea")).toHaveLength(order.length);
  });
});

describe("gece açık kalan sekme", () => {
  const tomorrow = quoteList({ today: "2026-12-28", default_valid_until: "2027-01-27", last_valid_until: "2028-12-28" });

  /** Listeyi bugün yükler, gone kadar sonra formu açar; ikinci liste yarınındır. */
  async function openAfter(gone: number) {
    const lists = [quoteList(), tomorrow];
    let listReads = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string) => (url.endsWith("/quotes") ? reply(200, lists[Math.min(listReads++, 1)])() : reply(200, { customers: [vega] })())),
    );
    render(<QuotesPage onSignOut={vi.fn()} onExpired={vi.fn()} />);
    const opener = await screen.findByRole("button", { name: "+ Yeni Teklif" });
    const now = Date.now();
    const clock = vi.spyOn(Date, "now").mockReturnValue(now + gone);
    await userEvent.setup().click(opener);
    await screen.findByRole("option", { name: "Vega Lojistik" });
    clock.mockRestore();
    return () => listReads;
  }

  it.each([
    ["gün bitmişse", 36_000_000],
    ["saat geri alınmışsa", -3_600_000],
  ])("%s form yeni günün tarihleriyle açılır", async (_, gone) => {
    const reads = await openAfter(gone);
    expect(validUntil()).toHaveValue("2027-01-27");
    expect(validUntil()).toHaveAttribute("min", "2026-12-28");
    expect(reads()).toBe(2);
  });

  it("gün bitmemişse liste yeniden istenmez", async () => {
    const reads = await openAfter(30_000_000);
    expect(validUntil()).toHaveValue("2027-01-26");
    expect(reads()).toBe(1);
  });
});

describe("formda müşteri listesi", () => {
  it("yüklenirken söyler ve duyurur", async () => {
    await openForm({ customers: never });
    expect(within(customer()).getByRole("option")).toHaveTextContent("Müşteriler yükleniyor…");
    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("Müşteriler yükleniyor…"));
  });

  it("yüklenemezse hata, destek kodu ve Tekrar dene; girilenler kalır", async () => {
    const { user, answers } = await openForm({ customers: network });
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/^Müşteriler yüklenemediBir sorun oluştu\..*Destek kodu: req-[0-9a-f]{8}$/);
    await user.type(title(), "Depo");
    answers.customers = reply(200, { customers: [vega] });
    await user.click(button("Tekrar dene"));
    expect(await screen.findByRole("option", { name: "Vega Lojistik" })).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(title()).toHaveValue("Depo");
  });
});

describe("yeni müşteri bölümü", () => {
  const yeni = { id: "c9", title: "Yeni A.Ş." };

  it("eklenen müşteri seçili gelir; bütün alanlar gönderilir, etiketler virgülle ayrılır", async () => {
    const { user, sent } = await openForm({ customers: reply(200, { customers: [vega] }), customer: reply(201, yeni) });
    await user.click(button("+ Yeni müşteri"));
    expect(newTitle()).toHaveFocus();
    await user.type(newTitle(), "Yeni A.Ş.");
    await user.type(screen.getByLabelText("İlgili kişi"), "Can");
    await user.type(screen.getByLabelText("Telefon"), "0555");
    await user.type(screen.getByLabelText("E-posta"), "can@yeni.com");
    await user.type(screen.getByLabelText("Etiketler"), " lojistik, İzmir,,lojistik ");
    await user.click(button("Müşteriyi kaydet"));
    await waitFor(() => expect(customer()).toHaveValue("c9"));
    expect(customer()).toHaveFocus();
    expect(customer().selectedOptions[0]?.text).toBe("Yeni A.Ş.");
    expect(sent[0]).toMatchObject({
      path: "customers",
      body: { title: "Yeni A.Ş.", contact_name: "Can", phone: "0555", email: "can@yeni.com", tags: ["lojistik", "İzmir"] },
    });
  });

  it("var olan unvan gösterilir ve seçilir", async () => {
    const { user } = await openForm({ customers: reply(200, { customers: [atlas] }), customer: reply(409, { type: "/problems/title-taken", customer: vega }) });
    await user.click(button("+ Yeni müşteri"));
    await user.type(newTitle(), "VEGA  LOJİSTİK");
    await user.click(button("Müşteriyi kaydet"));
    const pick = await screen.findByRole("button", { name: "Var olan “Vega Lojistik”i seç" });
    expect(newTitle()).toHaveAccessibleDescription("Bu unvanla bir müşteri var: Vega Lojistik");
    expect(newTitle()).toHaveFocus();
    await user.click(pick);
    expect(customer()).toHaveValue("c1");
    expect(screen.queryByRole("group")).not.toBeInTheDocument();
  });

  it("geçersiz alanlar: uyarı alanındadır, odak ilk hatalıya gider, kayıt gitmez", async () => {
    const { user, sent } = await openForm();
    await user.click(button("+ Yeni müşteri"));
    const paste = async (label: string, text: string) => {
      await user.click(screen.getByLabelText(label));
      await user.paste(text);
    };
    await user.click(button("Müşteriyi kaydet"));
    expect(newTitle()).toHaveAccessibleDescription("Unvan girin.");
    expect(newTitle()).toHaveFocus();
    await paste("Unvan", "u".repeat(201));
    await paste("İlgili kişi", "k".repeat(201));
    await paste("Telefon", "5".repeat(51));
    await paste("E-posta", `${"e".repeat(250)}@b.co`);
    await paste("Etiketler", Array.from({ length: 11 }, (_, i) => `e${i}`).join(","));
    await user.click(button("Müşteriyi kaydet"));
    const said = (l: string) => expect(screen.getByLabelText(l));
    said("Unvan").toHaveAccessibleDescription("En çok 200 karakter olabilir.");
    said("İlgili kişi").toHaveAccessibleDescription("En çok 200 karakter olabilir.");
    said("Telefon").toHaveAccessibleDescription("En çok 50 karakter olabilir.");
    said("E-posta").toHaveAccessibleDescription("En çok 254 karakter olabilir.");
    said("Etiketler").toHaveAccessibleDescription("En çok 10 etiket girilebilir; her biri en çok 30 karakter.");
    expect(sent).toEqual([]);
  });

  it("e-postanın biçimini sunucu denetler", async () => {
    const { user } = await openForm({
      customers: reply(200, { customers: [] }),
      customer: reply(422, { type: "/problems/invalid-fields", errors: [{ field: "email", code: "invalid" }] }),
    });
    await user.click(button("+ Yeni müşteri"));
    await user.type(newTitle(), "Yeni");
    await user.type(screen.getByLabelText("E-posta"), "bozuk");
    await user.click(button("Müşteriyi kaydet"));
    await waitFor(() => expect(screen.getByLabelText("E-posta")).toHaveFocus());
    expect(screen.getByLabelText("E-posta")).toHaveAccessibleDescription("Geçerli bir e-posta girin.");
  });

  it("kayıt hatası bölümün içinde duyurulur; Enter müşteriyi yineler, aynı anahtarla; teklif gönderilmez", async () => {
    const { user, sent, answers } = await openForm({ customers: reply(200, { customers: [] }), customer: network });
    await user.click(button("+ Yeni müşteri"));
    await user.type(newTitle(), "Yeni A.Ş.{Enter}");
    expect(await within(section()).findByRole("alert")).toHaveTextContent(/^Müşteri kaydedilemedi.*Destek kodu: req-/);
    expect(newTitle()).toHaveValue("Yeni A.Ş.");
    answers.customer = reply(200, yeni);
    await user.type(newTitle(), "{Enter}");
    await waitFor(() => expect(customer()).toHaveValue("c9"));
    expect(sent.map((s) => s.path)).toEqual(["customers", "customers"]);
    expect(sent[0]?.key).toBe(sent[1]?.key);
  });

  it("çift tıklama tek müşteri gönderir", async () => {
    const { user, sent } = await openForm({ customers: reply(200, { customers: [] }), customer: never });
    await user.click(button("+ Yeni müşteri"));
    await user.type(newTitle(), "Yeni");
    await user.dblClick(button("Müşteriyi kaydet"));
    expect(sent).toHaveLength(1);
    expect(button("Müşteriyi kaydet")).toHaveAttribute("aria-disabled", "true");
  });

  it("aynı formda iki müşteri eklenebilir: ikinci kaydın anahtarı yenidir ve teklifinki ikisinden de farklıdır", async () => {
    const { user, sent, answers } = await openForm({ customers: reply(200, { customers: [] }), customer: reply(201, yeni) });
    await user.click(button("+ Yeni müşteri"));
    await user.type(newTitle(), "Yeni A.Ş.");
    await user.click(button("Müşteriyi kaydet"));
    await waitFor(() => expect(customer()).toHaveValue("c9"));
    answers.customer = reply(201, vega);
    await user.click(button("+ Yeni müşteri"));
    expect(newTitle()).toHaveValue("");
    await user.type(newTitle(), "Vega Lojistik");
    await user.click(button("Müşteriyi kaydet"));
    await waitFor(() => expect(customer()).toHaveValue("c1"));
    await user.type(title(), "T");
    await user.type(amount(), "1");
    await user.click(button("Teklifi kaydet"));
    await waitFor(() => expect(sent).toHaveLength(3));
    expect(new Set(sent.map((s) => s.key)).size).toBe(3);
  });

  it("değiştirilip yinelenen kayıtta ilk müşteri seçilir ve söylenir", async () => {
    const { user } = await openForm({ customers: reply(200, { customers: [] }), customer: reply(409, { type: "/problems/already-saved", customer: vega }) });
    await user.click(button("+ Yeni müşteri"));
    await user.type(newTitle(), "Vega");
    await user.click(button("Müşteriyi kaydet"));
    await waitFor(() => expect(customer()).toHaveValue("c1"));
    const text = "Bu müşteri ilk denemede kaydedilmiş: Vega Lojistik. Son değişiklikleriniz kaydedilmedi.";
    expect(within(screen.getByRole("main")).getByText(text)).toBeVisible();
    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent(text));
  });

  it("bölüm açıkken teklif kaydedilmez; Vazgeç yalnız bölümü kapatır ve seçimi korur", async () => {
    const { user, sent } = await openForm();
    await fill(user);
    await user.click(button("+ Yeni müşteri"));
    await user.click(button("Teklifi kaydet"));
    expect(newTitle()).toHaveAccessibleDescription("Müşteri seçin.");
    expect(newTitle()).toHaveFocus();
    expect(sent).toEqual([]);
    await user.click(within(section()).getByRole("button", { name: "Vazgeç" }));
    expect(customer()).toHaveValue("c1");
    expect(customer()).toBeValid();
    expect(customer()).toHaveFocus();
    expect(title()).toHaveValue("Depo Otomasyonu");
  });
});
