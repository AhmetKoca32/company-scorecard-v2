# Spec 0007 — Teklif yaşam döngüsü

- Status: In progress
- Mode: lite
- Plan: `specs/plans/0007-plan.md`
- Self-critique: done
- Revision: 1 (2026-12-27, ilk taslak; dokuz özeleştiri önerisi onayla birlikte kabul edildi)
- Sıra: teklif zincirinin ikinci halkası. Önkoşul: 0005 yayında. Sonraki: 0008, kazanılan teklifin işe ve gelir planına dönüşmesi.

## Intent
Şirket sahibi ve satış sorumlusu, açtıkları teklifin sonrasını da aynı yerde izlemek ister: müşteriye gitti mi, kaç kez değişti, nasıl sonuçlandı.
Teklifin ayrıntısını açar, "Gönderildi" olarak işaretler, müşteri dönünce yeni sürüm ekler ve sonunda kazanıldı, kaybedildi ya da vazgeçildi olarak
kapatır. Başarı: karnedeki "Açık teklif hattı" yalnız gerçekten açık olan teklifleri gösterir ve şirket sahibi kazanma oranını elle hesaplamadan
görür. Eski sürümler ve sonuçlar değişmez. Bilinçli olarak yapılmayanlar: kazanılan teklifin işe dönüşmesi, müşterinin internetten onayı, e-posta
gönderimi, sonucun geri alınması.

## Requirements
- **Durumlar ve geçişler.** Tabloda olmayan her işlem reddedilir ve hiçbir şeyi değiştirmez.

  | Şu anki durum | Gönderildi olarak işaretle | Revizyon ekle | Kazanıldı | Kaybedildi | Vazgeçildi |
  |---|---|---|---|---|---|
  | Taslak | Gönderildi | Taslak kalır | — | — | Vazgeçildi |
  | Gönderildi | — | Revizyonda | Kazanıldı | Kaybedildi | Vazgeçildi |
  | Revizyonda | Gönderildi | Revizyonda kalır | — | Kaybedildi | Vazgeçildi |
  | Kazanıldı, Kaybedildi, Vazgeçildi | — | — | — | — | — |

- **Yetki.**

  | Rol | Listeler, ayrıntı, kazanma oranı | İşaretleme, revizyon, sonuçlandırma |
  |---|---|---|
  | Sahip | bütün teklifler | bütün teklifler |
  | Satış | yalnız sorumlusu olduğu teklifler | yalnız sorumlusu olduğu teklifler |
  | Finans | bütün teklifler | yapamaz |
  | Görüntüleyici | göremez | yapamaz |

- Kullanıcının göremediği bir teklif (başka şirketin, satışta başkasının) var olmayan teklifle aynı yanıtı alır. Böyle bir istek olay günlüğüne yazılır; bir kullanıcının dakikadaki istekleri sınırlıdır, sınırı aşan istek reddedilir ve günlüğe yazılmaz.
- **"Gönderildi olarak işaretle"** yalnız durumu değiştirir; müşteriye bir şey göndermez. Süresi dolmuş teklif de işaretlenebilir.
- **Revizyon.** Yeni tutar, son geçerlilik tarihi ve not ile teklifin bir sonraki sürümünü (R1, R2…) oluşturur. Tutar ve tarih kuralları 0005'tekiyle aynıdır. Not zorunludur (1–500 karakter). Formda tutar son sürümden, tarih bugünden 30 gün sonrası olarak hazır gelir. Tutar ve tarih aynı kalabilir; değişen yalnız kapsamsa not bunu anlatır.
- Son sürüm geçerlidir: listelerdeki, toplamlardaki, karnedeki ve sonuçtaki tutar onun tutarıdır. Eski sürüm değiştirilmez ve silinmez.
- **Sonuçlandırma.** Süresi dolmuş teklif de sonuçlandırılabilir. Kaybedildi için neden zorunludur: Fiyat, Rakip, Zamanlama ya da Diğer. Sonuç notu isteğe bağlıdır (en çok 500 karakter); neden "Diğer" ise zorunludur. Kaydetmeden önce sonuç, tutar, sürüm ve varsa neden bir onay adımında gösterilir. Sonuç geri alınamaz.
- Sonuçlanan teklif açık listeden, açık toplamdan, "Kalan süreye göre tutar" grafiğinden ve karnedeki "Açık teklif hattı"ndan düşer. "Gönderildi" ve "Revizyonda" açık teklif sayılır.
- **Ayrıntı.** Teklifin başlığı, kimliği, müşterisi, geçerli sürümü ve tutarı, durumu, kalan süresi (yalnız açıkken), sorumlusu, açılış tarihi, son durum değişikliğinin tarihi ve bütün sürümleri (yeniden eskiye: tutar, geçerlilik, not, ekleyen, tarih) görünür. R0'ın notu yoktur; yerinde "İlk sürüm" yazar. Sonuçlanmışsa sonuç, tarihi, nedeni, notu ve sonuçlandıran da görünür. Yalnız o durumda ve rolde yapılabilen işlemlerin düğmesi vardır.
- Ayrıntının kendi adresi vardır: sayfa yenilenince aynı teklif açılır, tarayıcının geri tuşu gelinen listeye döner.
- **Teklif Hattı** iki görünümdür: "Açık" (0005'teki liste) ve "Sonuçlanan". "Sonuçlanan", seçilen çeyrekte sonuçlanan teklifleri sonuç tarihine göre yeniden eskiye gösterir. İlk açılışta bu çeyrek seçilidir; kullanıcının gördüğü ilk sonuçlanan teklifin çeyreğine kadar geri gidilir.
- **Kazanma oranı** = kazanılan ÷ (kazanılan + kaybedilen); vazgeçilen teklif orana girmez. Seçilen çeyrekte sonuçlananlardan hem adetle hem tutarla hesaplanır, en yakın tam yüzdeye yuvarlanır (yarım yukarı). Kazanılan ve kaybedilen yoksa "—" yazar. Herkes kendi gördüğü tekliflerin oranını görür.
- "Bugün", çeyrek ve bütün tarihler kurumun saat dilimindedir. Bir teklif sonuçlandığı günün çeyreğine yazılır.
- **Eşzamanlı değişiklik.** Kullanıcı bakarken teklif değiştiyse işlemi kaydedilmez; ayrıntı güncel haliyle ve bir uyarıyla açılır, formda yazılanlar kalmaz. Yanıtı alınamayan işlem aynen yeniden denenince ikinci bir sürüm, geçiş ya da günlük kaydı oluşmaz ve uyarı görünmez.
- Her işaretleme, revizyon ve sonuçlandırma olay günlüğüne yazılır: kim, ne zaman, hangi teklif, eski ve yeni durum, sürüm. Tutar ve notlar uygulama günlüğüne yazılmaz.
- Gece açık kalan sekmede yeni teklif ve revizyon formu bugünün tarihleriyle açılır.

## User experience
- Flow: Teklif Hattı → teklifin adı → ayrıntı → "Gönderildi olarak işaretle" → müşteri dönünce "Revizyon ekle" → tutar, tarih, not → "Revizyonu kaydet" → yeniden "Gönderildi olarak işaretle" → "Sonuçlandır" → sonuç, neden, not → "Devam et" → onay → "Evet, sonuçlandır" → ayrıntı sonuçla görünür → "Sonuçlanan" görünümünde oran günceldir. "Vazgeç" ve "Geri" kaydetmez; onaydaki "Geri" yazılanlarla forma döner.
- States: ayrıntı (Taslak, Gönderildi, Revizyonda, sonuçlanmış) · ayrıntı yalnız okuma (finans) · ayrıntı yükleniyor / yüklenemedi / bulunamadı · revizyon formu · sonuçlandırma formu · onay adımı · geçersiz giriş · işlem sürüyor · işlem kaydedilemedi · işlem başarılı · teklif bu arada değişti · sonuçlanan liste dolu / boş / yükleniyor / yüklenemedi · açık liste boş ama sonuçlanan var · yetki yok (görüntüleyici: 0005'teki gibi) · oturum sona erdi (0004'teki gibi).
- Metinler (birebir; burada olmayanlar 0004 ve 0005'teki gibidir):
  - Durumlar: "Taslak", "Gönderildi", "Revizyonda", "Kazanıldı", "Kaybedildi", "Vazgeçildi".
  - Görünümler: "Açık", "Sonuçlanan". Açık liste boş ama sonuçlanan varsa "Açık teklif yok" / "Kapanan teklifler “Sonuçlanan” görünümündedir."
  - Sonuçlanan: "Dönem", "<YYYY> Q<n>", içinde bulunulan çeyrekte "<YYYY> Q<n> (bu çeyrek)"; "Kazanma oranı" (satışta "Kazanma oranım"), "%<n>", "tutar bazında %<n>"; "Kazanıldı", "Kaybedildi", "Vazgeçildi" altında "₺<tam tutar>" ve "<n> teklif"; "Oran kazanılan ve kaybedilen tekliflerden hesaplanır · tüm tutarlar KDV hariç"; sütunlar "Teklif", "Müşteri", "Tutar", "Sonuç", "Sonuç tarihi"; boş "Bu dönemde sonuçlanan teklif yok" / "Başka bir dönem seçebilirsiniz.", oran yerinde "Kazanma oranı: —" (satışta "Kazanma oranım: —"). Yalnız vazgeçilen varsa oran "—", altı "tutar bazında —".
  - Ayrıntı: "‹ Teklif Hattı"; "TKF-YYYY-NNN · <müşteri>"; "R<n> · KDV hariç · <kalan süre>"; "Revizyon geçmişi", sütunlar "Sürüm", "Tutar", "Geçerlilik", "Not", "Ekleyen", son sürümde "Geçerli", R0'da "İlk sürüm"; "Bilgiler", "Sorumlu", "Açılış", "Durum" / "<durum> · <tarih>", "Sonuç" / "<sonuç> · <tarih>", "Kayıp nedeni", "Sonuç notu", "Sonuçlandıran".
  - Düğmeler: "Gönderildi olarak işaretle", "Revizyon ekle", "Sonuçlandır".
  - Revizyon formu: "Yeni revizyon: R<n>", "Revizyon notu", "Kaydedince teklif “Revizyonda” olur. R<n-1> silinmez, geçmişte kalır." (taslakta yalnız "R<n-1> silinmez, geçmişte kalır."), "Revizyonu kaydet", "Vazgeç"; uyarı "Not girin.".
  - Sonuçlandırma: "Teklifi sonuçlandır", "Sonuç", "Kayıp nedeni", "Neden seçin", "Fiyat", "Rakip", "Zamanlama", "Diğer", "Sonuç notu", "Devam et", "Geri"; seçilemeyen sonuç için revizyondayken "R<n> henüz gönderilmedi. Kazanıldı seçmek için önce “Gönderildi olarak işaretle”yi kullanın.", taslakta "Teklif henüz gönderilmedi. Kazanıldı ya da Kaybedildi seçmek için önce “Gönderildi olarak işaretle”yi kullanın."; uyarılar "Sonuç seçin.", "Neden seçin.", "“Diğer” seçilince not girin.".
  - Onay: "Onaylayın", "TKF-YYYY-NNN “<sonuç>” olarak kapanacak.", "Tutar: ₺<tam tutar> (R<n>, KDV hariç)", kaybedildiyse "Kayıp nedeni: <neden>", "Bu işlem geri alınamaz. Teklif açık toplamdan ve karnedeki “Açık teklif hattı”ndan düşer.", "Evet, sonuçlandır", "Geri".
  - Durum mesajları: "Teklif yükleniyor…"; "Teklif yüklenemedi"; "Teklif bulunamadı" / "Bu teklif yok ya da görme yetkiniz yok." / "Teklif Hattı’na dön"; "İşlem kaydedilemedi" (0004'ün açıklaması ve destek koduyla); "TKF-YYYY-NNN gönderildi olarak işaretlendi."; "R<n> eklendi."; "TKF-YYYY-NNN “<sonuç>” olarak kapandı."; "Bu teklif siz bakarken değişti; son işleminiz kaydedilmedi. Güncel hali aşağıda.".
- Design reference: [Şirket Karnesi: Ekranlar](https://claude.ai/artifact/Neh65AnmBz1G9kkww58uf2), sabit sürüm `1798356940-957d`. Geçerli ekranlar: "Teklif Hattı", "Sonuçlanan teklifler ve kazanma oranı", "Teklif ayrıntısı", "Revizyon ve sonuçlandırma" bölümleri. Bilgi mimarisinin kaynağı: `docs/domain-brief-v2.pdf`, Ekran 2. Maketteki veriler örnektir; metinde spec esastır.
- Accessibility: tüm öğelere Tab ile erişilir ve etiketlidir; ekran, form ya da onay adımı değişince odak yeni içeriğe gider; geçersiz kayıtta odak ilk hatalı alana gider ve hata alanıyla ilişkilidir; yükleniyor, hata, başarı ve "bu arada değişti" ekran okuyucuya duyurulur; durum yalnız renkle değil adıyla da yazılır; metin kontrastı en az 4.5:1.

## Constraints & out of scope
- Sensitive area: Tenant izolasyonu ve erişim kontrolü
- Sensitive area: Para ve hedef zinciri
- Supersedes: 0005/AC-3 (yalnız durumun hep "Taslak", sürümün hep R0 kalması), 0005/AC-6 (tek liste; listede artık yalnız açık teklifler, durumları ve son sürümleri vardır) ve 0005'in "teklif ayrıntı sayfası, gönderme, revizyon, sonuçlandırma, kazanma oranı yok" sınırı. 0005'in diğer kriterleri aynen sürer.
- Docs: `docs/domain.md`'de "Kazanma oranı" tanımı (vazgeçilen hariç) ve BR-1 (taslakta revizyon, her açık durumdan vazgeçme) bu spec'le güncellenir.
- Backlog: B-31 burada kapanır. B-29: sonuçlanan liste çeyrekle sınırlıdır; açık liste ve müşteri listesi sayfalanmaz, 500 açık teklif eşiği sürer. B-25: yeni ayrıntı yolu burada sınırlanır.
- Out of scope: kazanılan teklifin işe ve gelir planına dönüşmesi (0008; o zamana kadar kazanılan tutar karnede görünmez); sonucun geri alınması; müşterinin internetten onayı; e-posta gönderimi; PDF; silme; başlık, müşteri ya da sorumlu değiştirme; brief'teki Durum ve Sorumlu süzgeçleri, arama, sayfalama; kayıp nedeni raporu; kazanma oranının karnede görünmesi; telefon düzeni (0005'teki gibi).
- Split: proposed ayrıntı, gönderme ve revizyon / sonuçlandırma ve kazanma oranı; kept as one — Ahmet KOCA, 2026-12-27, ikisi aynı ekranı ve aynı durum kurallarını paylaşır.

## Acceptance criteria
- [ ] AC-1 — Geçiş tablosundaki her izinli işlem, tablodaki yeni durumu verir ve kendi başarı mesajı ("… gönderildi olarak işaretlendi.", "R<n> eklendi.", "… olarak kapandı.") görünür.
- [ ] AC-2 — Tabloda "—" olan her işlem doğrudan istekle denendiğinde de reddedilir; durum, sürümler ve olay günlüğü değişmez. Ekranda düğmesi yoktur ya da seçilemez ve nedeni yazar.
- [ ] AC-3 — Revizyon yeni sürümü ekler; önceki sürümlerin tutarı, tarihi ve notu aynı kalır, veritabanında değiştirilemez ve silinemez.
- [ ] AC-4 — Liste, ayrıntı, açık toplam, "Kalan süreye göre tutar" grafiği, karne ve sonuç tutarı son sürümün tutarını ve tarihini kullanır; "Revizyonda" iken kaybedilen teklif de son sürümün tutarıyla sayılır.
- [ ] AC-5 — Geçersiz revizyon (tutar 0 / 1.000.000.000 / kuruşlu, geçmiş ya da iki yıldan uzak tarih, boş ya da 501 karakterlik not) kaydedilmez; uyarı ilgili alanda görünür, girilenler kalır. 1 ve 500 karakterlik not, aynı tutar ve aynı tarih kabul edilir.
- [ ] AC-6 — Kaybedildi, nedensiz ya da listede olmayan bir nedenle kaydedilmez; "Diğer" notsuz kaydedilmez; diğer nedenler ve sonuçlar notsuz kaydedilir; 501 karakterlik not reddedilir.
- [ ] AC-7 — Onay adımı sonucu, tutarı, sürümü ve varsa nedeni gösterir; "Geri" hiçbir şey kaydetmez ve yazılanlar formda kalır; kayıt yalnız "Evet, sonuçlandır" ile olur.
- [ ] AC-8 — Kazanılan, kaybedilen ve vazgeçilen teklif açık listeden, toplamdan, grafikten ve karnedeki "Açık teklif hattı"ndan düşer; "Gönderildi" ve "Revizyonda" teklifler dördünde de kalır. Son açık teklif de sonuçlanınca karne "—" ve "Açık teklif yok" gösterir.
- [ ] AC-9 — Kazanma oranı: 6 kazanılan, 2 kaybedilen, 1 vazgeçilen → %75; tutarlar 1.700.000 / 800.000 → tutar bazında %68; 1 / 7 → %13 (12,5 yukarı); yalnız kazanılan → %100; yalnız kaybedilen → %0; yalnız vazgeçilen ya da hiç → "—".
- [ ] AC-10 — "Sonuçlanan", seçilen çeyreğin tekliflerini sonuç tarihine göre yeniden eskiye gösterir; adet, tutar ve oran listeyle aynıdır. 31 Aralık 23:30 UTC'de `Europe/Istanbul` kurumunda sonuçlanan teklif yeni yılın Q1'indedir. Dönem seçici bu çeyrekle açılır ve kullanıcının gördüğü ilk sonuçlanan teklifin çeyreğine kadar gider.
- [ ] AC-11 — Sahip ve finans bütün teklifleri ve şirketin oranını, satış yalnız sorumlusu olduklarını ve onların oranını görür.
- [ ] AC-12 — Finansın ayrıntısında işlem düğmesi yoktur; finansın işaretleme, revizyon ve sonuçlandırma isteği reddedilir ve teklifi değiştirmez.
- [ ] AC-13 — Satışın, sorumlusu olmadığı bir teklifi açma ve ona işlem yapma isteği var olmayan teklifle aynı yanıtı alır ("Teklif bulunamadı") ve teklifi değiştirmez.
- [ ] AC-14 — Başka şirketin teklifini açma ve ona işlem yapma isteği var olmayan teklifle aynı yanıtı alır ve teklifi değiştirmez.
- [ ] AC-15 — Görüntüleyiciye ayrıntı, sonuçlanan liste ve kazanma oranı verilmez; işlem isteği reddedilir.
- [ ] AC-16 — A şirketinin işlemleri B'nin açık toplamını, sonuçlanan listesini ve kazanma oranını değiştirmez; A'nın listesi ve oranı B'nin tekliflerini içermez.
- [ ] AC-17 — Aynı teklife aynı anda gelen iki farklı işlemden yalnız biri kaydedilir. Kullanıcının ekranındaki sürüm ya da durum eskiyse işaretleme, revizyon ve üç sonuçtan hiçbiri kaydedilmez; "Bu teklif siz bakarken değişti…" uyarısı ve güncel hal görünür.
- [ ] AC-18 — Yanıtı kaybolan işaretleme, revizyon ya da sonuçlandırma aynen yeniden denenince tek geçiş, tek sürüm ve tek günlük kaydı kalır, kullanıcı başarı mesajını görür. İşlem sürerken düğme yeniden gönderilemez; başarısız olursa hata ve destek kodu görünür, girilenler kalır.
- [ ] AC-19 — Her işaretleme, revizyon ve sonuçlandırma olay günlüğünde kişi, zaman, teklif, eski ve yeni durum ve sürümle yer alır.
- [ ] AC-20 — Tutar, revizyon notu ve sonuç notu uygulama günlüğünde bulunmaz.
- [ ] AC-21 — Görünmeyen teklife yapılan istek olay günlüğüne yazılır; dakikalık istek sınırını aşan istek reddedilir ve günlüğe kayıt eklemez.
- [ ] AC-22 — Ayrıntı; geçerli sürümü, durumu, bilgileri ve bütün sürümleri yeniden eskiye gösterir; R0'da "İlk sürüm" yazar; 0005 döneminde açılan teklif de eksiksiz açılır. Sonuçlanmışsa sonuç bilgileri görünür, kalan süre görünmez. Sayfa yenilenince aynı teklif açılır; geri tuşu gelinen listeye döner.
- [ ] AC-23 — Ayrıntı ve sonuçlanan liste yüklenirken yükleniyor metni, sunucu ya da ağ hatasında ve 10 saniyede yanıt gelmemesinde hata, destek kodu ve "Tekrar dene" gösterir. Dönemde sonuçlanan yoksa ve açık liste boşken sonuçlanan varsa kendi boş metinleri görünür.
- [ ] AC-24 — Dün yüklenmiş sayfada açılan yeni teklif ve revizyon formu, bugünün tarihleriyle gelir.
- [ ] AC-25 — Yeni ekranlardaki tüm öğelere Tab ile erişilir ve etiketlidir; ekran, form ve onay adımı değişince odak yeni içeriğe, geçersiz kayıtta ilk hatalı alana gider; durum adıyla yazılır; metin kontrastı en az 4.5:1'dir.

## Definition of Done
- [ ] Every acceptance criterion mapped to proof (test or reproducible observation)
- [ ] `scripts/check` green
- [ ] Independent review done; real findings fixed, noise rejected with written rationale, deferred ones in `specs/backlog.md`
- [ ] Docs / ADRs updated if behavior or architecture changed
- [ ] Spec moved to `specs/done/` (it becomes immutable there)

## Scorecard (fill at ship — honest numbers make the process improvable)
| Metric | Value |
|---|---|
| Spec revisions | 1 (ilk taslak onaylandı; plan 1 denetim turu gördü, main alınınca yeniden onaylandı) |
| Fix rounds | 1 (2 review, 1 VERIFY turu) |
| Review findings: real / noise / deferred | 4 / 0 / 0 (VERIFY: 0 / 0 / 0) |
| Regressions introduced | 0 bilinen |
| Bugs escaped to production | 0 (ship anında; yayında değil) |
