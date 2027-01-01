# Architecture

> Kararlaştırılan mimari; temenni değil. Ajanlar planlamadan önce bu dosyayı okur.

## System overview
Şirket Karnesi, tek bir Go servisi (`cmd/api`) ve ayrı bir React önyüzünden (`web/`) oluşan **modüler monolittir**.
Backend dikey modüllere ayrılır; her modül kendi içinde `domain / app / infra / http` katmanlarına sahiptir
(Clean Architecture + hafif CQRS). Veri PostgreSQL'dedir (satır bazlı tenant izolasyonu + Row Level Security);
Redis yalnızca karne önbelleği içindir. Neden modüler monolit: ekip tek kişi, ürün tek dağıtım birimi yeter;
sınırlar yine de modül düzeyinde zorlanır, böylece ileride ayrılabilir.

**Stack:** Go 1.26+ (yalnız stdlib `net/http` `ServeMux`; `chi` kullanılmadı, `ServeMux` desen yönlendirmesi yetiyor) · PostgreSQL 16 (`pgx`, parametreli sorgular; `sqlc` yok, sorgu sayısı az; şema için kendi migration koşucusu `internal/platform/migrate`, ~70 satır) · Redis 7 · React 18 + TypeScript + Vite ·
OpenTelemetry + Grafana · k6 · Docker Compose (yerel ve test altyapısı).

## Modules / components and ownership

| Module | Single responsibility | Owns |
|---|---|---|
| `identity` | Kurum, kullanıcı, rol, oturum, tenant çözümleme | Organization, User, oturum/token |
| `quotes` | Müşteri kartı, teklif yaşam döngüsü, revizyon zinciri, kazanma (bugün: müşteri ekleme, teklif açma, açık teklif listesi ve toplamı, ayrıntı, revizyon, sonuçlandırma, sonuçlanan teklifler ve kazanma oranı) | Customer, Quote, QuoteRevision, teklif değişiklik kaydı (`quote_changes`), teklif sayacı |
| `jobs` | İş, gelir planı satırları, tahsilat (bugün: işi tekliften ya da doğrudan açma, planı değiştirme, iptal, kazancı geri alma, liste ve altı aylık dağılım; tahsilat henüz yok) | Job, gelir planı (`job_plans`), RevenueLine, iş değişiklik kaydı (`job_changes`), iş sayacı |
| `expenses` | Gider ve tekrar kuralı | Expense |
| `targets` | Hedef ve değişiklik tarihçesi | Target |
| `scorecard` | Karne okuma modeli + Redis önbelleği (yalnız okur) | — (görünümler) |
| `publicquote` | Token'lı anonim teklif görüntüleme/onay yüzeyi | Public token (özet), onay kaydı |
| `platform` | Ortak altyapı: db, telemetry, eventlog, ratelimit, config, orgtime (kurumun saat dilimi) | EventLog |
| `web/` | React uygulaması (6 ekran + public onay sayfası) | — |

Dizin düzeni: `cmd/api/` · `internal/<modül>/{domain,app,infra,http}/` · `web/`.

## Communication rules
- Modüller birbirinin **`app` arayüzü ya da olaylar** üzerinden konuşur; başka modülün `domain/infra/http` paketine doğrudan erişmez.
- CQRS: her komut/sorgu kendi tipi ve işleyicisi olan bir fonksiyondur; kütüphane yok. Pipeline (middleware zinciri):
  doğrulama → yetki (RBAC) → tenant bağlama → telemetri → (yalnız sorgularda) önbellek.
- `scorecard` yazmaz; sorgu/görünüm okur. Önbellek geçersiz kılma, yazan komutun sonunda olayla tetiklenir.
- `web/` backend ile yalnızca REST ile konuşur.
- Bir modül başka modülün verisine ihtiyaç duyarsa kendi `app`'inde port tanımlar, portu kendi `infra`'sı öteki modülün `app`'i ile uygular; `http`
  oturumu dışarıdan verilen işlevlerle okur, bağlama `cmd/api`'dedir ([ADR 0005](decisions/0005-scorecard-identity-port.md)).
- **Tenant izolasyonu iki katmanlıdır:** her tabloda `tenant_id` + her sorguda zorunlu tenant koşulu + PostgreSQL RLS
  (işlem başına `set_config('app.tenant_id', …, true)`, yalnız `tenant.WithTx`/`tenant.Bind`/`tenant.Atomically` ile; değer oturumdan gelir). Başka kiracının
  kaydı **404** döner. İki rol: sahip (`scorecard`, migrasyon ve `setup`) ve çalışma zamanı (`scorecard_app`, RLS onu bağlar);
  `api` yanlış rolle başlamaz ([ADR 0004](decisions/0004-rls-two-role-model.md)).

- **Yazan komut ile olay kaydı aynı işlemdedir:** iş olayı (ör. `quote_opened`) `eventlog.AppendTx` ile komutun işleminde yazılır; olay yazılamazsa kayıt da
  olmaz. Reddedilen denemelerin olayı ayrı yazılır (`eventlog.Append`).
- Karnenin rakamı rolden bağımsız kurum toplamıdır (`quotes/app.Service.OpenTotal`); kullanıcının rolüne göre süzülen liste karneye bağlanmaz.
- Teklifi değiştiren her işlem, kullanıcının gördüğü `version` ile gelir ve tek işlemde `quotes`'u, varsa yeni sürümü, `quote_changes` satırını ve olayı yazar;
  sürüm eskiyse hiçbiri yazılmaz ([ADR 0008](decisions/0008-quote-change-record.md)).
- **İki modülün yazması gereken komut tek işlemdir** ([ADR 0010](decisions/0010-one-transaction-across-modules.md)): `jobs`, teklifi kazandırma, geri alma ve "İş aç"ı
  `tenant.Atomically` içinde yürütür, teklif tarafını kendi `Quotes` portuyla `quotes/app`'e yaptırır. Uçları (`/quotes/{id}/win`, `/undo-win`, `/job`) `jobs/http`'dedir;
  `/quotes/{id}/close` kazanmayı kabul etmez. `quotes` ters yönde yalnız teklifin işini okur. Kilit sırası: önce teklif, sonra iş. İçeride havuzdan ikinci bağlantı alınmaz.
- Gelir planının satırlarını sunucu hesaplar. Web aynı hesabı yalnız önizleme için yapar; iki taraf `internal/jobs/domain/testdata/plan_cases.json` örneklerini koşar.
- `quotes` ve `jobs`, kişi adlarını kendi `Actors` portuyla `identity/app`'ten okur; `users` tablosuna bakmaz.
- Kiracı tabloları arasındaki yabancı anahtarlar birleşiktir ve yazan istekler tekrar anahtarı taşır ([ADR 0006](decisions/0006-quote-number-and-retry-key.md)).
- `web/`: ekran adresteki `#` değerinden seçilir (`web/src/shell/route.ts`), yönlendirme kütüphanesi yoktur; menü ve üst bant `web/src/shell/Shell.tsx`'tedir. Rol yalnız
  menüyü belirler, yetki sunucudadır. "Bugün", kalan gün, toplam ve gruplar sunucuda hesaplanır; web yalnız yazar.

## Forbidden dependencies (make them testable)
Her madde `scripts/check` içindeki mimari testle (`internal/arch`) doğrulanır; ihlal check'i kırar.
1. `internal/*/domain` yalnızca Go standart kütüphanesini içe aktarır (veritabanı, HTTP, Redis, üçüncü taraf yok).
2. `internal/*/app` yalnızca kendi modülünün `domain`'ini ve kendi tanımladığı portları içe aktarır; `infra`'yı asla.
3. `infra` portları uygular; `http` yalnızca `app`'i çağırır.
4. Bir modül başka modülün `domain`, `infra` ya da `http` paketini içe aktaramaz.
5. **`publicquote`, `identity`'yi içe aktaramaz** (token ile erişir; JWT yok). Kimlik sınırı yapısaldır.
6. `scorecard` yazma yapan hiçbir `app` komutunu çağıramaz.
7. `web/`, backend kodunu içe aktarmaz; sözleşme REST'tir.
Üçüncü taraf kütüphane politikası: `docs/security.md`, "Dependencies".

**Testli olanlar:** kural 1, 2 (`app` → `infra` yasağı), 3, 4, 6 ve 5'in bir bölümü `internal/arch` içinde sınanır. Kural 7 ile kural 2'nin geri kalanı
(app'in başka paket içe aktarması) henüz testsizdir (backlog B-13). Kural 6 bir izin listesidir (`scorecardMayUse`): `scorecard`, başka modülün `app`
paketinden yalnız listedeki adları kullanabilir. Sınırı: yalnız standart tiplerle yazılmış dar bir arayüz (ör. `Logout(ctx, string, string) error`)
o paketten ad kullanmadığı için yakalanmaz; review'da bakılır. `http` paketlerinin Go paket adı stdlib ile karışmasın diye `idhttp` gibi önek alır;
bütün yığını kuran uçtan uca testler katman dışında, `internal/<modül>/integration/` altında durur (kural 3 onları `http/` içinde yasaklar).

## Deliberately out of scope
Mikroservis ayrımı, olay veriyolu/kuyruk altyapısı, muhasebe entegrasyonu, çoklu para birimi, teklif PDF üretimi,
dış API, kurumsal SSO (v2), on-prem dağıtım, mobil uygulama (v1'de yalnız karne ekranı telefonda okunur olmalı).
