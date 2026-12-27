import { getNotice, getSession, setSession } from "../auth/session";
import { loadScorecard, newRequestId } from "./scorecard";

const session = { accessToken: "tok-1", expiresAt: "x", user: { id: "u", role: "owner", organization: { id: "o" } } };
const renewed = { access_token: "tok-2", expires_at: "y", user: session.user };
const card = {
  user: { name: "Ayşe", role: "owner" },
  organization: { name: "Acme" },
  period: { year: 2027, quarter: 1, month: "2027-01" },
  heroes: { quarter_target: null, open_quotes: null, month_net: null, overdue: null },
};
const reply = (status: number, body: unknown = {}) => Promise.resolve(new Response(JSON.stringify(body), { status }));
const never = () => new Promise<Response>(() => undefined);

/** Karne ve yenileme yanıtlarını sırayla verir; istekleri kaydeder. */
function server(cards: Array<() => Promise<Response>>, refresh: () => Promise<Response> = () => reply(500)) {
  const calls: Array<{ path: string; id: string; auth: string | undefined; signal: AbortSignal | null | undefined }> = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init?: RequestInit) => {
      const h = init?.headers as Record<string, string>;
      const path = url.replace("/api/v1/", "");
      calls.push({ path, id: h["X-Request-Id"] ?? "", auth: h.Authorization, signal: init?.signal });
      if (path === "auth/refresh") return refresh();
      const next = cards.shift();
      if (!next) throw new Error("beklenmeyen karne isteği");
      return next();
    }),
  );
  return calls;
}

beforeEach(() => setSession(session));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
  setSession(null);
});

describe("karne isteği", () => {
  it("istek kimliği sunucunun kabul ettiği biçimdedir ve her seferinde yenidir", () => {
    const ids = Array.from({ length: 50 }, newRequestId);
    for (const id of ids) expect(id).toMatch(/^req-[0-9a-f]{8}$/);
    expect(new Set(ids).size).toBe(50);
  });

  it("belirteç ve kimlikle ister", async () => {
    const calls = server([() => reply(200, card)]);
    expect(await loadScorecard()).toEqual({ kind: "ok", scorecard: card });
    expect(calls).toHaveLength(1);
    expect(calls[0]).toMatchObject({ path: "scorecard", auth: "Bearer tok-1" });
    expect(calls[0]?.id).toMatch(/^req-/);
  });

  it("401'de bir kez yeniler ve yeni belirteçle bir kez yineler", async () => {
    const calls = server([() => reply(401), () => reply(200, card)], () => reply(200, renewed));
    expect(await loadScorecard()).toEqual({ kind: "ok", scorecard: card });
    expect(calls.map((c) => c.path)).toEqual(["scorecard", "auth/refresh", "scorecard"]);
    expect(calls[2]?.auth).toBe("Bearer tok-2");
    expect(calls[1]?.id).toBe(calls[0]?.id); // yenileme, onu tetikleyen isteğin kimliğini taşır
    expect(calls[2]?.id).not.toBe(calls[0]?.id);
  });

  it("yenileme reddedilirse ya da yinelenen istek de 401 alırsa oturum bitmiştir", async () => {
    let calls = server([() => reply(401)], () => reply(401));
    expect(await loadScorecard()).toEqual({ kind: "expired" });
    expect(calls).toHaveLength(2);
    calls = server([() => reply(401), () => reply(401)], () => reply(200, renewed));
    expect(await loadScorecard()).toEqual({ kind: "expired" });
    expect(calls).toHaveLength(3); // ikinci bir yenileme denenmez
  });

  it.each([
    ["500", () => reply(500)],
    ["ağ hatası", () => Promise.reject(new TypeError("network"))],
  ])("yenilemenin %s sonucu oturum bitmesi değil hatadır; kod yenilemeyi de bulur", async (_, refresh) => {
    const calls = server([() => reply(401)], refresh);
    expect(await loadScorecard()).toEqual({ kind: "error", requestId: calls[1]?.id });
    expect(getSession()).toBe(session);
    expect(getNotice()).toBeNull();
  });

  it.each([
    ["500", () => reply(500)],
    ["403", () => reply(403)],
    ["ağ hatası", () => Promise.reject(new TypeError("network"))],
    ["bozuk gövde", () => Promise.resolve(new Response("<html>", { status: 200 }))],
    ["eksik gövde", () => reply(200, { user: {} })],
    ["rakamsız gövde", () => reply(200, { ...card, heroes: undefined })],
    ["eksik rakam", () => reply(200, { ...card, heroes: { ...card.heroes, open_quotes: undefined } })],
    ["bozuk rakam", () => reply(200, { ...card, heroes: { ...card.heroes, open_quotes: { total_kurus: "1", count: 1 } } })],
    ["ekranın tanımadığı rakam", () => reply(200, { ...card, heroes: { ...card.heroes, month_net: 5 } })],
  ])("%s hatadır ve o isteğin kimliğini verir", async (_, answer) => {
    const calls = server([answer]);
    expect(await loadScorecard()).toEqual({ kind: "error", requestId: calls[0]?.id });
    expect(calls).toHaveLength(1);
  });

  it("10 saniye bütün zinciri kapsar; yenileme iptal edilmez", async () => {
    vi.useFakeTimers();
    const slow = () => new Promise<Response>((r) => setTimeout(() => r(new Response("{}", { status: 401 })), 6_000));
    const calls = server([slow], never);
    let result: unknown;
    void loadScorecard().then((r) => (result = r));
    await vi.advanceTimersByTimeAsync(9_999);
    expect(result).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1);
    expect(result).toEqual({ kind: "error", requestId: calls[0]?.id });
    expect(calls[0]?.signal?.aborted).toBe(true);
    expect(calls[1]).toMatchObject({ path: "auth/refresh", signal: undefined });
  });

  it("süre dolduktan sonra biten yenileme yeni istek başlatmaz ama oturumu yeniler", async () => {
    vi.useFakeTimers();
    const calls = server(
      [() => reply(401)],
      () => new Promise((r) => setTimeout(() => r(new Response(JSON.stringify(renewed), { status: 200 })), 12_000)),
    );
    const p = loadScorecard();
    await vi.advanceTimersByTimeAsync(12_000);
    expect(await p).toMatchObject({ kind: "error" });
    expect(calls).toHaveLength(2);
    expect(getSession()?.accessToken).toBe("tok-2");
  });
});
