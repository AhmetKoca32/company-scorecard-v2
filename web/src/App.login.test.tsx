import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import App from "./App";
import { setSession } from "./auth/session";

afterEach(() => {
  vi.unstubAllGlobals();
  setSession(null);
});

describe("uygulama: giriş akışı", () => {
  it("oturum geri yüklenemezse giriş ekranını, giriş sonrası karne yer tutucusunu gösterir", async () => {
    const body = {
      access_token: "tok",
      expires_at: "2030-01-01T00:00:00Z",
      user: { id: "u1", role: "finance", organization: { id: "o1", name: "Acme" } },
    };
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string) =>
        Promise.resolve(url.endsWith("/refresh") ? new Response("{}", { status: 401 }) : new Response(JSON.stringify(body), { status: 200 })),
      ),
    );
    const user = userEvent.setup();
    render(<App />);
    expect(await screen.findByRole("heading", { name: "Giriş yap" })).toBeInTheDocument();
    await user.type(screen.getByLabelText("E-posta"), "ad@sirketiniz.com");
    await user.type(screen.getByLabelText("Parola"), "parola-123456");
    await user.click(screen.getByRole("button", { name: "Giriş yap" }));
    expect(await screen.findByRole("heading", { name: "Karne" })).toBeInTheDocument();
    expect(screen.getByText(/Acme · finance/)).toBeInTheDocument();
  });

  it("açılışta çerezle oturum geri yüklenirse giriş ekranı hiç görünmez", async () => {
    const body = {
      access_token: "tok",
      expires_at: "2030-01-01T00:00:00Z",
      user: { id: "u1", role: "owner", organization: { id: "o1" } },
    };
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))));
    render(<App />);
    expect(await screen.findByRole("heading", { name: "Karne" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Giriş yap" })).not.toBeInTheDocument();
  });
});
