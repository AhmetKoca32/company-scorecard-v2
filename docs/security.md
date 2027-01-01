# Security

> Her planın ve review'ın uyması gereken temel kurallar. Dört hassas alan `docs/domain.md` içindedir.

## Secrets
- Secrets never enter the repo, specs, prompts, or chat. `.env` is gitignored; provide `.env.example`.
- Agents never print secret values, even when debugging.
- Yapılandırma ve sırlar yalnızca ortam değişkeninden gelir; ortam başına ayrı yapılandırma.

## Input & output
- Her sınırda (HTTP, Excel içe aktarma, public uçlar) doğrulama: tip, uzunluk, aralık; parametreli `pgx` sorguları, dinamik SQL yok.
- Excel içe aktarma: dosya boyutu sınırı, içerik doğrulama, `=`/`+`/`-`/`@` ile başlayan hücrelerin etkisizleştirilmesi (formül enjeksiyonu), kültüre duyarlı sayı ayrıştırma.
- Hata gövdeleri iç ayrıntı sızdırmaz (RFC 9457, `docs/conventions.md`). Güvenlik başlıkları: CSP, HSTS, `X-Content-Type-Options`; sıkı CORS; her yerde TLS.
- Kişisel veri (müşteri iletişim bilgisi), token, parola ve tutarlar günlüğe yazılmaz.
- İstek günlüğü ham yolu ve sorguyu yazmaz, eşleşen rota kalıbını yazar (yolda kimlik ya da belirteç olabilir). İstemcinin verdiği `X-Request-Id`
  yalnız tam `req-` + 8 küçük onaltılık hane ise kabul edilir; başka her değer sunucunun ürettiğiyle değişir.

## AuthN / AuthZ
- **Kimlik:** e-posta + parola (**Argon2id**) ve Google/Microsoft girişi (OIDC). Kurumsal SSO v2'dir.
- **Oturum:** opak belirteçler ([ADR 0003](decisions/0003-opaque-session-tokens.md)): erişim 15 dk, dönen yenileme 7 gün; veritabanında yalnızca
  SHA-256 özeti. Yenileme `HttpOnly; SameSite=Strict` çerezinde, erişim belirteci bellekte; yeniden kullanılan yenileme belirteci oturumu iptal eder; kullanıcı devre dışı bırakılınca oturumları aynı işlemde iptal edilir.
  Dinleyicide okuma/yazma/boşta zaman aşımları vardır (`server.NewHTTP`); giriş isteği 3 sn bağlam tavanıyla çalışır, Argon2 yuvası bulunamazsa 503.
  Login'de e-posta başına 5 başarısızlıkta 15 dk kilit (bilinmeyen e-posta da aynı davranır, kilit uzatılmaz), IP başına dakikada 10 deneme (429).
  Web, 401 alınca oturumu bir kez yeniler; yalnız yenilemenin 401'i "oturum bitti" sayılır. **Bilinen sınırlar:** (a) yenileme sekme başına tek uçuşludur;
  iki sekme aynı anda yenilerse ikincisi "yeniden kullanım" sayılıp oturumu iptal ettirebilir (B-19). (b) Çıkış sunucuya ulaşmazsa oturum ve `HttpOnly`
  çerez kalır; giriş ekranında uyarı ve "Tekrar dene" çıkar, kullanıcı bunu geçip sayfayı yenilerse oturum geri gelir.
- **Yetki:** varsayılan reddet (default-deny). RBAC matrisi (sahip / satış / finans / görüntüleyici) application pipeline'ında
  zorunlu; her hücre testlidir. Satış yalnızca kendi tekliflerini yazar ve görür; teklif değiştirmeyi (`change_quote`) sahip bütün tekliflerde, satış kendininkilerde yapar, finans yapamaz. Kazancı geri alma (`undo_win`), teklifsiz iş açma, plan değiştirme ve iş iptali yalnız sahiptedir; satış kendi teklifini kazanır ve işini açar, yalnız kendi tekliflerinin işlerini görür; finans bütün işleri yalnız okur; görüntüleyici işleri görmez. Karnedeki toplam dört rolde de kurumun tamamıdır.
  Rol her istekte veritabanından okunur: rolü düşürülen kullanıcı eski oturumuyla (ve eski tekrar anahtarıyla) 403 alır.
- **Tenant izolasyonu:** `tenant_id` + zorunlu tenant koşulu + PostgreSQL RLS (`set_config(…, true)`, işlem yerel); başka kiracının kaydı **404**
  ([ADR 0004](decisions/0004-rls-two-role-model.md)). Şirket bağlamı yalnız oturumdan türetilir, istemci (gövde, başlık, sorgu) değiştiremez.
  Kiracı tabloları arasındaki yabancı anahtar `(organization_id, …)` birleşiktir: PostgreSQL yabancı anahtarı RLS'siz denetler, tekil anahtar başka kurumun
  satırını kabul ederdi. Çalışma zamanı rolü sahip ya da süper kullanıcı değildir ve `api` başlarken denetlenir (rol, `users`, `organizations`, `customers`, `quotes`, `quote_revisions`, `quote_changes`, `quote_counters`, `jobs`, `job_plans`, `revenue_lines`, `job_changes`, `job_counters`:
  RLS açık, politika var, tablonun sahibi değil; kiracı tablosu eklenince `guardedTables` listesi de büyür); **sahip rol üretimde süper kullanıcı olmamalı**.
  `users` ve `organizations` RLS altındadır; çalışma rolü `organizations`'ın yalnız `id`, `name`, `timezone` sütunlarını, yalnız kendi satırında okur
  ([ADR 0005](decisions/0005-scorecard-identity-port.md)). RLS'in **iki** belgelenmiş istisnası vardır, ikisi de `SECURITY DEFINER`: giriş e-posta araması ve 404'ü sınıflandıran `identity_is_foreign_user`.
  Yetki ihlali denemesi (başka kurumun kaydı) `cross_tenant_access` olayı olarak yazılır (aktör, hedef, zaman); olay bloklamayan sınırlı bir
  kuyruktan yazılır, bu yüzden süreç çökerse ya da kuyruk taşarsa kaybolabilir (sayılır ve günlüğe yazılır). Kuyruk işçisi çalışma havuzunu
  paylaşır: çok sayıda yabancı kimlik göndererek havuz rekabeti yaratmak genel gecikme olarak görünebilir, bir kimliğin varlığına bağlanamaz.
  Kurumda bulunmayan müşteriyle teklif denemesi `unknown_customer_ref` olayını yazar (aktör, istenen kimlik, zaman). Kimliğin başka kurumun mu yoksa hiç yok mu olduğu
  ayrılmaz (üçüncü bir RLS istisnası gerekirdi): ikisi de aynı 404'ü, aynı gövdeyi ve aynı olayı alır.
  Kullanıcının göremediği teklif (başka kurumun, satışta başkasının, hiç olmayan) için de aynısı geçerlidir; olay `unknown_quote_ref`'tir, işte `unknown_job_ref`. Biçimi bozuk teklif ya da iş
  kimliği de 404'tür ama olay yazmaz.
- **Public teklif bağlantısı:** `crypto/rand` ile ≥128 bit token; veritabanında yalnızca **SHA-256 özeti**; varsayılan 21 gün geçerli, tek teklife bağlı.
  Görüntüleme ve onay IP + zaman damgasıyla EventLog'a yazılır; onaydan sonra tutar/revizyon özeti değiştirilemez.
- **Rate limit:** public uçlarda IP + token bazlı, login'de brute force eşiği, iç API'de kullanıcı bazlı; aşımda 429. Müşteri ekleme ve teklif açmada her ucun kullanıcı başına kendi dakikalık sınırı vardır; ikisi aynı ayarı kullanır (`QUOTE_WRITE_RATE_PER_MINUTE`, varsayılan 30). İşaretleme, revizyon ve sonuçlandırma aynı ayarla ortak, ayrı bir sayaçtadır; teklif ayrıntısı `QUOTE_DETAIL_RATE_PER_MINUTE` (varsayılan 60) ile sınırlıdır. İşi değiştiren bütün uçlar (kazanma, geri alma, "İş aç", yeni iş, plan, iptal) ve iş ayrıntısı aynı iki ayarla, kendi sayaçlarındadır. Sınırı aşan istek servise ulaşmaz ve olay yazmaz. Eşikler yapılandırmadadır, pilotta kalibre edilir.
- **Güvenlik olayları** (başarısız giriş, yetki ihlali denemesi, public anomali) EventLog'a ve telemetriye yazılır. EventLog'a e-posta düz yazılmaz:
  `HMAC-SHA256(LOG_HMAC_KEY, normalize(e-posta))` ilk 16 bayt; EventLog yalnız eklenir (veritabanı tetikleyicisi güncelleme/silmeyi reddeder). `quote_revisions`, `quote_changes`, `job_plans` ve `job_changes` de öyledir (`truncate` dahil).
  Teklif değişikliğinin olayı `quote_sent`, `quote_revised` ya da `quote_closed`'dur; konusu `TKF-2027-001 R2 revising>sent` biçimindedir, tutar ve not taşımaz.
  Geri alma `quote_win_undone`, iş olayları `job_opened`, `job_replanned` ve `job_cancelled`'dır; tutar, başlık ve gerekçe taşımaz.
- **Teklif satırı:** çalışma rolü `quotes`'ta yalnız `status` ve `version` sütununu günceller; sonuçlanmış teklifin değişmesini tetikleyici sahip rolüyle de reddeder
  ([ADR 0008](decisions/0008-quote-change-record.md)); tek geçiş `won → sent`'tir ([ADR 0010](decisions/0010-one-transaction-across-modules.md)).
- **İş ve gelir satırı:** çalışma rolü `jobs`'ta yalnız `status`, `plan_no` ve `version` sütununu günceller; `revenue_lines`'a yalnız bekleyen satır ekler, durumunu ve
  tahsilat gününü yazamaz (yetkiyi tahsilat spec'i verir). Tetikleyici iptal edilmiş ya da tahsil edilmiş satırı olan işin değişmesini sahip rolüyle de reddeder.
- **Parola:** Argon2id (64 MiB, 3 tur, 2 iş parçacığı; eşzamanlı özet sayısı sınırlı). En az 12 karakter; parola yalnız stdin'den alınır (`cmd/setup`), argümanla verilmez.
- **Güvenilen vekil:** `X-Forwarded-For` yalnız `TRUSTED_PROXY_CIDRS` içindeki eşten kabul edilir; hız sınırı IP anahtarı buna göre çözülür.

## Dependencies
- Önce Go standart kütüphanesi. Her yeni üçüncü taraf paket plan adımında gerekçeyle önerilir ve insan onayıyla eklenir.
- Kontrol: lisans (yalnızca MIT / BSD / Apache-2.0; istisna aşağıda), bakım durumu, bilinen güvenlik açığı. `govulncheck` ve `npm audit --audit-level=high` check'tedir.
- Yalnız yazı tipi dosyalarında SIL OFL-1.1 de geçerlidir; her yeni yazı tipi yine insan onayıyla eklenir, lisans metni derlemeye girer (`web/public/fonts/`).
- Sürümler kilitlidir (`go.sum`, `package-lock.json`); kilit dosyası değişmeden bağımlılık eklenmez.

## Review lens
Security is a mandatory dimension of every independent review (see `prompts/review.md`), not a
separate afterthought phase.
