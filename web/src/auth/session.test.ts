import { expireSession, getNotice, getSession, refreshSession, retrySignOut, setSession, signOut, tryRefresh } from "./session";

const body = {
  access_token: "tok-1",
  expires_at: "2030-01-01T00:00:00Z",
  user: { id: "u1", role: "owner", organization: { id: "o1" } },
};

afterEach(() => {
  vi.unstubAllGlobals();
  setSession(null);
});

describe("oturum", () => {
  it("eşzamanlı yenilemeler tek istek paylaşır, sonrakiler yeni istek yapar", async () => {
    const fetchMock = vi.fn(() => Promise.resolve(new Response(JSON.stringify(body), { status: 200 })));
    vi.stubGlobal("fetch", fetchMock);

    const [a, b] = await Promise.all([refreshSession(), refreshSession()]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(a).toBe(b);
    expect(getSession()?.accessToken).toBe("tok-1");

    await refreshSession();
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("yenileme reddedilirse oturum boş kalır", async () => {
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response("{}", { status: 401 }))));
    expect(await refreshSession()).toBeNull();
    expect(getSession()).toBeNull();
  });

  it("belirteç depolamaya yazılmaz", async () => {
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))));
    await refreshSession();
    expect(JSON.stringify({ ...localStorage })).not.toContain("tok-1");
    expect(JSON.stringify({ ...sessionStorage })).not.toContain("tok-1");
  });

  it("çıkış yerel oturumu hemen siler ve belirteci sunucuya bildirir", async () => {
    const fetchMock = vi.fn<typeof fetch>(() => Promise.resolve(new Response(null, { status: 204 })));
    vi.stubGlobal("fetch", fetchMock);
    setSession({ accessToken: "tok-9", expiresAt: "x", user: { id: "u", role: "owner", organization: { id: "o" } } });
    const p = signOut();
    expect(getSession()).toBeNull();
    await p;
    const init = fetchMock.mock.calls[0]?.[1];
    expect((init?.headers as Record<string, string>).Authorization).toBe("Bearer tok-9");
  });

  const session = { accessToken: "tok-9", expiresAt: "x", user: { id: "u", role: "owner", organization: { id: "o" } } };
  const reply = (status: number, b: unknown = {}) => Promise.resolve(new Response(status === 204 ? null : JSON.stringify(b), { status }));

  it("yenilemenin 401'i ret, 500'ü ve ağ hatası ulaşılamama sayılır; ulaşılamamada oturum kalır", async () => {
    setSession(session);
    vi.stubGlobal("fetch", vi.fn(() => reply(500)));
    expect(await tryRefresh()).toEqual({ kind: "unreachable" });
    vi.stubGlobal("fetch", vi.fn(() => Promise.reject(new TypeError("network"))));
    expect(await tryRefresh()).toEqual({ kind: "unreachable" });
    expect(await refreshSession()).toBeNull();
    expect(getSession()).toBe(session);
    vi.stubGlobal("fetch", vi.fn(() => reply(401)));
    expect(await tryRefresh()).toEqual({ kind: "rejected" });
    expect(getNotice()).toBeNull(); // durumu yalnız Karne zinciri kurar
  });

  it("çıkıştan önce başlayan yenileme oturumu geri getirmez", async () => {
    setSession(session);
    let answer: (r: Response) => void = () => undefined;
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string) => (url.endsWith("/refresh") ? new Promise<Response>((r) => (answer = r)) : reply(204))),
    );
    const late = tryRefresh();
    await signOut();
    answer(new Response(JSON.stringify(body), { status: 200 }));
    expect(await late).toEqual({ kind: "rejected" });
    expect(getSession()).toBeNull();
  });

  it("yeni girişten önce başlayan yenileme yeni oturumun yerine geçmez", async () => {
    let answer: (r: Response) => void = () => undefined;
    vi.stubGlobal("fetch", vi.fn(() => new Promise<Response>((r) => (answer = r))));
    const late = tryRefresh();
    setSession(session);
    answer(new Response(JSON.stringify(body), { status: 200 }));
    expect(await late).toEqual({ kind: "ok", session });
    expect(getSession()).toBe(session);
  });

  it("başarısız çıkış bildirilir ve aynı belirteçle yinelenir", async () => {
    setSession(session);
    const fetchMock = vi.fn<typeof fetch>(() => reply(500));
    vi.stubGlobal("fetch", fetchMock);
    await signOut();
    expect(getSession()).toBeNull();
    expect(getNotice()).toBe("logout-failed");
    fetchMock.mockImplementation(() => reply(204));
    await retrySignOut();
    expect(getNotice()).toBeNull();
    const auth = fetchMock.mock.calls.map(([, init]) => (init?.headers as Record<string, string>).Authorization);
    expect(auth).toEqual(["Bearer tok-9", "Bearer tok-9"]);
  });

  it("çıkış yanıtı 10 saniyede gelmezse başarısız sayılır", async () => {
    vi.useFakeTimers();
    try {
      setSession(session);
      vi.stubGlobal("fetch", vi.fn(() => new Promise<Response>(() => undefined)));
      const p = signOut();
      await vi.advanceTimersByTimeAsync(9_999);
      expect(getNotice()).toBeNull();
      await vi.advanceTimersByTimeAsync(1);
      await p;
      expect(getNotice()).toBe("logout-failed");
    } finally {
      vi.useRealTimers();
    }
  });

  it("geç gelen çıkış hatası yeni girişe dokunmaz; yeni giriş uyarıları siler", async () => {
    setSession({ ...session, accessToken: "eski" });
    let answer: (r: Response) => void = () => undefined;
    vi.stubGlobal("fetch", vi.fn(() => new Promise<Response>((r) => (answer = r))));
    const out = signOut();
    setSession(session);
    answer(new Response("{}", { status: 500 }));
    await out;
    expect(getSession()).toBe(session);
    expect(getNotice()).toBeNull();
    expireSession();
    expect([getSession(), getNotice()]).toEqual([null, "expired"]);
    setSession(session);
    expect(getNotice()).toBeNull();
  });
});
