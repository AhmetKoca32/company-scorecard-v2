import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { setSession } from "../auth/session";
import ScorecardPage from "./ScorecardPage";
import { expenses } from "./labels";

const card = {
  user: { name: "Ayşe Yılmaz", role: "sales" },
  organization: { name: "Acme Ltd" },
  period: { year: 2027, quarter: 1, month: "2027-01" },
  heroes: { quarter_target: null, open_quotes: null, month_net: null, overdue: null },
  target_chart: [],
  overdue_collections: [],
  expense_breakdown: [],
};
const ok = (body: unknown = card) => Promise.resolve(new Response(JSON.stringify(body), { status: 200 }));
const never = () => new Promise<Response>(() => undefined);

function show(fetchImpl: typeof fetch) {
  const onSignOut = vi.fn();
  const onExpired = vi.fn();
  const fetchMock = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchMock);
  render(<ScorecardPage onSignOut={onSignOut} onExpired={onExpired} />);
  return { onSignOut, onExpired, fetchMock };
}
/** Yalnız veri gelince görünen bir metin; "Çeyreğin durumu" yüklenirken de vardır. */
const loaded = () => screen.findByText("Açık teklif hattı");
/** Yükleniyor metni duyuru bölgesine yazıldı. */
const announced = () => vi.waitFor(() => expect(screen.getByRole("status")).toHaveTextContent(/^Karne yükleniyor…$/));
const sentId = (init?: RequestInit) => (init?.headers as Record<string, string>)["X-Request-Id"];

beforeEach(() => setSession({ accessToken: "t", expiresAt: "x", user: { id: "u", role: "sales", organization: { id: "o" } } }));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
  setSession(null);
});

describe("Karne ekranı", () => {
  it("başlıkta ad, rol, şirket, çeyrek ve Çıkış bulunur", async () => {
    show(() => ok());
    const bar = await screen.findByRole("banner");
    expect(await within(bar).findByText("Karne — 2027 Q1")).toBeInTheDocument();
    for (const t of ["Ayşe Yılmaz", "Satış", "Acme Ltd"]) expect(within(bar).getByText(t)).toBeInTheDocument();
    expect(within(bar).getByRole("button", { name: "Çıkış" })).toBeInTheDocument();
  });

  it("baş harf rozeti yoktur; ad, rol ve şirket bir kez yazılır", async () => {
    show(() => ok());
    const bar = await screen.findByRole("banner");
    await within(bar).findByText("Ayşe Yılmaz");
    expect(document.querySelector(".sc-avatar")).toBeNull();
    expect(screen.queryByText("AY")).not.toBeInTheDocument();
    for (const t of ["Ayşe Yılmaz", "Satış", "Acme Ltd"]) expect(screen.getAllByText(t)).toHaveLength(1);
  });

  it("menünün başında logo ve ürün adı vardır; logo okunmaz, bağlantı değildir", async () => {
    show(() => ok());
    const brand = within(screen.getByRole("navigation", { name: "Ana menü" })).getByText("Şirket Karnesi");
    expect(brand.closest("a")).toBeNull();
    expect(brand.parentElement?.querySelector("svg")).toHaveAttribute("aria-hidden", "true");
    await loaded();
  });

  it("gider başlığında ayın adı normal yazılır", () => {
    const names = Array.from({ length: 12 }, (_, i) => expenses(`2027-${String(i + 1).padStart(2, "0")}`).replace("Gider dağılımı — ", ""));
    expect(names).toEqual(["Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"]);
  });

  it("boş grafikteki çubuklar süstür: ekran okuyucuya okunmaz", async () => {
    show(() => ok());
    await loaded();
    const ghost = document.querySelector(".sc-ghost");
    expect(ghost?.children).toHaveLength(6);
    expect(ghost).toHaveAttribute("aria-hidden", "true");
    expect(ghost).toHaveTextContent(/^$/);
  });

  it.each([
    ["owner", "Sahip"],
    ["sales", "Satış"],
    ["finance", "Finans"],
    ["viewer", "Görüntüleyici"],
  ])("%s rolü %s olarak yazılır", async (role, label) => {
    show(() => ok({ ...card, user: { name: "A", role } }));
    expect(await screen.findByText(label)).toBeInTheDocument();
  });

  it("veri yokken dört kahraman sayı ve üç bölüm birebir boş metinlerini gösterir", async () => {
    show(() => ok());
    await loaded();
    expect(screen.getByRole("heading", { level: 1, name: "Çeyreğin durumu" })).toBeInTheDocument();
    expect(screen.getByText("Henüz veri yok · tüm tutarlar KDV hariç")).toBeInTheDocument();
    expect(within(screen.getByRole("main")).getAllByRole("listitem").map((li) => Array.from(li.children, (c) => c.textContent))).toEqual([
      ["Q1 hedef → gerçekleşen", "—", "Hedef girilmedi"],
      ["Açık teklif hattı", "—", "Açık teklif yok"],
      ["Bu ay gelir − gider", "—", "Gelir ya da gider kaydı yok"],
      ["Geciken tahsilat", "—", "Geciken tahsilat yok"],
    ]);
    const region = (name: string) => within(screen.getByRole("region", { name }));
    const chart = region("Aylık hedef vs gerçekleşme — son 6 ay");
    expect(chart.getByText("Henüz hedef ya da tahsilat yok")).toBeInTheDocument();
    expect(chart.getByText("Hedefler ve tahsilatlar girildikçe grafik burada görünecek.")).toBeInTheDocument();
    expect(region("Geciken tahsilatlar").getByText("Geciken tahsilat yok.")).toBeInTheDocument();
    expect(region("Gider dağılımı — Ocak").getByText("Bu ay gider girilmemiş.")).toBeInTheDocument();
  });

  it("açık teklif varken kısa tutar ve adet görünür, tam tutar ekran okuyucuya okunur; öteki üç sayı boş kalır", async () => {
    show(() => ok({ ...card, heroes: { ...card.heroes, open_quotes: { total_kurus: 248_000_000, count: 6 } } }));
    await loaded();
    expect(screen.getByText("Tüm tutarlar KDV hariç")).toBeInTheDocument();
    expect(screen.queryByText(/Henüz veri yok/)).not.toBeInTheDocument();
    const items = within(screen.getByRole("main")).getAllByRole("listitem");
    expect(items.map((li) => li.children[2]?.textContent)).toEqual(["Hedef girilmedi", "6 açık teklif", "Gelir ya da gider kaydı yok", "Geciken tahsilat yok"]);
    expect([items[0], items[2], items[3]].map((li) => li?.children[1]?.textContent)).toEqual(["—", "—", "—"]);
    const value = within(items[1] as HTMLElement);
    expect(value.getByText("₺2,48M")).toHaveAttribute("aria-hidden", "true");
    expect(value.getByText("₺2.480.000")).not.toHaveAttribute("aria-hidden");
  });

  it("çeyrek ve ay tarayıcının saatinden değil yanıttan gelir", async () => {
    vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-12-15T12:00:00Z") }); // her saat diliminde Aralık
    show(() => ok());
    expect(await screen.findByRole("region", { name: "Gider dağılımı — Ocak" })).toBeInTheDocument();
    expect(screen.getByText("Karne — 2027 Q1")).toBeInTheDocument();
  });

  it("veri gelene dek yükleniyor durumunu duyurur", async () => {
    let answer: (r: Response) => void = () => undefined;
    show(() => new Promise((r) => (answer = r)));
    await announced();
    expect(within(screen.getByRole("main")).getByText("Karne yükleniyor…")).toBeVisible();
    expect(screen.getByRole("heading", { level: 1, name: "Çeyreğin durumu" })).toBeInTheDocument();
    expect(screen.queryByText("Açık teklif hattı")).not.toBeInTheDocument();
    await act(async () => answer(await ok()));
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
    expect(screen.queryByText("Karne yükleniyor…")).not.toBeInTheDocument();
    expect(screen.getByText("Açık teklif hattı")).toBeInTheDocument();
  });

  it("100 ms dolmadan gelen yanıttan sonra duyuru bölgesi boş kalır", async () => {
    vi.useFakeTimers();
    show(() => ok());
    await act(() => vi.advanceTimersByTimeAsync(50));
    expect(screen.getByText("Açık teklif hattı")).toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(200));
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
  });

  it("duyuru bölgesi metninden önce vardır ve durumlar arasında aynı öğe kalır", async () => {
    vi.useFakeTimers();
    const { fetchMock } = show(() => new Promise((_, reject) => setTimeout(() => reject(new TypeError("network")), 500)));
    const region = screen.getByRole("status");
    expect(region).toBeEmptyDOMElement();
    await act(() => vi.advanceTimersByTimeAsync(99));
    expect(region).toBeEmptyDOMElement();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(region).toHaveTextContent(/^Karne yükleniyor…$/);
    await act(() => vi.advanceTimersByTimeAsync(400));
    vi.useRealTimers();
    const retry = await screen.findByRole("button", { name: "Tekrar dene" });
    expect(region).toBeEmptyDOMElement();
    fetchMock.mockImplementation(never);
    await userEvent.setup().click(retry);
    expect(screen.getByRole("status")).toBe(region);
    await announced();
  });

  it.each([
    ["sunucu hatası", () => Promise.resolve(new Response("{}", { status: 500 }))],
    ["ağ hatası", () => Promise.reject(new TypeError("network"))],
  ])("%s: duyurulan hata, o isteğin destek kodu; Tekrar dene yeniden ister", async (_, failure) => {
    const { fetchMock, onExpired } = show(failure);
    const alert = await screen.findByRole("alert");
    expect(within(alert).getByRole("heading", { name: "Karne yüklenemedi" })).toBeInTheDocument();
    expect(alert).toHaveTextContent("Bir sorun oluştu. Lütfen tekrar deneyin. Sorun sürerse destek koduyla bize ulaşın.");
    const code = within(alert).getByText(/^req-[0-9a-f]{8}$/);
    expect(code.parentElement?.textContent).toBe(`Destek kodu: ${sentId(fetchMock.mock.calls[0]?.[1])}`);

    fetchMock.mockImplementation(never);
    await userEvent.setup().click(screen.getByRole("button", { name: "Tekrar dene" }));
    await announced();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(sentId(fetchMock.mock.calls[1]?.[1])).not.toBe(sentId(fetchMock.mock.calls[0]?.[1]));
    expect(screen.getByRole("main")).toHaveFocus();
    expect(onExpired).not.toHaveBeenCalled();
  });

  it("Tekrar dene başarılı olunca karne açılır", async () => {
    const { fetchMock } = show(() => Promise.reject(new TypeError("network")));
    const retry = await screen.findByRole("button", { name: "Tekrar dene" });
    fetchMock.mockImplementation(() => ok());
    await userEvent.setup().click(retry);
    expect(await loaded()).toBeInTheDocument();
  });

  it("10 saniyede yanıt gelmezse hata gösterir", async () => {
    vi.useFakeTimers();
    show(never);
    await act(() => vi.advanceTimersByTimeAsync(9_999));
    expect(screen.getByRole("status")).toHaveTextContent("Karne yükleniyor…");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(screen.getByRole("alert")).toHaveTextContent("Karne yüklenemedi");
  });

  it("oturum yenilenemezse kabuğa bildirir", async () => {
    const { onExpired } = show(() => Promise.resolve(new Response("{}", { status: 401 })));
    await vi.waitFor(() => expect(onExpired).toHaveBeenCalledTimes(1));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it.each([
    ["sales", ["Karne", "Teklif Hattı", "İşler ve Gelir"]],
    ["viewer", ["Karne"]],
  ])("yan menü %s için; etkin öğe Karne'dir", async (role, menu) => {
    setSession({ accessToken: "t", expiresAt: "x", user: { id: "u", role, organization: { id: "o" } } });
    show(() => ok());
    const links = within(screen.getByRole("navigation", { name: "Ana menü" })).getAllByRole("link");
    expect(links.map((l) => l.textContent)).toEqual(menu);
    expect(links[0]).toHaveAttribute("aria-current", "page");
    await loaded();
  });

  it("etkileşimli öğelere Tab ile sırayla ulaşılır, hepsi etiketlidir", async () => {
    const { onSignOut } = show(() => Promise.reject(new TypeError("network")));
    await screen.findByRole("alert");
    const user = userEvent.setup();
    const order: Array<HTMLElement> = [
      screen.getByRole("link", { name: "Karne" }),
      screen.getByRole("link", { name: "Teklif Hattı" }),
      screen.getByRole("link", { name: "İşler ve Gelir" }),
      screen.getByRole("button", { name: "Çıkış" }),
      screen.getByRole("button", { name: "Tekrar dene" }),
    ];
    for (const el of order) {
      await user.tab();
      expect(el).toHaveFocus();
    }
    expect(document.querySelectorAll("a, button, input, select, textarea")).toHaveLength(order.length);
    order[3]?.focus();
    await user.keyboard("{Enter}");
    expect(onSignOut).toHaveBeenCalledTimes(1);
  });
});
