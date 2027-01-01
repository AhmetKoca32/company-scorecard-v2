import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { JobList } from "../api/jobs";
import { setSession } from "../auth/session";
import { emptyJobs, jobId, jobList, jobRow } from "./fixtures";
import JobsPage from "./JobsPage";

type Answer = () => Promise<Response>;
const reply =
  (status: number, body: unknown = {}): Answer =>
  () =>
    Promise.resolve(new Response(JSON.stringify(body), { status }));
const never: Answer = () => new Promise(() => undefined);

function open(read: Answer, cancelled = false) {
  const answers = { read };
  const reads: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string) => {
      reads.push(url);
      return url.endsWith("/customers") ? reply(200, { customers: [] })() : answers.read();
    }),
  );
  const onExpired = vi.fn();
  render(<JobsPage cancelled={cancelled} onSignOut={vi.fn()} onExpired={onExpired} />);
  return { user: userEvent.setup(), answers, reads, onExpired };
}
async function show(list: JobList, cancelled = false) {
  const r = open(reply(200, list), cancelled);
  await screen.findByRole("heading", { level: 1, name: "İşler ve Gelir" });
  await waitFor(() => expect(screen.queryByText("İşler yükleniyor…", { selector: "main *" })).not.toBeInTheDocument());
  return r;
}
const main = () => screen.getByRole("main");
const cells = () => screen.getAllByRole("row").slice(1).map((r) => within(r).getAllByRole("cell").map((c) => c.textContent));
const months = () => Array.from(main().querySelectorAll(".j-chart li"), (li) => li.textContent);

beforeEach(() => setSession({ accessToken: "t", expiresAt: "x", user: { id: "u", role: "owner", organization: { id: "o" } } }));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
  setSession(null);
});

describe("İşler ve Gelir", () => {
  it("aktif işleri sunucunun sırasıyla, toplamı, adedi ve altı ayı gösterir", async () => {
    const { reads } = await show(jobList());
    expect(reads).toEqual(["/api/v1/jobs?view=active"]);
    expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual(["İş", "Müşteri", "Sözleşme tutarı", "Plan", "Kaynak"]);
    expect(cells()).toEqual([
      ["Enerji İzleme YazılımıİŞ-003", "Atlas Tekstil", "₺340.000", "Oca 2027 – Nis 20274 satır", "TKF-2026-014"],
      ["Aylık BakımİŞ-002", "Doruk Gıda", "₺180.000", "Oca 2027 – Ara 202712 satır", "Doğrudan"],
      ["Pano YenilemeİŞ-001", "Vega Lojistik", "₺100.000", "Ara 20261 satır", "TKF-2026-006"],
    ]);
    expect(screen.getByRole("link", { name: "Enerji İzleme Yazılımı" })).toHaveAttribute("href", `#is/${jobId}`);
    expect(main().querySelector(".q-total")).toHaveTextContent(/^Aktif işlerin toplamı₺620.0003 aktif iş · tüm tutarlar KDV hariç$/);
  });

  it("aylık dağılım yıl geçişinde de metin olarak okunur; plansız ay ₺0'dır ve çubuğu yoktur", async () => {
    await show(jobList());
    expect(screen.getByRole("region", { name: "Bu ay ve sonraki 5 ayın planı" })).toBeInTheDocument();
    expect(months()).toEqual([
      "₺0₺0AraAralık 2026",
      "₺133K₺133.333OcaOcak 2027",
      "₺133K₺133.333ŞubŞubat 2027",
      "₺100K₺100.000MarMart 2027",
      "₺100K₺100.000NisNisan 2027",
      "₺15K₺15.000MayMayıs 2027",
    ]);
    expect(main().querySelectorAll(".q-bar")).toHaveLength(5);
  });

  it("satış kendi toplamını görür ve iş açamaz", async () => {
    await show(jobList({ own_only: true, may_open: false }));
    expect(screen.getByText("Aktif işlerimin toplamı")).toBeInTheDocument();
    expect(within(main()).queryAllByRole("button")).toEqual([]);
  });

  it("iptal edilenlerde toplam, dağılım ve yeni iş düğmesi yoktur", async () => {
    const { reads } = await show(jobList({ total_kurus: 0, jobs: [jobRow()] }), true);
    expect(reads).toEqual(["/api/v1/jobs?view=cancelled"]);
    expect(cells()).toHaveLength(1);
    expect(main().querySelector(".q-summary")).toBeNull();
    expect(within(main()).queryAllByRole("button")).toEqual([]);
    const views = within(screen.getByRole("navigation", { name: "Görünüm" })).getAllByRole("link");
    expect(views.map((v) => [v.textContent, v.getAttribute("href"), v.getAttribute("aria-current")])).toEqual([
      ["Aktif", "#isler", null],
      ["İptal edilen", "#isler/iptal-edilen", "page"],
    ]);
  });

  it.each([
    ["sahip", emptyJobs(), false, "Henüz iş yok", "Bir teklif kazanılınca işi burada görünür. Teklifi olmayan işi “+ Yeni iş” ile açabilirsiniz."],
    ["finans", emptyJobs({ may_open: false }), false, "Henüz iş yok", "Bir teklif kazanılınca işi burada görünür."],
    ["iptal edilen", emptyJobs(), true, "İptal edilen iş yok", ""],
  ])("boş liste, %s", async (_, list, cancelled, title, hint) => {
    await show(list, cancelled);
    const heading = screen.getByRole("heading", { level: 2, name: title });
    expect(heading.nextElementSibling?.textContent).toBe(hint);
    expect(main().querySelector(".q-summary")).toBeNull();
  });
});

describe("listenin durumları", () => {
  it("yükleniyor metni görünür ve duyurulur", async () => {
    open(never);
    expect(within(main()).getByText("İşler yükleniyor…")).toBeVisible();
    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("İşler yükleniyor…"));
  });

  it.each<[string, Answer]>([
    ["sunucu hatası", reply(500)],
    ["ağ hatası", () => Promise.reject(new TypeError("network"))],
    ["eksik ay", reply(200, jobList({ months: jobList().months.slice(1) }))],
    ["bozuk satır", reply(200, { ...jobList(), jobs: [{ ...jobRow(), first_month: "2027-13" }] })],
  ])("%s: duyurulan hata, destek kodu ve Tekrar dene", async (_, failure) => {
    const { user, answers } = open(failure);
    expect(await screen.findByRole("alert")).toHaveTextContent(/^İşler yüklenemediBir sorun oluştu\..*Destek kodu: req-[0-9a-f]{8}$/);
    answers.read = reply(200, jobList());
    await user.click(screen.getByRole("button", { name: "Tekrar dene" }));
    expect(await screen.findByRole("table")).toBeInTheDocument();
    expect(main()).toHaveFocus();
  });

  it("10 saniyede yanıt gelmezse hata gösterir", async () => {
    vi.useFakeTimers();
    open(never);
    await act(() => vi.advanceTimersByTimeAsync(9_999));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(screen.getByRole("alert")).toHaveTextContent("İşler yüklenemedi");
  });

  it("oturum yenilenemezse kabuğa bildirir", async () => {
    const { onExpired } = open(reply(401));
    await waitFor(() => expect(onExpired).toHaveBeenCalledTimes(1));
  });
});

describe("klavye ve form", () => {
  it("bütün öğelere sırayla ulaşılır", async () => {
    const { user } = await show(jobList());
    main().focus();
    const link = (name: string) => screen.getByRole("link", { name });
    const order = [
      screen.getByRole("button", { name: "+ Yeni iş" }),
      link("Aktif"),
      link("İptal edilen"),
      screen.getByRole("region", { name: "İşler ve Gelir" }),
      link("Enerji İzleme Yazılımı"),
      link("Aylık Bakım"),
      link("Pano Yenileme"),
    ];
    for (const el of order) {
      await user.tab();
      expect(el).toHaveFocus();
    }
    expect(main().querySelectorAll("a, button, input, select, [tabindex='0']")).toHaveLength(order.length);
  });

  it("gece açık kalan sekmede form yeni günün aylarıyla açılır", async () => {
    const { user, answers, reads } = await show(jobList({ today: "2026-12-31" }));
    answers.read = reply(200, jobList({ today: "2027-01-01" }));
    const now = Date.now();
    vi.spyOn(Date, "now").mockReturnValue(now + 36_000_000);
    await user.click(screen.getByRole("button", { name: "+ Yeni iş" }));
    expect(await screen.findByLabelText("Ay")).toHaveValue("2027-01");
    expect(reads.filter((r) => r.includes("/jobs"))).toHaveLength(2);
  });
});
