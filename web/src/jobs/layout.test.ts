import quotesCss from "../quotes/quotes.css?raw";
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

  // Paketteki sıra import'lara göre değişir: iki dosyanın çeliştiği yerde sonuç sıraya bağlı olamaz.
  it.each([
    ["jobs.css sonra", quotesCss + css],
    ["jobs.css önce", css + quotesCss],
  ])("quotes.css ile hangi sırayla yüklenirse yüklensin aynı sonuç çıkar: %s", (_, both) => {
    const row = "<tr><td>1</td><td>2</td><td>3</td><td>4</td><td>5</td></tr>";
    document.head.innerHTML = `<style>${both.replace(/@media[^{]*\{(?:[^{}]*\{[^{}]*\})*\s*\}/g, "")}</style>`;
    document.body.innerHTML = `<div class="q-history j-plan"><table>${row}</table></div>
      <div class="q-table j-table"><table>${row}</table></div>
      <div class="q-chart j-chart"><ul><li><b>1</b></li></ul></div>`;
    const style = (selector: string) => {
      const found = document.querySelector(selector);
      if (!found) throw new Error(selector);
      return getComputedStyle(found);
    };
    expect(style(".j-plan table").minWidth).toBe("380px");
    expect(style(".j-plan td:nth-child(2)").textAlign).toBe("right");
    expect(style(".j-table td:last-child").textAlign).toBe("left");
    expect(style(".j-table td:nth-child(3)").textAlign).toBe("right");
    expect(style(".j-chart ul").flexWrap).toBe("nowrap");
    expect(style(".j-chart li").flexBasis).toMatch(/^0(px|%)?$/);
    expect(style(".j-chart b").fontSize).toBe("14px");
    document.head.innerHTML = "";
    document.body.innerHTML = "";
  });

  it("tutarlar bölünmez", () => {
    expect(base).toMatch(/\.j-chart b \{[^}]*white-space: nowrap/);
    expect(base).toMatch(/\.j-preview dd \{[^}]*white-space: nowrap/);
  });
});
