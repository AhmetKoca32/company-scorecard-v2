import css from "./jobs.css?raw";

const plain = css.replace(/\/\*[\s\S]*?\*\//g, "");
const base = plain.slice(0, plain.indexOf("@media"));

/** Gerçek düzen tarayıcıda ölçülür; burada kurallar sınanır. */
describe("İşler ve Gelir düzen kuralları", () => {
  it("CSS gerçekten okunur ve tek eşik 768 px'tir", () => {
    expect(css.length).toBeGreaterThan(500);
    expect(plain.match(/@media[^{]*/g)?.map((m) => m.trim())).toEqual(["@media (min-width: 768px)"]);
  });

  it("ızgaralar tek sütundur; altı ay her genişlikte yan yanadır", () => {
    expect(new Set(Array.from(plain.matchAll(/grid-template-columns:\s*([^;]+);/g), (m) => m[1]))).toEqual(new Set(["minmax(0, 1fr)"]));
    expect(base).toMatch(/\.j-chart ul \{ flex-wrap: nowrap/);
  });

  it("tutarlar bölünmez", () => {
    expect(base).toMatch(/\.j-chart b \{[^}]*white-space: nowrap/);
    expect(base).toMatch(/\.j-preview dd \{[^}]*white-space: nowrap/);
  });
});
