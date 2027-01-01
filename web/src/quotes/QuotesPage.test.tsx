import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { QuoteList } from "../api/quotes";
import { setSession } from "../auth/session";
import { emptyList, quoteList, row } from "./fixtures";
import QuotesPage from "./QuotesPage";

const ok = (body: unknown = quoteList()) => Promise.resolve(new Response(JSON.stringify(body), { status: 200 }));
const never = () => new Promise<Response>(() => undefined);

function show(fetchImpl: typeof fetch) {
  const onSignOut = vi.fn();
  const onExpired = vi.fn();
  const fetchMock = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchMock);
  render(<QuotesPage onSignOut={onSignOut} onExpired={onExpired} />);
  return { onSignOut, onExpired, fetchMock };
}
async function showList(over: Partial<QuoteList> = {}) {
  const r = show(() => ok(quoteList(over)));
  await screen.findByRole("table");
  return r;
}
const cells = () =>
  screen
    .getAllByRole("row")
    .slice(1)
    .map((r) => within(r).getAllByRole("cell").map((c) => c.textContent));
const announced = (text: string) => vi.waitFor(() => expect(screen.getByRole("status")).toHaveTextContent(text));

beforeEach(() => setSession({ accessToken: "t", expiresAt: "x", user: { id: "u", role: "owner", organization: { id: "o" } } }));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
  setSession(null);
});

describe("Teklif Hattı listesi", () => {
  it("bütün alanları sunucunun verdiği sırayla gösterir", async () => {
    await showList();
    expect(screen.getByRole("heading", { level: 1, name: "Teklif Hattı" })).toBeInTheDocument();
    expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual(["Teklif", "Müşteri", "Tutar", "Durum", "Geçerlilik", "Yaş"]);
    expect(cells()).toEqual([
      ["Depo Otomasyon SistemiTKF-2026-006 · R0", "Vega Lojistik", "₺395.000", "Taslak", "26.01.202730 gün kaldı", "Bugün"],
      ["Saha Veri ToplamaTKF-2026-003 · R0", "Meridyen Tarım", "₺260.000", "Taslak", "31.12.20264 gün kaldı", "12 g"],
      ["Kontrol PaneliTKF-2026-002 · R0", "Liman İşletmesi", "₺285.000", "Taslak", "27.12.2026Bugün bitiyor", "19 g"],
      ["Hat ModernizasyonuTKF-2026-001 · R0", "Doruk Gıda", "₺720.000", "Taslak", "24.12.2026Süresi doldu", "33 g"],
    ]);
  });

  it("durum adıyla yazılır, son sürüm görünür, teklifin adı ayrıntıya götürür", async () => {
    await showList({ quotes: [row({ status: "sent", rev: 1 }), row({ id: "b", title: "B", status: "revising", rev: 12 })] });
    expect(cells().map((c) => [c[0], c[3]])).toEqual([
      ["Depo Otomasyon SistemiTKF-2026-006 · R1", "Gönderildi"],
      ["BTKF-2026-006 · R12", "Revizyonda"],
    ]);
    expect(screen.getByRole("link", { name: "B" })).toHaveAttribute("href", "#teklif/b");
  });

  it("iki görünüm vardır, açık olan seçilidir", async () => {
    await showList();
    const views = within(screen.getByRole("navigation", { name: "Görünüm" })).getAllByRole("link");
    expect(views.map((l) => [l.textContent, l.getAttribute("href"), l.getAttribute("aria-current")])).toEqual([
      ["Açık", "#teklif-hatti", "page"],
      ["Sonuçlanan", "#teklif-hatti/sonuclanan", null],
    ]);
  });

  it("başlıkta toplam ve adet; üst bantta ad, rol ve şirket vardır", async () => {
    await showList();
    expect(screen.getByText("Açık teklif toplamı")).toBeInTheDocument();
    expect(screen.getByText("₺1.660.000")).toBeInTheDocument();
    expect(screen.getByText("4 açık teklif · tüm tutarlar KDV hariç")).toBeInTheDocument();
    for (const t of ["Ayşe Yılmaz", "Sahip", "Acme Ltd"]) expect(within(screen.getByRole("banner")).getByText(t)).toBeInTheDocument();
  });

  it("satışta toplam kendi tekliflerinindir", async () => {
    await showList({ own_only: true });
    expect(screen.getByText("Açık tekliflerimin toplamı")).toBeInTheDocument();
    expect(screen.queryByText("Açık teklif toplamı")).not.toBeInTheDocument();
  });

  it.each([
    [99_999_999, "₺99.999.999", false],
    [100_000_000, "₺100.000.000", true],
    [5_999_999_994, "₺5.999.999.994", true],
  ])("%i TL toplam tam yazılır; yüz milyondan itibaren küçülür", async (tl, text, long) => {
    await showList({ total_kurus: tl * 100 });
    expect(screen.getByText(text).classList.contains("q-long")).toBe(long);
  });

  it("finansta + Yeni Teklif yoktur, boş liste metni de farklıdır", async () => {
    show(() => ok(emptyList({ may_open: false, user: { name: "M", role: "finance" } })));
    expect(await screen.findByText("Teklif açıldığında burada görünür.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "+ Yeni Teklif" })).not.toBeInTheDocument();
  });

  it("kalan gün ve yaş yazımı", async () => {
    await showList({ quotes: [row({ days_left: 1, age_days: 1 }), row({ id: "b", days_left: -1, age_days: 0 })] });
    expect(cells().map((c) => c.slice(4))).toEqual([
      ["26.01.20271 gün kaldı", "1 g"],
      ["26.01.2027Süresi doldu", "Bugün"],
    ]);
  });
});

describe("kalan süreye göre tutar", () => {
  const chart = () => screen.getByRole("region", { name: "Kalan süreye göre tutar" });

  it("her grup adı, kısa tutarı ve adediyle yazar; tam tutar ekran okuyucuya okunur", async () => {
    await showList();
    const items = within(chart()).getAllByRole("listitem");
    const read = items.map((li) => {
      const copy = li.cloneNode(true) as HTMLElement;
      copy.querySelectorAll("[aria-hidden=true]").forEach((e) => e.remove());
      return Array.from(copy.children, (c) => c.textContent);
    });
    expect(read).toEqual([
      ["₺720.000", "Süresi doldu", "1 teklif"],
      ["₺545.000", "7 gün içinde", "2 teklif"],
      ["₺0", "8–14 gün", "0 teklif"],
      ["₺395.000", "15 gün ve üstü", "1 teklif"],
    ]);
    expect(items.map((li) => li.querySelector("b > [aria-hidden]")?.textContent)).toEqual(["₺720K", "₺545K", "₺0", "₺395K"]);
  });

  it("çubuk boyu tutarla orantılıdır; boş grubun çubuğu yoktur", async () => {
    await showList();
    const share = within(chart())
      .getAllByRole("listitem")
      .map((li) => li.querySelector<HTMLElement>(".q-bar")?.style.getPropertyValue("--share"));
    expect(share[2]).toBeUndefined();
    expect([share[0], share[1], share[3]].map(Number)).toEqual([1, 545 / 720, 395 / 720]);
  });

  it("uyarı cümlesi yalnız 7 gün içinde biten teklif varken görünür", async () => {
    await showList();
    const sentence = screen.getByText("₺545.000", { selector: ".q-soon b" }).parentElement;
    expect(sentence).toHaveTextContent(/^₺545\.000 tutarında 2 teklifin süresi 7 gün içinde bitiyor\.$/);
  });

  it("7 gün içinde biten teklif yoksa uyarı cümlesi yoktur", async () => {
    await showList({ expiry: quoteList().expiry.map((g) => (g.group === "within_7" ? { ...g, total_kurus: 0, count: 0 } : g)) });
    expect(screen.queryByText(/gün içinde bitiyor/)).not.toBeInTheDocument();
  });
});

describe("listenin durumları", () => {
  it("teklif yokken boş durum gösterilir; toplam ve grafik yoktur", async () => {
    show(() => ok(emptyList()));
    expect(await screen.findByRole("heading", { name: "Henüz teklif yok" })).toBeInTheDocument();
    expect(screen.getByText("İlk teklifinizi açın; tutarı karnedeki “Açık teklif hattı”na yansır.")).toBeInTheDocument();
    expect(screen.getByText("Tüm tutarlar KDV hariç")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "+ Yeni Teklif" })).toBeInTheDocument();
    expect(screen.queryByText("Açık teklif toplamı")).not.toBeInTheDocument();
    expect(screen.queryByText("Kalan süreye göre tutar")).not.toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("açık teklif yokken sonuçlanan varsa bunu söyler", async () => {
    show(() => ok(emptyList({ has_closed: true })));
    expect(await screen.findByRole("heading", { name: "Açık teklif yok" })).toBeInTheDocument();
    expect(screen.getByText("Kapanan teklifler “Sonuçlanan” görünümündedir.")).toBeInTheDocument();
    expect(screen.queryByText("Henüz teklif yok")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "+ Yeni Teklif" })).toBeInTheDocument();
  });

  it("veri gelene dek yükleniyor durumunu gösterir ve duyurur", async () => {
    let answer: (r: Response) => void = () => undefined;
    show(() => new Promise((r) => (answer = r)));
    expect(within(screen.getByRole("main")).getByText("Teklifler yükleniyor…")).toBeVisible();
    await announced("Teklifler yükleniyor…");
    expect(screen.queryByRole("button", { name: "+ Yeni Teklif" })).not.toBeInTheDocument();
    await act(async () => answer(await ok()));
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
    expect(screen.queryByText("Teklifler yükleniyor…")).not.toBeInTheDocument();
  });

  it.each([
    ["sunucu hatası", () => Promise.resolve(new Response("{}", { status: 500 }))],
    ["yetki reddi", () => Promise.resolve(new Response("{}", { status: 403 }))],
    ["ağ hatası", () => Promise.reject(new TypeError("network"))],
  ])("%s: duyurulan hata ve destek kodu; Tekrar dene yeniden ister", async (_, failure) => {
    const { fetchMock } = show(failure);
    const alert = await screen.findByRole("alert");
    expect(within(alert).getByRole("heading", { name: "Teklifler yüklenemedi" })).toBeInTheDocument();
    expect(alert).toHaveTextContent("Bir sorun oluştu. Lütfen tekrar deneyin. Sorun sürerse destek koduyla bize ulaşın.");
    const sent = (fetchMock.mock.calls[0]?.[1]?.headers as Record<string, string>)["X-Request-Id"];
    expect(alert).toHaveTextContent(`Destek kodu: ${sent}`);
    fetchMock.mockImplementation(() => ok());
    await userEvent.setup().click(screen.getByRole("button", { name: "Tekrar dene" }));
    expect(await screen.findByRole("table")).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(screen.getByRole("main")).toHaveFocus();
  });

  it("10 saniyede yanıt gelmezse hata gösterir", async () => {
    vi.useFakeTimers();
    show(never);
    await act(() => vi.advanceTimersByTimeAsync(9_999));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(screen.getByRole("alert")).toHaveTextContent("Teklifler yüklenemedi");
  });

  it("oturum yenilenemezse kabuğa bildirir", async () => {
    const { onExpired } = show(() => Promise.resolve(new Response("{}", { status: 401 })));
    await vi.waitFor(() => expect(onExpired).toHaveBeenCalledTimes(1));
  });

  it("etkileşimli öğelere Tab ile sırayla ulaşılır, hepsi etiketlidir", async () => {
    await showList();
    const user = userEvent.setup();
    const order = [
      screen.getByRole("link", { name: "Karne" }),
      screen.getByRole("link", { name: "Teklif Hattı" }),
      screen.getByRole("link", { name: "İşler ve Gelir" }),
      screen.getByRole("button", { name: "Çıkış" }),
      screen.getByRole("button", { name: "+ Yeni Teklif" }),
      screen.getByRole("link", { name: "Açık" }),
      screen.getByRole("link", { name: "Sonuçlanan" }),
      screen.getByRole("region", { name: "Teklif Hattı" }), // dar ekranda kayan tablo
      ...quoteList().quotes.map((q) => screen.getByRole("link", { name: q.title })),
    ];
    for (const el of order) {
      await user.tab();
      expect(el).toHaveFocus();
    }
    expect(document.querySelectorAll("a, button, input, select, textarea, [tabindex='0']")).toHaveLength(order.length);
  });
});

describe("kayıttan sonra liste", () => {
  /** Formu doldurup kaydeder; save teklif kaydının yanıtıdır. */
  async function saveOne(save: () => Promise<Response>, afterwards: () => Promise<Response>) {
    let saved = false;
    show((url, init) => {
      if (String(url).endsWith("/customers")) return ok({ customers: [{ id: "c1", title: "Vega Lojistik" }] });
      if (init?.method === "POST") {
        saved = true;
        return save();
      }
      return saved ? afterwards() : ok(emptyList());
    });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "+ Yeni Teklif" }));
    await screen.findByRole("option", { name: "Vega Lojistik" });
    await user.selectOptions(screen.getByLabelText("Müşteri"), "c1");
    await user.type(screen.getByLabelText("Başlık"), "Depo");
    await user.type(screen.getByLabelText("Tutar (₺, KDV hariç)"), "395.000");
    await user.click(screen.getByRole("button", { name: "Teklifi kaydet" }));
  }
  const created = () => Promise.resolve(new Response(JSON.stringify({ id: "q6", number: "TKF-2026-006" }), { status: 201 }));

  it("başarı mesajı kimliği gösterir ve duyurulur; yeni teklif en üsttedir", async () => {
    await saveOne(created, () => ok());
    await screen.findByRole("table");
    expect(within(screen.getByRole("main")).getByText("TKF-2026-006 kaydedildi.")).toBeVisible();
    await announced("TKF-2026-006 kaydedildi.");
    expect(cells()[0]?.[0]).toContain("TKF-2026-006");
    expect(screen.queryByRole("heading", { name: "Yeni teklif" })).not.toBeInTheDocument();
  });

  it("kayıttan sonra liste yüklenemezse kaydedildiği yine söylenir", async () => {
    await saveOne(created, () => Promise.reject(new TypeError("network")));
    expect(await screen.findByRole("alert")).toHaveTextContent("Teklifler yüklenemedi");
    expect(within(screen.getByRole("main")).getByText("TKF-2026-006 kaydedildi.")).toBeVisible();
  });

  it("değiştirilip yinelenen kayıtta ilk kayıt gösterilir, değişikliğin kaydedilmediği söylenir", async () => {
    const body = { type: "/problems/already-saved", quote: { id: "q6", number: "TKF-2026-006" } };
    await saveOne(
      () => Promise.resolve(new Response(JSON.stringify(body), { status: 409 })),
      () => ok(),
    );
    await screen.findByRole("table");
    const text = "Bu teklif ilk denemede kaydedilmiş: TKF-2026-006. Son değişiklikleriniz kaydedilmedi.";
    expect(within(screen.getByRole("main")).getByText(text)).toBeVisible();
    await announced(text);
  });
});
