import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import App from "./App";
import { setSession } from "./auth/session";

const session = {
  access_token: "tok-1",
  expires_at: "2030-01-01T00:00:00Z",
  user: { id: "u1", role: "owner", organization: { id: "o1" } },
};
const card = {
  user: { name: "Ayşe Yılmaz", role: "owner" },
  organization: { name: "Acme" },
  period: { year: 2026, quarter: 4, month: "2026-12" },
  heroes: { quarter_target: null, open_quotes: null, month_net: null, overdue: null },
};
const warning = "Çıkış tamamlanamadı. Bağlantınızı kontrol edip yeniden deneyin.";

type Answer = () => Promise<Response>;
const reply =
  (status: number, body: unknown = {}): Answer =>
  () =>
    Promise.resolve(new Response(status === 204 ? null : JSON.stringify(body), { status }));
const network: Answer = () => Promise.reject(new TypeError("network"));

/** Yanıtları test sırasında değiştirilebilen sunucu; varsayılan: açık oturum ve boş karne. */
function serve(over: Partial<Record<"refresh" | "scorecard" | "logout" | "login", Answer>> = {}) {
  const answers = {
    refresh: reply(200, session),
    scorecard: reply(200, card),
    logout: reply(204),
    login: reply(200, session),
    ...over,
  };
  const calls: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string) => {
      const name = url.slice(url.lastIndexOf("/") + 1) as keyof typeof answers;
      calls.push(name);
      return answers[name]();
    }),
  );
  return { answers, calls };
}

const loginHeading = () => screen.findByRole("heading", { name: "Giriş yap" });
/** Yalnız veri gelince görünür; "Çeyreğin durumu" yüklenirken de vardır. */
const cardHeading = () => screen.findByText("Açık teklif hattı");

async function signIn(user: ReturnType<typeof userEvent.setup>) {
  await loginHeading();
  await user.type(screen.getByLabelText("E-posta"), "ad@sirketiniz.com");
  await user.type(screen.getByLabelText("Parola"), "parola-123456");
  await user.click(screen.getByRole("button", { name: "Giriş yap" }));
}

afterEach(() => {
  vi.unstubAllGlobals();
  act(() => setSession(null));
});

describe("çıkış", () => {
  it("oturumu sunucuda sonlandırır ve giriş ekranına döner", async () => {
    const { calls } = serve();
    render(<App />);
    await cardHeading();
    await userEvent.setup().click(screen.getByRole("button", { name: "Çıkış" }));
    await loginHeading();
    expect(calls.at(-1)).toBe("logout");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it.each([
    ["500", reply(500)],
    ["ağ hatası", network],
  ])("%s: giriş ekranında duyurulan uyarı; Tekrar dene klavyeyle çalışır ve uyarıyı kapatır", async (_, failure) => {
    const { answers, calls } = serve({ logout: failure });
    render(<App />);
    await cardHeading();
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Çıkış" }));
    await loginHeading();
    const first = await screen.findByRole("alert");
    expect(first).toHaveTextContent(new RegExp(`^${warning}$`));

    // yine başarısız: uyarı kalır ve yeniden duyurulur (yeni öğe)
    await user.click(screen.getByRole("button", { name: "Tekrar dene" }));
    await waitFor(() => expect(first).not.toBeInTheDocument());
    expect(screen.getByRole("alert")).toHaveTextContent(warning);

    answers.logout = reply(204);
    act(() => (document.activeElement as HTMLElement).blur());
    await user.tab();
    expect(screen.getByRole("button", { name: "Tekrar dene" })).toHaveFocus();
    await user.keyboard("{Enter}");
    await waitFor(() => expect(screen.queryByText(warning)).not.toBeInTheDocument());
    expect(calls.filter((c) => c === "logout")).toHaveLength(3);
    expect(await loginHeading()).toBeInTheDocument();
  });

  it("uçuştaki yenileme çıkıştan sonra oturumu geri getirmez", async () => {
    const { answers } = serve({ refresh: reply(401), scorecard: reply(401) });
    render(<App />);
    await loginHeading();
    let late: (r: Response) => void = () => undefined;
    // karne 401 alır ve yenileme askıda kalır
    answers.refresh = () => new Promise((r) => (late = r));
    const user = userEvent.setup();
    await signIn(user);
    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("Karne yükleniyor…"));
    await user.click(screen.getByRole("button", { name: "Çıkış" }));
    await loginHeading();
    await act(async () => late(await reply(200, session)()));
    expect(await loginHeading()).toBeInTheDocument();
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
  });
});

describe("oturumun bitmesi", () => {
  it("giriş → karne 401 → yenileme 401: Tekrar giriş yapın → giriş ekranı → yeniden giriş", async () => {
    const { answers } = serve({ refresh: reply(401), scorecard: reply(401) });
    render(<App />);
    const user = userEvent.setup();
    await signIn(user);
    const alert = await screen.findByRole("alert");
    expect(screen.getByRole("heading", { name: "Tekrar giriş yapın" })).toBeInTheDocument();
    expect(alert).toHaveTextContent("Oturumunuzun süresi doldu. Güvenliğiniz için tekrar giriş yapmanız gerekiyor.");
    expect(screen.queryByRole("heading", { name: "Giriş yap" })).not.toBeInTheDocument();

    act(() => (document.activeElement as HTMLElement).blur());
    await user.tab();
    expect(screen.getByRole("button", { name: "Giriş ekranına git" })).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(await loginHeading()).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    answers.scorecard = reply(200, card);
    await signIn(user);
    expect(await cardHeading()).toBeInTheDocument();
  });

  it("yenilenen oturumla yinelenen istek de 401 alırsa oturum bitmiştir", async () => {
    serve({ scorecard: reply(401) });
    render(<App />);
    expect(await screen.findByRole("heading", { name: "Tekrar giriş yapın" })).toBeInTheDocument();
  });

  it("oturum yenilenebiliyorsa kullanıcı bu durumu hiç görmez", async () => {
    const { answers, calls } = serve();
    let first = true;
    answers.scorecard = () => {
      if (!first) return reply(200, card)();
      first = false;
      return reply(401)();
    };
    render(<App />);
    let seen = false;
    const watch = new MutationObserver(() => (seen ||= document.body.textContent?.includes("Tekrar giriş yapın") ?? false));
    watch.observe(document.body, { childList: true, subtree: true, characterData: true });
    await cardHeading();
    watch.disconnect();
    expect(seen).toBe(false);
    expect(calls).toEqual(["refresh", "scorecard", "refresh", "scorecard"]);
  });

  it("açılışta oturum yoksa doğrudan giriş ekranı gelir", async () => {
    serve({ refresh: reply(401) });
    render(<App />);
    await loginHeading();
    expect(screen.queryByText("Tekrar giriş yapın")).not.toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("yenileme sunucu hatası alırsa oturum kalır ve Tekrar dene çalışır", async () => {
    const { answers } = serve({ refresh: reply(401) });
    render(<App />);
    const user = userEvent.setup();
    answers.scorecard = reply(401);
    await loginHeading();
    answers.refresh = reply(500);
    await signIn(user);
    expect(await screen.findByRole("heading", { name: "Karne yüklenemedi" })).toBeInTheDocument();
    answers.scorecard = reply(200, card);
    await user.click(screen.getByRole("button", { name: "Tekrar dene" }));
    expect(await cardHeading()).toBeInTheDocument();
  });
});
