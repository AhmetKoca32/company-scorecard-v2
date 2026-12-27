# Spec 0005 — Müşteri kartı ve teklif açma

- Status: In progress
- Mode: lite
- Plan: `specs/plans/0005-plan.md`
- Self-critique: done
- Revision: 3 (2026-12-27, plan kontrolü, insan kararı: yalnız üç eksik metin eklendi — değiştirilerek yinelenen kayıt, uzunluk uyarıları, formda müşteri listesi; kriterler aynı; önceki: 2, 2026-12-27, onaydan önce: ortak maketin yeni görünümüne uyarlandı; metinler ve Karne başlıkları 0006'nın yazımına döndü, "Kalan süreye göre tutar" grafiği ve AC-16 eklendi; ondan önce: 1, 2026-12-27, ilk taslak)
- Sıra: teklif zincirinin ilk halkası. Önkoşul: 0004 ve 0006 yayında. Sonraki: teklif yaşam döngüsü (gönderme, revizyon, sonuçlandırma, kazanma oranı).

## Intent
Şirket sahibi ve satış sorumlusu, bugün Excel'de ve e-postada dağınık duran tekliflerini tek yerde toplamak ister. Müşteriyi bir kez hafif bir
kartla ekler, ona teklif açar ve açık tekliflerini listede görür. Başarı: şirket sahibi karneyi açtığında "Açık teklif hattı"nda ilk kez gerçek bir
tutar görür; bu tutar elle girilmez, tekliflerden hesaplanır. Başka bir şirketin müşterisi, teklifi ya da toplamı hiçbir koşulda görünmez. Bilinçli
olarak yapılmayanlar: gönderme, revizyon, sonuçlandırma, kazanma oranı, girilen kaydın düzeltilmesi.

## Requirements
- **Yetki.** Karnedeki toplamı dört rol de görür ve toplam şirketin tamamıdır. Diğerleri:

  | Rol | Müşteri | Teklif |
  |---|---|---|
  | Sahip | görür, ekler | hepsini görür, açar |
  | Satış | hepsini görür, ekler | yalnız kendi açtıklarını görür, açar |
  | Finans | görür | hepsini görür |
  | Görüntüleyici | göremez | göremez |

- **Müşteri.** Unvan zorunludur (1–200 karakter). İlgili kişi (en çok 200), e-posta (geçerli biçim, en çok 254), telefon (en çok 50) ve etiketler (en çok 10, her biri 1–30 karakter) isteğe bağlıdır. Baştaki ve sondaki boşluklar atılır.
- Aynı şirkette aynı unvan ikinci kez eklenemez; karşılaştırma büyük/küçük harfi (Türkçe İ/ı dahil) ve fazla boşlukları gözetmez. Kullanıcıya var olan müşteri gösterilir ve onu seçebilir.
- **Teklif.** Müşteri, başlık (1–200 karakter), tutar ve son geçerlilik tarihi zorunludur. Teklif "Taslak" durumunda ve R0 sürümüyle açılır; açan kişi teklifin sorumlusudur.
- Tutar kuruşsuz, KDV hariç Türk lirasıdır: 1 ile 999.999.999 arası tam sayı. "395000" ve "395.000" aynı kabul edilir; "395,50" reddedilir.
- Son geçerlilik tarihi bugün ile iki yıl sonrası arasındadır; formda bugünden 30 gün sonrası hazır gelir. Son gün teklif hâlâ geçerlidir; ertesi gün "Süresi doldu" görünür. Süresi dolan teklif kendiliğinden kapanmaz ve toplamda kalır.
- Teklif kimliği `TKF-YYYY-NNN`'dir. Sayaç şirket başınadır ve her yıl 001'den başlar; 999'dan sonra 1000 gelir. Aynı anda açılan iki teklif aynı kimliği almaz.
- "Bugün", yıl ve yaş kurumun saat diliminde hesaplanır.
- **Açık teklif:** sonuçlanmamış her teklif. "Taslak" da açıktır.
- Liste açık teklifleri yeniden eskiye gösterir. Üstündeki toplam ve adet, kullanıcının gördüğü listeye aittir; satışta etiketi bu yüzden "Açık tekliflerimin toplamı"dır.
- **Kalan süreye göre tutar.** Toplamın yanındaki grafik aynı listeyi son geçerlilik gününe kalan süreye göre dört gruba böler: "Süresi doldu" (son gün geçmiş), "7 gün içinde" (0–7 gün), "8–14 gün", "15 gün ve üstü". Her teklif tek gruptadır. Her grupta tutar toplamı ve adet yazar; çubuk boyu tutarla orantılıdır. Boş grup "₺0" ve "0 teklif" ile çubuksuz durur. Liste boşken grafik görünmez.
- "7 gün içinde" grubunda teklif varsa toplamın altında tutarı ve adediyle bir uyarı cümlesi yazar; yoksa cümle görünmez.
- Karnedeki "Açık teklif hattı" bütün açık tekliflerin tutar toplamı ve adedidir; açık teklif yoksa 0004'teki boş hali kalır.
- Karnede ve grafikte tutar kısa yazılır: 1.000'in altı tam ("₺750"), 1.000 ve üstü bin ("₺395K"), 1.000.000 ve üstü iki ondalıklı milyon ("₺1,86M"); milyar da milyonla yazılır ("₺1.250,00M"). Yarımlar yukarı yuvarlanır; bine yuvarlanınca 1.000K olan tutar "₺1,00M" yazılır. Tam tutar ekran okuyucuya okunur.
- Kayıt sürerken ikinci kez gönderilemez. Yanıtı alınamayan kayıt yeniden denenince ikinci bir teklif ya da müşteri oluşmaz.
- Teklifin açılışı olay günlüğüne yazılır (kim, ne zaman, hangi teklif).
- Yan menüde "Teklif Hattı" görünür; görüntüleyici için görünmez.

## User experience
- Flow: Karne → menüden Teklif Hattı → "+ Yeni Teklif" → müşteriyi seç ya da "+ Yeni müşteri" ile aynı formda ekle → başlık, tutar, geçerlilik → "Teklifi kaydet" → listeye dönülür, yeni teklif en üstte → Karne'de "Açık teklif hattı" güncel. "Vazgeç" kaydetmeden listeye döner; müşteri bölümündeki "Vazgeç" yalnız o bölümü kapatır.
- States: liste dolu (toplam ve grafikle) · liste boş · liste yükleniyor · liste yüklenemedi · yeni teklif formu · yeni müşteri bölümü · geçersiz giriş · aynı unvan · kayıt sürüyor · kayıt başarısız · kayıt başarılı · yalnız okuma (finans) · yetki yok (görüntüleyici: menüde yok, veri verilmez) · oturum sona erdi (0004'teki gibi) · karnede açık teklif var / yok.
- Metinler (birebir): menü ve sayfa başlığı "Teklif Hattı"; toplam "Açık teklif toplamı" (satışta "Açık tekliflerimin toplamı") / "₺<tam tutar>" / "<n> açık teklif · tüm tutarlar KDV hariç"; uyarı cümlesi "₺<tam tutar> tutarında <n> teklifin süresi 7 gün içinde bitiyor."; grafik "Kalan süreye göre tutar", grupları "Süresi doldu", "7 gün içinde", "8–14 gün", "15 gün ve üstü", her birinde "₺<kısa tutar>" ve "<n> teklif"; liste boşken toplam ve grafik yerine başlığın altında "Tüm tutarlar KDV hariç"; düğme "+ Yeni Teklif"; sütunlar "Teklif", "Müşteri", "Tutar", "Durum", "Geçerlilik", "Yaş"; durum "Taslak"; geçerlilikte tarihin altında "<n> gün kaldı", son gün "Bugün bitiyor", sonrasında "Süresi doldu"; yaş "Bugün" ya da "<n> g"; boş "Henüz teklif yok" / "İlk teklifinizi açın; tutarı karnedeki “Açık teklif hattı”na yansır." (finansta "Teklif açıldığında burada görünür."); yükleniyor "Teklifler yükleniyor…"; hata "Teklifler yüklenemedi" ve kayıtta "Teklif kaydedilemedi" / "Müşteri kaydedilemedi", ikisinde de 0004'ün açıklaması ve destek kodu; form "Yeni teklif", "Müşteri", "+ Yeni müşteri", "Başlık", "Tutar (₺, KDV hariç)", "Kuruşsuz girin", "Son geçerlilik tarihi", "Bugünden 30 gün sonrası hazır gelir", "Teklifi kaydet", "Vazgeç"; müşteri bölümü "Yeni müşteri", "Unvan", "İlgili kişi", "Telefon", "E-posta", "Etiketler", "(isteğe bağlı)", "Virgülle ayırın: lojistik, İzmir", "Müşteriyi kaydet"; uyarılar "Müşteri seçin.", "Başlık girin.", "Tutar 1 ile 999.999.999 arasında olmalı.", "Tarih bugün ya da sonrası olmalı.", "Tarih en çok iki yıl sonrası olabilir.", "Unvan girin.", "Geçerli bir e-posta girin.", "Bu unvanla bir müşteri var: <unvan>" / "Var olan “<unvan>”i seç"; uzunluk uyarısı "En çok <n> karakter olabilir.", etiketlerde "En çok 10 etiket girilebilir; her biri en çok 30 karakter."; formda müşteri listesi "Müşteriler yükleniyor…" ve "Müşteriler yüklenemedi" (0004'ün açıklaması, destek kodu ve "Tekrar dene" ile); başarı "TKF-YYYY-NNN kaydedildi."; yanıtı kaybolan kayıt değiştirilip yeniden gönderilirse listede "Bu teklif ilk denemede kaydedilmiş: TKF-YYYY-NNN. Son değişiklikleriniz kaydedilmedi.", müşteride "Bu müşteri ilk denemede kaydedilmiş: <unvan>. Son değişiklikleriniz kaydedilmedi."; karne kartı "₺<kısa tutar>" / "<n> açık teklif"; açık teklif varken karnenin alt başlığı "Tüm tutarlar KDV hariç".
- Design reference: [Şirket Karnesi: Ekranlar](https://claude.ai/artifact/Neh65AnmBz1G9kkww58uf2), sabit sürüm `1798323480-2af5`. Geçerli ekranlar: "Teklif Hattı" ve "Yeni teklif ve müşteri" bölümlerinin tamamı, "Karne, açık teklif var". Bilgi mimarisinin kaynağı: `docs/domain-brief-v2.pdf`, Ekran 2. Maketteki veriler örnektir; metinde spec esastır.
- Accessibility: tüm öğelere Tab ile erişilir ve etiketlidir; geçersiz kayıtta odak ilk hatalı alana gider ve hata alanıyla ilişkilidir; yükleniyor, hata ve başarı ekran okuyucuya duyurulur; durum yalnız renkle anlatılmaz; grafiğin her grubu adı, tam tutarı ve adediyle metin olarak okunur; metin kontrastı en az 4.5:1.

## Constraints & out of scope
- Sensitive area: Tenant izolasyonu ve erişim kontrolü
- Sensitive area: Para ve hedef zinciri
- Supersedes: 0004/AC-9 ve 0006/PB-2 (yalnız "menüde yalnız Karne vardır" ve "Açık teklif hattı"nın "—" kalması; "yapılmamış ekran görünmez" kuralı sürer).
- Out of scope: gönderme, revizyon, sonuçlandırma, kazanma oranı; teklif ya da müşteri düzenleme ve silme (yanlış tutar, sonraki spec'teki revizyona kadar toplamda kalır); ayrı müşteri ekranı; teklif ayrıntı sayfası; süzme, arama ve sayfalama; para birimi ayarı; Excel aktarımı; önbellek; performans ölçümü; Teklif Hattı ve formun telefon düzeni (giriş ekranları v1'de masaüstüdür).
- Split: proposed müşteri kartı / teklif açma; kept as one — Ahmet KOCA, 2026-12-27, müşteri kartı tek başına kullanıcıya değer vermez.

## Acceptance criteria
- [x] AC-1 — Sahip ve satış, yalnız unvanla ya da bütün alanlarla müşteri ekler; eklenen müşteri formda seçili gelir ve şirketin müşterileri arasında görünür.
- [x] AC-2 — Var olan unvan, harf büyüklüğü (İ/ı dahil) ya da boşluk farkıyla yeniden girilince kayıt oluşmaz, var olan müşteri gösterilir ve seçilebilir; başka bir şirkette aynı unvanın bulunması kaydı engellemez ve belli olmaz.
- [x] AC-3 — Sahip ve satış teklif açar; teklif "Taslak", R0, sorumlusu açan kişi olarak oluşur, başarı mesajı kimliğini gösterir ve teklif listenin en üstünde yer alır.
- [x] AC-4 — Kimlik şirket ve yıl başına 001'den artar; aynı anda açılan teklifler farklı kimlik alır; 31 Aralık 23:30 UTC'de `Europe/Istanbul` kurumunda açılan teklif yeni yılın 001'idir; 999'dan sonra 1000 gelir.
- [x] AC-5 — Eksik ya da sınır dışı giriş (müşteri, başlık, tutar 0 / 1.000.000.000 / kuruşlu, geçmiş ya da iki yıldan uzak tarih, unvan, e-posta, uzunluklar) kaydedilmez; uyarı ilgili alanda görünür, girilenler kalır. Sınır değerleri (1, 999.999.999, bugün, tam iki yıl) kabul edilir.
- [x] AC-6 — Liste; başlık, kimlik ve sürüm, müşteri, tutar, durum, geçerlilik ve yaşı yeniden eskiye gösterir; üstteki toplam ve adet listeyle aynıdır.
- [x] AC-7 — Son geçerlilik gününden önce "<n> gün kaldı", o gün "Bugün bitiyor", ertesi gün "Süresi doldu" yazar; süresi dolan teklif toplamda kalır.
- [x] AC-8 — Sahip ve finans bütün teklifleri, satış yalnız kendi açtıklarını görür; finansta "+ Yeni Teklif" yoktur ve ekleme isteği reddedilir; görüntüleyicide menü yoktur, müşteri ve teklif istekleri veri vermeden reddedilir.
- [x] AC-9 — A şirketinin kullanıcısı B'nin müşterilerini, tekliflerini, toplamını ve sayacını göremez, etkileyemez; B'nin müşterisine teklif açma denemesi, var olmayan müşteriyle aynı yanıtı alır ve kayıt oluşturmaz.
- [x] AC-10 — Karnedeki "Açık teklif hattı" dört rolde de şirketin bütün açık tekliflerinin toplamını ve adedini gösterir, yeni teklif sonrası karne açılınca günceldir; açık teklif yokken "—" ve "Açık teklif yok" kalır. Diğer üç sayı boş halindedir. Tutar, telefonda 320 px'te de kesilmez ve yazılara binmez (₺1.250,00M dahil).
- [x] AC-11 — Kısa tutar kuralı: 750 → "₺750", 395.000 → "₺395K", 999.499 → "₺999K", 999.500 → "₺1,00M", 1.855.000 → "₺1,86M", 1.250.000.000 → "₺1.250,00M"; tam tutar ekran okuyucuya verilir.
- [x] AC-12 — Teklif yokken boş durum gösterilir; yüklenirken "Teklifler yükleniyor…", sunucu ya da ağ hatasında ve 10 saniyede yanıt gelmemesinde "Teklifler yüklenemedi", destek kodu ve "Tekrar dene" gösterilir, duyurulur; "Tekrar dene" veriyi yeniden ister.
- [x] AC-13 — Kayıt sürerken düğme yeniden gönderilemez; kayıt başarısız olursa hata ve destek kodu gösterilir, girilenler kalır; yanıtı kaybolan kayıt yeniden denenince tek teklif ve tek müşteri oluşur.
- [x] AC-14 — Teklif açılışı olay günlüğünde kişi, zaman ve teklif kimliğiyle yer alır; müşteri iletişim bilgisi ve tutar uygulama günlüğüne yazılmaz.
- [x] AC-15 — Teklif Hattı ve formdaki tüm öğelere Tab ile erişilir ve etiketlidir; geçersiz kayıtta odak ilk hatalı alana gider; metin kontrastı en az 4.5:1'dir.
- [x] AC-16 — "Kalan süreye göre tutar" kullanıcının gördüğü listeyi böler: son gün dün olan teklif "Süresi doldu", bugün ve 7 gün sonra olan "7 gün içinde", 8 ve 14 gün sonra olan "8–14 gün", 15 gün sonra olan "15 gün ve üstü" grubundadır. Grup tutarları ve adetleri üstteki toplama eşittir; boş grup "₺0" ve "0 teklif" gösterir; uyarı cümlesi yalnız "7 gün içinde" doluyken ve onun tutarı ile adediyle görünür; satış yalnız kendi tekliflerinin dağılımını görür.

## Definition of Done
- [x] Every acceptance criterion mapped to proof (test or reproducible observation)
- [x] `scripts/check` green
- [x] Independent review done; real findings fixed, noise rejected with written rationale, deferred ones in `specs/backlog.md`
- [x] Docs / ADRs updated if behavior or architecture changed
- [x] Spec moved to `specs/done/` (it becomes immutable there)

## Scorecard (fill at ship — honest numbers make the process improvable)
| Metric | Value |
|---|---|
| Spec revisions | 3 (ikisi onaydan önce, biri plan kontrolünde: üç eksik metin) |
| Fix rounds | 2 (3 review, 2 VERIFY turu) |
| Review findings: real / noise / deferred | 5 / 0 / 2 (B-30, B-31; VERIFY: 1 / 0 / 0) |
| Regressions introduced | 0 bilinen |
| Bugs escaped to production | 0 (ship anında; yayında değil) |
