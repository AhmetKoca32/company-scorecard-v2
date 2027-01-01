import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { setSession } from "../auth/session";
import { jobId, jobList } from "./fixtures";
import JobsPage from "./JobsPage";

type Answer = () => Promise<Response>;
const reply =
  (status: number, body: unknown = {}): Answer =>
  () =>
    Promise.resolve(new Response(JSON.stringify(body), { status }));
const network: Answer = () => Promise.reject(new TypeError("network"));
const never: Answer = () => new Promise(() => undefined);
const doruk = { id: "c1", title: "Doruk Gıda" };
const saved = reply(201, { job: { id: jobId, number: "İŞ-004" }, quote: null });

interface Sent {
  path: string;
  key: string;
  body: Record<string, unknown>;
}

/** Yanıtları test sırasında değiştirilebilen sunucu ile formu açar. */
async function openForm(job: Answer = saved, customer: Answer = reply(201, doruk)) {
  const answers = { job };
  const sent: Sent[] = [];
  const reads: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init: RequestInit = {}) => {
      const path = url.replace("/api/v1/", "");
      if (init.method !== "POST") {
        reads.push(path);
        return path === "customers" ? reply(200, { customers: [doruk] })() : reply(200, jobList())();
      }
      sent.push({ path, key: (init.headers as Record<string, string>)["Idempotency-Key"] ?? "", body: JSON.parse(String(init.body)) as Record<string, unknown> });
      return path === "customers" ? customer() : answers.job();
    }),
  );
  render(<JobsPage cancelled={false} onSignOut={vi.fn()} onExpired={vi.fn()} />);
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "+ Yeni iş" }));
  await screen.findByRole("option", { name: "Doruk Gıda" });
  return { user, answers, sent, reads };
}
type User = ReturnType<typeof userEvent.setup>;

const main = () => screen.getByRole("main");
const input = (label: string) => screen.getByLabelText<HTMLInputElement>(label);
const button = (name: string) => screen.getByRole("button", { name });
const radio = (name: string) => screen.getByRole("radio", { name });
const line = (n: number) => within(screen.getByRole("group", { name: `${n}. satır` }));
const month = (n: number) => line(n).getByLabelText<HTMLSelectElement>("Ay");
const lineAmount = (n: number) => line(n).getByLabelText<HTMLInputElement>("Tutar (₺, KDV hariç)");
const lines = () => screen.getAllByRole("group", { name: /satır$/ }).map((_, i) => [month(i + 1).value, lineAmount(i + 1).value]);
const preview = () => Array.from(screen.getByRole("region", { name: "Önizleme" }).querySelectorAll("dl > div"), (d) => Array.from(d.children, (c) => c.textContent));
const announced = (text: string) => waitFor(() => expect(screen.getByRole("status")).toHaveTextContent(text));
const save = (user: User) => user.click(button("İşi kaydet"));

async function fill(user: User, amount = "100.000") {
  await user.selectOptions(input("Müşteri"), "c1");
  await user.type(input("Başlık"), "Aylık Bakım");
  await user.type(input("Tutar (₺, KDV hariç)"), amount);
}
async function retype(user: User, field: HTMLInputElement, value: string) {
  await user.clear(field);
  if (value) await user.type(field, value);
}

beforeEach(() => setSession({ accessToken: "t", expiresAt: "x", user: { id: "u", role: "owner", organization: { id: "o" } } }));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
  setSession(null);
  window.location.hash = "";
});

describe("yeni iş", () => {
  it("form Tek seferlik ve bu ayla açılır; kaydedince işin ayrıntısına geçilir", async () => {
    const { user, sent } = await openForm();
    expect(screen.getByRole("heading", { level: 1, name: "Yeni iş" })).toBeInTheDocument();
    expect(main()).toHaveFocus();
    expect(radio("Tek seferlik")).toBeChecked();
    expect(input("Ay")).toHaveValue("2026-12");
    await fill(user);
    expect(preview()).toEqual([
      ["Aralık 2026", "₺100.000"],
      ["Toplam", "₺100.000"],
    ]);
    await save(user);
    await waitFor(() => expect(window.location.hash).toBe(`#is/${jobId}`));
    expect(sent.map((s) => s.body)).toEqual([{ customer_id: "c1", title: "Aylık Bakım", amount_kurus: 10_000_000, plan: { template: "single", start: "2026-12" } }]);
  });

  it("eksik kayıt gönderilmez: uyarılar alanlarındadır, odak ilk hatalıya gider, girilenler kalır", async () => {
    const { user, sent } = await openForm();
    await user.click(radio("Eşit taksit"));
    await user.type(input("Taksit sayısı"), "61");
    await save(user);
    expect(input("Müşteri")).toHaveAccessibleDescription("Müşteri seçin.");
    expect(input("Başlık")).toHaveAccessibleDescription("Başlık girin.");
    expect(input("Tutar (₺, KDV hariç)")).toHaveAccessibleDescription("Tutar 1 ile 999.999.999 arasında olmalı.");
    expect(input("Taksit sayısı")).toHaveAccessibleDescription("Taksit sayısı 2 ile 60 arasında olmalı.");
    expect(input("Müşteri")).toHaveFocus();
    expect(input("Taksit sayısı")).toHaveValue("61");
    await user.type(input("Taksit sayısı"), "{Backspace}");
    expect(input("Taksit sayısı")).toBeValid(); // yazarken yalnız o alanın uyarısı kalkar
    expect(input("Başlık")).toBeInvalid();
    expect(sent).toEqual([]);
  });

  it.each(["0", "1.000.000.000", "100,50"])("%s tutarlı iş kaydedilmez", async (amount) => {
    const { user, sent } = await openForm();
    await fill(user, amount);
    await save(user);
    expect(input("Tutar (₺, KDV hariç)")).toHaveFocus();
    expect(input("Tutar (₺, KDV hariç)")).toBeInvalid();
    expect(sent).toEqual([]);
  });

  it("formdan eklenen müşteri seçili gelir", async () => {
    const { user, sent } = await openForm(saved, reply(201, { id: "c9", title: "Yeni A.Ş." }));
    await user.click(button("+ Yeni müşteri"));
    await user.type(input("Unvan"), "Yeni A.Ş.");
    await user.click(button("Müşteriyi kaydet"));
    await waitFor(() => expect(input("Müşteri")).toHaveValue("c9"));
    await user.type(input("Başlık"), "İş");
    await user.type(input("Tutar (₺, KDV hariç)"), "5");
    await save(user);
    await waitFor(() => expect(sent.at(-1)?.body).toMatchObject({ customer_id: "c9" }));
  });

  it("müşteri bölümü açıkken iş kaydedilmez", async () => {
    const { user, sent } = await openForm();
    await fill(user);
    await user.click(button("+ Yeni müşteri"));
    await save(user);
    expect(input("Unvan")).toHaveAccessibleDescription("Müşteri seçin.");
    expect(sent).toEqual([]);
  });
});

describe("dağıtım", () => {
  it("eşit taksit: artan lira ilk aylardadır; önizleme duyurulur", async () => {
    const { user, sent } = await openForm();
    await fill(user);
    await user.click(radio("Eşit taksit"));
    expect(input("Taksit sayısı")).toHaveAccessibleDescription("2 ile 60 arasında; her ay bir taksit");
    await user.type(input("Taksit sayısı"), "3");
    expect(preview()).toEqual([
      ["Aralık 2026", "₺33.334"],
      ["Ocak 2027", "₺33.333"],
      ["Şubat 2027", "₺33.333"],
      ["Toplam", "₺100.000"],
    ]);
    await announced("Önizleme: Aralık 2026 – Şubat 2027, 3 satır. Toplam: ₺100.000");
    await save(user);
    expect(sent[0]?.body.plan).toEqual({ template: "installments", start: "2026-12", count: 3 });
  });

  it("aya bir lira düşmüyorsa ay sayısını azaltması istenir", async () => {
    const { user } = await openForm();
    await fill(user, "2");
    await user.click(radio("Eşit taksit"));
    await user.type(input("Taksit sayısı"), "3");
    await save(user);
    expect(input("Taksit sayısı")).toHaveAccessibleDescription("Her aya en az ₺1 düşmeli; ay sayısını azaltın.");
    await user.type(input("Tutar (₺, KDV hariç)"), "0");
    expect(input("Taksit sayısı")).toBeValid();
  });

  it("aylık tekrarlı: ₺15.000 × 12 ay sözleşme tutarını verir", async () => {
    const { user, sent } = await openForm();
    await fill(user);
    await user.click(radio("Aylık tekrarlı"));
    expect(screen.queryByLabelText("Tutar (₺, KDV hariç)")).not.toBeInTheDocument();
    await user.type(input("Aylık tutar (₺, KDV hariç)"), "15.000");
    await user.selectOptions(input("Başlangıç ayı"), "2027-01");
    await user.selectOptions(input("Bitiş ayı"), "2027-12");
    expect(main()).toHaveTextContent("Sözleşme tutarı: ₺180.000 (12 ay × ₺15.000)");
    expect(preview()).toEqual([
      ["Ocak 2027 – Aralık 2027, her ay", "₺15.000"],
      ["Toplam", "₺180.000"],
    ]);
    await save(user);
    expect(sent.map((s) => s.body)).toEqual([
      { customer_id: "c1", title: "Aylık Bakım", monthly_amount_kurus: 1_500_000, plan: { template: "monthly", start: "2027-01", end: "2027-12" } },
    ]);
  });

  it("aylık tekrarlı: aşan çarpım, bitişsiz ve başlangıcın gerisinde kalan bitiş kaydedilmez", async () => {
    const { user, sent } = await openForm();
    await fill(user);
    await user.click(radio("Aylık tekrarlı"));
    await user.type(input("Aylık tutar (₺, KDV hariç)"), "500.000.000");
    await save(user);
    expect(input("Bitiş ayı")).toHaveAccessibleDescription("Bitiş ayı başlangıçtan 1 ile 59 ay sonra olmalı.");
    expect(Array.from((screen.getByLabelText<HTMLSelectElement>("Bitiş ayı")).options, (o) => o.value).filter(Boolean)).toHaveLength(59);
    await user.selectOptions(input("Bitiş ayı"), "2027-01");
    await save(user);
    expect(input("Aylık tutar (₺, KDV hariç)")).toHaveAccessibleDescription("Sözleşme tutarı 1 ile 999.999.999 arasında olmalı.");
    expect(input("Aylık tutar (₺, KDV hariç)")).toHaveFocus();
    await user.selectOptions(input("Başlangıç ayı"), "2027-06");
    expect(input("Bitiş ayı")).toHaveValue("2027-01"); // seçilen kalır
    await save(user);
    expect(input("Bitiş ayı")).toBeInvalid();
    expect(sent).toEqual([]);
  });

  it("Elle'ye geçince önizlemedeki satırlar hazır gelir; aylık tekrarlının tutarı da taşınır", async () => {
    const { user, sent } = await openForm();
    await fill(user);
    await user.click(radio("Aylık tekrarlı"));
    await user.type(input("Aylık tutar (₺, KDV hariç)"), "15.000");
    await user.selectOptions(input("Bitiş ayı"), "2027-01");
    await user.click(radio("Elle"));
    expect(screen.getAllByLabelText<HTMLInputElement>("Tutar (₺, KDV hariç)")[0]).toHaveValue("30.000");
    expect(lines()).toEqual([
      ["2026-12", "15.000"],
      ["2027-01", "15.000"],
    ]);
    await user.selectOptions(month(1), "2027-03");
    await save(user);
    expect(sent[0]?.body).toMatchObject({ amount_kurus: 3_000_000, plan: { template: "manual", lines: [{ month: "2027-03", amount_kurus: 1_500_000 }, { month: "2027-01", amount_kurus: 1_500_000 }] } });
  });
});

describe("elle dağıtım", () => {
  async function manual(amount = "340.000") {
    const r = await openForm();
    await fill(r.user, amount);
    await r.user.click(radio("Elle"));
    return r;
  }

  it("eksik ve fazla toplam yazılır, duyurulur ve kaydedilmez; tutunca kaydedilir", async () => {
    const { user, sent } = await manual();
    await retype(user, lineAmount(1), "300.000");
    const short = "Toplam ₺300.000; sözleşme tutarına ulaşmak için ₺40.000 eksik.";
    expect(screen.getByText(short, { selector: "p.msg" })).toBeVisible();
    await announced(short);
    await save(user);
    expect(lineAmount(1)).toHaveFocus();
    expect(lineAmount(1)).toHaveAccessibleDescription(short);
    expect(lineAmount(1)).toBeInvalid();
    await retype(user, lineAmount(1), "340.001");
    expect(lineAmount(1)).toBeValid();
    expect(screen.getByText("Toplam ₺340.001; sözleşme tutarından ₺1 fazla.")).toBeVisible();
    await save(user);
    expect(sent).toEqual([]);
    await retype(user, lineAmount(1), "340.000");
    expect(screen.queryByText(/^Toplam ₺/)).not.toBeInTheDocument();
    await save(user);
    expect(sent).toHaveLength(1);
  });

  it("satır eklenir ve silinir; odak eklenen satıra, silinince komşusuna gider", async () => {
    const { user } = await manual("300");
    expect(screen.queryByRole("button", { name: "Sil" })).not.toBeInTheDocument(); // tek satır silinmez
    await user.click(button("+ Ay ekle"));
    expect(month(2)).toHaveFocus();
    expect(month(2)).toHaveValue("2027-01");
    await user.type(lineAmount(2), "2");
    await user.click(button("+ Ay ekle"));
    await user.type(lineAmount(3), "3");
    await user.click(line(2).getByRole("button", { name: "Sil" }));
    expect(lines()).toEqual([
      ["2026-12", "300"],
      ["2027-02", "3"],
    ]);
    expect(month(2)).toHaveFocus(); // sonraki satır
    await user.click(line(2).getByRole("button", { name: "Sil" }));
    expect(month(1)).toHaveFocus(); // son satır silindi: önceki
  });

  it("aynı ay, ₺0 satır ve sınır dışı aylar kendi satırında uyarılır", async () => {
    const { user, sent } = await manual("300");
    await user.click(button("+ Ay ekle"));
    await user.selectOptions(month(2), "2026-12");
    await user.type(lineAmount(2), "0");
    await save(user);
    expect(month(2)).toHaveAccessibleDescription("Bu ay zaten var.");
    expect(month(2)).toHaveFocus();
    expect(lineAmount(2)).toHaveAccessibleDescription("Tutar 1 ile 999.999.999 arasında olmalı.");
    await user.selectOptions(month(1), "2029-01");
    expect(month(2)).toBeValid();
    await user.selectOptions(month(2), "2029-02");
    await save(user);
    expect(month(1)).toHaveAccessibleDescription("Ay, Aralık 2025 ile Aralık 2028 arasında olmalı.");
    await user.selectOptions(month(1), "2025-12");
    await user.selectOptions(month(2), "2030-12");
    await save(user);
    expect(month(1)).toBeValid();
    expect(month(2)).toHaveAccessibleDescription("Ay, Aralık 2025 ile Kasım 2030 arasında olmalı.");
    expect(sent).toEqual([]);
  });

  it("61 satır kaydedilmez, 60 satır kaydedilir", async () => {
    const { user, sent } = await openForm();
    await fill(user, "60");
    await user.click(radio("Eşit taksit"));
    await user.type(input("Taksit sayısı"), "60");
    await user.click(radio("Elle"));
    act(() => button("+ Ay ekle").click());
    act(() => button("İşi kaydet").click());
    expect(screen.getByText("En çok 60 satır girilebilir.")).toBeVisible();
    expect(month(61)).toHaveFocus();
    expect(month(61)).toBeInvalid();
    expect(month(61)).toHaveAccessibleDescription("En çok 60 satır girilebilir.");
    expect(lineAmount(1)).toBeValid(); // toplam tutuyor ya da tutmuyor: odağı fazla satır alır
    fireEvent.change(lineAmount(61), { target: { value: "5" } });
    act(() => button("İşi kaydet").click());
    expect(month(61)).toHaveFocus();
    expect(month(61)).toHaveAccessibleDescription("En çok 60 satır girilebilir.");
    expect(sent).toEqual([]);
    act(() => screen.getAllByRole("button", { name: "Sil" }).at(-1)?.click());
    act(() => button("İşi kaydet").click());
    await waitFor(() => expect(sent).toHaveLength(1));
  }, 20_000);
});

describe("kayıt", () => {
  it("sürerken yeniden gönderilemez ve vazgeçilemez", async () => {
    const { user, sent } = await openForm(never);
    await fill(user);
    await user.dblClick(button("İşi kaydet"));
    expect(button("İşi kaydet")).toHaveAttribute("aria-disabled", "true");
    await user.click(button("Vazgeç"));
    await user.click(screen.getByRole("link", { name: "İşler ve Gelir" }));
    expect(input("Başlık")).toBeInTheDocument();
    expect(sent).toHaveLength(1);
  });

  it("başarısız olursa hata ve destek kodu görünür, girilenler kalır, yineleme aynı anahtarla gider", async () => {
    const { user, sent, answers } = await openForm(network);
    await fill(user);
    await save(user);
    expect(await screen.findByRole("alert")).toHaveTextContent(/^İş kaydedilemediBir sorun oluştu\..*Destek kodu: req-[0-9a-f]{8}$/);
    expect(input("Başlık")).toHaveValue("Aylık Bakım");
    answers.job = reply(200, { job: { id: jobId, number: "İŞ-004" }, quote: null });
    await save(user);
    await waitFor(() => expect(window.location.hash).toBe(`#is/${jobId}`));
    expect(sent).toHaveLength(2);
    expect(sent[1]).toEqual(sent[0]);
  });

  it("ilk deneme başka içerikle kaydolmuşsa numarasıyla söylenir ve liste yenilenir", async () => {
    const { user, reads } = await openForm(reply(409, { type: "/problems/already-saved", job: { id: jobId, number: "İŞ-004" } }));
    await fill(user);
    await save(user);
    expect(await within(main()).findByText("Bu iş ilk denemede kaydedilmiş: İŞ-004. Son değişiklikleriniz kaydedilmedi.")).toBeVisible();
    await screen.findByRole("table");
    expect(reads.filter((r) => r.startsWith("jobs"))).toHaveLength(2);
  });

  it("sunucunun alan reddi alanında görünür; tanınmayan alan kayıt hatasıdır", async () => {
    const refuse = (field: string) => reply(422, { type: "/problems/invalid-fields", errors: [{ field, code: "out_of_range" }] });
    const { user, answers } = await openForm(refuse("plan.start"));
    await fill(user);
    await save(user);
    await waitFor(() => expect(input("Ay")).toHaveFocus());
    expect(input("Ay")).toHaveAccessibleDescription("Ay, Aralık 2025 ile Aralık 2028 arasında olmalı.");
    answers.job = refuse("baska");
    await save(user);
    expect(await screen.findByRole("alert")).toHaveTextContent("İş kaydedilemedi");
  });

  it("Vazgeç kaydetmeden listeye döner; yanıtsız kalan kayıttan sonra liste yenilenir", async () => {
    const { user, sent, reads } = await openForm(network);
    await user.click(button("Vazgeç"));
    expect(screen.getByRole("table")).toBeInTheDocument();
    expect(main()).toHaveFocus();
    expect(sent).toEqual([]);
    await user.click(button("+ Yeni iş"));
    await screen.findByRole("option", { name: "Doruk Gıda" });
    await fill(user);
    await save(user);
    await screen.findByRole("alert");
    await user.click(button("Vazgeç"));
    await screen.findByRole("table");
    expect(reads.filter((r) => r.startsWith("jobs"))).toHaveLength(2);
  });

  it("bütün alanlara Tab ile sırayla ulaşılır", async () => {
    const { user } = await openForm();
    await fill(user, "2");
    await user.click(radio("Elle"));
    await user.click(button("+ Ay ekle"));
    act(() => main().focus());
    const order = [
      input("Müşteri"),
      button("+ Yeni müşteri"),
      input("Başlık"),
      radio("Elle"),
      screen.getAllByLabelText("Tutar (₺, KDV hariç)")[0],
      ...[1, 2].flatMap((n) => [month(n), lineAmount(n), line(n).getByRole("button", { name: "Sil" })]),
      button("+ Ay ekle"),
      button("İşi kaydet"),
      button("Vazgeç"),
    ];
    for (const el of order) {
      await user.tab();
      expect(el).toHaveFocus();
    }
    // öteki üç şablon ok tuşlarıyla seçilir
    expect(main().querySelectorAll("a, button, input, select, textarea")).toHaveLength(order.length + 3);
  });
});
