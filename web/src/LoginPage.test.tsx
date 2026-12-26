import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import LoginPage from "./LoginPage";

const sessionBody = {
  access_token: "tok",
  expires_at: "2030-01-01T00:00:00Z",
  user: { id: "u1", role: "sales", organization: { id: "o1", name: "Acme" } },
};

function reply(status: number, body: unknown = {}, headers: Record<string, string> = {}) {
  return Promise.resolve(new Response(JSON.stringify(body), { status, headers }));
}

async function fill(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByLabelText("E-posta"), "ad@sirketiniz.com");
  await user.type(screen.getByLabelText("Parola"), "parola-123456");
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("giriş ekranı", () => {
  it("varsayılan durumda birebir metinleri gösterir ve uyarı yoktur", () => {
    render(<LoginPage onSuccess={vi.fn()} />);
    expect(screen.getByRole("heading", { level: 1, name: "Giriş yap" })).toBeInTheDocument();
    expect(screen.getByLabelText("E-posta")).toBeInTheDocument();
    expect(screen.getByLabelText("Parola")).toHaveAttribute("type", "password");
    expect(screen.getByRole("button", { name: "Giriş yap" })).toBeEnabled();
    expect(screen.getByText("Hesabınız yok mu? Şirket yöneticinizden hesap açmasını isteyin.")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("marka alanında logo, ürün adı ve slogan vardır; süsler okunmaz", () => {
    render(<LoginPage onSuccess={vi.fn()} />);
    expect(screen.getByText("Şirket Karnesi").parentElement?.querySelector("svg")).toHaveAttribute("aria-hidden", "true");
    expect(screen.getByText("Teklif, gelir ve hedef tek bakışta")).toBeInTheDocument();
    expect(document.querySelector(".login-bars")).toHaveAttribute("aria-hidden", "true");
    expect(within(screen.getByRole("main")).getByRole("heading", { level: 1, name: "Giriş yap" })).toBeInTheDocument();
  });

  it("başarılı girişte oturumu iletir; istek JSON gövdeli ve çerezlidir", async () => {
    const fetchMock = vi.fn<typeof fetch>(() => reply(200, sessionBody));
    vi.stubGlobal("fetch", fetchMock);
    const onSuccess = vi.fn();
    const user = userEvent.setup();
    render(<LoginPage onSuccess={onSuccess} />);
    await fill(user);
    await user.keyboard("{Enter}"); // klavyeyle gönderim
    await waitFor(() => expect(onSuccess).toHaveBeenCalledTimes(1));
    expect(onSuccess.mock.calls[0]?.[0].accessToken).toBe("tok");
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe("/api/v1/auth/login");
    expect(init?.credentials).toBe("same-origin");
    expect(JSON.parse(String(init?.body))).toEqual({ email: "ad@sirketiniz.com", password: "parola-123456" });
  });

  it("yanlış bilgide genel hatayı role=alert ile duyurur ve alanları işaretler", async () => {
    vi.stubGlobal("fetch", vi.fn(() => reply(401)));
    const user = userEvent.setup();
    render(<LoginPage onSuccess={vi.fn()} />);
    await fill(user);
    await user.click(screen.getByRole("button", { name: "Giriş yap" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("E-posta ya da parola hatalı. Lütfen kontrol edip tekrar deneyin.");
    expect(screen.getByLabelText("E-posta")).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByLabelText("E-posta")).toHaveAccessibleDescription("E-posta ya da parola hatalı. Lütfen kontrol edip tekrar deneyin.");
    expect(screen.getByRole("button", { name: "Giriş yap" })).toBeEnabled();
  });

  it("kilitliyken mesajı gösterir, butonu devre dışı bırakır ve süre dolunca açar", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.stubGlobal("fetch", vi.fn(() => reply(423, {}, { "Retry-After": "900" })));
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(<LoginPage onSuccess={vi.fn()} />);
    await fill(user);
    await user.click(screen.getByRole("button", { name: "Giriş yap" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Çok fazla başarısız deneme. Hesabınız 15 dakika kilitlendi; sonra tekrar deneyin.");
    const locked = screen.getByRole("button", { name: "Giriş yap (kilitli)" });
    expect(locked).toBeDisabled();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(900_000);
    });
    expect(screen.getByRole("button", { name: "Giriş yap" })).toBeEnabled();
  });

  it("429'da istek sınırı mesajını gösterir ve buton açık kalır", async () => {
    vi.stubGlobal("fetch", vi.fn(() => reply(429, {}, { "Retry-After": "30" })));
    const user = userEvent.setup();
    render(<LoginPage onSuccess={vi.fn()} />);
    await fill(user);
    await user.click(screen.getByRole("button", { name: "Giriş yap" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Kısa sürede çok fazla istek gönderildi. Bir dakika bekleyip tekrar deneyin.");
    expect(screen.getByRole("button", { name: "Giriş yap" })).toBeEnabled();
  });

  it("sunucuya ulaşılamazsa genel bir sorun mesajı gösterir", async () => {
    vi.stubGlobal("fetch", vi.fn(() => Promise.reject(new TypeError("network"))));
    const user = userEvent.setup();
    render(<LoginPage onSuccess={vi.fn()} />);
    await fill(user);
    await user.click(screen.getByRole("button", { name: "Giriş yap" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Bir sorun oluştu. Lütfen biraz sonra tekrar deneyin.");
  });

  it("gönderilirken buton devre dışıdır ve çift gönderim tek istek yapar", async () => {
    let release: (r: Response) => void = () => undefined;
    const fetchMock = vi.fn(() => new Promise<Response>((r) => (release = r)));
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(<LoginPage onSuccess={vi.fn()} />);
    await fill(user);
    await user.keyboard("{Enter}{Enter}");
    await user.click(screen.getByRole("button", { name: "Giriş yap" }));
    expect(screen.getByRole("button", { name: "Giriş yap" })).toBeDisabled();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await act(async () => {
      release(new Response("{}", { status: 401 }));
    });
    expect(await screen.findByRole("alert")).toBeInTheDocument();
  });

  it("tüm alanlar Tab ile sırayla gezilir", async () => {
    const user = userEvent.setup();
    render(<LoginPage onSuccess={vi.fn()} />);
    await user.tab();
    expect(screen.getByLabelText("E-posta")).toHaveFocus();
    await user.tab();
    expect(screen.getByLabelText("Parola")).toHaveFocus();
    await user.tab();
    expect(screen.getByRole("button", { name: "Giriş yap" })).toHaveFocus();
  });
});
