# Security

> Her planın ve review'ın uyması gereken temel kurallar. Dört hassas alan `docs/domain.md` içindedir.

## Secrets
- Secrets never enter the repo, specs, prompts, or chat. `.env` is gitignored; provide `.env.example`.
- Agents never print secret values, even when debugging.
- Yapılandırma ve sırlar yalnızca ortam değişkeninden gelir; ortam başına ayrı yapılandırma.

## Input & output
- Her sınırda (HTTP, Excel içe aktarma, public uçlar) doğrulama: tip, uzunluk, aralık; parametreli sorgular (`sqlc`), dinamik SQL yok.
- Excel içe aktarma: dosya boyutu sınırı, içerik doğrulama, `=`/`+`/`-`/`@` ile başlayan hücrelerin etkisizleştirilmesi (formül enjeksiyonu), kültüre duyarlı sayı ayrıştırma.
- Hata gövdeleri iç ayrıntı sızdırmaz (RFC 9457, `docs/conventions.md`). Güvenlik başlıkları: CSP, HSTS, `X-Content-Type-Options`; sıkı CORS; her yerde TLS.
- Kişisel veri (müşteri iletişim bilgisi), token, parola ve tutarlar günlüğe yazılmaz.

## AuthN / AuthZ
- **Kimlik:** e-posta + parola (**Argon2id**) ve Google/Microsoft girişi (OIDC). Kurumsal SSO v2'dir.
- **Oturum:** kısa ömürlü JWT (15 dk) + dönen yenileme token'ı; login'de brute force eşiği ve hesap kilidi.
- **Yetki:** varsayılan reddet (default-deny). RBAC matrisi (sahip / satış / finans / görüntüleyici) application pipeline'ında
  zorunlu; her hücre testlidir. Satış yalnızca kendi tekliflerini yazar.
- **Tenant izolasyonu:** `tenant_id` + zorunlu tenant koşulu + PostgreSQL RLS (`SET LOCAL`); başka kiracının kaydı **404**.
- **Public teklif bağlantısı:** `crypto/rand` ile ≥128 bit token; veritabanında yalnızca **SHA-256 özeti**; varsayılan 21 gün geçerli, tek teklife bağlı.
  Görüntüleme ve onay IP + zaman damgasıyla EventLog'a yazılır; onaydan sonra tutar/revizyon özeti değiştirilemez.
- **Rate limit:** public uçlarda IP + token bazlı, login'de brute force eşiği, iç API'de kullanıcı bazlı; aşımda 429. Eşikler yapılandırmadadır, pilotta kalibre edilir.
- **Güvenlik olayları** (başarısız giriş, yetki ihlali denemesi, public anomali) EventLog'a ve telemetriye yazılır.

## Dependencies
- Önce Go standart kütüphanesi. Her yeni üçüncü taraf paket plan adımında gerekçeyle önerilir ve insan onayıyla eklenir.
- Kontrol: lisans (yalnızca MIT / BSD / Apache-2.0), bakım durumu, bilinen güvenlik açığı. `govulncheck` ve `npm audit --audit-level=high` check'tedir.
- Sürümler kilitlidir (`go.sum`, `package-lock.json`); kilit dosyası değişmeden bağımlılık eklenmez.

## Review lens
Security is a mandatory dimension of every independent review (see `prompts/review.md`), not a
separate afterthought phase.
