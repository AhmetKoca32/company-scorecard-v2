# ADR 0010 — Modüller arası tek işlem ve sonucun geri alınması

- Status: Accepted
- Date: 2026-12-28

## Context
Kazanılan teklif işini ve gelir planını aynı anda açar, geri alınan kazanç o işi iptal eder (spec 0010). Teklif `quotes`'un, iş `jobs`'undur; her modülün
SQL'i kendi `infra`'sındadır ve her yazma `tenant.WithTx` ile kendi işlemini açar (ADR 0004). İki ayrı işlemde ikincisi başarısız olursa işi olmayan
kazanılmış teklif ya da sahipsiz iş kalır. ADR 0008 ise sonucun hiç değişmemesine dayanıyordu; yanlış kapatılan teklif oranı ve toplamı kalıcı bozuyordu (B-33).

## Decision
- **Tek işlem `tenant.Atomically` ile açılır.** İşlemi bağlama koyar; o bağlamla çağrılan her `tenant.WithTx`, hangi modülde olursa olsun yeni bağlantı
  almaz, o işlemde bir savepoint açar. Kurum başkaysa hata döner. Bu, ADR 0004'ün işlem girişlerine (`WithTx`, `Bind`) üçüncüsünü ekler; kurum ayarı yine
  yalnız `Bind` ile kurulur.
- **Yön tektir:** `jobs`, `quotes`'a kendi `Quotes` portuyla komut verir. `quotes`, `jobs`'tan yalnız teklifin işini okur (`Jobs` portu). Kilit sırası hep önce teklif, sonra iştir.
- **Yalnız "Kazanıldı" geri alınır,** yalnız şirket sahibi, gerekçeyle. Teklif "Gönderildi"ye döner, varsa aktif işi aynı işlemde iptal edilir. `quote_changes`'e
  `undo` satırı eklenir, kazanç satırı kalır. Sonuç, sürümü teklifin güncel sürümüne eşit olan değişikliktir (`ch.version = q.version`): geri alınan kazanç orana
  girmez, yeniden kazanılan teklif bir kez sayılır. Bu, ADR 0008'in "sonuç değişmez" maddesini daraltır; kaybedilen ve vazgeçilen teklif değişmez.
- **İstek, ekranda görülen işi de taşır** (kimlik ve sürüm). "İş aç" ve plan değişikliği teklifin sürümünü artırmadığı için teklif sürümü tek başına yetmez.
- **İzin listeleri için dar istisna** (insan kararı, AhmetKoca32, 2026-12-28): rol matrisine `undo_win` ve iş işlemleri, geçiş tablosuna yalnız `won → sent`
  ayrı mini-spec olmadan eklenir. Önceden reddedilen hiçbir hücre açılmaz. İstisna yalnız spec 0010 içindir (`docs/testing.md`, "Lists that grow").

## Consequences
- Kazanç: teklif, iş, plan ve olaylar ya hep ya hiç yazılır; modül sınırı ve her modülün kendi SQL'i korunur; geri alma tarihçeyi silmez.
- Maliyet: işlem bağlamda gizlidir, imzada görünmez. `Atomically` içinde havuzdan ikinci bağlantı alan kod yük altında kilitlenebilir; bu yüzden görünürlük ve
  bilinmeyen kimlik olayı işlemden önce bakılır, `TestIntegrationWinNeedsOneConnection` tek bağlantılı havuzla sınar. Bağlam başka goroutine'e verilemez.
- `jobs`, teklifin sorumlusunu, başlığını, tutarını ve sürümünü kopyalar; satışın hangi işi gördüğü bu kopyadan okunur. Bugün hiçbiri iş açıldıktan sonra
  değişemez. Sürüm numarasının yabancı anahtarı yoktur: sürüm tablosu salt-eklemedir ve numara kilitli tekliften okunur.

## Alternatives considered
- **`quotes`'un işi de yazması:** modül sınırını bozar, gelir planı kuralları iki yerde yaşardı.
- **İki işlem ve telafi:** arada işi olmayan kazanılmış teklif görünür; telafi de başarısız olabilir.
- **Olayla tetiklenen iş açma:** olay altyapısı yoktur ve "tek onayla ikisi birden" kuralı gecikmeli olurdu.
- **İşlemi (`pgx.Tx`) portlardan geçirmek:** `app` katmanına veritabanı tipi sokardı (mimari kural 2).
- **Geri alma yerine kaydı düzeltmek:** kimin neyi neden geri aldığı kaybolurdu.

## Revisit triggers
- Teklifin ya da işin sorumlusu, başlığı değiştirilebilir olursa: `jobs`'taki kopya eskir.
- Kaybedilen ya da vazgeçilen teklifin geri alınması istenirse.
- Üçüncü bir modül aynı işleme katılırsa ya da işlem içinde dış çağrı gerekirse.
- Tahsilat geldiğinde (B-4): tahsilatı olan işin geri alınması bugün reddedilir.
