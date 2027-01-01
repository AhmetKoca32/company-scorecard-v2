import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { Done, QuoteDetail } from "../api/quoteLifecycle";
import { setSession } from "../auth/session";
import { jobId } from "../jobs/fixtures";
import { detail, draftDetail, lostDetail, quoteId, revisingDetail, wonDetail } from "./fixtures";
import QuoteDetailPage from "./QuoteDetailPage";

type Answer = () => Promise<Response>;
const reply =
  (status: number, body: unknown = {}): Answer =>
  () =>
    Promise.resolve(new Response(JSON.stringify(body), { status }));
const network: Answer = () => Promise.reject(new TypeError("network"));
const never: Answer = () => new Promise(() => undefined);
const done = (change: Done, quote: QuoteDetail) => reply(200, { change, quote });
const changedTo = reply(409, { type: "/problems/quote-changed" });

interface Sent {
  path: string;
  key: string;
  body: Record<string, unknown>;
}

/** Yanıtları test sırasında değiştirilebilen sunucu ile ayrıntıyı açar. */
function open(read: Answer, change: Answer = never) {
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
      sent.push({ path: url.slice(url.lastIndexOf("/") + 1), key, body: JSON.parse(String(init.body)) as Record<string, unknown> });
      return answers.change();
    }),
  );
  const onExpired = vi.fn();
  render(<QuoteDetailPage id={quoteId} onSignOut={vi.fn()} onExpired={onExpired} />);
  return { user: userEvent.setup(), answers, sent, reads, onExpired };
}
async function show(quote: QuoteDetail, change?: Answer) {
  const r = open(reply(200, quote), change);
  await screen.findByRole("heading", { level: 1, name: quote.title });
  return r;
}

const main = () => screen.getByRole("main");
const button = (name: string) => screen.getByRole("button", { name });
const note = (label = "Revizyon notu") => screen.getByLabelText<HTMLTextAreaElement>(label);
const amount = () => screen.getByLabelText<HTMLInputElement>("Tutar (₺, KDV hariç)");
const validUntil = () => screen.getByLabelText<HTMLInputElement>("Son geçerlilik tarihi");
const radio = (name: string) => screen.getByRole<HTMLInputElement>("radio", { name });
const reason = () => screen.getByLabelText<HTMLSelectElement>("Kayıp nedeni");
const actions = () => within(main()).queryAllByRole("button").map((b) => b.textContent);
const announced = (text: string) => waitFor(() => expect(screen.getByRole("status")).toHaveTextContent(text));
const info = () => {
  const section = screen.getByRole("region", { name: "Bilgiler" });
  return Array.from(section.querySelectorAll("dl > div"), (d) => Array.from(d.children, (c) => c.textContent));
};
const warning = "Bu teklif siz bakarken değişti; son işleminiz kaydedilmedi. Güncel hali aşağıda.";
type User = ReturnType<typeof userEvent.setup>;
async function fillLost(user: User) {
  await user.click(button("Sonuçlandır"));
  await user.click(radio("Kaybedildi"));
  await user.selectOptions(reason(), "price");
  await user.type(note("Sonuç notu"), "Pahalı");
}

beforeEach(() => setSession({ accessToken: "t", expiresAt: "x", user: { id: "u", role: "owner", organization: { id: "o" } } }));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
  setSession(null);
});

describe("teklif ayrıntısı", () => {
  it("başlık, geçerli sürüm, bilgiler ve bütün sürümler yeniden eskiye görünür", async () => {
    await show(detail());
    expect(screen.getByText("TKF-2026-013 · Kuzey Enerji")).toBeInTheDocument();
    expect(screen.getByText("₺495.000", { selector: ".q-amount" })).toBeInTheDocument();
    expect(screen.getByText("Gönderildi", { selector: ".q-chip" })).toBeInTheDocument();
    expect(main().querySelector(".q-meta")).toHaveTextContent(/^R1 · KDV hariç · 24 gün kaldı$/);
    expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual(["Sürüm", "Tutar", "Geçerlilik", "Not", "Ekleyen"]);
    const rows = screen.getAllByRole("row").slice(1);
    expect(rows.map((r) => within(r).getAllByRole("cell").map((c) => c.textContent))).toEqual([
      ["R1Geçerli", "₺495.000", "20.01.2027", "Bakım ziyareti ayda bire indirildi.", "Can Er23.12.2026"],
      ["R0", "₺520.000", "20.01.2027", "İlk sürüm", "Aslı Demir21.12.2026"],
    ]);
    expect(info()).toEqual([
      ["Sorumlu", "Aslı Demir"],
      ["Açılış", "21.12.2026"],
      ["Durum", "Gönderildi · 26.12.2026"],
    ]);
  });

  it("sonuçlanmış teklifte sonuç bilgileri vardır; kalan süre ve düğme yoktur", async () => {
    await show(lostDetail());
    expect(main().querySelector(".q-meta")).toHaveTextContent(/^R1 · KDV hariç$/);
    expect(info()).toEqual([
      ["Sonuç", "Kaybedildi · 27.12.2026"],
      ["Kayıp nedeni", "Diğer"],
      ["Sonuç notu", "Yatırım ertelendi."],
      ["Sonuçlandıran", "Ayşe Yılmaz"],
      ["Sorumlu", "Aslı Demir"],
      ["Açılış", "21.12.2026"],
    ]);
    expect(actions()).toEqual([]);
  });

  it("nedeni ve notu olmayan sonuçta o satırlar yoktur", async () => {
    await show(lostDetail({ status: "won", closing: { outcome: "won", on: "2026-12-27", reason: null, note: null, by: "Can Er" } }));
    expect(info().map((r) => r[0])).toEqual(["Sonuç", "İş", "Sonuçlandıran", "Sorumlu", "Açılış"]);
  });

  it.each([
    ["taslak", draftDetail(), ["Gönderildi olarak işaretle", "Revizyon ekle", "Sonuçlandır"]],
    ["gönderildi", detail(), ["Revizyon ekle", "Sonuçlandır"]],
    ["revizyonda", revisingDetail(), ["Gönderildi olarak işaretle", "Revizyon ekle", "Sonuçlandır"]],
    ["finans", detail({ user: { name: "M", role: "finance" }, actions: { send: false, revise: false, outcomes: [], open_job: false, undo_win: false } }), []],
  ])("%s: yalnız yapılabilen işlemlerin düğmesi vardır", async (_, quote, want) => {
    await show(quote);
    expect(actions()).toEqual(want);
  });
});

describe("ayrıntının durumları", () => {
  it("yükleniyor metni görünür ve duyurulur", async () => {
    open(never);
    expect(within(main()).getByText("Teklif yükleniyor…")).toBeVisible();
    await announced("Teklif yükleniyor…");
  });

  it.each([
    ["sunucu hatası", reply(500)],
    ["ağ hatası", network],
    ["hız sınırı", reply(429)],
  ])("%s: duyurulan hata, destek kodu ve Tekrar dene", async (_, failure) => {
    const { user, answers } = open(failure);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      /^Teklif yüklenemediBir sorun oluştu\. Lütfen tekrar deneyin\. Sorun sürerse destek koduyla bize ulaşın\.Destek kodu: req-[0-9a-f]{8}$/,
    );
    answers.read = reply(200, detail());
    await user.click(button("Tekrar dene"));
    expect(await screen.findByRole("heading", { name: "Revizyon geçmişi" })).toBeInTheDocument();
    expect(main()).toHaveFocus();
  });

  it("10 saniyede yanıt gelmezse hata gösterir", async () => {
    vi.useFakeTimers();
    open(never);
    await act(() => vi.advanceTimersByTimeAsync(9_999));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(screen.getByRole("alert")).toHaveTextContent("Teklif yüklenemedi");
  });

  it("bulunamayan teklif söylenir ve listeye dönülür", async () => {
    open(reply(404, { type: "/problems/not-found" }));
    const alert = await screen.findByRole("alert");
    expect(within(alert).getByRole("heading", { level: 1, name: "Teklif bulunamadı" })).toBeInTheDocument();
    expect(alert).toHaveTextContent("Bu teklif yok ya da görme yetkiniz yok.");
    expect(screen.getByRole("link", { name: "Teklif Hattı’na dön" })).toHaveAttribute("href", "#teklif-hatti");
  });

  it("oturum yenilenemezse kabuğa bildirir", async () => {
    const { onExpired } = open(reply(401), reply(401));
    await waitFor(() => expect(onExpired).toHaveBeenCalledTimes(1));
  });
});

describe("gönderildi olarak işaretleme", () => {
  it("durum değişir, başarı mesajı görünür ve duyurulur", async () => {
    const { user, sent, reads } = await show(draftDetail(), done({ operation: "send", rev: 0 }, detail({ version: 1 })));
    await user.click(button("Gönderildi olarak işaretle"));
    const text = "TKF-2026-013 gönderildi olarak işaretlendi.";
    expect(await within(main()).findByText(text)).toBeVisible();
    await announced(text);
    expect(screen.getByText("Gönderildi", { selector: ".q-chip" })).toBeInTheDocument();
    expect(main()).toHaveFocus();
    expect(sent).toEqual([{ path: "send", key: expect.stringMatching(/^[0-9a-f-]{36}$/) as string, body: { version: 0 } }]);
    expect(reads).toHaveLength(1); // yanıt güncel ayrıntıyı taşır
  });

  it("çift tıklama tek istek gönderir; sürerken hiçbir işlem başlatılamaz", async () => {
    const { user, sent } = await show(draftDetail());
    await user.dblClick(button("Gönderildi olarak işaretle"));
    expect(sent).toHaveLength(1);
    for (const name of ["Gönderildi olarak işaretle", "Revizyon ekle", "Sonuçlandır"]) expect(button(name)).toHaveAttribute("aria-disabled", "true");
    await user.click(button("Revizyon ekle"));
    expect(screen.queryByLabelText("Revizyon notu")).not.toBeInTheDocument();
  });

  it("başarısız olursa hata ve destek kodu görünür; yineleme aynı anahtarla gider", async () => {
    const { user, sent, answers } = await show(draftDetail(), network);
    await user.click(button("Gönderildi olarak işaretle"));
    expect(await screen.findByRole("alert")).toHaveTextContent(/^İşlem kaydedilemediBir sorun oluştu\..*Destek kodu: req-[0-9a-f]{8}$/);
    answers.change = done({ operation: "send", rev: 0 }, detail({ version: 1 }));
    await user.click(button("Gönderildi olarak işaretle"));
    await within(main()).findByText("TKF-2026-013 gönderildi olarak işaretlendi.");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(sent).toHaveLength(2);
    expect(sent[1]).toEqual(sent[0]);
  });

  it("yanıtsız kalan işaretlemeden sonra form güncel ayrıntıyla açılır", async () => {
    const { user, answers, reads, sent } = await show(draftDetail(), network);
    await user.click(button("Gönderildi olarak işaretle"));
    await screen.findByRole("alert");
    answers.read = reply(200, detail({ version: 1 })); // işlem aslında kaydolmuştu
    answers.change = done({ operation: "revise", rev: 2 }, revisingDetail({ version: 2 }));
    await user.click(button("Revizyon ekle"));
    await user.type(await screen.findByLabelText("Revizyon notu"), "n");
    expect(reads).toHaveLength(2);
    await user.click(button("Revizyonu kaydet"));
    await within(main()).findByText("R2 eklendi.");
    expect(sent[1]?.body.version).toBe(1);
  });
});

describe("revizyon", () => {
  it("tutar son sürümden, tarih 30 gün sonrası gelir; yalnız not girilerek kaydedilir", async () => {
    const { user, sent } = await show(detail(), done({ operation: "revise", rev: 2 }, revisingDetail({ version: 4, rev: 2 })));
    await user.click(button("Revizyon ekle"));
    const heading = screen.getByRole("heading", { level: 2, name: "Yeni revizyon: R2" });
    expect(heading).toHaveFocus();
    expect(amount()).toHaveValue("495.000");
    expect(validUntil()).toHaveValue("2027-01-26");
    expect(screen.getByText("Kaydedince teklif “Revizyonda” olur. R1 silinmez, geçmişte kalır.")).toBeInTheDocument();
    await user.type(note(), "Kapsam daraldı");
    await user.click(button("Revizyonu kaydet"));
    expect(await within(main()).findByText("R2 eklendi.")).toBeVisible();
    await announced("R2 eklendi.");
    expect(main()).toHaveFocus();
    expect(sent.map((s) => [s.path, s.body])).toEqual([
      ["revisions", { version: 3, amount_kurus: 49_500_000, valid_until: "2027-01-26", note: "Kapsam daraldı" }],
    ]);
  });

  it("taslakta durumun değişeceği söylenmez", async () => {
    const { user } = await show(draftDetail());
    await user.click(button("Revizyon ekle"));
    expect(screen.getByText("R0 silinmez, geçmişte kalır.")).toBeInTheDocument();
  });

  it("geçersiz alanlar kendi uyarısını gösterir, odak ilk hatalıya gider, girilenler kalır, istek gitmez", async () => {
    const { user, sent } = await show(detail());
    await user.click(button("Revizyon ekle"));
    await user.clear(amount());
    await user.type(amount(), "395,50");
    await user.clear(validUntil());
    await user.type(validUntil(), "2026-12-26");
    await user.type(note(), "  ");
    await user.click(button("Revizyonu kaydet"));
    expect(amount()).toHaveAccessibleDescription("Tutar 1 ile 999.999.999 arasında olmalı.");
    expect(validUntil()).toHaveAccessibleDescription("Tarih bugün ya da sonrası olmalı.");
    expect(note()).toHaveAccessibleDescription("Not girin.");
    expect(amount()).toHaveFocus();
    expect(amount()).toHaveValue("395,50");
    for (const bad of ["0", "1.000.000.000"]) {
      await user.clear(amount());
      await user.type(amount(), bad);
      expect(amount()).toBeValid(); // yazarken uyarı kalkar
      await user.click(button("Revizyonu kaydet"));
      expect(amount()).toBeInvalid();
    }
    await user.clear(validUntil());
    await user.type(validUntil(), "2028-12-28");
    await user.click(button("Revizyonu kaydet"));
    expect(validUntil()).toHaveAccessibleDescription("Tarih en çok iki yıl sonrası olabilir.");
    expect(sent).toEqual([]);
  });

  it.each([
    [1, true],
    [500, true],
    [501, false],
  ])("%i karakterlik not: %s", async (length, accepted) => {
    const { user, sent } = await show(detail());
    await user.click(button("Revizyon ekle"));
    await user.click(note());
    await user.paste("ş".repeat(length));
    await user.click(button("Revizyonu kaydet"));
    expect(sent).toHaveLength(accepted ? 1 : 0);
    if (!accepted) expect(note()).toHaveAccessibleDescription("En çok 500 karakter olabilir.");
  });

  it("sunucunun alan reddi alanında görünür", async () => {
    const { user } = await show(detail(), reply(422, { type: "/problems/invalid-fields", errors: [{ field: "valid_until", code: "past" }] }));
    await user.click(button("Revizyon ekle"));
    await user.type(note(), "n");
    await user.click(button("Revizyonu kaydet"));
    await waitFor(() => expect(validUntil()).toHaveFocus());
    expect(validUntil()).toHaveAccessibleDescription("Tarih bugün ya da sonrası olmalı.");
    expect(note()).toHaveValue("n");
  });

  it("Vazgeç kaydetmeden ayrıntıya döner; kayıt sürerken dönülemez ve yeniden gönderilemez", async () => {
    const { user, sent, reads } = await show(detail());
    await user.click(button("Revizyon ekle"));
    await user.type(note(), "n");
    await user.click(button("Vazgeç"));
    expect(screen.getByRole("heading", { name: "Revizyon geçmişi" })).toBeInTheDocument();
    expect(main()).toHaveFocus();
    expect(sent).toEqual([]);
    expect(reads).toHaveLength(1);
    await user.click(button("Revizyon ekle"));
    await user.type(note(), "n");
    await user.dblClick(button("Revizyonu kaydet"));
    await user.click(button("Vazgeç"));
    expect(button("Revizyonu kaydet")).toHaveAttribute("aria-disabled", "true");
    expect(note()).toHaveValue("n");
    expect(sent).toHaveLength(1);
  });

  it("başarısız kayıtta girilenler kalır, yineleme aynı anahtarla gider; mesaj isteğin kendi sürümüdür", async () => {
    const { user, sent, answers } = await show(detail(), reply(500));
    await user.click(button("Revizyon ekle"));
    await user.type(note(), "n");
    await user.click(button("Revizyonu kaydet"));
    expect(await screen.findByRole("alert")).toHaveTextContent(/^İşlem kaydedilemedi.*Destek kodu: req-/);
    expect(note()).toHaveValue("n");
    answers.change = done({ operation: "revise", rev: 2 }, revisingDetail({ version: 5, rev: 3 })); // araya R3 girmiş
    await user.click(button("Revizyonu kaydet"));
    expect(await within(main()).findByText("R2 eklendi.")).toBeVisible();
    expect(sent[1]).toEqual(sent[0]);
  });

  it("yanıtı kaybolan revizyonun formundan çıkılınca ayrıntı yenilenir; değişti uyarısı çıkmaz", async () => {
    const { user, sent, answers, reads } = await show(detail(), network);
    await user.click(button("Revizyon ekle"));
    await user.type(note(), "n");
    await user.click(button("Revizyonu kaydet"));
    await screen.findByRole("alert");
    answers.read = reply(200, revisingDetail({ version: 4, rev: 2 })); // aslında kaydolmuştu
    await user.click(button("Vazgeç"));
    expect(await screen.findByText("Revizyonda", { selector: ".q-chip" })).toBeInTheDocument();
    expect(reads).toHaveLength(2);
    expect(screen.queryByText(warning)).not.toBeInTheDocument();
    answers.change = done({ operation: "revise", rev: 3 }, revisingDetail({ version: 5, rev: 3 }));
    await user.click(button("Revizyon ekle"));
    expect(screen.getByRole("heading", { name: "Yeni revizyon: R3" })).toBeInTheDocument();
    await user.type(note(), "n");
    await user.click(button("Revizyonu kaydet"));
    await within(main()).findByText("R3 eklendi.");
    expect(sent[1]?.body.version).toBe(4);
    expect(sent[1]?.key).not.toBe(sent[0]?.key);
  });

  it("kaydolmamış denemenin formu kapanıp açılsa da anahtar aynıdır", async () => {
    const { user, sent } = await show(detail(), network);
    for (const n of [1, 2]) {
      await user.click(await screen.findByRole("button", { name: "Revizyon ekle" }));
      await user.type(note(), "n");
      await user.click(button("Revizyonu kaydet"));
      await screen.findByRole("alert");
      expect(sent).toHaveLength(n);
      await user.click(button("Vazgeç"));
    }
    expect(sent[1]?.key).toBe(sent[0]?.key);
  });
});

describe("gece açık kalan sekme", () => {
  const tomorrow = detail({ today: "2026-12-28", default_valid_until: "2027-01-27", days_left: 23 });
  it.each([
    ["gün bitmişse", 36_000_000, "2027-01-27", 2],
    ["saat geri alınmışsa", -3_600_000, "2027-01-27", 2],
    ["gün bitmemişse", 30_000_000, "2027-01-26", 1],
  ])("%s", async (_, gone, date, requests) => {
    const { user, answers, reads } = await show(detail());
    answers.read = reply(200, tomorrow);
    const now = Date.now();
    vi.spyOn(Date, "now").mockReturnValue(now + gone);
    await user.click(button("Revizyon ekle"));
    expect(await screen.findByLabelText("Son geçerlilik tarihi")).toHaveValue(date);
    expect(reads).toHaveLength(requests);
    expect(screen.getByRole("heading", { name: "Yeni revizyon: R2" })).toHaveFocus();
  });
});

describe("sonuçlandırma", () => {
  it.each([
    ["taslak", draftDetail(), ["Kazanıldı", "Kaybedildi"], "Teklif henüz gönderilmedi. Kazanıldı ya da Kaybedildi seçmek için önce “Gönderildi olarak işaretle”yi kullanın."],
    ["revizyonda", revisingDetail(), ["Kazanıldı"], "R1 henüz gönderilmedi. Kazanıldı seçmek için önce “Gönderildi olarak işaretle”yi kullanın."],
    ["gönderildi", detail(), [], null],
  ])("%s: seçilemeyen sonuç ve nedeni", async (_, quote, blocked, why) => {
    const { user } = await show(quote);
    await user.click(button("Sonuçlandır"));
    expect(screen.getByRole("heading", { name: "Teklifi sonuçlandır" })).toHaveFocus();
    const off = screen.getAllByRole<HTMLInputElement>("radio").filter((r) => r.disabled);
    expect(off.map((r) => r.labels?.[0]?.textContent)).toEqual(blocked);
    const group = screen.getByRole("group", { name: "Sonuç" });
    if (why) expect(group).toHaveAccessibleDescription(why);
    else expect(screen.queryByText(/henüz gönderilmedi/)).not.toBeInTheDocument();
  });

  it("sonuç, neden ve Diğer'in notu istenir; odak ilk hatalı alana gider, istek gitmez", async () => {
    const { user, sent } = await show(detail());
    await user.click(button("Sonuçlandır"));
    await user.click(button("Devam et"));
    expect(screen.getByText("Sonuç seçin.")).toBeInTheDocument();
    expect(radio("Kazanıldı")).toHaveFocus();
    expect(radio("Kazanıldı")).toBeInvalid();
    expect(radio("Kazanıldı")).toHaveAccessibleDescription("Sonuç seçin.");
    await user.click(radio("Kaybedildi"));
    expect(Array.from(reason().options, (o) => o.text)).toEqual(["Neden seçin", "Fiyat", "Rakip", "Zamanlama", "Diğer"]);
    await user.click(button("Devam et"));
    expect(reason()).toHaveAccessibleDescription("Neden seçin.");
    expect(reason()).toHaveFocus();
    await user.selectOptions(reason(), "other");
    await user.click(button("Devam et"));
    expect(note("Sonuç notu")).toHaveAccessibleDescription("“Diğer” seçilince not girin.");
    expect(note("Sonuç notu")).toHaveFocus();
    await user.click(note("Sonuç notu"));
    await user.paste("n".repeat(501));
    await user.click(button("Devam et"));
    expect(note("Sonuç notu")).toHaveAccessibleDescription("En çok 500 karakter olabilir.");
    expect(sent).toEqual([]);
  });

  it("onay sonucu, tutarı, sürümü ve nedeni gösterir; Geri kaydetmez ve yazılanlar kalır", async () => {
    const { user, sent } = await show(detail());
    await fillLost(user);
    await user.click(button("Devam et"));
    expect(screen.getByRole("heading", { name: "Onaylayın" })).toHaveFocus();
    expect(main()).toHaveTextContent("TKF-2026-013 “Kaybedildi” olarak kapanacak.Tutar: ₺495.000 (R1, KDV hariç)Kayıp nedeni: Fiyat");
    expect(screen.getByText("Bu işlem geri alınamaz. Teklif açık toplamdan ve karnedeki “Açık teklif hattı”ndan düşer.")).toBeInTheDocument();
    await user.click(button("Geri"));
    expect(screen.getByRole("heading", { name: "Teklifi sonuçlandır" })).toHaveFocus();
    expect(radio("Kaybedildi")).toBeChecked();
    expect(reason()).toHaveValue("price");
    expect(note("Sonuç notu")).toHaveValue("Pahalı");
    await user.click(button("Geri"));
    expect(screen.getByRole("heading", { name: "Revizyon geçmişi" })).toBeInTheDocument();
    expect(sent).toEqual([]);
  });

  it("kayıt yalnız onayla olur; mesaj sonucu söyler", async () => {
    const { user, sent } = await show(detail(), done({ operation: "lost", rev: 1 }, lostDetail()));
    await fillLost(user);
    await user.click(button("Devam et"));
    expect(sent).toEqual([]);
    await user.click(button("Evet, sonuçlandır"));
    const text = "TKF-2026-013 “Kaybedildi” olarak kapandı.";
    expect(await within(main()).findByText(text)).toBeVisible();
    await announced(text);
    expect(main()).toHaveFocus();
    expect(info()[0]).toEqual(["Sonuç", "Kaybedildi · 27.12.2026"]);
    expect(sent.map((s) => [s.path, s.body])).toEqual([["close", { version: 3, outcome: "lost", reason: "price", note: "Pahalı" }]]);
  });

  it("Devam et'e çift tıklama onayı geçmez", async () => {
    const { user, sent } = await show(detail());
    await user.click(button("Sonuçlandır"));
    await user.click(radio("Vazgeçildi"));
    const at = button("Devam et");
    act(() => at.click());
    act(() => {
      button("Evet, sonuçlandır").dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 2 }));
    });
    expect(screen.getByRole("heading", { name: "Onaylayın" })).toBeInTheDocument();
    expect(sent).toEqual([]);
  });

  it("sonuç değişince seçilmiş neden gönderilmez ve onayda görünmez", async () => {
    const { user, sent } = await show(detail());
    await fillLost(user);
    await user.click(radio("Kazanıldı"));
    expect(screen.queryByLabelText("Kayıp nedeni")).not.toBeInTheDocument();
    await user.click(button("Devam et"));
    await user.click(button("Devam et")); // gelir planı adımı
    expect(main()).not.toHaveTextContent("Kayıp nedeni");
    await user.dblClick(button("Evet, sonuçlandır"));
    await user.click(button("Geri"));
    expect(button("Evet, sonuçlandır")).toHaveAttribute("aria-disabled", "true");
    expect(sent.map((s) => [s.path, s.body])).toEqual([["win", { version: 3, note: "Pahalı", plan: { template: "single", start: "2026-12" } }]]);
  });

  it("başarısız kayıt onayda söylenir; yineleme aynı anahtarla gider", async () => {
    const { user, sent, answers } = await show(detail(), network);
    await fillLost(user);
    await user.click(button("Devam et"));
    await user.click(button("Evet, sonuçlandır"));
    expect(await screen.findByRole("alert")).toHaveTextContent(/^İşlem kaydedilemedi.*Destek kodu: req-/);
    answers.change = done({ operation: "lost", rev: 1 }, lostDetail());
    await user.click(button("Evet, sonuçlandır"));
    await within(main()).findByText("TKF-2026-013 “Kaybedildi” olarak kapandı.");
    expect(sent[1]).toEqual(sent[0]);
  });

  it("sunucunun alan reddi formu açar ve alanında görünür", async () => {
    const { user } = await show(detail(), reply(422, { type: "/problems/invalid-fields", errors: [{ field: "note", code: "too_long" }] }));
    await fillLost(user);
    await user.click(button("Devam et"));
    await user.click(button("Evet, sonuçlandır"));
    await waitFor(() => expect(note("Sonuç notu")).toHaveFocus());
    expect(note("Sonuç notu")).toHaveAccessibleDescription("En çok 500 karakter olabilir.");
    expect(note("Sonuç notu")).toHaveValue("Pahalı");
  });
});

const jobDone = (job: unknown = { id: jobId, number: "İŞ-003" }) => reply(200, { job, quote: { id: quoteId, number: "TKF-2026-013" } });
const planField = (label: string) => screen.getByLabelText<HTMLInputElement>(label);
async function toConfirm(user: User) {
  await user.click(button("Sonuçlandır"));
  await user.click(radio("Kazanıldı"));
  await user.click(button("Devam et"));
  await user.click(radio("Eşit taksit"));
  await user.selectOptions(planField("Başlangıç ayı"), "2027-01");
  await user.type(planField("Taksit sayısı"), "4");
  await user.click(button("Devam et"));
}

describe("kazanma", () => {
  it("araya gelir planı girer; onay sonucu, tutarı, sürümü ve açılacak işi gösterir; Geri kaydetmez, yazılanlar kalır", async () => {
    const { user, sent } = await show(detail());
    await user.click(button("Sonuçlandır"));
    await user.click(radio("Kazanıldı"));
    await user.type(note("Sonuç notu"), "Teşekkür");
    await user.click(button("Devam et"));
    expect(screen.getByRole("heading", { level: 2, name: "Gelir planı" })).toHaveFocus();
    expect(main()).toHaveTextContent("Sözleşme tutarı: ₺495.000 (R1, KDV hariç)");
    expect(radio("Tek seferlik")).toBeChecked();
    expect(planField("Ay")).toHaveValue("2026-12");
    await user.click(radio("Eşit taksit"));
    await user.click(button("Devam et"));
    expect(planField("Taksit sayısı")).toHaveAccessibleDescription("Taksit sayısı 2 ile 60 arasında olmalı.");
    expect(planField("Taksit sayısı")).toHaveFocus();
    await user.type(planField("Taksit sayısı"), "4");
    await announced("Önizleme: Aralık 2026 – Mart 2027, 4 satır. Toplam: ₺495.000");
    await user.click(button("Devam et"));
    expect(screen.getByRole("heading", { name: "Onaylayın" })).toHaveFocus();
    expect(main()).toHaveTextContent("TKF-2026-013 “Kazanıldı” olarak kapanacak.Tutar: ₺495.000 (R1, KDV hariç)Açılacak iş: Eşit taksit · 4 ay · Aralık 2026 – Mart 2027");
    expect(
      screen.getByText("Teklif açık toplamdan ve karnedeki “Açık teklif hattı”ndan düşer. Yanlış kapatılan teklifi yalnız şirket sahibi, gerekçe yazarak geri alabilir."),
    ).toBeInTheDocument();
    await user.click(button("Geri"));
    expect(screen.getByRole("heading", { name: "Gelir planı" })).toHaveFocus();
    expect(planField("Taksit sayısı")).toHaveValue("4");
    await user.click(button("Geri"));
    expect(radio("Kazanıldı")).toBeChecked();
    expect(note("Sonuç notu")).toHaveValue("Teşekkür");
    await user.click(button("Devam et"));
    expect(planField("Taksit sayısı")).toHaveValue("4");
    expect(sent).toEqual([]);
  });

  it("tek onayla kaydedilir: ayrıntı yeniden gelir, işin bağlantısı ve başarı mesajı görünür", async () => {
    const { user, sent, answers, reads } = await show(detail(), jobDone());
    await toConfirm(user);
    answers.read = reply(200, wonDetail());
    await user.click(button("Evet, sonuçlandır"));
    const text = "TKF-2026-013 “Kazanıldı” olarak kapandı. İŞ-003 açıldı.";
    expect(await within(main()).findByText(text)).toBeVisible();
    await announced(text);
    expect(await screen.findByRole("link", { name: "İŞ-003" })).toHaveAttribute("href", `#is/${jobId}`);
    expect(info()[1]).toEqual(["İş", "İŞ-003"]);
    expect(main()).toHaveFocus();
    expect(reads).toHaveLength(2);
    expect(sent.map((s) => [s.path, s.body])).toEqual([["win", { version: 3, note: "", plan: { template: "installments", start: "2027-01", count: 4 } }]]);
  });

  it("başarısız olursa onayda söylenir; yineleme aynı anahtarla gider", async () => {
    const { user, sent, answers } = await show(detail(), network);
    await toConfirm(user);
    await user.click(button("Evet, sonuçlandır"));
    expect(await screen.findByRole("alert")).toHaveTextContent(/^İşlem kaydedilemedi.*Destek kodu: req-/);
    answers.change = jobDone();
    await user.click(button("Evet, sonuçlandır"));
    await within(main()).findByText(/İŞ-003 açıldı\.$/);
    expect(sent[1]).toEqual(sent[0]);
  });

  it.each([
    ["plan.start", "Başlangıç ayı", "Ay, Aralık 2025 ile Aralık 2028 arasında olmalı."],
    ["note", "Sonuç notu", "En çok 500 karakter olabilir."],
  ])("sunucunun %s reddi kendi adımını açar, yazılanlar kalır", async (field, label, text) => {
    const { user } = await show(detail(), reply(422, { type: "/problems/invalid-fields", errors: [{ field, code: field === "note" ? "too_long" : "out_of_range" }] }));
    await toConfirm(user);
    await user.click(button("Evet, sonuçlandır"));
    await waitFor(() => expect(screen.getByLabelText(label)).toHaveFocus());
    expect(screen.getByLabelText(label)).toHaveAccessibleDescription(text);
    if (field !== "note") expect(planField("Taksit sayısı")).toHaveValue("4");
  });
});

describe("İş aç", () => {
  const jobless = wonDetail({ job: null, actions: { send: false, revise: false, outcomes: [], open_job: true, undo_win: true } });
  it("işi olmayan kazanılmış teklifte vardır; kaydedince işin ayrıntısına geçilir", async () => {
    const { user, sent } = await show(jobless, jobDone());
    expect(info()[1]).toEqual(["İş", "Henüz açılmadı"]);
    expect(actions()).toEqual(["İş aç", "Kazanıldı’yı geri al"]);
    await user.click(button("İş aç"));
    expect(screen.getByRole("heading", { level: 2, name: "Gelir planı" })).toHaveFocus();
    expect(main()).toHaveTextContent("Sözleşme tutarı: ₺495.000 (R1, KDV hariç)");
    await user.click(button("İşi kaydet"));
    await waitFor(() => expect(window.location.hash).toBe(`#is/${jobId}`));
    expect(sent.map((s) => [s.path, s.body])).toEqual([["job", { version: 4, plan: { template: "single", start: "2026-12" } }]]);
    window.location.hash = "";
  });

  it("aktif işi olan teklifte yoktur", async () => {
    await show(wonDetail());
    expect(actions()).toEqual(["Kazanıldı’yı geri al"]);
  });
});

describe("Kazanıldı'yı geri alma", () => {
  const intro = "TKF-2026-013 yeniden “Gönderildi” olacak.";
  const outro = "₺495.000 açık toplama ve karnedeki “Açık teklif hattı”na geri döner.Kazanma oranı bu teklif hiç kazanılmamış gibi hesaplanır.";
  async function undo(user: User) {
    await user.click(button("Kazanıldı’yı geri al"));
    await user.type(note("Gerekçe"), "Yanlış teklif");
    await user.click(button("Evet, geri al"));
  }

  it("ne olacağını söyler; görülen işle ve gerekçeyle gider, güncel hal ve geri alma bilgisi görünür", async () => {
    const { user, sent, answers } = await show(wonDetail(), jobDone());
    await user.click(button("Kazanıldı’yı geri al"));
    expect(screen.getByRole("heading", { level: 2, name: "Kazanıldı’yı geri al" })).toHaveFocus();
    expect(main()).toHaveTextContent(`${intro}İŞ-003 iptal edilecek; silinmez, numarası yeniden kullanılmaz.${outro}`);
    await user.click(button("Evet, geri al"));
    expect(note("Gerekçe")).toHaveAccessibleDescription("Gerekçe girin.");
    expect(note("Gerekçe")).toHaveFocus();
    expect(sent).toEqual([]);
    await user.type(note("Gerekçe"), "Yanlış teklif");
    answers.read = reply(200, detail({ version: 5, undone: { on: "2026-12-28", by: "Ayşe Yılmaz", reason: "Yanlış teklif" } }));
    await user.click(button("Evet, geri al"));
    const text = "TKF-2026-013 yeniden “Gönderildi” oldu. İŞ-003 iptal edildi.";
    expect(await within(main()).findByText(text)).toBeVisible();
    await announced(text);
    await screen.findByText("Gönderildi", { selector: ".q-chip" });
    expect(info().slice(-2)).toEqual([
      ["Kazanıldı geri alındı", "28.12.2026 · Ayşe Yılmaz"],
      ["Geri alma gerekçesi", "Yanlış teklif"],
    ]);
    expect(sent.map((s) => [s.path, s.body])).toEqual([["undo-win", { version: 4, job: { id: jobId, version: 2 }, reason: "Yanlış teklif" }]]);
  });

  it("işi olmayan teklifte iş söylenmez ve job: null gider", async () => {
    const { user, sent } = await show(wonDetail({ job: null }), jobDone(null));
    await user.click(button("Kazanıldı’yı geri al"));
    expect(main()).toHaveTextContent(`${intro}${outro}`);
    await user.click(button("Vazgeç"));
    expect(sent).toEqual([]);
    await undo(user);
    expect(await within(main()).findByText("TKF-2026-013 yeniden “Gönderildi” oldu.")).toBeVisible();
    expect(sent[0]?.body.job).toBeNull();
  });

  it.each([
    ["has-collections", "Bu işte tahsilat var; işlem yapılamaz."],
    ["job-changed", warning],
  ])("%s: söylenir, form kapanır, ayrıntı yenilenir", async (slug, text) => {
    const { user, reads } = await show(wonDetail(), reply(409, { type: `/problems/${slug}` }));
    await undo(user);
    expect(await within(main()).findByText(text)).toBeVisible();
    await waitFor(() => expect(reads).toHaveLength(2));
    expect(main().querySelector("form")).toBeNull();
  });
});

describe("teklif bu arada değişti", () => {
  it.each<[string, (user: User) => Promise<void>]>([
    ["işaretleme", (user) => user.click(button("Gönderildi olarak işaretle"))],
    [
      "revizyon",
      async (user) => {
        await user.click(button("Revizyon ekle"));
        await user.type(note(), "n");
        await user.click(button("Revizyonu kaydet"));
      },
    ],
    [
      "sonuçlandırma",
      async (user) => {
        await fillLost(user);
        await user.click(button("Devam et"));
        await user.click(button("Evet, sonuçlandır"));
      },
    ],
  ])("%s kaydedilmez: uyarı ve güncel hal görünür, form kapanır, yazılanlar kalmaz", async (_, act_) => {
    const { user, answers, reads } = await show(revisingDetail(), changedTo);
    answers.read = reply(200, detail({ version: 9, title: "Yeni ad" }));
    await act_(user);
    expect(await screen.findByRole("heading", { level: 1, name: "Yeni ad" })).toBeInTheDocument();
    expect(within(main()).getByText(warning)).toBeVisible();
    await announced(warning);
    expect(reads).toHaveLength(2);
    expect(main().querySelector("form, textarea")).toBeNull();
    await user.click(button("Revizyon ekle"));
    expect(note()).toHaveValue("");
    expect(screen.queryByText(warning)).not.toBeInTheDocument();
  });

  it("artık görünmeyen teklif bulunamadı olur", async () => {
    const { user } = await show(draftDetail(), reply(404, { type: "/problems/not-found" }));
    await user.click(button("Gönderildi olarak işaretle"));
    expect(await screen.findByRole("heading", { name: "Teklif bulunamadı" })).toBeInTheDocument();
  });

  it("işlemde oturum bitmişse kabuğa bildirilir", async () => {
    const { user, onExpired } = await show(draftDetail(), reply(401));
    vi.mocked(fetch).mockImplementation(() => reply(401)());
    await user.click(button("Gönderildi olarak işaretle"));
    await waitFor(() => expect(onExpired).toHaveBeenCalledTimes(1));
  });
});

describe("klavye", () => {
  async function walk(user: User, order: HTMLElement[]) {
    for (const el of order) {
      await user.tab();
      expect(el).toHaveFocus();
    }
  }
  const back = () => screen.getByRole("link", { name: "‹ Teklif Hattı" });
  const count = () => main().querySelectorAll("a, button, input:not(:disabled), select, textarea, [tabindex='0']").length;

  it("ayrıntıda bütün öğelere sırayla ulaşılır", async () => {
    const { user } = await show(revisingDetail());
    main().focus();
    const order = [back(), button("Gönderildi olarak işaretle"), button("Revizyon ekle"), button("Sonuçlandır"), screen.getByRole("region", { name: "Revizyon geçmişi" })];
    await walk(user, order);
    expect(count()).toBe(order.length);
  });

  it("revizyon formunda bütün alanlara sırayla ulaşılır", async () => {
    const { user } = await show(detail());
    await user.click(button("Revizyon ekle"));
    await walk(user, [amount(), validUntil(), note(), button("Revizyonu kaydet"), button("Vazgeç")]);
    expect(count()).toBe(6); // ve geri bağlantısı
  });

  it("sonuçlandırma ve onayda bütün alanlara sırayla ulaşılır", async () => {
    const { user } = await show(detail());
    await fillLost(user);
    screen.getByRole("heading", { name: "Teklifi sonuçlandır" }).focus();
    await walk(user, [radio("Kaybedildi"), reason(), note("Sonuç notu"), button("Devam et"), button("Geri")]);
    await user.click(button("Devam et"));
    await walk(user, [button("Evet, sonuçlandır"), button("Geri")]);
    expect(count()).toBe(3);
  });
});
