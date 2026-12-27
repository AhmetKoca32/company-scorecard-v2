import css from "./quotes.css?raw";

const plain = css.replace(/\/\*[\s\S]*?\*\//g, "");
const split = plain.indexOf("@media");
const base = plain.slice(0, split);
const wide = plain.slice(split);

/** Gerçek düzen tarayıcıda ölçülür; burada kurallar sınanır. */
describe("Teklif Hattı düzen kuralları", () => {
  it("CSS gerçekten okunur ve tek eşik 768 px'tir", () => {
    expect(css.length).toBeGreaterThan(500);
    expect(plain.match(/@media[^{]*/g)?.map((m) => m.trim())).toEqual(["@media (min-width: 768px)"]);
  });

  it("767 px ve altında her ızgara tek sütundur; üstünde form alanları ikişerlidir", () => {
    const columns = Array.from(base.matchAll(/grid-template-columns:\s*([^;]+);/g), (m) => m[1]);
    expect(columns.length).toBeGreaterThanOrEqual(3);
    expect(new Set(columns)).toEqual(new Set(["minmax(0, 1fr)"]));
    expect(wide).toMatch(/\.q-row \{ grid-template-columns: repeat\(2, minmax\(0, 1fr\)\); \}/);
  });

  it("geniş tablo sayfayı değil kendi kartını kaydırır", () => {
    expect(base).toMatch(/\.q-table \{[^}]*overflow-x: auto/);
  });

  it("sürüm tablosu da kendi kartını kaydırır; durum etiketi bölünmez", () => {
    expect(base).toMatch(/\.q-scroll \{ overflow-x: auto; \}/);
    expect(base).toMatch(/\.q-chip \{[^}]*white-space: nowrap/);
  });

  it("uzun toplam masaüstünde küçülür, telefonda aynı kalır", () => {
    expect(wide).toMatch(/\.q-sum\.q-long \{ font-size: 44px; \}/);
    expect(base).not.toContain("q-long");
  });

  it("çubuk boyu tutarın payıyla orantılıdır", () => {
    expect(base).toMatch(/\.q-bar \{ height: calc\(var\(--share\) \* 118px\)/);
  });
});
