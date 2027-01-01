import indexHtml from "../index.html?raw";
import baseCss from "./base.css?raw";
import jobsCss from "./jobs/jobs.css?raw";
import loginCss from "./login.css?raw";
import quotesCss from "./quotes/quotes.css?raw";
import scorecardCss from "./scorecard/scorecard.css?raw";
import shellCss from "./shell/shell.css?raw";
import { colors } from "./theme";

const strip = (css: string) => css.replace(/\/\*[\s\S]*?\*\//g, "");
const sheets = {
  "base.css": strip(baseCss),
  "login.css": strip(loginCss),
  "shell.css": strip(shellCss),
  "scorecard.css": strip(scorecardCss),
  "quotes.css": strip(quotesCss),
  "jobs.css": strip(jobsCss),
};
const all = Object.values(sheets).join("\n");

/** Ortak görünüm kuralları (spec 0006). Gerçek ağ kaydı ve düzen tarayıcıda ayrıca ölçülür. */
describe("ortak görünüm", () => {
  it("CSS gerçekten okunur", () => {
    for (const css of Object.values(sheets)) expect(css.length).toBeGreaterThan(500);
  });

  it("yazı tipi uygulamanın kendi dosyasıdır; dış adres yoktur", () => {
    const faces = all.match(/@font-face\s*\{[^}]*\}/g) ?? [];
    expect(faces).toHaveLength(3);
    for (const f of faces) {
      expect(f).toContain("font-display: swap");
      expect(f).toMatch(/src: url\("\.\/fonts\/[\w-]+\.woff2"\) format\("woff2"\);/);
    }
    for (const text of [all, indexHtml]) expect(text).not.toMatch(/https?:|url\(\s*["']?\/\/|(?:src|href)=["']\/\/|@import/i);
  });

  it("yazı tipi yüklenemezse cihazın yazı tipi kullanılır", () => {
    const families = Array.from(all.replace(/@font-face\s*\{[^}]*\}/g, "").matchAll(/font-family:\s*([^;]+);/g), (m) => m[1]);
    expect(families).toContain('"Hanken Grotesk", system-ui, sans-serif');
    for (const f of families) expect(f).toMatch(/(?:sans-serif|monospace)$/);
    expect(all).not.toContain("Inter");
  });

  it("renkler theme.ts'ten gelir: CSS'te doğrudan renk yalnız gölgededir, her değişken tanımlıdır", () => {
    const withoutShadows = all.replace(/box-shadow:[^;]*;/g, "");
    expect(withoutShadows).not.toMatch(/#[0-9a-f]{3,8}\b|\b(?:rgb|hsl)a?\(/i);
    const names = Object.keys(colors).map((n) => `--c-${n.replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`)}`);
    const used = new Set(all.match(/--c-[\w-]+/g));
    expect([...used].filter((v) => !names.includes(v))).toEqual([]);
    expect(names.filter((v) => !used.has(v))).toEqual([]);
  });

  it("giriş: 767 px ve altında tek sütun, tek eşik 768 px'tir", () => {
    const css = sheets["login.css"];
    expect(css.match(/@media[^{]*/g)?.map((m) => m.trim())).toEqual(["@media (min-width: 768px)"]);
    const [base = "", wide = ""] = css.split("@media");
    expect(Array.from(base.matchAll(/grid-template-columns:\s*([^;]+);/g), (m) => m[1])).toEqual(["minmax(0, 1fr)"]);
    expect(wide).toContain("grid-template-columns: repeat(2, minmax(0, 1fr))");
    expect(base).not.toMatch(/(?:^|[;{\s])(?:min-)?width:\s*[1-9]\d*px|white-space:\s*nowrap/);
  });

  it("giriş: odak çizgisi görünür, yer tutucu metin okunur renktedir", () => {
    expect(sheets["login.css"]).toMatch(/\.field input:focus-visible, \.login-card button:focus-visible \{ outline: 3px solid var\(--c-accent\)/);
    expect(sheets["login.css"]).toMatch(/::placeholder \{ color: var\(--c-text-muted\); opacity: 1; \}/);
    expect(all).not.toMatch(/focus-visible[^{]*\{[^}]*outline:\s*(?:none|0)/);
  });
});
