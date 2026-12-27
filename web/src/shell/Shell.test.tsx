import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import App from "../App";
import { setSession } from "../auth/session";
import { quoteList } from "../quotes/fixtures";
import { screenFor, seesQuotes } from "./route";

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
});
