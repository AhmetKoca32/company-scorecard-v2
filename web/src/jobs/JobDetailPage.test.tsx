import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { JobDetail } from "../api/jobs";
import { setSession } from "../auth/session";
import { goWith } from "../shell/route";
import { cancelledJob, directJob, jobDetail, jobId, quoteId } from "./fixtures";
import JobDetailPage from "./JobDetailPage";

type Answer = () => Promise<Response>;
const reply =
  (status: number, body: unknown = {}): Answer =>
  () =>
    Promise.resolve(new Response(JSON.stringify(body), { status }));
const network: Answer = () => Promise.reject(new TypeError("network"));
const never: Answer = () => new Promise(() => undefined);
const done = reply(200, { job: { id: jobId, number: "İŞ-003" }, quote: null });

interface Sent {
  path: string;
  key: string;
  body: Record<string, unknown>;
}

function open(read: Answer, change: Answer = never, id = jobId) {
  const answers = { read, change };
  const sent: Sent[] = [];
  const reads: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init: RequestInit = {}) => {
      if (init.method !== "POST") {
        reads.push(url);
        return answers.read();
      }
      const key = (init.headers as Record<string, string>)["Idempotency-Key"] ?? "";
      sent.push({ path: url, key, body: JSON.parse(String(init.body)) as Record<string, unknown> });
      return answers.change();
    }),
  );
  const onExpired = vi.fn();
  render(<JobDetailPage id={id} onSignOut={vi.fn()} onExpired={onExpired} />);
  return { user: userEvent.setup(), answers, sent, reads, onExpired };
}
async function show(job: JobDetail, change?: Answer) {
  const r = open(reply(200, job), change);
  await screen.findByRole("heading", { level: 1, name: job.title });
  return r;
}
type User = ReturnType<typeof userEvent.setup>;

const main = () => screen.getByRole("main");
const button = (name: string) => screen.getByRole("button", { name });
const reason = () => screen.getByLabelText<HTMLTextAreaElement>("Gerekçe");
const count = () => screen.getByLabelText<HTMLInputElement>("Taksit sayısı");
const actions = () => within(main()).queryAllByRole("button").map((b) => b.textContent);
const announced = (text: string) => waitFor(() => expect(screen.getByRole("status")).toHaveTextContent(text));
const info = () => Array.from(screen.getByRole("region", { name: "Bilgiler" }).querySelectorAll("dl > div"), (d) => Array.from(d.children, (c) => c.textContent));
const warning = "Bu iş siz bakarken değişti; son işleminiz kaydedilmedi. Güncel hali aşağıda.";
const collected = "Bu işte tahsilat var; işlem yapılamaz.";

async function replan(user: User, n = "2") {
  await user.click(button("Planı değiştir"));
  await user.clear(count());
  await user.type(count(), n);
  await user.click(button("Planı kaydet"));
}
async function cancel(user: User, why = "Süre yanlış") {
  await user.click(button("İşi iptal et"));
  await user.type(reason(), why);
  await user.click(button("Evet, iptal et"));
}

beforeEach(() => setSession({ accessToken: "t", expiresAt: "x", user: { id: "u", role: "owner", organization: { id: "o" } } }));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
  setSession(null);
  window.location.hash = "";
});

describe("iş ayrıntısı", () => {
  it("tekliften açılan işin bütün alanlarını gösterir ve teklife bağlar", async () => {
    const { reads } = await show(jobDetail());
    expect(reads).toEqual([`/api/v1/jobs/${jobId}`]);
    expect(screen.getByText("İŞ-003 · Atlas Tekstil")).toBeInTheDocument();
    expect(screen.getByText("₺340.000", { selector: ".q-amount" })).toBeInTheDocument();
    expect(screen.getByText("Sözleşme tutarı · KDV hariç")).toBeInTheDocument();
    expect(screen.getByText("Aktif", { selector: ".q-chip" })).toBeInTheDocument();
    expect(screen.getAllByRole("row").map((r) => Array.from(r.children, (c) => c.textContent))).toEqual([
      ["Ay", "Planlanan"],
      ["Ocak 2027", "₺85.000"],
      ["Şubat 2027", "₺85.000"],
      ["Mart 2027", "₺85.000"],
      ["Nisan 2027", "₺85.000"],
      ["Toplam", "₺340.000"],
    ]);
    expect(info()).toEqual([
      ["Durum", "Aktif"],
      ["Kaynak teklif", "TKF-2026-014 · R1"],
      ["Dağıtım", "Eşit taksit · 4 ay"],
      ["Açan", "Aslı Demir"],
      ["Açılış", "28.12.2026"],
    ]);
    expect(screen.getByRole("link", { name: "TKF-2026-014 · R1" })).toHaveAttribute("href", `#teklif/${quoteId}`);
    expect(screen.getByRole("link", { name: "‹ İşler ve Gelir" })).toHaveAttribute("href", "#isler");
  });

  it("iptal edilmiş işte tarih, gerekçe ve iptal eden görünür; düğme yoktur", async () => {
    await show(cancelledJob());
    expect(screen.getByText("İptal", { selector: ".q-chip" })).toBeInTheDocument();
    expect(info().slice(0, 4)).toEqual([
      ["Durum", "İptal · 29.12.2026"],
      ["İptal gerekçesi", "Süre yanlış girildi."],
      ["İptal eden", "Ayşe Yılmaz"],
      ["Kaynak", "Doğrudan"],
    ]);
    expect(actions()).toEqual([]);
  });

  it.each<[string, JobDetail, string[]]>([
    ["tekliften açılan iş", jobDetail(), ["Planı değiştir"]],
    ["teklifsiz iş", directJob(), ["Planı değiştir", "İşi iptal et"]],
    ["satış", jobDetail({ user: { name: "C", role: "sales" }, actions: { change_plan: false, cancel: false } }), []],
    ["finans", directJob({ user: { name: "M", role: "finance" }, actions: { change_plan: false, cancel: false } }), []],
  ])("%s: yalnız yapılabilen işlemlerin düğmesi vardır", async (_, job, want) => {
    await show(job);
    expect(actions()).toEqual(want);
  });

  it("yeni açılan iş, geldiği ekranın mesajıyla görünür", async () => {
    act(() => goWith(`#is/${jobId}`, "İŞ-003 açıldı."));
    await show(jobDetail());
    expect(within(main()).getByText("İŞ-003 açıldı.")).toBeVisible();
    await announced("İŞ-003 açıldı.");
  });
});

describe("ayrıntının durumları", () => {
  it("yükleniyor metni görünür ve duyurulur", async () => {
    open(never);
    expect(within(main()).getByText("İş yükleniyor…")).toBeVisible();
    await announced("İş yükleniyor…");
  });

  it.each<[string, Answer]>([
    ["sunucu hatası", reply(500)],
    ["ağ hatası", network],
    ["iptal bilgisi olmayan iptal", reply(200, { ...cancelledJob(), cancelled: null })],
    ["satırsız plan", reply(200, jobDetail({ plan: { template: "single", lines: [] } }))],
  ])("%s: duyurulan hata, destek kodu ve Tekrar dene", async (_, failure) => {
    const { user, answers } = open(failure);
    expect(await screen.findByRole("alert")).toHaveTextContent(/^İş yüklenemediBir sorun oluştu\..*Destek kodu: req-[0-9a-f]{8}$/);
    answers.read = reply(200, jobDetail());
    await user.click(button("Tekrar dene"));
    expect(await screen.findByRole("heading", { name: "Gelir planı" })).toBeInTheDocument();
    expect(main()).toHaveFocus();
  });

  it("10 saniyede yanıt gelmezse hata gösterir", async () => {
    vi.useFakeTimers();
    open(never);
    await act(() => vi.advanceTimersByTimeAsync(9_999));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(screen.getByRole("alert")).toHaveTextContent("İş yüklenemedi");
  });

  it("bulunamayan iş söylenir ve listeye dönülür; biçimi bozuk kimlikle istek yapılmaz", async () => {
    const { reads } = open(reply(404, { type: "/problems/not-found" }));
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("İş bulunamadıBu iş yok ya da görme yetkiniz yok.");
    expect(screen.getByRole("link", { name: "İşler ve Gelir’e dön" })).toHaveAttribute("href", "#isler");
    expect(reads).toHaveLength(1);
  });

  it("biçimi bozuk kimlikle istek yapılmaz", async () => {
    const { reads } = open(reply(200, jobDetail()), never, "../quotes");
    expect(await screen.findByText("İş bulunamadı")).toBeInTheDocument();
    expect(reads).toEqual([]);
  });

  it("oturum yenilenemezse kabuğa bildirir", async () => {
    const { onExpired } = open(reply(401), reply(401));
    await waitFor(() => expect(onExpired).toHaveBeenCalledTimes(1));
  });
});

describe("plan değiştirme", () => {
  it("form geçerli planla açılır; kaydedince güncel ayrıntı ve başarı mesajı görünür", async () => {
    const { user, sent, answers, reads } = await show(jobDetail(), done);
    await user.click(button("Planı değiştir"));
    expect(screen.getByRole("heading", { level: 2, name: "Planı değiştir" })).toHaveFocus();
    expect(screen.getByRole("radio", { name: "Eşit taksit" })).toBeChecked();
    expect(screen.getByLabelText("Başlangıç ayı")).toHaveValue("2027-01");
    expect(count()).toHaveValue("4");
    await user.clear(count());
    await user.type(count(), "2");
    answers.read = reply(200, jobDetail({ version: 3, plan: { template: "installments", lines: ["2027-01", "2027-02"].map((month) => ({ month, amount_kurus: 17_000_000 })) } }));
    await user.click(button("Planı kaydet"));
    expect(await within(main()).findByText("İŞ-003 planı değişti.")).toBeVisible();
    await announced("İŞ-003 planı değişti.");
    expect(await screen.findByText("Eşit taksit · 2 ay")).toBeInTheDocument();
    expect(main()).toHaveFocus();
    expect(reads).toHaveLength(2);
    expect(sent).toEqual([
      { path: `/api/v1/jobs/${jobId}/plan`, key: expect.stringMatching(/^[0-9a-f-]{36}$/) as string, body: { version: 2, plan: { template: "installments", start: "2027-01", count: 2 } } },
    ]);
  });

  it.each<[string, JobDetail, string]>([
    ["tekliften açılan iş", jobDetail(), "Sözleşme tutarı: ₺340.000 (R1, KDV hariç)"],
    ["teklifsiz iş", directJob(), "Sözleşme tutarı: ₺340.000"],
  ])("%s: formda sözleşme tutarı yazar", async (_, job, want) => {
    const { user } = await show(job);
    await user.click(button("Planı değiştir"));
    expect(screen.getByText(/^Sözleşme tutarı:/)).toHaveTextContent(new RegExp(`^${want.replace(/[().]/g, "\\$&")}$`));
  });

  it("ilk ayı 12 aydan eski plan ay değiştirilmeden kaydedilir", async () => {
    const old = jobDetail({ plan: { template: "single", lines: [{ month: "2025-03", amount_kurus: 34_000_000 }] } });
    const { user, sent } = await show(old, done);
    await user.click(button("Planı değiştir"));
    expect(screen.getByLabelText<HTMLSelectElement>("Ay").options[0]?.value).toBe("2025-03");
    await user.click(button("Planı kaydet"));
    expect(sent[0]?.body.plan).toEqual({ template: "single", start: "2025-03" });
  });

  it("Vazgeç kaydetmez; işlem sürerken ne yeniden gönderilir ne vazgeçilir", async () => {
    const { user, sent, reads } = await show(jobDetail());
    await user.click(button("Planı değiştir"));
    await user.click(button("Vazgeç"));
    expect(screen.getByRole("heading", { name: "Gelir planı" })).toBeInTheDocument();
    expect(main()).toHaveFocus();
    await user.click(button("Planı değiştir"));
    await user.dblClick(button("Planı kaydet"));
    await user.click(button("Vazgeç"));
    expect(button("Planı kaydet")).toHaveAttribute("aria-disabled", "true");
    expect(sent).toHaveLength(1);
    expect(reads).toHaveLength(1);
  });

  it("başarısız olursa hata ve destek kodu görünür, girilenler kalır, yineleme aynı anahtarla gider", async () => {
    const { user, sent, answers } = await show(jobDetail(), network);
    await replan(user);
    expect(await screen.findByRole("alert")).toHaveTextContent(/^İşlem kaydedilemedi.*Destek kodu: req-/);
    expect(count()).toHaveValue("2");
    answers.change = done;
    await user.click(button("Planı kaydet"));
    await within(main()).findByText("İŞ-003 planı değişti.");
    expect(sent[1]).toEqual(sent[0]);
  });

  it("gece açık kalan sekmede form yeni günün aylarıyla açılır", async () => {
    const { user, answers } = await show(jobDetail({ today: "2026-12-31" }));
    answers.read = reply(200, jobDetail({ today: "2027-01-01" }));
    const now = Date.now();
    vi.spyOn(Date, "now").mockReturnValue(now + 36_000_000);
    await user.click(button("Planı değiştir"));
    expect((await screen.findByLabelText<HTMLSelectElement>("Başlangıç ayı")).options[0]?.value).toBe("2026-01");
  });
});

describe("iptal", () => {
  it("ne olacağını söyler, gerekçeyle iptal eder", async () => {
    const { user, sent, answers } = await show(directJob(), done);
    await user.click(button("İşi iptal et"));
    expect(screen.getByRole("heading", { level: 2, name: "İşi iptal et" })).toHaveFocus();
    expect(main()).toHaveTextContent(
      "İŞ-003 iptal edilecek.Silinmez, “İptal edilen” görünümünde kalır; numarası yeniden kullanılmaz.Planı toplamlardan ve aylık dağılımdan düşer. Bu işlem geri alınamaz.",
    );
    expect(reason()).toHaveAccessibleDescription("En çok 500 karakter");
    answers.read = reply(200, cancelledJob({ version: 3 }));
    await user.type(reason(), "Süre yanlış");
    await user.click(button("Evet, iptal et"));
    expect(await within(main()).findByText("İŞ-003 iptal edildi.")).toBeVisible();
    expect(await screen.findByText("İptal · 29.12.2026")).toBeInTheDocument();
    expect(sent.map((s) => [s.path, s.body])).toEqual([[`/api/v1/jobs/${jobId}/cancel`, { version: 2, reason: "Süre yanlış" }]]);
  });

  it.each([
    ["", "Gerekçe girin."],
    ["   ", "Gerekçe girin."],
    ["ş".repeat(501), "En çok 500 karakter olabilir."],
    ["ş".repeat(500), null],
  ])("gerekçe sınırı", async (text, want) => {
    const { user, sent } = await show(directJob());
    await user.click(button("İşi iptal et"));
    await user.click(reason());
    if (text) await user.paste(text);
    await user.click(button("Evet, iptal et"));
    expect(sent).toHaveLength(want ? 0 : 1);
    if (want) {
      expect(reason()).toHaveAccessibleDescription(want);
      expect(reason()).toHaveFocus();
    }
  });

  it("sunucunun gerekçe reddi alanında görünür", async () => {
    const { user } = await show(directJob(), reply(422, { type: "/problems/invalid-fields", errors: [{ field: "reason", code: "too_long" }] }));
    await cancel(user);
    await waitFor(() => expect(reason()).toHaveAccessibleDescription("En çok 500 karakter olabilir."));
    expect(reason()).toHaveValue("Süre yanlış");
  });
});

describe("reddedilen işlem", () => {
  it.each<[string, string, string, (user: User) => Promise<void>]>([
    ["değişmiş iş, plan", "job-changed", warning, replan],
    ["değişmiş iş, iptal", "job-changed", warning, cancel],
    ["iptal edilmiş iş", "transition-not-allowed", warning, replan],
    ["tahsilat, plan", "has-collections", collected, replan],
    ["tahsilat, iptal", "has-collections", collected, cancel],
  ])("%s: uyarı ve güncel hal görünür, form kapanır", async (_, slug, text, act_) => {
    const { user, answers, reads } = await show(directJob(), reply(409, { type: `/problems/${slug}` }));
    answers.read = reply(200, directJob({ version: 9, title: "Yeni ad" }));
    await act_(user);
    expect(await screen.findByRole("heading", { level: 1, name: "Yeni ad" })).toBeInTheDocument();
    expect(within(main()).getByText(text)).toBeVisible();
    await announced(text);
    expect(reads).toHaveLength(2);
    expect(main().querySelector("form")).toBeNull();
  });

  it("yanıtı kaybolan işlemin formundan çıkılınca ayrıntı yenilenir; sonraki işlem yeni hal ve yeni anahtarla gider", async () => {
    const { user, answers, sent, reads } = await show(directJob(), network);
    await replan(user);
    await screen.findByRole("alert");
    answers.read = reply(200, directJob({ version: 3 })); // aslında kaydolmuştu
    await user.click(button("Vazgeç"));
    await screen.findByRole("heading", { level: 1 });
    expect(reads).toHaveLength(2);
    await replan(user, "3");
    expect(sent[1]?.body.version).toBe(3);
    expect(sent[1]?.key).not.toBe(sent[0]?.key);
  });

  it("artık görünmeyen iş bulunamadı olur", async () => {
    const { user } = await show(directJob(), reply(404, { type: "/problems/not-found" }));
    await cancel(user);
    expect(await screen.findByText("İş bulunamadı")).toBeInTheDocument();
  });
});

describe("klavye", () => {
  async function walk(user: User, order: Array<HTMLElement | null>) {
    for (const el of order) {
      await user.tab();
      expect(el).toHaveFocus();
    }
  }
  it("ayrıntıda ve iki formda bütün öğelere sırayla ulaşılır", async () => {
    const { user } = await show(directJob());
    act(() => main().focus());
    await walk(user, [screen.getByRole("link", { name: "‹ İşler ve Gelir" }), button("Planı değiştir"), button("İşi iptal et"), screen.getByRole("region", { name: "Gelir planı" })]);
    await user.click(button("Planı değiştir"));
    await walk(user, [screen.getByRole("radio", { name: "Eşit taksit" }), screen.getByLabelText("Başlangıç ayı"), count(), button("Planı kaydet"), button("Vazgeç")]);
    await user.click(button("Vazgeç"));
    await user.click(button("İşi iptal et"));
    await walk(user, [reason(), button("Evet, iptal et"), button("Vazgeç")]);
  });
});
