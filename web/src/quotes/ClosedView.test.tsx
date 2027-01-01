import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ClosedList } from "../api/quoteLifecycle";
import { setSession } from "../auth/session";
import ClosedView from "./ClosedView";
import { closedList, emptyClosedList } from "./fixtures";

const ok = (body: unknown = closedList()) => Promise.resolve(new Response(JSON.stringify(body), { status: 200 }));

function show(fetchImpl: (url: string) => Promise<Response>, quarter: string | null = null) {
  const onExpired = vi.fn();
  const fetchMock = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchMock);
  const page = (q: string | null) => <ClosedView quarter={q} onSignOut={vi.fn()} onExpired={onExpired} />;
  const { rerender } = render(page(quarter));
  return { onExpired, fetchMock, turnTo: (q: string | null) => rerender(page(q)) };
}
async function showList(over: Partial<ClosedList> = {}) {
  const r = show(() => ok(closedList(over)));
  await screen.findByRole("table");
  return r;
}
const band = () => screen.getByRole("main").querySelector<HTMLElement>(".sc-band") ?? document.body;
const rates = () => Array.from(band().querySelectorAll(".q-rates > div"), (d) => Array.from(d.children, (c) => c.textContent));
const period = () => screen.getByRole<HTMLSelectElement>("combobox", { name: "Dönem" });

beforeEach(() => setSession({ accessToken: "t", expiresAt: "x", user: { id: "u", role: "owner", organization: { id: "o" } } }));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
  setSession(null);
  window.location.hash = "";
});

describe("Sonuçlanan görünümü", () => {
  it("teklifleri sunucunun sırasıyla, sonucu adıyla ve son sürümüyle gösterir", async () => {
    await showList();
    expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual(["Teklif", "Müşteri", "Tutar", "Sonuç", "Sonuç tarihi"]);
    const rows = screen.getAllByRole("row").slice(1);
    expect(rows.map((r) => within(r).getAllByRole("cell").map((c) => c.textContent))).toEqual([
      ["Raf Sistemi KurulumuTKF-2026-009 · R0", "Vega Lojistik", "₺1.700.000", "Kazanıldı", "22.12.2026"],
      ["Kazan DairesiTKF-2026-008 · R2", "Atlas Tekstil", "₺800.000", "Kaybedildi", "18.12.2026"],
      ["Rıhtım AydınlatmasıTKF-2026-005 · R1", "Liman İşletmesi", "₺150.000", "Vazgeçildi", "26.11.2026"],
    ]);
    expect(screen.getByRole("link", { name: "Kazan Dairesi" })).toHaveAttribute("href", "#teklif/q8");
    expect(screen.getByRole("link", { name: "Sonuçlanan" })).toHaveAttribute("aria-current", "page");
  });

  it("oranı adetle ve tutarla, üç sonucu tutar ve adetle yazar", async () => {
    await showList();
    expect(rates()).toEqual([
      ["Kazanma oranı", "%75", "tutar bazında %68"],
      ["Kazanıldı", "₺1.700.000", "6 teklif"],
      ["Kaybedildi", "₺800.000", "2 teklif"],
      ["Vazgeçildi", "₺150.000", "1 teklif"],
    ]);
    expect(screen.getByText("Oran kazanılan ve kaybedilen tekliflerden hesaplanır · tüm tutarlar KDV hariç")).toBeInTheDocument();
  });

  it("%0 bir orandır, yokluğu değildir", async () => {
    await showList({ win_rate: { by_count: 0, by_amount: 0 } });
    expect(rates()[0]).toEqual(["Kazanma oranı", "%0", "tutar bazında %0"]);
  });

  it("yalnız vazgeçilen varsa oran —", async () => {
    await showList({ win_rate: null });
    expect(rates()[0]).toEqual(["Kazanma oranı", "—", "tutar bazında —"]);
  });

  it("satışta oran kendisinindir", async () => {
    await showList({ own_only: true });
    expect(rates()[0]?.[0]).toBe("Kazanma oranım");
  });

  it.each([
    [false, "Kazanma oranı: —"],
    [true, "Kazanma oranım: —"],
  ])("dönemde sonuçlanan yoksa boş metin görünür (yalnız kendisi: %s)", async (own_only, rate) => {
    show(() => ok(emptyClosedList({ own_only })));
    expect(await screen.findByRole("heading", { name: "Bu dönemde sonuçlanan teklif yok" })).toBeInTheDocument();
    expect(screen.getByText("Başka bir dönem seçebilirsiniz.")).toBeInTheDocument();
    expect(screen.getByText(rate)).toBeInTheDocument();
    expect(screen.getByText("Tüm tutarlar KDV hariç")).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    expect(period()).toBeInTheDocument();
  });
});

describe("dönem seçici", () => {
  it("bu çeyrekle açılır, sunucunun verdiği ilk döneme kadar gider", async () => {
    await showList();
    expect(period()).toHaveValue("2026-Q4");
    expect(Array.from(period().options, (o) => o.text)).toEqual(["2026 Q4 (bu çeyrek)", "2026 Q3", "2026 Q2"]);
  });

  it("seçim adrese yazılır; bu çeyrek yalın adrestir", async () => {
    await showList();
    const user = userEvent.setup();
    await user.selectOptions(period(), "2026-Q3");
    expect(window.location.hash).toBe("#teklif-hatti/sonuclanan/2026-Q3");
    await user.selectOptions(period(), "2026-Q4");
    expect(window.location.hash).toBe("#teklif-hatti/sonuclanan");
  });

  it("dönem değişirken eski rakamlar gösterilmez; seçim ve odak yerinde kalır", async () => {
    let next: (r: Response) => void = () => undefined;
    const { turnTo } = show((url) => (url.includes("Q3") ? new Promise((r) => (next = r)) : ok()));
    await screen.findByRole("table");
    period().focus();
    turnTo("2026-Q3");
    expect(period()).toHaveFocus();
    expect(period()).toHaveValue("2026-Q3");
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    expect(screen.queryByText("%75")).not.toBeInTheDocument();
    expect(within(screen.getByRole("main")).getByText("Teklifler yükleniyor…")).toBeVisible();
    await act(async () => next(await ok(closedList({ quarter: "2026-Q3", win_rate: { by_count: 13, by_amount: 40 } }))));
    expect(screen.getByText("%13")).toBeInTheDocument();
    expect(period()).toHaveFocus();
  });

  it("geç gelen önceki dönem yanıtı yeni dönemin yerine geçmez", async () => {
    let late: (r: Response) => void = () => undefined;
    const { turnTo } = show((url) => (url.includes("Q3") ? new Promise((r) => (late = r)) : ok()), "2026-Q3");
    turnTo(null);
    await screen.findByText("%75");
    await act(async () => late(await ok(closedList({ quarter: "2026-Q3", win_rate: { by_count: 13, by_amount: 40 } }))));
    expect(screen.getByText("%75")).toBeInTheDocument();
    expect(period()).toHaveValue("2026-Q4");
  });
});

describe("Sonuçlanan görünümünün durumları", () => {
  it("yükleniyor metni görünür ve duyurulur", async () => {
    show(() => new Promise(() => undefined));
    expect(within(screen.getByRole("main")).getByText("Teklifler yükleniyor…")).toBeVisible();
    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("Teklifler yükleniyor…"));
  });

  it.each([
    ["sunucu hatası", () => Promise.resolve(new Response("{}", { status: 500 }))],
    ["ağ hatası", () => Promise.reject(new TypeError("network"))],
  ])("%s: duyurulan hata, destek kodu ve Tekrar dene", async (_, failure) => {
    const { fetchMock } = show(failure);
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/^Teklifler yüklenemedi.*Destek kodu: req-[0-9a-f]{8}$/);
    fetchMock.mockImplementation(() => ok());
    await userEvent.setup().click(screen.getByRole("button", { name: "Tekrar dene" }));
    expect(await screen.findByRole("table")).toBeInTheDocument();
    expect(screen.getByRole("main")).toHaveFocus();
  });

  it("10 saniyede yanıt gelmezse hata gösterir", async () => {
    vi.useFakeTimers();
    show(() => new Promise(() => undefined));
    await act(() => vi.advanceTimersByTimeAsync(9_999));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(screen.getByRole("alert")).toHaveTextContent("Teklifler yüklenemedi");
  });

  it("oturum yenilenemezse kabuğa bildirir", async () => {
    const { onExpired } = show(() => Promise.resolve(new Response("{}", { status: 401 })));
    await waitFor(() => expect(onExpired).toHaveBeenCalledTimes(1));
  });

  it("bütün öğelere Tab ile sırayla ulaşılır, hepsi etiketlidir", async () => {
    await showList();
    const link = (name: string) => screen.getByRole("link", { name });
    const order = [
      link("Karne"),
      link("Teklif Hattı"),
      link("İşler ve Gelir"),
      screen.getByRole("button", { name: "Çıkış" }),
      period(),
      link("Açık"),
      link("Sonuçlanan"),
      screen.getByRole("region", { name: "Sonuçlanan" }),
      ...closedList().quotes.map((q) => link(q.title)),
    ];
    const user = userEvent.setup();
    for (const el of order) {
      await user.tab();
      expect(el).toHaveFocus();
    }
    expect(document.querySelectorAll("a, button, input, select, textarea, [tabindex='0']")).toHaveLength(order.length);
  });
});
