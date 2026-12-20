import { getSession, refreshSession, setSession, signOut } from "./session";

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
});
