# Conventions

> Yalnızca gerçek kurallar: her biri araçla zorlanır (tercih) ya da review'da kontrol edilir.

## Language
- Chat language (interviews, sessions): Turkish
- Document language (docs/, specs, plans, ADRs, review and verify reports): Turkish
- Always English (protocol, not prose): ANEW core files, template headings and field labels,
  `Status:` values (Draft / Approved / In progress / Shipped), `Approved by / on:`, `Source:`.
- Code identifiers, branch names, commit messages: English (alan sözlüğü: `docs/domain.md`). Kullanıcıya görünen
  metinler Türkçe ve ileride çeviri gerekirse dil dosyasından gelir.
- Agent messages (handoff summaries, refusals, `Next:` lines): chat language; command names, file
  paths and protocol fields verbatim.

## Language & framework versions
Go 1.26 (`go.mod`: `go 1.26.0`; en güncel `pgx` ve `testcontainers-go` bu tabanı ister, ilk bakışta 1.24 hedeflenmişti) · PostgreSQL 16 · Redis 7 · Node 22 LTS · React 18 + TypeScript (`strict`) + Vite.
Araç sürümleri (yerel ve `.github/workflows/check.yml` aynı): golangci-lint v2.16.0, govulncheck v1.11.0; Go sürümü `go.mod`'dan, Node `web/package.json` `engines` (>=22). Yerel govulncheck `$(go env GOPATH)/bin` altındadır; check.conf onu oradan çağırır.

## Naming
- Go: standart idiom (`gofmt`, `go vet`, `golangci-lint`); dışa açık her şeyin doc yorumu var; paket adları kısa, küçük harf.
- Veritabanı: `snake_case`, çoğul tablo adları; migration dosyaları numaralı ve yalnızca ileri yönlüdür.
- TypeScript: `strict` açık, `any` yasak.
- Durum değerleri tek yerde tanımlı sabitlerdir (`QuoteStatus`, `RevenueLineStatus` …); dağınık string yok.
- Dallar ve commit biçimi: `docs/git.md`.

## Error handling
- Hatalar `%w` ile sarılır; domain hataları tiplidir (`ErrQuoteNotFound`, `ErrInvalidTransition` …). `panic` yalnızca programlama hatası içindir.
- HTTP hata gövdesi **RFC 9457 `application/problem+json`**. İç hata detayı, SQL, yığın izi istemciye gitmez.
- Kaynak yoksa **ya da başka kiracıya aitse** aynı `404` (varlık sızdırılmaz).
- Günlük: yapılandırılmış `log/slog`; her istekte `request_id` ve `tenant_id`. `request_id` (`req-<8 hex>`) kullanıcının gördüğü destek kodudur ve yanıtta
  `X-Request-Id` ile döner. İstek satırını kimlik doğrulamanın dışındaki ara katman yazar, bu yüzden `tenant_id` taşımaz; `tenant_id`'yi işleyicinin hata
  satırı `request_id` ile birlikte yazar (`server.RequestID(ctx)`). Token, parola, e-posta ve tutar günlüğe yazılmaz.
- Her dış çağrı `context.Context` ile gelir ve zaman aşımı zorunludur.

## Data rules
- **Para:** `int64` minör birim (kuruş), PostgreSQL `bigint`; `float` hiçbir yerde. Domain'de `Money` tipi. Giriş/gösterim
  kuruşsuz varsayılır, KDV hariçtir, para birimi kurum ayarıdır.
- **Dönem:** `Period` tipi (`YYYY-MM`); çeyrek ve yıl ay hedeflerinden türetilir.
- **Zaman:** `timestamptz`, UTC saklanır; dönem sınırları kurumun saat diliminde (`organizations.timezone`; boş ya da geçersizse `Europe/Istanbul`) hesaplanır, tarayıcının saatiyle asla.
  Saat domain'e enjekte edilen `Clock` arayüzünden gelir; `time.Now()` doğrudan çağrılmaz.
- **Kimlik:** iç kimlik UUID v7; kullanıcıya görünen kimlikler (`TKF-YYYY-NNN`, `İŞ-NNN`) kurum başına sayaçla üretilir.
- **Silme:** teklif sürümleri, EventLog ve hedef tarihçesi asla güncellenmez/silinmez; diğer kayıtlarda iş kuralı gerektirmedikçe yumuşak silme yok.
- **Şema:** yalnızca migration dosyalarıyla; elle şema değişikliği yok.

## Web look
- Bütün ekranlar tek ortak maketi izler ("Şirket Karnesi: Ekranlar", bağlantısı spec'in `Design:` satırında); yeni ekran ayrı makete değil ona eklenir.
- Renk yalnız `web/src/theme.ts`'te tanımlanır, CSS onu değişkenle kullanır (gölge hariç); yeni metin/zemin çifti `textPairs`'e yazılır (en az 4.5:1).
- Logo ve ürün adı `web/src/Brand.tsx`'ten, yazı tipi `web/src/base.css`'ten gelir; başka sunucudan yazı tipi, stil ya da betik yüklenmez.
- Başlık ve etiketler normal yazımladır, büyük harf değil.
- Hanken Grotesk dosyalarında "₺" (U+20BA) yoktur: işaret cihazın yazı tipinden çizilir. "→" ayrı dosyadadır (`extra`).

## Known traps
- Eski döngü değişkeni semantiği — `go.mod` en az `go 1.24` — bootstrap
- `time.Now()` doğrudan çağrısı — `Clock` arayüzü; gecikme/dönem/token süresi testleri deterministik olur — bootstrap
- `float` ile para hesabı — `int64` minör birim; eşit taksitte artan kuruş deterministik dağıtılır, toplam sözleşme tutarına eşit kalır (mülk testiyle kanıtlanır) — bootstrap
- Havuzdaki bağlantıda kalan `app.tenant_id` (RLS yanlış kiracıyı gösterir) — her işlemde `set_config(…, true)` (işlem yerel; `tenant.WithTx`), kalıcı `SET`/`set_config(…, false)` asla — bootstrap
- Boş liste `null` serileşir ve önyüzü kırar — API'de boş liste `[]` döner — bootstrap
- İstek bitince açık kalan sorgu/önbellek yazımı — her dış çağrı `ctx` ve zaman aşımıyla — bootstrap
- Yazan komutun karne önbellek anahtarlarını düşürmeyi unutması (karne eski rakamı gösterir) — geçersiz kılma ayrı testle kanıtlanır (BR-7 zinciri) — bootstrap
- Dönem sınırı ve saat dilimi (31 Aralık 23:30 UTC = İstanbul'da 1 Ocak) — dönem hesabı kurumun saat diliminde — bootstrap
- Excel içe aktarma: `=`, `+`, `-`, `@` ile başlayan hücre (formül enjeksiyonu) ve Türkçe ondalık ayracı (`1.234,50`) — etkisizleştir ve kültüre duyarlı ayrıştır — bootstrap
- E-posta büyük/küçük harf: `strings.ToLower` Türkçe `İ/ı` ile yanlış katlar — kimlik anahtarı `infra/email.go` içinde NFKC + dilden bağımsız `cases.Fold()` ile üretilir (`x/text` sürümü kilitlidir; sürüm değişince `TestNormalizeEmail` tablosu yeniden doğrulanır) — 0002
- Giriş yanıtında "e-posta yok" ile "parola yanlış" farkı (kullanıcı numaralandırma) — bilinmeyen e-postada da sahte özetle doğrulama yapılır, aynı yanıt ve aynı kilit sayacı — 0002
- Test içinde `tail`/`head` ile boru: çıkış kodunu gizler, kırmızı check ile commit atılır — `check` çıkış kodu ayrıca denetlenir — 0002
- `http.Server` yalnız `ReadHeaderTimeout` ile: yavaş gövde ve boş bağlantı goroutine tutar; sınırlı kaynağı (Argon2 yuvası) bekleyen istek bağlam süresiyle kesilmezse sınır DoS'a döner — dinleyici `server.NewHTTP` ile kurulur, girişin bağlam tavanı vardır (3 sn) ve testlidir — 0002
- Kullanıcıyı devre dışı bırakmak yalnız `disabled_at` yazarsa açık erişim belirteci ömrü sonuna kadar çalışır — `Disable` oturumları aynı işlemde iptal eder, belirteç sorgusu da `disabled_at`'e bakar — 0002
- Sızıntı testi (parola, belirteç, e-posta günlükte yok) üretim yolu hiçbir şey loglamadığında boş tamponla da geçer ve kendi yakalamasını kanıtlamaz — yakalamanın çalıştığı bilinen bir log satırıyla (kanarya) gösterilir; test yorumu gerçeği söyler — 0002
- RLS tabloda **sahibi** ve **süper kullanıcıyı** bağlamaz: çalışma zamanı rolü sahip ya da süper kullanıcıysa izolasyon sessizce kapanır, testler de öyle yeşil kalır — çalışma zamanı kodu ve testleri `scorecard_app` ile bağlanır (`pg.Start().URL`), sahip yalnız tohumlama ve doğrulama içindir (`AdminURL`), `api` `CheckRuntimeRole` ile yanlış rolde kalkmaz — 0003
- Bir sorgunun RLS'ten geçip geçmediğini yalnız süper kullanıcıyla denemek: `FORCE` ya da sahip yetkisi her şeyi gösterir — izolasyon testi kısıtlı rolle, bağlamsız ve bağlamlı, `RowsAffected`/satır sayısıyla yazılır; `UPDATE`/`DELETE` bağlamsız hata vermez, 0 satır döner — 0003
- `tenant.WithTx` hata dönünce geri alır: kalıcı olması gereken karar (ör. yeniden kullanılan yenileme belirteci için oturum iptali) `fn`'den nil dönüp sentinel'i sonuçta taşır, yoksa iptal geri alınır — 0003
- `identity_is_foreign_user`'da `IS DISTINCT FROM`: bağlamsız çağrıda her kullanıcı yabancı sayılır ve sahte `cross_tenant_access` olayı yazılır — `<>` kullanılır, bağlamsız çağrı `false` döner (testli) — 0003
- Rol üyeliğini `pg_has_role(…, 'USAGE')` ile denetlemek: NOINHERIT üyeliği kaçırır ve rol `SET ROLE` ile sahibe geçer — `'MEMBER'` kullanılır — 0003
- `time.LoadLocation("Local")` hata vermez, makinenin dilimini döndürür; `""` de UTC verir — ikisi de `orgtime.LocationOrDefault` içinde ayrıca ele alınır — 0004
- Servis görüntüsünde saat dilimi veritabanı yoksa her kurum sessizce varsayılana düşer — `cmd/api` `time/tzdata` içe aktarır — 0004
- Vitest varsayılanda `.css` içeriğini (`?raw` dahil) boş verir, düzen testi boş metinle yeşil kalabilir — `vite.config.ts` `test.css: true`, test ayrıca CSS'in dolu olduğunu doğrular — 0004
- İstek günlüğü satırını işleyiciden sonra düz yazmak: panikte satır kaybolur, destek kodu eşleşmez — satır `defer` içinde yazılır — 0004
- `useEffect` ile yazılan canlı bölge metni, eşzamanlı çizimde bölgeyle aynı anda doğar (ekran okuyucu duyurmayabilir) — metin zamanlayıcıyla yazılır, test `render` ile kurulur — 0004
- `unicode.IsControl` ve `strings.TrimSpace` sıfır genişlikli karakterleri (U+200B, U+FEFF) görmez: boş görünen metin "zorunlu" denetimini geçer, aynı unvan iki kez kaydolur — `quotes/domain/text.go` `clean` onları atar, zorunlu alan görünür karakter ister, unvan anahtarı `Invisible` olanları saymaz — 0005

- `cases.Fold()` Türkçe metni eşitlemez: IŞIK → `işik`, ışık → `ışık`, İZMİR → `i̇zmi̇r` — müşteri unvanı `quotes/infra/titlekey.go`'daki anahtarla karşılaştırılır (NFKC, dört i tek harf, U+0307 atılır) — 0005
- Tekil yabancı anahtar başka kurumun satırını kabul eder: denetim RLS'siz çalışır — kiracı tabloları arasında anahtar `(organization_id, …)` — 0005
- `toFixed` ile para yuvarlama: `(1.855).toFixed(2)` "1.85" verir — tutar yalnız `web/src/money.ts`'te, tam sayıyla yazılır — 0005
- `TKF-…` metniyle sıralama 1000'i 999'un altına koyar, UUID v7 aynı milisaniyede rastgeledir — sıra `created_at, year, seq` — 0005
- Gerçek rakam boş "—"den geniştir: dört sayılı satır 3+1 bölünebilir — en uzun tutarla ("₺1.250,00M") tarayıcıda ölçülür, jsdom düzeni göstermez — 0005
- `check` kısıtı NULL'a varırsa satırı kabul eder (`char_length(note) between 1 and 500`, `note` NULL iken geçer) — zorunlu alanda `is not null` açıkça yazılır, reddi test veritabanında denenir — 0007
- `select … for update`, birleştirilen her tabloyu kilitler ve hepsinde `UPDATE` yetkisi ister: çalışma rolünde "permission denied" — kilit adıyla alınır (`for update of q`) — 0010
- `tenant.Atomically` içinde havuzdan ikinci bağlantı almak: tek kullanıcıda çalışır, havuz dolunca kilitlenir — içeride yalnız `WithTx` kullanan yollar çağrılır, tek bağlantılı havuzla sınanır — 0010
- Ertelenmiş kısıt hatası `insert`'te değil `commit`'te gelir: tablo testi işlemi bitirmezse reddi görmez — 0010
- Teklifin sonucunu "`won` satırı var mı" diye okumak, geri alınan kazancı da sayar — sonuç `ch.version = q.version` olan satırdır — 0010
- Tablo okuyan tetikleyici fonksiyonunda şemasız tablo adı: çalışma rolü aynı adla geçici tablo kurarsa denetim onu okur — fonksiyon `set search_path = public, pg_temp` ile tanımlanır, test geçici tabloyla dener — 0010

## Enforced by tooling
`gofmt`, `go vet`, `golangci-lint`, `go build`, `govulncheck` (Go); `tsc --noEmit` (strict), ESLint, `npm audit` (web);
yasak bağımlılıklar için mimari test (`docs/architecture.md`). Bunlar `scripts/check` içindedir (`scripts/check.conf`); review bunları yeniden tartışmaz.
