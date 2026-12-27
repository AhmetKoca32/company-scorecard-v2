import { request, type Failure } from "./request";

export { newRequestId } from "./request";

/** Bir toplam ve kaç kayıttan oluştuğu; tutar kuruştur. */
export interface Total {
  total_kurus: number;
  count: number;
}

/** Sunucunun karne yanıtı. null "veri yok" demektir, 0 değil. */
export interface Scorecard {
  user: { name: string; role: string };
  organization: { name: string };
  /** month: kurumun takviminde YYYY-MM; tarayıcının saati kullanılmaz. */
  period: { year: number; quarter: number; month: string };
  /** Yalnız açık teklifler hesaplanıyor; öteki üçü henüz hep null'dır. */
  heroes: { quarter_target: null; open_quotes: Total | null; month_net: null; overdue: null };
}

export type ScorecardResult = { kind: "ok"; scorecard: Scorecard } | Failure;

export function isTotal(v: unknown): v is Total {
  const t = v as Partial<Total> | null | undefined;
  return Number.isSafeInteger(t?.total_kurus) && Number.isSafeInteger(t?.count);
}

/** Eksik ya da tanınmayan rakam hatadır: ekranda "veri yok" gibi görünmemeli. */
function isHeroes(v: unknown): v is Scorecard["heroes"] {
  const h = v as Partial<Scorecard["heroes"]> | null | undefined;
  return h?.quarter_target === null && h.month_net === null && h.overdue === null && (h.open_quotes === null || isTotal(h.open_quotes));
}

function isScorecard(v: unknown): v is Scorecard {
  const s = v as Partial<Scorecard> | null;
  return (
    typeof s?.user?.name === "string" &&
    typeof s.user.role === "string" &&
    typeof s.organization?.name === "string" &&
    typeof s.period?.year === "number" &&
    typeof s.period.quarter === "number" &&
    /^\d{4}-(0[1-9]|1[0-2])$/.test(s.period.month) &&
    isHeroes(s.heroes)
  );
}

export function loadScorecard(): Promise<ScorecardResult> {
  return request("/api/v1/scorecard", async (res): Promise<ScorecardResult | null> => {
    if (res.status !== 200) return null;
    const body: unknown = await res.json();
    return isScorecard(body) ? { kind: "ok", scorecard: body } : null;
  });
}
