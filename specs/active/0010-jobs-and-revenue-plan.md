# Spec 0010 — İş ve gelir planı

- Status: In progress
- Mode: lite
- Plan: `specs/plans/0010-plan.md`
- Self-critique: done
- Revision: 1 (2026-12-28, ilk taslak; yedi netleştirme kararı ve on özeleştiri önerisi kabul edildi; 2027-01-01: SHIP'te iki metin insan onayıyla metin listesine eklendi, davranış değişmedi)
- Sıra: teklif zincirinin üçüncü halkası. Önkoşul: 0007 yayında. Sonraki: tahsilat.

## Intent
Şirket sahibi ve satış sorumlusu, kazanılan teklifin tutarını başka bir yere yeniden yazmadan işe dönüştürmek ister. Teklif kazanılınca iş açılır,
sözleşme tutarı son sürümden gelir ve seçilen şablonla aylara dağılır. Teklifi olmayan sözleşmeler de doğrudan iş olarak girilir. Başarı: şirket hangi
işten hangi ay ne kadar gelir beklediğini tek yerde görür, planın toplamı her zaman sözleşme tutarına eşittir ve yanlış "Kazanıldı" düzeltilebilir.
Bilinçli olarak yapılmayanlar: tahsilat işaretleme, hedefler, giderler; karnenin hesapları değişmez.

## Requirements
- **İşin açılması.** Üç yolu vardır; üçünde de iş ve planı birlikte kaydedilir ya da hiçbiri kaydedilmez.
  1. Teklif "Kazanıldı" ile sonuçlandırılırken gelir planı da seçilir; teklif ve iş tek onayla kaydedilir. Plansız "Kazanıldı" kaydedilmez.
  2. Bu spec'ten önce kazanılmış teklifte iş kendiliğinden açılmaz; ayrıntısındaki "İş aç" ile açılır.
  3. "+ Yeni iş" ile teklifsiz iş açılır: müşteri, başlık, tutar, plan. Müşteri, başlık ve tutar kuralları 0005'tekiyle aynıdır; form içinden müşteri eklenebilir.
- Bir teklifin aynı anda en çok bir aktif işi vardır. Tekliften açılan işin başlığı ve müşterisi teklifinkidir; sözleşme tutarı teklifin son sürümünün tutarıdır ve değiştirilemez.
- **Kimlik.** İş `İŞ-NNN` numarası alır (`İŞ-001`, 999'dan sonra `İŞ-1000`). Sayaç kurum başınadır, yılla sıfırlanmaz; iptal edilen işin numarası yeniden kullanılmaz.
- **Yetki.** Tabloda olmayan işlem reddedilir.

  | Rol | İşleri görme | Tekliften iş açma | Teklifsiz iş, plan değiştirme, iptal, "Kazanıldı"yı geri alma |
  |---|---|---|---|
  | Sahip | bütün işler | bütün teklifler | yapar |
  | Satış | yalnız sorumlusu olduğu teklifin işi | yalnız sorumlusu olduğu teklif | yapamaz |
  | Finans | bütün işler | yapamaz | yapamaz |
  | Görüntüleyici | göremez | yapamaz | yapamaz |

- Kullanıcının göremediği iş (başka şirketin, satışta başkasının ya da teklifsiz) var olmayan işle aynı yanıtı alır. Olay günlüğü kaydı ve dakikalık istek sınırı 0007'deki gibidir.
- **Dağıtım şablonları.** Her satır bir ay ve bir tutardır.

  | Şablon | Girilen | Oluşan satırlar |
  |---|---|---|
  | Tek seferlik | ay | tek satır, tutarın tamamı |
  | Eşit taksit | başlangıç ayı, taksit sayısı (2–60) | ardışık aylarda eşit satırlar |
  | Aylık tekrarlı | başlangıç ve bitiş ayı (2–60 ay) | iki ay dahil her ay bir satır |
  | Elle | her satırın ayı ve tutarı (1–60 satır) | girilen satırlar |

- Satır tutarları kuruşsuzdur ve en az ₺1'dir. Planın toplamı her zaman sözleşme tutarına eşittir. Eşit taksit ve aylık tekrarlıda bölünmeyen liralar ilk aylardan başlayarak birer birer eklenir: ₺100.000 / 3 → ₺33.334, ₺33.333, ₺33.333.
- Teklifsiz işte "Aylık tekrarlı" seçilirse aylık tutar girilir; sözleşme tutarı = aylık tutar × ay sayısı. Hesaplanan tutar da ₺1–₺999.999.999 arasında olmalıdır. Diğer durumlarda tutar sözleşme tutarıdır.
- **Elle** dağıtımda bir ay yalnız bir kez girilir, arada boş ay kalabilir; satırlar ay sırasıyla kaydedilir. Başka şablondan "Elle"ye geçilince önizlemedeki satırlar hazır gelir. Toplam tutmuyorsa eksik ya da fazla tutar yazılır ve plan kaydedilmez.
- **Aylar.** İlk ay, içinde bulunulan aydan en çok 12 ay önce ve 24 ay sonra olabilir; son ay ilk aydan en çok 59 ay sonradır. Plan değiştirilirken geçerli planın ilk ayı daha eskiyse ona kadar inilebilir. "Bugün" ve ay kurumun saat dilimindedir. Form "Tek seferlik" ve bu ay ile açılır.
- **Plan değiştirme.** Sahip, aktif işin planını baştan dağıtabilir; form geçerli planla açılır. Sözleşme tutarı değişmez. Önceki plan silinmez; ekranda yalnız geçerli plan görünür.
- **Teklifsiz işin iptali.** Sahip gerekçe yazarak iptal eder; geri alınamaz. Tekliften açılan iş tek başına iptal edilemez, "Kazanıldı" geri alınarak iptal olur.
- **"Kazanıldı"yı geri alma.** Sahip, gerekçe yazarak ve süre sınırı olmadan yapar. Teklif son sürümüyle "Gönderildi" olur ve açık listeye, açık toplama, grafiğe ve karnedeki "Açık teklif hattı"na döner; "Sonuçlanan" listesinden ve kazanma oranından, geçmiş çeyrek dahil, çıkar. Varsa işi iptal olur. Teklif 0007'deki bütün işlemlere yeniden açılır; yeniden kazanılırsa yeni numarayla iş açılır. İşi hiç açılmamış teklifte de yapılabilir. "Kaybedildi" ve "Vazgeçildi" geri alınamaz.
- Gerekçe zorunludur, 1–500 karakterdir.
- **Tahsilat koruması.** Tahsil edilmiş satırı olan işin planı değiştirilemez, işi iptal edilemez ve "Kazanıldı"sı geri alınamaz. Bu spec'te tahsilat işaretlenemez; kural sonraki spec için şimdiden geçerlidir.
- **Kısmi tahsilat kararı (B-4).** Kısmi tahsilatta satır ikiye bölünecek ve toplam değişmeyecek. Saklanan plan bu yüzden aynı ayda birden çok satırı ve satır başına tek durumu taşıyabilir; bölme işleminin kendisi burada yoktur.
- **İşler ve Gelir** ekranında iki görünüm vardır: "Aktif" ve "İptal edilen". İşler açılışa göre yeniden eskiye sıralanır. "Aktif" görünümünde kullanıcının gördüğü aktif işlerin toplamı, adedi ve bu ay ile sonraki 5 ayın plan toplamı görünür; planı olmayan ay ₺0'dır. İptal edilen iş hiçbir toplama girmez.
- **İş ayrıntısı** başlığı, kimliği, müşteriyi, sözleşme tutarını, durumu, plan satırlarını ve toplamı, kaynağı (teklif ve sürümü ya da "Doğrudan"), dağıtımı, açanı ve açılış tarihini gösterir; iptal edilmişse tarihi, gerekçesi ve iptal eden de görünür. Kendi adresi vardır: yenilenince aynı iş açılır, geri tuşu gelinen yere döner. Teklif ile iş birbirine bağlantı verir.
- Geri alınmış teklifin ayrıntısında son geri almanın tarihi, yapanı ve gerekçesi görünür.
- **Eşzamanlı değişiklik ve yeniden deneme** 0007'deki gibidir: kullanıcı bakarken teklif ya da iş değiştiyse işlem kaydedilmez; yanıtı kaybolan istek yeniden denenince ikinci iş, plan ya da günlük kaydı oluşmaz.
- İşin açılması, planın değişmesi, iptal ve geri alma olay günlüğüne yazılır: kim, ne zaman, hangi iş ve teklif. Tutar, başlık ve gerekçe uygulama günlüğüne yazılmaz.

## User experience
- Flow (kazanma): teklif ayrıntısı → "Sonuçlandır" → "Kazanıldı" → "Devam et" → gelir planı adımı, önizleme → "Devam et" → onay → "Evet, sonuçlandır" → teklif ayrıntısı, işin bağlantısı. "Geri" bir önceki adıma döner ve yazılanlar kalır.
- Flow (teklifsiz): "İşler ve Gelir" → "+ Yeni iş" → müşteri, başlık, dağıtım, önizleme → "İşi kaydet" → iş ayrıntısı.
- Flow (önceden kazanılmış): teklif ayrıntısı → "İş aç" → gelir planı → "İşi kaydet" → iş ayrıntısı.
- Flow (düzeltme): iş ayrıntısı → "Planı değiştir" → "Planı kaydet"; teklif ayrıntısı → "Kazanıldı’yı geri al" → gerekçe → "Evet, geri al"; iş ayrıntısı → "İşi iptal et" → gerekçe → "Evet, iptal et". "Vazgeç" kaydetmez.
- States: liste dolu / boş / iptal edilen boş / yükleniyor / yüklenemedi · iş ayrıntısı aktif / iptal / yalnız okuma / yükleniyor / yüklenemedi / bulunamadı · plan formu dört şablon, geçersiz giriş, toplam tutmuyor · geri alma ve iptal formu, gerekçe eksik · işlem sürüyor / kaydedilemedi / başarılı · iş ya da teklif bu arada değişti · tahsilat var · teklif ayrıntısı işli / işsiz / geri alınmış · yetki yok (görüntüleyici: menüde yoktur, adres Karne'yi açar) · oturum sona erdi (0004'teki gibi).
- Metinler (birebir; burada olmayanlar 0004, 0005 ve 0007'deki gibidir):
  - Liste: "İşler ve Gelir", "Aktif", "İptal edilen", "+ Yeni iş"; "Aktif işlerin toplamı" (satışta "Aktif işlerimin toplamı"), "<n> aktif iş · tüm tutarlar KDV hariç", "Bu ay ve sonraki 5 ayın planı"; sütunlar "İş", "Müşteri", "Sözleşme tutarı", "Plan", "Kaynak"; planda "<ilk ay> – <son ay>" (tek ayda yalnız o ay) ve "<n> satır"; kaynakta teklif numarası ya da "Doğrudan".
  - Boş: "Henüz iş yok" / sahipte "Bir teklif kazanılınca işi burada görünür. Teklifi olmayan işi “+ Yeni iş” ile açabilirsiniz.", diğerlerinde "Bir teklif kazanılınca işi burada görünür."; "İptal edilen iş yok".
  - Ayrıntı: "‹ İşler ve Gelir", "İŞ-NNN · <müşteri>", "Sözleşme tutarı · KDV hariç", "Gelir planı", "Ay", "Planlanan", "Toplam"; "Bilgiler", "Durum", "Aktif", "İptal · <tarih>", "Kaynak teklif" / "TKF-YYYY-NNN · R<n>", "Kaynak" / "Doğrudan", "Dağıtım" / "Tek seferlik", "Eşit taksit · <n> ay", "Aylık tekrarlı · <n> ay", "Elle · <n> satır"; "Açan", "Açılış", "İptal gerekçesi", "İptal eden"; "Planı değiştir", "İşi iptal et".
  - Teklif ayrıntısı: "İş" / "İŞ-NNN" ya da "Henüz açılmadı"; "İş aç", "Kazanıldı’yı geri al"; "Kazanıldı geri alındı" / "<tarih> · <kişi>", "Geri alma gerekçesi".
  - Plan formu: "Gelir planı", "Yeni iş", "Planı değiştir", "Sözleşme tutarı: ₺<tam tutar>", tekliften "(R<n>, KDV hariç)", aylık tekrarlı teklifsiz işte "(<n> ay × ₺<aylık tutar>)"; "Dağıtım", "Tek seferlik", "Eşit taksit", "Aylık tekrarlı", "Elle"; "Ay", "Başlangıç ayı", "Bitiş ayı", "Taksit sayısı" / "2 ile 60 arasında; her ay bir taksit", "Aylık tutar (₺, KDV hariç)", "+ Ay ekle", "Sil", "Önizleme"; "İşi kaydet", "Planı kaydet".
  - Uyarılar: "Taksit sayısı 2 ile 60 arasında olmalı.", "Bitiş ayı başlangıçtan 1 ile 59 ay sonra olmalı.", "Ay, <ilk ay> ile <son ay> arasında olmalı.", "Bu ay zaten var.", "Her aya en az ₺1 düşmeli; ay sayısını azaltın.", "Sözleşme tutarı 1 ile 999.999.999 arasında olmalı.", "Toplam ₺<toplam>; sözleşme tutarına ulaşmak için ₺<fark> eksik.", "Toplam ₺<toplam>; sözleşme tutarından ₺<fark> fazla.", "Gerekçe girin.", "En çok 60 satır girilebilir.".
  - Kazanıldı onayı: 0007'deki satırlar, ardından "Açılacak iş: <dağıtım> · <ilk ay> – <son ay>" ve "Teklif açık toplamdan ve karnedeki “Açık teklif hattı”ndan düşer. Yanlış kapatılan teklifi yalnız şirket sahibi, gerekçe yazarak geri alabilir.". Kaybedildi ve Vazgeçildi onayı 0007'deki gibi kalır.
  - Geri alma: "Kazanıldı’yı geri al", "TKF-YYYY-NNN yeniden “Gönderildi” olacak.", işi varsa "İŞ-NNN iptal edilecek; silinmez, numarası yeniden kullanılmaz.", "₺<tutar> açık toplama ve karnedeki “Açık teklif hattı”na geri döner.", "Kazanma oranı bu teklif hiç kazanılmamış gibi hesaplanır.", "Gerekçe", "Evet, geri al".
  - İptal: "İşi iptal et", "İŞ-NNN iptal edilecek.", "Silinmez, “İptal edilen” görünümünde kalır; numarası yeniden kullanılmaz.", "Planı toplamlardan ve aylık dağılımdan düşer. Bu işlem geri alınamaz.", "Evet, iptal et".
  - Durum mesajları: "İşler yükleniyor…", "İşler yüklenemedi", "İş yükleniyor…", "İş yüklenemedi"; "İş bulunamadı" / "Bu iş yok ya da görme yetkiniz yok." / "İşler ve Gelir’e dön"; "TKF-YYYY-NNN “Kazanıldı” olarak kapandı. İŞ-NNN açıldı.", "İŞ-NNN açıldı.", "İŞ-NNN planı değişti.", "İŞ-NNN iptal edildi.", "TKF-YYYY-NNN yeniden “Gönderildi” oldu." ve işi varsa "İŞ-NNN iptal edildi."; "Bu iş siz bakarken değişti; son işleminiz kaydedilmedi. Güncel hali aşağıda."; "Bu işte tahsilat var; işlem yapılamaz."; "Bu iş ilk denemede kaydedilmiş: İŞ-NNN. Son değişiklikleriniz kaydedilmedi.".
- Design reference: [Şirket Karnesi: Ekranlar](https://claude.ai/artifact/Neh65AnmBz1G9kkww58uf2), sabit sürüm `1798487716-c182`. Geçerli ekranlar: "İşler ve Gelir", "Gelir planı, teklifsiz iş ve geri alma" bölümleri ve "Sonuçlandırma onayı" ekranı. Menü bütün ekranlarda bu bölümlerdeki gibidir. Maketteki veriler örnektir; metinde spec esastır.
- Accessibility: 0007'deki kurallar yeni ekranlarda da geçerlidir. Ek olarak önizleme ve toplam farkı ekran okuyucuya duyurulur; satır silinince odak kaybolmaz; aylık grafik değerleri metin olarak da okunur.

## Constraints & out of scope
- Sensitive area: Tenant izolasyonu ve erişim kontrolü
- Sensitive area: Para ve hedef zinciri
- Supersedes: 0007'nin "Sonuç geri alınamaz" kuralı ve onay metni (yalnız Kazanıldı için), geçiş tablosunun Kazanıldı satırı (yalnız geri alma eklenir), 0007/AC-7 (Kazanıldı için araya plan adımı girer), 0007/AC-10 (geri alınan teklif "Sonuçlanan"dan çıkar). 0007'nin diğer kriterleri aynen sürer.
- Docs: `docs/domain.md`'de BR-1 (Kazanıldı'nın geri alınması), BR-4 (süresiz sözleşme yok, tam lira dağıtım), I-5 ve İş satırı (durum, iptal); `docs/security.md`'de iş yetkileri; `docs/architecture.md`'de `jobs` modülü.
- Backlog: B-33 burada kapanır. B-4'ün kararı verildi; bölme işlemi tahsilat spec'ine kalır, kayıt o zaman kapanır. B-6 (projeksiyon ufku) ertelenir.
- Out of scope: tahsilat işaretleme, "Gecikti" gösterimi ve karnedeki "Geciken tahsilat"; hedefler; giderler; karneye iş ya da plan rakamı; süresiz sözleşme; "Tamamlandı" durumu; sözleşme tutarını, başlığı ya da müşteriyi değiştirme; aylık dışında taksit aralığı; önceki planları ekranda gösterme; iptal edilen teklifsiz işi geri alma; arama, süzgeç, sayfalama (500 aktif işe kadar); telefon düzeni.
- Split: proposed kazanılan tekliften iş ve plan / teklifsiz iş ve geri alma; kept as one — AhmetKoca32, 2026-12-28, iki parça aynı formu, planı ve yetki kurallarını paylaşır.

## Acceptance criteria
- [ ] AC-1 — Teklif "Kazanıldı" ile sonuçlanınca iş açılır: numarası sıradaki `İŞ-NNN`, başlığı ve müşterisi teklifin, sözleşme tutarı son sürümün tutarıdır (R0 ₺360.000, R1 ₺340.000 → ₺340.000). İkisinden biri kaydedilemezse hiçbiri kaydedilmez.
- [ ] AC-2 — Plansız ya da geçersiz planlı "Kazanıldı" isteği reddedilir; teklif, iş ve olay günlüğü değişmez. Kaybedildi ve Vazgeçildi plan istemez ve iş açmaz.
- [ ] AC-3 — Onay adımı sonucu, tutarı, sürümü, dağıtımı ve ay aralığını gösterir; "Geri" hiçbir şey kaydetmez ve yazılanlar kalır.
- [ ] AC-4 — Önceden kazanılmış teklifte iş kendiliğinden açılmaz, ayrıntıda "Henüz açılmadı" ve "İş aç" görünür; "İş aç" son sürümün tutarıyla iş açar. Aktif işi olan teklifte düğme yoktur ve ikinci iş isteği reddedilir.
- [ ] AC-5 — Sahip teklifsiz iş açar; form içinden eklenen müşteri seçili gelir. Müşterisiz, başlıksız ya da ₺0 / ₺1.000.000.000 / kuruşlu tutarlı iş kaydedilmez; uyarı alanında görünür, girilenler kalır.
- [ ] AC-6 — Tek seferlik tek satır üretir. Eşit taksit: ₺100.000 / 3 → ₺33.334, ₺33.333, ₺33.333; ₺5 / 3 → ₺2, ₺2, ₺1. Aylık tekrarlı Kasım 2026 – Şubat 2027 dört satırdır. Önizleme ile kaydedilen satırlar aynıdır.
- [ ] AC-7 — Geçerli her tutar ve ay sayısında eşit taksit ve aylık tekrarlı satırlarının toplamı sözleşme tutarına eşittir, satırlar arası fark en çok ₺1'dir. Toplamı tutmayan plan veritabanına da yazılamaz.
- [ ] AC-8 — Teklifsiz aylık tekrarlı işte ₺15.000 × 12 ay → ₺180.000 sözleşme tutarı; çarpım ₺999.999.999'u aşarsa kaydedilmez.
- [ ] AC-9 — Elle dağıtım: toplam ₺1 eksik ya da fazlaysa, bir ay iki kez girilirse, satır ₺0 ise ya da 61 satır varsa kaydedilmez ve ilgili uyarı görünür; 1 ve 60 satır, aralı aylar kabul edilir. Şablondan "Elle"ye geçince satırlar hazır gelir.
- [ ] AC-10 — Sınırlar: taksit 2 ve 60 kabul, 1 ve 61 ret; ilk ay 12 ay önce ve 24 ay sonra kabul, 13 ve 25 ret; son ay ilk aydan 59 ay sonra kabul, 60 ret; ay sayısı liradan çoksa ret. 31 Aralık 23:30 UTC'de `Europe/Istanbul` kurumunda "bu ay" Ocak'tır.
- [ ] AC-11 — Sahip planı değiştirir: yeni plan görünür, sözleşme tutarı aynı kalır, önceki planın satırları veritabanında değişmeden durur. Form geçerli planla açılır; ilk ayı 12 aydan eski plan da ay değiştirilmeden kaydedilebilir.
- [ ] AC-12 — Sahip teklifsiz işi gerekçeyle iptal eder; iş "İptal edilen"e geçer, toplamdan ve aylık dağılımdan düşer, sonraki iş yeni numara alır. İptal edilmiş işte işlem düğmesi yoktur, istek reddedilir. Tekliften açılan işin tek başına iptali reddedilir.
- [ ] AC-13 — Sahip "Kazanıldı"yı geri alır: teklif "Gönderildi" olur, dört açık gösterime döner, "Sonuçlanan"dan çıkar, işi iptal olur; hepsi birlikte olur ya da hiçbiri olmaz. 6 kazanılan, 2 kaybedilen varken biri geri alınınca oran %75'ten %71'e iner; önceki çeyrekte kazanılan da aynı şekilde çıkar.
- [ ] AC-14 — Geri alınan teklif yeniden gönderilmeden kazanılabilir, revize edilebilir, kaybedilebilir; yeniden kazanılınca yeni numarayla iş açılır, eski iş iptal kalır. İşi olmayan kazanılmış teklif de geri alınır. Kaybedildi ve Vazgeçildi için geri alma reddedilir.
- [ ] AC-15 — Boş, yalnız boşluk ya da 501 karakterlik gerekçeyle geri alma ve iptal kaydedilmez; 1 ve 500 karakter kabul edilir. Geri alınan teklifin ayrıntısında tarih, kişi ve gerekçe görünür.
- [ ] AC-16 — Tahsil edilmiş satırı olan işte (test verisiyle) plan değiştirme, iptal ve geri alma reddedilir, "Bu işte tahsilat var; işlem yapılamaz." görünür ve hiçbir şey değişmez.
- [ ] AC-17 — Saklanan plan, aynı ayda biri bekleyen biri tahsil edilmiş iki satırı (test verisiyle) kabul eder; iş toplamı ve ayın toplamı değişmez.
- [ ] AC-18 — Yetki tablosunun her hücresi doğrudan istekle sınanır: izinli işlem olur, izinsiz işlem reddedilir ve veriyi değiştirmez. Ekranda izinsiz işlemin düğmesi yoktur; görüntüleyicinin menüsünde "İşler ve Gelir" yoktur.
- [ ] AC-19 — Satış yalnız sorumlusu olduğu tekliflerin işlerini, toplamını ve aylık dağılımını görür; başkasının ve teklifsiz işi açma isteği "İş bulunamadı" ile aynı yanıtı alır.
- [ ] AC-20 — Başka şirketin işine ve teklifine yapılan her istek var olmayan kayıtla aynı yanıtı alır ve hiçbir şeyi değiştirmez; A'nın işleri B'nin listesini, toplamlarını ve iş numarasını etkilemez. Başka şirketin müşterisiyle iş açılamaz.
- [ ] AC-21 — Aynı teklife ya da işe aynı anda gelen iki farklı işlemden yalnız biri kaydedilir; ekranı eski kalan kullanıcı "… siz bakarken değişti" uyarısını ve güncel hali görür. Aynı anda açılan iki iş farklı numara alır.
- [ ] AC-22 — Yanıtı kaybolan iş açma, plan değiştirme, iptal ve geri alma aynen yeniden denenince tek kayıt ve tek olay kalır, kullanıcı başarı mesajını görür. İşlem sürerken düğme yeniden gönderilemez; başarısız olursa hata ve destek kodu görünür, girilenler kalır.
- [ ] AC-23 — İş açma, plan değiştirme, iptal ve geri alma olay günlüğünde kişi, zaman, iş ve varsa teklifle yer alır. Görünmeyen işe istek de yazılır; dakikalık sınırı aşan istek reddedilir ve yazılmaz. Tutar, başlık ve gerekçe uygulama günlüğünde bulunmaz.
- [ ] AC-24 — "Aktif" listesi yeniden eskiye sıralıdır; toplam, adet ve altı aylık dağılım listedeki işlerin planıyla aynıdır, plansız ay ₺0'dır, yıl geçişi doğrudur. "İptal edilen" yalnız iptal edilenleri gösterir. Karnede yalnız "Açık teklif hattı" değişir.
- [ ] AC-25 — İş ayrıntısı bütün alanlarını gösterir; yenilenince aynı iş açılır, geri tuşu gelinen yere döner; tekliften işe ve işten teklife gidilir. Finansın ve satışın ayrıntısında düğme yoktur.
- [ ] AC-26 — Liste ve ayrıntı yüklenirken yükleniyor metni; sunucu ya da ağ hatasında ve 10 saniyede yanıt gelmeyince hata, destek kodu ve "Tekrar dene" görünür. İki görünümün boş metinleri role göre doğrudur.
- [ ] AC-27 — Yeni ekranlardaki tüm öğelere Tab ile erişilir ve etiketlidir; ekran, form ve adım değişince odak yeni içeriğe, geçersiz kayıtta ilk hatalı alana, satır silinince komşu satıra gider; önizleme toplamı ve fark duyurulur; metin kontrastı en az 4.5:1'dir.

## Definition of Done
- [ ] Every acceptance criterion mapped to proof (test or reproducible observation)
- [ ] `scripts/check` green
- [ ] Independent review done; real findings fixed, noise rejected with written rationale, deferred ones in `specs/backlog.md`
- [ ] Docs / ADRs updated if behavior or architecture changed
- [ ] Spec moved to `specs/done/` (it becomes immutable there)

## Scorecard (fill at ship — honest numbers make the process improvable)
| Metric | Value |
|---|---|
| Spec revisions | 1 (ilk taslak onaylandı; plan 1 denetim turu gördü) |
| Fix rounds | 3 (4 inceleme, 2 VERIFY turu) |
| Review findings: real / noise / deferred | 3 / 1 / 6 (VERIFY: 6 / 1 / 2) |
| Regressions introduced | 1 (telefonda aylık grafiğin büyük tutarları üst üste biniyor; M-2 düzeltmesinden, L-4, B-39) |
| Bugs escaped to production | 0 (ship anında; yayında değil) |
