# Spec 0003 — Tenant bağlama ve veri izolasyonu

- Status: Shipped
- Mode: lite
- Plan: `specs/plans/0003-plan.md`
- Self-critique: done
- Revision: 1 (2026-12-20, eski "Tenant'lı giriş" spec'inin tenant yarısı; bağımsız review triage'ından çıktı)
- Sıra: walking skeleton'un 3/4'ü. Önkoşul: 0002 yayında. Sonraki: 0004.

## Intent
Bir şirketin çalışanı yalnızca kendi şirketinin verisini görebilmeli; başka bir şirketin verisi hiçbir yoldan (istek değeri, başka bir
kullanıcının kimliği, uygulamadaki bir filtre hatası) görünmemeli. Bu, çok kiracılı ürünün en kritik güvencesidir ve sonraki her
ekranın zemini. Başarı: şirket bağlamı yalnızca oturumdaki kullanıcıdan türetilir, istemci değiştiremez, veritabanı düzeyinde de
zorlanır ve başka şirketin kaydı hiç var olmamış gibi davranır. Bilinçli olarak yapılmayanlar: giriş ve oturum davranışı (0002),
iş verisi tabloları (teklif, iş, gelir), alt alan adıyla şirket çözümleme, kurumlar arası paylaşım.

## Requirements
- Şirket bağlamı yalnızca oturumdaki kullanıcıdan türetilir. İstemcinin istekle (gövde, başlık ya da sorgu) gönderdiği hiçbir değer şirketi değiştiremez.
- Giriş yapmış kullanıcı kendi şirketindeki kullanıcıların profilini (ad, rol) görebilir. Bu, iskelette kuruma ait veri olarak kullanıcı kaydının gözlemlenebilir halidir.
- Başka şirkete ait bir kullanıcı kaydının kimliğiyle yapılan istek, var olmayan bir kimlikle yapılan istekle aynı yanıtı (404) verir; kaydın varlığı sızdırılmaz.
- Şirket bağlamı kurulmamışsa kurumlara ait hiçbir veri okunamaz ya da yazılamaz; uygulamanın bir sorguda şirket koşulunu unutması durumunda bile başka şirketin verisi görünmez. Bu, veritabanı düzeyinde zorlanır.
- Şirket bağlamı bir işlemle sınırlıdır; bir bağlantıda bir önceki isteğin bağlamı kalmaz.
- Giriş sırasında e-postadan kullanıcıyı bulma, şirket bağlamı kurulmadan önce yapılan tek, belgelenmiş istisnadır ve yalnızca e-postayı kullanıcıyla eşleştirir; bu yoldan başka hiçbir kurum verisine erişilemez.
- Yetki ihlali denemeleri (başka şirketin kaydına erişme girişimi) olay günlüğüne yazılır; kullanıcıya verilen yanıt değişmez.
- Dört rolün tümü izolasyon kurallarına aynı şekilde bağlıdır.

## User experience
none — no user interface

Bu spec'te kullanıcıya görünen bir ekran yok. İlişkili mockup (ekranlar 0002 ve 0004'te):
[Şirket Karnesi — Walking skeleton mockup](https://claude.ai/artifact/4Mby1hto9tsP9srwhXx79v), sabit sürüm `1797760678-5d44`.

## Constraints & out of scope
- Sensitive area: Tenant izolasyonu ve erişim kontrolü
- Out of scope: giriş ve oturum davranışı (0002), iş verisi tabloları (teklif, iş, gelir, gider, hedef), Karne ekranı (0004), alt alan adıyla şirket çözümleme, rol yetki matrisinin iş ekranlarındaki hücreleri.
- Kısıt (mimari kuralı, `docs/architecture.md`): veritabanı düzeyi zorlama satır bazlı güvenlikle (RLS) yapılır; 404 kuralı `docs/domain.md` I-1'dir.
- Test kuruluşu: veritabanı düzeyi kanıtlar için yalnızca testlerde var olan, kuruma ait bir örnek tablo (fixture) kullanılır; üretim şemasına iş verisi tablosu eklenmez.
- Split: proposed 0002 (giriş) ve 0003 (tenant) ayrı; 0003 is kept as one spec with 9 criteria — Ahmet KOCA, 2026-12-20.

## Acceptance criteria
- [x] AC-1 — Kurum A kullanıcısı, istekle (gövde, başlık ya da sorgu) kurum B'nin kimliğini gönderse de yalnızca kurum A bağlamında çalışır; B'nin verisine erişemez.
- [x] AC-2 — Kurum A'nın kullanıcısı, kendi kurumundaki bir kullanıcının profilini (ad, rol) kimliğiyle görebilir.
- [x] AC-3 — Kurum B'deki bir kullanıcının kimliğiyle yapılan istek, var olmayan bir kimlikle yapılan istekle aynı durum kodunu (404) ve aynı gövdeyi döndürür.
- [x] AC-4 — Şirket bağlamı kurulmamış bir veritabanı bağlantısı, kuruma ait örnek tablodan hiçbir satır okuyamaz ve hiçbir satır yazamaz.
- [x] AC-5 — Kurum A bağlamıyla çalışan ve şirket koşulu içermeyen bir sorgu, kurum B'nin satırlarını döndürmez (yalnızca veritabanı düzeyi zorlama ile).
- [x] AC-6 — Aynı bağlantıdan art arda kurum A ve sonra kurum B için yapılan istekler yalnızca kendi kurumlarının verisini görür; bir bağlamın değeri bağlantıda kalmaz.
- [x] AC-7 — Giriş sırasındaki e-posta araması şirket bağlamı kurulmadan yalnızca e-postayı kullanıcıyla eşleştirir; bu yolda başka hiçbir kuruma ait tabloya erişilemez.
- [x] AC-8 — Başka kurumun kaydına yapılan her erişim girişimi olay günlüğüne (aktör, hedef kimlik, zaman) yazılır ve kullanıcıya verilen yanıt AC-3'teki yanıttır.
- [x] AC-9 — AC-1, AC-3 ve AC-5'teki izolasyon davranışı dört rolün her biri için aynıdır.

## Definition of Done
- [x] Every acceptance criterion mapped to proof (test or reproducible observation)
- [x] `scripts/check` green
- [x] Independent review done; real findings fixed, noise rejected with written rationale, deferred ones in `specs/backlog.md`
- [x] Docs / ADRs updated if behavior or architecture changed
- [x] Spec moved to `specs/done/` (it becomes immutable there)

## Scorecard (fill at ship — honest numbers make the process improvable)
| Metric | Value |
|---|---|
| Spec revisions | 1 |
| Fix rounds | 1 (2 review turu) |
| Review findings: real / noise / deferred | 3 / 4 / 0 (VERIFY: 0 / 3 / 1) |
| Regressions introduced | kayıt yok |
| Bugs escaped to production | kayıt yok |

Karne sonradan, 2026-12-26'da `specs/plans/0003-plan.md` triage kayıtlarından dolduruldu; tek seferlik istisna, onaylayan: Ahmet KOCA.
