import { getSession, setSession } from "../auth/session";
import { newRetryKey, request } from "./request";

const session = { accessToken: "tok-1", expiresAt: "x", user: { id: "u", role: "owner", organization: { id: "o" } } };
const renewed = { access_token: "tok-2", expires_at: "y", user: session.user };
const reply = (status: number, body: unknown = {}) => Promise.resolve(new Response(JSON.stringify(body), { status }));
const read = (res: Response) => Promise.resolve(res.status === 201 ? { kind: "ok" as const } : null);

function server(answers: Array<() => Promise<Response>>, refresh: () => Promise<Response> = () => reply(500)) {
  const calls: Array<{ url: string; init: RequestInit; headers: Record<string, string> }> = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init: RequestInit = {}) => {
      calls.push({ url, init, headers: init.headers as Record<string, string> });
      if (url.endsWith("/auth/refresh")) return refresh();
      const next = answers.shift();
      if (!next) throw new Error("beklenmeyen istek");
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

describe("ortak istek", () => {
  it("tekrar anahtarı her seferinde yeni bir UUID'dir", () => {
    const keys = Array.from({ length: 200 }, newRetryKey);
    for (const k of keys) expect(k).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    expect(new Set(keys).size).toBe(200);
  });

  it("okuma isteği gövde ve anahtar taşımaz", async () => {
    const calls = server([() => reply(201)]);
    expect(await request("/api/v1/x", read)).toEqual({ kind: "ok" });
    expect(calls[0]?.init.method).toBeUndefined();
    expect(calls[0]?.headers).not.toHaveProperty("Idempotency-Key");
    expect(calls[0]?.headers.Authorization).toBe("Bearer tok-1");
  });

  it("yazan istek 401'den sonra aynı gövde ve aynı anahtarla, yeni belirteçle bir kez yinelenir", async () => {
    const calls = server([() => reply(401), () => reply(201)], () => reply(200, renewed));
    expect(await request("/api/v1/x", read, { body: { a: 1 }, key: "k-1" })).toEqual({ kind: "ok" });
    const [first, refresh, second] = calls;
    expect(refresh?.url).toBe("/api/v1/auth/refresh");
    for (const c of [first, second]) {
      expect(c?.init).toMatchObject({ method: "POST", body: '{"a":1}' });
      expect(c?.headers).toMatchObject({ "Idempotency-Key": "k-1", "Content-Type": "application/json" });
    }
    expect(second?.headers.Authorization).toBe("Bearer tok-2");
    expect(calls).toHaveLength(3);
  });

  it("yenileme reddedilirse ya da yinelenen istek de 401 alırsa oturum bitmiştir", async () => {
    server([() => reply(401)], () => reply(401));
    expect(await request("/api/v1/x", read)).toEqual({ kind: "expired" });
    const calls = server([() => reply(401), () => reply(401)], () => reply(200, renewed));
    expect(await request("/api/v1/x", read)).toEqual({ kind: "expired" });
    expect(calls).toHaveLength(3);
  });

  it.each([
    ["tanınmayan yanıt", () => reply(500)],
    ["ağ hatası", () => Promise.reject(new TypeError("network"))],
  ])("%s hatadır; kod o isteğin kimliğidir", async (_, answer) => {
    const calls = server([answer]);
    expect(await request("/api/v1/x", read)).toEqual({ kind: "error", requestId: calls[0]?.headers["X-Request-Id"] });
    expect(getSession()).toBe(session);
  });

  it("10 saniyede yanıt gelmezse hatadır ve istek iptal edilir", async () => {
    vi.useFakeTimers();
    const calls = server([() => new Promise(() => undefined)]);
    let result: unknown;
    void request("/api/v1/x", read).then((r) => (result = r));
    await vi.advanceTimersByTimeAsync(9_999);
    expect(result).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1);
    expect(result).toMatchObject({ kind: "error" });
    expect(calls[0]?.init.signal?.aborted).toBe(true);
  });
});
