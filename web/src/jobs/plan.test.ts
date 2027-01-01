import cases from "../../../internal/jobs/domain/testdata/plan_cases.json?raw";
import type { PlanInput } from "../api/jobs";
import { spreadName } from "./labels";
import { contractOf, draftOf, firstMonths, inputOf, manualTotal, monthAt, monthNo, newDraft, spread, sum } from "./plan";

type Line = [month: string, liras: number];
interface Case {
  name: string;
  amount: number;
  inForce?: string;
  plan: Omit<PlanInput, "lines"> & { lines?: Line[] };
  lines?: Line[];
  errors?: string[];
}
const file = JSON.parse(cases) as { present: string; cases: Case[] };
const kurus = (lines: Line[]) => lines.map(([month, liras]) => ({ month, amount_kurus: liras * 100 }));
const range = firstMonths("2026-12-28");

describe("gelir planı hesabı", () => {
  // "no template" dışında: ekranda şablon hep seçilidir.
  const shared = file.cases.filter((c) => c.plan.template as string);

  it("sunucuyla aynı örnek dosyası okunur", () => {
    expect(shared.length).toBeGreaterThan(25);
    expect(file.cases.length - shared.length).toBe(1);
  });

  it.each(shared.map((c) => [c.name, c] as const))("%s", (_, c) => {
    const { lines, ...rest } = c.plan;
    const got = spread({ ...rest, ...(lines ? { lines: kurus(lines) } : {}) }, c.amount * 100, firstMonths(`${file.present}-28`, c.inForce));
    if (c.lines) expect(got).toEqual({ lines: kurus(c.lines), errors: null });
    else expect(Object.entries(got.errors ?? {}).map(([field, code]) => `${field}: ${String(code)}`)).toEqual(c.errors);
  });

  it("her tutar ve ay sayısında toplam tutar, satırlar en çok bir lira farklıdır", () => {
    for (const liras of [60, 61, 100, 99_999, 340_001, 999_999_999]) {
      for (let count = 2; count <= 60; count++) {
        const { lines } = spread({ template: "installments", start: "2026-12", count }, liras * 100, range);
        const amounts = (lines ?? []).map((l) => l.amount_kurus);
        expect(amounts).toHaveLength(count);
        expect(sum(amounts)).toBe(liras * 100);
        expect(Math.max(...amounts) - Math.min(...amounts)).toBeLessThanOrEqual(100);
      }
    }
  });

  it("61 satır reddedilir, 60 satır kabul edilir", () => {
    const manual = (n: number) => spread({ template: "manual", lines: Array.from({ length: n }, (_, i) => ({ month: monthAt(monthNo("2026-12") + i), amount_kurus: 100 })) }, n * 100, range);
    expect(manual(60).lines).toHaveLength(60);
    expect(manual(61).errors).toEqual({ "plan.lines": "too_many" });
  });

  it("aylar yıl sınırından geçer", () => {
    expect(monthAt(monthNo("2026-12") + 1)).toBe("2027-01");
    expect(monthAt(monthNo("2027-01") - 1)).toBe("2026-12");
    expect([monthAt(range.from), monthAt(range.to)]).toEqual(["2025-12", "2028-12"]);
    expect(monthAt(firstMonths("2026-12-28", "2025-03").from)).toBe("2025-03");
    expect(monthAt(firstMonths("2026-12-28", "2026-03").from)).toBe("2025-12");
  });

  it("aylık tutar × ay sayısı sözleşme tutarıdır; sınırı aşan çarpım söylenir", () => {
    expect(contractOf(1_500_000, "2027-01", "2027-12")).toEqual({ amount: 18_000_000, months: 12 });
    expect(contractOf(49_999_999_900, "2027-01", "2027-02")).toEqual({ amount: 99_999_999_800, months: 2 });
    expect(contractOf(50_000_000_000, "2027-01", "2027-02")).toBe("too_much");
    for (const end of ["", "2027-01", "2026-12", "2032-01"]) expect(contractOf(100, "2027-01", end)).toBeNull();
    expect(contractOf(null, "2027-01", "2027-02")).toBeNull();
  });
});

describe("form ve plan", () => {
  it("form Tek seferlik ve bu ay ile açılır", () => {
    expect(inputOf(newDraft("2026-12-28"))).toEqual({ template: "single", start: "2026-12" });
  });

  it.each<[PlanInput, number]>([
    [{ template: "single", start: "2027-01" }, 100],
    [{ template: "installments", start: "2027-01", count: 3 }, 10_000_000],
    [{ template: "monthly", start: "2026-11", end: "2027-02" }, 700],
    [{ template: "manual", lines: [{ month: "2026-12", amount_kurus: 123_400 }, { month: "2027-06", amount_kurus: 100 }] }, 123_500],
  ])("geçerli planla açılan form aynı planı verir: %o", (plan, amount) => {
    const { lines } = spread(plan, amount, range);
    expect(inputOf(draftOf({ template: plan.template, lines: lines ?? [] }))).toEqual(plan);
  });

  it.each(["", "3,5", "-3", "abc", "3 0"])("okunamayan taksit sayısı reddedilir: %s", (count) => {
    const input = inputOf({ ...newDraft("2026-12-28"), template: "installments", count });
    expect(spread(input, 10_000, range).errors).toEqual({ "plan.count": "out_of_range" });
  });

  it("satır toplamında boş satır sayılmaz, okunamayan tutar toplamı bilinmez yapar", () => {
    const line = (amount: string, id: number) => ({ id, month: "2027-01", amount });
    expect(manualTotal([line("100.000", 0), line("", 1)])).toBe(10_000_000);
    expect(manualTotal([line("100.000", 0), line("1,5", 1)])).toBeNull();
  });

  it("bölünmüş satır dağıtımın ay sayısını artırmaz", () => {
    const split = ["2027-01", "2027-01", "2027-02"].map((month) => ({ month, amount_kurus: 100 }));
    expect(spreadName("installments", split)).toBe("Eşit taksit · 2 ay");
    expect(spreadName("manual", split)).toBe("Elle · 3 satır");
  });
});
