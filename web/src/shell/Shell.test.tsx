import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import App from "../App";
import { setSession } from "../auth/session";
import { closedList, detail, quoteId, quoteList } from "../quotes/fixtures";
import { screenFor, seesQuotes, viewFor } from "./route";

/** Oturumu verilen rolle açılan uygulama; istenen adresleri kaydeder. */
function open(role: string, hash: string) {
  window.location.hash = hash;
  const user = { name: "Ayşe Yılmaz", role };
  const answers: Record<string, unknown> = {
    refresh: { access_token: "t", expires_at: "x", user: { id: "u", role, organization: { id: "o" } } },
    scorecard: {
      user,
      organization: { name: "Acme" },
      period: { year: 2026, quarter: 4, month: "2026-12" },
      heroes: { quarter_target: null, open_quotes: null, month_net: null, overdue: null },
    },
    quotes: quoteList({ user }),
    closed: closedList({ user }),
    "closed?quarter=2026-Q3": closedList({ user, quarter: "2026-Q3" }),
    [quoteId]: detail({ user }),
  };
  const calls: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string) => {
      const name = url.slice(url.lastIndexOf("/") + 1);
      calls.push(name);
      return Promise.resolve(new Response(JSON.stringify(answers[name]), { status: 200 }));
    }),
  );
  render(<App />);
  return calls;
}
const menu = () => within(screen.getByRole("navigation", { name: "Ana menü" })).getAllByRole("link");
const scorecardOpen = () => screen.findByText("Açık teklif hattı");
const quotesOpen = () => screen.findByText("Açık teklif toplamı");

afterEach(() => {
  vi.unstubAllGlobals();
  act(() => setSession(null));
  window.location.hash = "";
});

describe("kabuk ve ekran seçimi", () => {
  it.each(["owner", "sales", "finance"])("%s menüde Teklif Hattı'nı görür ve adresle açar", async (role) => {
    open(role, "#teklif-hatti");
    await quotesOpen();
    expect(menu().map((l) => [l.textContent, l.getAttribute("aria-current")])).toEqual([
      ["Karne", null],
      ["Teklif Hattı", "page"],
    ]);
  });

  it("görüntüleyicide menüde yoktur; adres Karne'yi açar ve teklif istenmez", async () => {
    const calls = open("viewer", "#teklif-hatti");
    await scorecardOpen();
    expect(menu().map((l) => l.textContent)).toEqual(["Karne"]);
    expect(calls).toEqual(["refresh", "scorecard"]);
  });

  it("bilinmeyen adres ve bilinmeyen rol Karne'ye gelir", () => {
    expect(screenFor("#baska", "owner")).toBe("karne");
    expect(screenFor("", "owner")).toBe("karne");
    expect(screenFor("#teklif-hatti", "yeni-rol")).toBe("karne");
    expect(screenFor("#teklif-hatti", undefined)).toBe("karne");
    expect(seesQuotes("viewer")).toBe(false);
  });

  it("menüyle gidilir, geri dönülür; odak yeni ekranın içeriğine geçer, Karne yeniden istenir", async () => {
    const calls = open("owner", "");
    await scorecardOpen();
    expect(document.body).toHaveFocus(); // ilk açılışta odak taşınmaz
    await userEvent.setup().click(screen.getByRole("link", { name: "Teklif Hattı" }));
    await quotesOpen();
    await waitFor(() => expect(screen.getByRole("main")).toHaveFocus());
    act(() => window.history.back());
    await scorecardOpen();
    await waitFor(() => expect(screen.getByRole("main")).toHaveFocus());
    expect(calls).toEqual(["refresh", "scorecard", "quotes", "scorecard"]);
  });

  it("adres görünümü, dönemi ve teklifi taşır; bozuk dönem bu çeyreği açar", () => {
    const at = (hash: string) => viewFor(hash, "sales");
    expect(at("#teklif-hatti")).toEqual({ screen: "teklif-hatti", closed: false });
    expect(at("#teklif-hatti/sonuclanan")).toEqual({ screen: "teklif-hatti", closed: true, quarter: null });
    expect(at("#teklif-hatti/sonuclanan/2026-Q3")).toEqual({ screen: "teklif-hatti", closed: true, quarter: "2026-Q3" });
    for (const bad of ["2026-Q5", "2026", "", "2026-Q3/x"]) expect(at(`#teklif-hatti/sonuclanan/${bad}`)).toEqual({ screen: "teklif-hatti", closed: true, quarter: null });
    expect(at(`#teklif/${quoteId}`)).toEqual({ screen: "teklif", id: quoteId });
    for (const other of ["#teklif", "#teklif/", "#teklif-hatti/baska"]) expect(at(other)).toEqual({ screen: "karne" });
  });

  it.each([`#teklif/${quoteId}`, "#teklif-hatti/sonuclanan"])("görüntüleyicide %s Karne'yi açar ve teklif istenmez", async (hash) => {
    const calls = open("viewer", hash);
    await scorecardOpen();
    expect(calls).toEqual(["refresh", "scorecard"]);
  });

  it("ayrıntı adresle açılır (yenileme) ve menüde Teklif Hattı seçili kalır", async () => {
    open("owner", `#teklif/${quoteId}`);
    expect(await screen.findByRole("heading", { level: 1, name: "Yıllık Bakım Sözleşmesi" })).toBeInTheDocument();
    expect(menu().map((l) => l.getAttribute("aria-current"))).toEqual([null, "page"]);
  });

  it("geri tuşu gelinen listeye, seçilmiş dönemiyle döner; odak her seferinde yeni içeriğe geçer", async () => {
    const calls = open("owner", "#teklif-hatti/sonuclanan");
    const user = userEvent.setup();
    const period = await screen.findByRole("combobox", { name: "Dönem" });
    await user.selectOptions(period, "2026-Q3");
    await waitFor(() => expect(calls.at(-1)).toBe("closed?quarter=2026-Q3"));
    expect(period).toHaveFocus(); // dönem değişince seçim yerinde kalır
    await user.click(await screen.findByRole("link", { name: "Raf Sistemi Kurulumu" }));
    await screen.findByRole("heading", { level: 1, name: "Yıllık Bakım Sözleşmesi" });
    await waitFor(() => expect(screen.getByRole("main")).toHaveFocus());
    act(() => window.history.back());
    expect(await screen.findByRole("combobox", { name: "Dönem" })).toHaveValue("2026-Q3");
    expect(window.location.hash).toBe("#teklif-hatti/sonuclanan/2026-Q3");
    await waitFor(() => expect(screen.getByRole("main")).toHaveFocus());
  });

  it("ayrıntıdan menüyle açık listeye, oradan Sonuçlanan'a geçilir", async () => {
    open("owner", `#teklif/${quoteId}`);
    const user = userEvent.setup();
    await screen.findByRole("heading", { name: "Revizyon geçmişi" });
    await user.click(screen.getByRole("link", { name: "Teklif Hattı" }));
    await quotesOpen();
    await user.click(screen.getByRole("link", { name: "Sonuçlanan" }));
    expect(await screen.findByText("Kazanma oranı")).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole("main")).toHaveFocus());
  });
});
