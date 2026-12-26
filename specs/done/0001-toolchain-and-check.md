# Spec 0001 — Araç zinciri ve check adımları

- Status: Shipped
- Mode: lite
- Plan: `specs/plans/0001-plan.md`
- Self-critique: done
- Revision: 3 (2026-12-20; rev. 2 bağımsız review triage'ı, rev. 3 Go tabanı 1.26 — plan A-1; insan kabul etti)
- Sıra: walking skeleton'un 1/4'ü. Sonraki: 0002 (giriş ve oturum), 0003 (tenant izolasyonu), 0004 (boş karne ekranı). Bu spec diğerlerinin önkoşuludur.

## Intent
Geliştirici (ve bağımsız review/QA oturumları) projenin kodunu tek komutla doğrulayabilmeli: derleme, biçim, statik denetim,
testler ve güvenlik taraması, hem hızlı hem tam profilde. Bugün `scripts/check.conf` yalnızca yorum satırı içeriyor; check hiçbir
şeyi kanıtlamıyor. Başarı: Go servisi ile web kabuğu çalışan bir iskelet olarak vardır, `./scripts/check` gerçek adımlarla yeşil
koşar, bir adım bozulduğunda kırmızı biter, hiçbir süreç ya da veri bırakmaz ve CI aynı sözleşmeyi koşar. Bilinçli olarak
yapılmayanlar: giriş, kurum (tenant) kavramı, herhangi bir iş ekranı, Redis, OpenTelemetry/Grafana, k6 yük testi.

## Requirements
- Depo, tek komutla (`./scripts/check`) Go ve web kodunu biçim, statik denetim, derleme ve testlerden geçirir; `--fast` yalnızca
  hızlı adımları, tam koşu bunlara ek olarak yavaş adımları (gerçek veritabanıyla entegrasyon testleri, güvenlik taramaları) çalıştırır.
- Hızlı ve tam profil, bir test seçicisiyle bölünür: her test hızlı kümede ya da yalnızca-tam kümede çalışır, hiçbiri dışarıda kalmaz;
  liste ile bölme yok.
- Yasak modül bağımlılıkları (`docs/architecture.md`) bir testle denetlenir; ihlal check'i kırar.
- Entegrasyon testleri gerçek bir PostgreSQL ile, her koşuda boş bir veritabanıyla başlar; bir koşunun verisi sonrakine geçmez.
- Check bittiğinde ya da yarıda kesildiğinde geriye çalışan süreç, konteyner ya da bekleyen veri bırakmaz.
- Check adımlarından biri başarısız olursa check sıfır olmayan çıkış koduyla kırmızı biter ve hangi adımın başarısız olduğunu söyler.
- Servis çalıştığında kendi durumunu dışarıya bildirir: hazırsa "hazır", veritabanına ulaşamıyorsa "hazır değil". Bu bildirim iç ayrıntı (sürüm, adres, hata metni) içermez.
- Web uygulaması derlenir ve en küçük bir kabuk sayfası olarak yüklenir.
- Makinenin gereksinimleri check'in başında doğrulanır; karşılanmayan gereksinim kırmızı sonuç verir ve atlanmaz.
- CI (GitHub), yerelde koşan aynı sözleşmeyi çalıştırır.

## User experience
none — no user interface

Bu spec'te kullanıcıya görünen bir ekran yok. İlişkili mockup (0002 ve 0004'ün ekranlarını içerir, bu spec'e ait ekran yok):
[Şirket Karnesi — Walking skeleton mockup](https://claude.ai/artifact/4Mby1hto9tsP9srwhXx79v), sabit sürüm `1797760678-5d44`.

## Constraints & out of scope
- Sensitive area: none
- Out of scope: giriş ve oturum (0002), tenant kavramı ve RLS (0003), Karne ekranı (0004), Redis, OpenTelemetry/Grafana, k6 yük testi
  (`load` adımı `check.conf` içinde yorum olarak kalır), Docker imajı ve dağıtım, Google/Microsoft girişi.
- Hedef stack: `docs/conventions.md` ("Language & framework versions"). Kesin sürümler PLAN'da kilitlenir.
- Split: proposed 0001 → 0002 → 0003 → 0004; kept as four — Ahmet KOCA, 2026-12-20 (clarify Q1; review triage). 0001 is kept as one spec with 11 criteria: one capability, a verifiable toolchain — Ahmet KOCA, 2026-12-20.
- Karar (self-critique 1): `govulncheck` ve `npm audit` ağ gerektirir. Ağ yoksa tam profil kırmızı biter ve eksiği (ağ) adıyla söyler; hızlı profil etkilenmez.
- PLAN notları (kriter değil): sürümler tek yerde yazılır (`docs/conventions.md` ve bağımlılık kilit dosyaları) ve check başında doğrulanır; iki profilin süresi check'in kendi zamanlamalarından, en az 3 koşunun medyanı olarak raporlanır, süre hedefi yoktur.

## Acceptance criteria
- [x] AC-1 — `./scripts/check --fast` Go biçim, vet, lint, derleme, birim ve mimari testlerini ve web lint, tip denetimi ve bileşen testlerini çalıştırır; hiçbiri atlanmaz ve hepsi geçince yeşil biter.
- [x] AC-2 — `./scripts/check` (tam) AC-1'in adımlarına ek olarak gerçek PostgreSQL'e karşı entegrasyon testlerini, `govulncheck`'i ve yüksek ve üstü önem derecesinde `npm audit`'i çalıştırır; hepsi geçince yeşil biter.
- [x] AC-3 — Hızlı küme ile yalnızca-tam kümenin birleşimi tüm testlerdir: seçiciye uyan yeni bir test eklenince toplam çalışan test sayısı bir artar; hiçbir seçiciye uymayan bir test check'i kırmızı bitirir (sessizce atlanmaz).
- [x] AC-4 — Mimari testi, `domain` paketine yasak bir bağımlılık (ör. altyapı paketi) eklenince başarısız olur ve check kırmızı biter.
- [x] AC-5 — Biçim, lint, birim test, entegrasyon testi, `govulncheck` ve `npm audit` adım türlerinin her biri için bilerek bozulmuş bir örnek check'i sıfır olmayan çıkış koduyla kırmızı bitirir ve başarısız adımın adı çıktıda yer alır.
- [x] AC-6 — Entegrasyon testleri her koşuda boş bir veritabanıyla başlar: ilk koşuda yazılan bir satır ikinci koşuda görünmez.
- [x] AC-7 — Art arda iki check koşusundan sonra ve yarıda kesilmiş ya da başarısız bir koşudan sonra da check'in başlattığı hiçbir süreç ya da konteyner kalmaz (`./scripts/residue`: `Residue: clean (fast + full)`).
- [x] AC-8 — Servis veritabanına ulaşabiliyorken durum sorgusu "hazır" döner; veritabanı durdurulunca "hazır değil" (HTTP 503) döner; her iki yanıtta sürüm, adres ya da hata metni bulunmaz.
- [x] AC-9 — Web uygulaması derlenir ve kabuk sayfası bileşen testinde yüklenir (başlık "Şirket Karnesi").
- [x] AC-10 — Hızlı profilde Go ≥ 1.26 ya da Node ≥ 22, tam profilde bunlara ek olarak konteyner çalışma zamanı ve ağ erişimi karşılanmazsa check ilk adımdan önce kırmızı biter ve eksiği adıyla söyler; hızlı profil konteyner ya da ağ eksikliğinden etkilenmez.
- [x] AC-11 — `./scripts/doctor` her iki profilin bu makinede koşabildiğini bildirir ve GitHub CI aynı sözleşmeyi koşar ve yeşil biter.

## Definition of Done
- [x] Every acceptance criterion mapped to proof (test or reproducible observation)
- [x] `scripts/check` green
- [x] Independent review done; real findings fixed, noise rejected with written rationale, deferred ones in `specs/backlog.md`
- [x] Docs / ADRs updated if behavior or architecture changed
- [x] Spec moved to `specs/done/` (it becomes immutable there)

## Scorecard (fill at ship — honest numbers make the process improvable)
| Metric | Value |
|---|---|
| Spec revisions | 3 |
| Fix rounds | 2 (2 review turu) |
| Review findings: real / noise / deferred | 8 / 1 / 4 (VERIFY: 0 / 3 / 0) |
| Regressions introduced | kayıt yok |
| Bugs escaped to production | kayıt yok |

Karne sonradan, 2026-12-26'da `specs/plans/0001-plan.md` triage kayıtlarından dolduruldu; tek seferlik istisna, onaylayan: Ahmet KOCA.
