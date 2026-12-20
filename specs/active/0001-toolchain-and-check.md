# Spec 0001 — Araç zinciri ve check adımları

- Status: Approved
- Mode: lite
- Plan: `specs/plans/0001-plan.md`
- Self-critique: done
- Sıra: walking skeleton'un 1/3'ü. Sonraki: 0002 (tenant'lı giriş), 0003 (boş karne ekranı). Bu spec ikisinin önkoşuludur.

## Intent
Geliştirici (ve bağımsız review/QA oturumları) projenin kodunu tek komutla doğrulayabilmeli: derleme, biçim, statik denetim,
testler ve güvenlik taraması, hem hızlı hem tam profilde. Bugün `scripts/check.conf` yalnızca yorum satırı içeriyor; check hiçbir
şeyi kanıtlamıyor. Başarı: Go servisi ile web kabuğu çalışan bir iskelet olarak vardır, `./scripts/check` gerçek adımlarla yeşil
koşar, hiçbir süreç ya da veri bırakmaz ve CI aynı sözleşmeyi koşar. Bilinçli olarak yapılmayanlar: giriş, kurum (tenant) kavramı,
herhangi bir iş ekranı, Redis, OpenTelemetry/Grafana, k6 yük testi.

## Requirements
- Depo, tek komutla (`./scripts/check`) Go ve web kodunu biçim, statik denetim, derleme ve testlerden geçirir; `--fast` yalnızca
  hızlı adımları, tam koşu bunlara ek olarak yavaş adımları (gerçek veritabanıyla entegrasyon testleri, güvenlik taramaları) çalıştırır.
- Hızlı ve tam profil, bir test seçiciyle bölünür: sonradan eklenen bir test iki profilden birinde mutlaka koşar; liste ile bölme yok.
- Yasak modül bağımlılıkları (`docs/architecture.md`) bir testle denetlenir; ihlal check'i kırar.
- Entegrasyon testleri gerçek bir PostgreSQL ile, her koşuda boş bir veritabanıyla başlar; bir koşunun verisi sonrakine geçmez.
- Check bittiğinde geriye çalışan süreç, konteyner ya da bekleyen veri bırakmaz.
- Servis çalıştığında kendi durumunu dışarıya bildirir: hazırsa "hazır", veritabanına ulaşamıyorsa "hazır değil".
- Web uygulaması derlenir ve en küçük bir kabuk sayfası olarak yüklenir.
- Makinenin gereksinimleri (Go sürümü, konteyner çalışma zamanı, Node sürümü) ve tam profilin ihtiyaç duyduğu ağ erişimi check'in başında doğrulanır; karşılanmayan gereksinim kırmızı sonuç verir ve atlanmaz.
- CI (GitHub), yerelde koşan aynı sözleşmeyi çalıştırır.

## User experience
none — no user interface

Bu spec'te kullanıcıya görünen bir ekran yok. İlişkili mockup (0002 ve 0003'ün ekranlarını içerir, bu spec'e ait ekran yok):
[Şirket Karnesi — Walking skeleton mockup](https://claude.ai/artifact/4Mby1hto9tsP9srwhXx79v), sabit sürüm `1797760678-5d44`.

## Constraints & out of scope
- Sensitive area: none
- Out of scope: giriş ve oturum (0002), tenant kavramı ve RLS (0002), Karne ekranı (0003), Redis, OpenTelemetry/Grafana, k6 yük testi
  (`load` adımı `check.conf` içinde yorum olarak kalır), Docker imajı ve dağıtım, Google/Microsoft girişi.
- Hedef stack: `docs/conventions.md` ("Language & framework versions"). Kesin sürümler PLAN'da kilitlenir.
- Split: proposed 0001 → 0002 → 0003; kept as three — Ahmet KOCA, 2026-12-20 (clarify Q1).
- Karar (self-critique 1): `govulncheck` ve `npm audit` ağ gerektirir. Ağ yoksa tam profil kırmızı biter ve eksiği (ağ) adıyla söyler; hızlı profil etkilenmez.
- Karar (self-critique 2): sürümler tek yerde yazılıdır (`docs/conventions.md` ve bağımlılık kilit dosyaları) ve check başında `requires` ile doğrulanır. Kesin sürüm seçimi PLAN'da yapılır.
- Karar (self-critique 3): süre hedefi yoktur; iki profilin süresi check'in kendi zamanlamalarından, en az 3 koşunun medyanı olarak raporlanır.

## Acceptance criteria
- [ ] AC-1 — `./scripts/check --fast` Go biçim, vet, lint, derleme, birim ve mimari testlerini ve web lint, tip denetimi ve bileşen testlerini çalıştırır; hiçbiri atlanmaz ve hepsi geçince yeşil biter.
- [ ] AC-2 — `./scripts/check` (tam) AC-1'in adımlarına ek olarak gerçek PostgreSQL'e karşı entegrasyon testlerini, `govulncheck`'i ve yüksek ve üstü önem derecesinde `npm audit`'i çalıştırır; hepsi geçince yeşil biter.
- [ ] AC-3 — Hızlı ve tam profil bir seçiciyle bölünür: seçicinin kapsadığı yeni bir test eklenince toplam çalışan test sayısı artar ve test iki profilden birinde koşar (test sayısı, bölme öncesiyle aynıdır).
- [ ] AC-4 — Mimari testi, `domain` paketine yasak bir bağımlılık (ör. altyapı paketi) eklenince başarısız olur ve check kırmızı biter.
- [ ] AC-5 — Entegrasyon testleri her koşuda boş bir veritabanıyla başlar: ilk koşuda yazılan bir satır ikinci koşuda görünmez.
- [ ] AC-6 — Art arda iki check koşusundan sonra check'in başlattığı hiçbir süreç ya da konteyner kalmaz (`./scripts/residue`: `Residue: clean (fast + full)`).
- [ ] AC-7 — Servis veritabanına ulaşabiliyorken sağlık sorgusu "hazır" döner; veritabanı durdurulunca "hazır değil" (HTTP 503) döner.
- [ ] AC-8 — Web uygulaması derlenir ve kabuk sayfası bileşen testinde yüklenir (başlık "Şirket Karnesi").
- [ ] AC-9 — Gereksinimlerden biri karşılanmazsa (Go ≥ 1.24, konteyner çalışma zamanı, Node ≥ 22; tam profilde ayrıca ağ erişimi) check başında kırmızı biter ve eksiği adıyla söyler, hızlı profil ağ eksikliğinden etkilenmez; `./scripts/doctor` her iki profilin bu makinede koşabildiğini bildirir. GitHub CI aynı sözleşmeyi koşar ve yeşil biter.

## Definition of Done
- [ ] Every acceptance criterion mapped to proof (test or reproducible observation)
- [ ] `scripts/check` green
- [ ] Independent review done; real findings fixed, noise rejected with written rationale, deferred ones in `specs/backlog.md`
- [ ] Docs / ADRs updated if behavior or architecture changed
- [ ] Spec moved to `specs/done/` (it becomes immutable there)

## Scorecard (fill at ship — honest numbers make the process improvable)
| Metric | Value |
|---|---|
| Spec revisions | |
| Fix rounds | |
| Review findings: real / noise / deferred | |
| Regressions introduced | |
| Bugs escaped to production | |
