import { render, screen } from "@testing-library/react";
import indexHtml from "../index.html?raw";
import App from "./App";

describe("uygulama kabuğu", () => {
  it("başlığı gösterir", () => {
    render(<App />);
    expect(screen.getByRole("heading", { name: "Şirket Karnesi" })).toBeInTheDocument();
  });

  it("sayfa başlığı Şirket Karnesi", () => {
    expect(indexHtml).toContain("<title>Şirket Karnesi</title>");
  });
});
