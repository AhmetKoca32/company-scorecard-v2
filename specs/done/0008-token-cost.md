# Spec 0008 — Spec başına token maliyetini düşürmek

- Status: Shipped
- Mode: lite
- Plan: `specs/plans/0008-plan.md`
- Self-critique: done
- Revision: 1 (2026-12-27, ilk taslak; altı özeleştiri kararı onayla birlikte kabul edildi)
- Sıra: 0007'nin yapımından önce biter. 0007 onaylı planıyla kendi dalında bekler. "İş ve gelir planı" 0009 olur.

## Intent
Projeyi yürüten kişi, her spec'in harcadığı token'ı azaltmak ister; inceleme, test ve onay kapıları bugünkü gücünde kalır. Ölçüm, maliyetin
yaklaşık %71'inin uzayan ana oturumlardan, %29'unun alt ajanlardan geldiğini gösterdi. Bu yüzden iş üç yere bakar: oturumun ne zaman yenileneceği,
bilinçli bozmaların gereksiz tekrarı ve her işin gerektirdiği model düzeyi. Başarı: sonraki iki ürün spec'i belirgin biçimde ucuzlar, birleştirme
sonrası çıkan hata artmaz. Bilinçli olarak yapılmayanlar: uygulama kodunda, testlerde, `scripts/` altında ya da onay kapılarında değişiklik.

## Requirements
- **Oturum sınırı.** Her yeni spec yeni oturumda başlar (`docs/roles/README.md`, kural 1; bugün de geçerli). Bu projede buna bir sınır eklenir:
  plan onayı kaydedilince ajan durur ve yapımı yeni oturumda başlatacak hazır mesajı verir. İnsan o anda açıkça "bu oturumda devam et" derse aynı
  oturumda sürer. Aynı pencerede sohbet geçmişini tümüyle boşaltmak da yeni oturum sayılır; geçmişi özetleyip sürdürmek sayılmaz. Ajan bu iki an dışında yeni oturum önermez; uzayan yapımda bağlam kayarsa R-09 geçerlidir.
- **Dosyadan devam.** Yeni oturum yalnız dosyaları okuyarak işe başlayabilir. Sohbette verilmiş ve sonraki adımı etkileyen her karar, oturum
  bitmeden spec'e ya da plana yazılmış olur.
- **Bilinçli bozmayı kim yapar.** Kanıt sayılan bozmayı VERIFY yapar. Yapım aynı bozmaları önceden toplu olarak koşmaz; yalnız kuşkulu bulduğu
  bir testi sınamak için bozma yapabilir, bu kanıt sayılmaz.
- **Bozma kaydı.** Her bozma planda bir satırdır: kriter, ne bozuldu, hangi test kırmızı verdi, hangi commit'te.
- **Sonraki VERIFY turu.** Kayıtlı bir bozma, aşağıdakilerden biri olmadıkça yinelenmez; tabloda ilk commit'iyle gösterilir:
  1. bozulan kod, onu kanıtlayan test ya da testin yardımcı dosyaları o commit'ten sonra değişti;
  2. veritabanı geçişi, paket sürümü ya da kontrol yapılandırması değişti;
  3. etkilenip etkilenmediği belirsiz;
  4. kriter kurum izolasyonu ya da erişim kontrolüyle ilgili. Bunlar her VERIFY turunda yinelenir.
- **Değişmeyen kanıt kuralları.** Hassas alandaki her kriter en az bir bozmayla kırmızı görülür. Son kodda tam kontrol yeşildir ve canlı koşu
  yapılır. Hassas alanda her düzeltme turu yeniden incelenir; inceleme bugünkü gibi düzeltmenin farkıyla sınırlıdır.
- **Model düzeyi.** Belgelerde her iş için bir düzey yazar; model adı yazmaz, çünkü adlar sık değişir ve kurallar araçtan bağımsızdır.
  Hangi modelin hangi düzey olduğu yerel ayarda durur. Aracın model seçtirmediği yerde tablo öneridir, iş durmaz.

  | İş | Hassas alan | Diğer |
  |---|---|---|
  | Spec, plan yazma | ana · yüksek | ana · orta |
  | Plan denetimi | en güçlü · yüksek | ana · orta |
  | Kodlama ve düzeltme | ana · yüksek | ekonomik · orta |
  | İlk inceleme | en güçlü · yüksek | ana · yüksek |
  | Düzeltme sonrası inceleme | ana · yüksek | ana · orta |
  | VERIFY | ana · orta | ana · orta |
  | Ekran görüntüsü, belge taslağı | ekonomik · düşük | ekonomik · düşük |
  | Arama, günlük süzme | hafif · düşük | hafif · düşük |

  İlk sözcük model düzeyi, ikincisi düşünme düzeyidir. İnceleyen hiçbir zaman yazandan düşük düzeyde olmaz.
- **Ölçüm.** Maliyet, oturum kayıtlarındaki token'lardan API liste fiyatıyla hesaplanır; fatura değildir. Başlangıç değeri: 0004, 0005 ve 0006 birlikte
  yaklaşık 80 $, spec başına yaklaşık 27 $. İlk üç spec başka bir modelle yapıldığından karşılaştırmaya girmez. Hedef: spec başına en çok 20 $ (yaklaşık
  %25 düşüş). Kriter sayıları farklı olduğundan (0004: 11, 0005: 16, 0007: 25) kriter başına maliyet de yazılır.
- **Geri alma.** 0007 ve ondan sonraki ürün spec'i birleşince sonuç insana gösterilir. Bu işin bir kuralı yüzünden kaçtığı anlaşılan her hata, o
  kuralın kaldırılması önerisiyle birlikte gelir.

## User experience
none — no user interface

## Constraints & out of scope
- Sensitive area: Tenant izolasyonu ve erişim kontrolü · Para ve hedef zinciri. Kod değişmez; bu alanların nasıl doğrulandığı değişir. Bütün kapılar
  insandadır.
- ANEW'in değişmez kuralları (`AGENTS.md`) ve onay kapıları aynı kalır. `scripts/` altındaki dosyalar değişmez (`/upgrade` ile çakışır).
- Proje kuralı, proje belgelerine yazılır; ANEW'in ortak süreç dosyalarında değişiklik gerekiyorsa plan her birini gerekçesiyle sayar.
- Kriterlerin kanıtı: her kriter bir komutla ya da metin karşılaştırmasıyla gösterilir; geçici bir kopyada kural silinince kontrolün kırmızı verdiği
  görülür. Yöntem plandadır.
- Kapsam dışı: uygulama kodu ve testler, ölçüm betiğinin depoya girmesi, kullanılmayan bağlantıların kapatılması (kişisel ayar), 0007 planının
  uyarlanması (bu iş birleşince 0007 dalında yapılır ve plan yeniden onaya gelir).

## Acceptance criteria
- [x] AC-1 — Belgeler, plan onayından sonra ajanın durduğunu, hazır mesaj verdiğini ve insanın açık isteğiyle aynı oturumda sürebileceğini yazar;
  hiçbir belge lite modda bununla çelişmez.
- [x] AC-2 — Belgeler, sonraki adımı etkileyen sohbet kararlarının oturum bitmeden spec'e ya da plana yazılmasını ister.
- [x] AC-3 — Belgeler, kanıt sayılan bozmayı VERIFY'ın yaptığını ve yapımın bozmaları toplu olarak koşmadığını yazar.
- [x] AC-4 — Bozma kaydının dört alanı (kriter, bozma, kırılan test, commit) belgede tanımlıdır ve bir örnek satırı vardır.
- [x] AC-5 — Yinelemeyi gerektiren dört durum belgede eksiksiz yazar; kurum izolasyonu ve erişim kontrolü her VERIFY turunda yinelenir.
- [x] AC-6 — Korunan: hassas alanda kriter başına en az bir bozma, son kodda tam kontrol, canlı koşu, her düzeltme turunun yeniden incelenmesi,
  `AGENTS.md`'nin sekiz değişmez kuralı ve bütün onay kapıları aynıdır.
- [x] AC-7 — Model düzeyi tablosu belgededir, sekiz satırı bu spec'tekiyle aynıdır, model adı içermez; inceleyenin yazandan düşük düzeyde
  olamayacağı ve tablonun ne zaman öneri olduğu yazar.
- [x] AC-8 — Başlangıç değeri, hedef, ölçüm yöntemi ve geri alma kuralı `specs/backlog.md`'de 0007'nin ve sonraki ürün spec'inin birleşmesine bağlı bir
  kayıttır.
- [x] AC-9 — `web/`, `internal/`, `cmd/`, `migrations/` ve `scripts/` altında hiçbir dosya değişmez.

## Definition of Done
- [x] Every acceptance criterion mapped to proof (test or reproducible observation)
- [x] `scripts/check` green
- [x] Independent review done; real findings fixed, noise rejected with written rationale, deferred ones in `specs/backlog.md`
- [x] Docs / ADRs updated if behavior or architecture changed
- [x] Spec moved to `specs/done/` (it becomes immutable there)

## Scorecard (fill at ship — honest numbers make the process improvable)
| Metric | Value |
|---|---|
| Spec revisions | 1 (ilk taslak onaylandı; plan 3 denetim turu gördü) |
| Fix rounds | 1 (1 review, 1 VERIFY turu) |
| Review findings: real / noise / deferred | 2 / 1 / 0 (VERIFY: 0 / 0 / 0) |
| Regressions introduced | 0 bilinen |
| Bugs escaped to production | 0 (ship anında) |
