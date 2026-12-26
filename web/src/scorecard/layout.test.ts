import css from "./scorecard.css?raw";

const plain = css.replace(/\/\*[\s\S]*?\*\//g, "");
const split = plain.indexOf("@media");
const base = plain.slice(0, split);
const wide = plain.slice(split);

/** Seçiciyi tam olarak içeren kuralların bildirimleri. */
function rule(block: string, selector: string): string {
  return Array.from(block.matchAll(/([^{}]+)\{([^{}]*)\}/g))
    .filter(([, s]) => s?.split(",").some((x) => x.trim() === selector))
    .map(([, , d]) => d)
    .join(";");
}

/** jsdom genişlik eşiğini uygulamaz; gerçek düzen ekran görüntüsüyle gösterilir. Burada kurallar sınanır. */
describe("düzen kuralları", () => {
  it("CSS gerçekten okunur", () => {
    expect(css.length).toBeGreaterThan(500);
    expect(rule(base, ".sc-shell")).toContain("display: grid");
  });

  it("tek eşik 768 px'tir", () => {
    expect(plain.match(/@media[^{]*/g)?.map((m) => m.trim())).toEqual(["@media (min-width: 768px)"]);
  });

  it("767 px ve altında her ızgara tek sütundur", () => {
    const columns = Array.from(base.matchAll(/grid-template-columns:\s*([^;]+);/g), (m) => m[1]);
    expect(columns.length).toBeGreaterThanOrEqual(3);
    expect(new Set(columns)).toEqual(new Set(["minmax(0, 1fr)"]));
    for (const s of [".sc-shell", ".sc-shell main", ".sc-heroes", ".sc-pair", ".sc-split"]) {
      expect(rule(base, s)).toContain("grid-template-columns: minmax(0, 1fr)");
    }
  });

  it("duyuru bölgesi görünmez ve yer kaplamaz, ama ekran okuyucudan gizlenmez", () => {
    const announce = rule(base, ".sc-announce");
    expect(announce).toContain("position: absolute");
    expect(announce).toContain("clip-path: inset(50%)");
    expect(announce).not.toMatch(/display:\s*none|visibility:\s*hidden/);
  });

  it("768 px ve üstünde menü yandadır", () => {
    expect(rule(wide, ".sc-shell:not(.sc-center)")).toContain("grid-template-columns: 220px minmax(0, 1fr)");
    expect(rule(wide, ".sc-nav")).toContain("flex-direction: column");
  });

  it("768 px ve üstünde kullanıcı bilgisi sol sütunun dibinde, içerik sağ sütundadır; durum ekranı bu ızgaraya girmez", () => {
    expect(rule(wide, ".sc-body")).toContain("display: contents");
    expect(rule(wide, ".sc-nav")).toContain("grid-area: 1 / 1");
    expect(rule(wide, ".sc-bar")).toContain("grid-area: 2 / 1");
    expect(rule(wide, ".sc-bar")).toContain("align-self: end");
    expect(rule(wide, ".sc-out")).toContain("position: static");
    expect(rule(wide, ".sc-shell:not(.sc-center) main")).toContain("grid-area: 1 / 2 / -1 / 3");
    expect(rule(wide, ".sc-shell:not(.sc-center)")).toContain("var(--c-side) 220px");
    expect(rule(wide, ".sc-shell")).toBe("");
  });

  it("dönem satırı bandın üstündedir; başlık bölgesi konumlu değildir", () => {
    expect(rule(wide, ".sc-title")).toMatch(/position: absolute;\s*z-index: 1/);
    for (const block of [base, wide]) expect(rule(block, ".sc-bar")).not.toMatch(/position:|transform:|z-index:/);
  });

  it("telefonda Çıkış en üsttedir", () => {
    expect(rule(base, ".sc-out")).toMatch(/position: absolute;\s*top: 10px/);
  });

  it("koyu zemindeki öğelerin odak çizgisi açık renktir ve hiçbir eşikte değişmez", () => {
    for (const s of [".sc-nav a:focus-visible", ".sc-out button:focus-visible"]) {
      expect(rule(base, s)).toContain("outline: 3px solid var(--c-on-dark)");
      expect(rule(wide, s)).toBe("");
    }
  });

  it("768 px ve üstünde grafik ve listeler yan yanadır (2:1), dar kalınca alt alta iner", () => {
    expect(rule(wide, ".sc-split")).toContain("flex-wrap: wrap");
    expect(rule(wide, ".sc-chart")).toContain("flex: 2 1 440px");
    expect(rule(wide, ".sc-pair")).toContain("flex: 1 1 220px");
  });

  it("içerik yatay kaydırma gerektirmez: sabit genişlik yok, uzun sözcük bölünür", () => {
    expect(rule(base, ".sc-shell")).toContain("overflow-wrap: anywhere");
    expect(rule(base, ".sc-bar")).toContain("flex-wrap: wrap");
    expect(base).not.toMatch(/(?:^|[;{\s])(?:min-)?width:\s*[1-9]\d*px/);
    expect(base).not.toMatch(/white-space:\s*nowrap/);
  });
});
