# Domain

> Business, insanlar ve ajanlar arasındaki ortak dil. Bir terim burada yoksa yapay zekâ kendi anlamını uydurur.
> Kaynak: `docs/domain-brief-v2.pdf` (Alan Tanım Dokümanı v2.0, Aralık 2026). Bu dosya ile PDF
> çelişirse dur ve recovery ramp'ini kullan; sessizce birini seçme (AGENTS.md kural 8).

## Ürün
Şirket Karnesi, 5–100 kişilik KOBİ'ler için teklif → iş → gelir planı → tahsilat → hedef zincirini tek karnede
gösteren çok kiracılı (multi-tenant) bir SaaS'tır. **Kurucu ilke:** hedef gerçekleşmesi elle girilmez, zincirden
akar; kullanıcıya çift veri girişi yaptıran her tasarım kararı reddedilir. CRM değildir (iletişim geçmişi,
aktivite takibi, pazarlama yok) ve muhasebe programı değildir (fatura, KDV, resmi defter yok).

**Personalar / roller:** Şirket Sahibi/GM (`sahip`), Satış Sorumlusu (`satış`), Finans/Operasyon (`finans`),
Görüntüleyici (`görüntüleyici`).

**v1 başarı ölçütü:** bir pilot şirket 4 hafta canlı kullanır; tekliflerinin ≥%80'i sistemde, aylık kapanış ≤30 dk,
GM karneyi haftada ≥2 kez açar. **v1 dışı:** muhasebe entegrasyonu, çoklu para birimi, teklif PDF üretimi,
aktivite/görev takibi, dış API.

## Ubiquitous language

| Term (kod, EN) | Türkçe | Meaning | Notes / not to be confused with |
|---|---|---|---|
| Company Scorecard | Şirket Karnesi | Ürünün adı | — |
| Organization / Tenant | Kurum / Kiracı | İzolasyon birimi; tüm veriler bir kuruma aittir | "Customer" değildir |
| Customer | Müşteri | Hafif kart: unvan, iletişim, etiketler. Bir kurumda aynı unvan bir kez bulunur | CRM kaydı değildir. Unvan karşılaştırması büyük/küçük harfi, fazla boşluğu ve ı/i farkını gözetmez (IŞIK = ışık, İZMİR = Izmir) |
| Quote | Teklif | `TKF-YYYY-NNN` kimlikli, sürümlü teklif | Revizyon ayrı teklif değildir |
| Revision | Revizyon | Teklifin sürüm zincirindeki bir halka (R0, R1, …); salt-ekleme | Eski sürüm silinmez |
| Job (contract) | İş (sözleşme) | Kazanılan teklifin dönüşümü; `İŞ-NNN`, yılla baştan başlamaz. Durumu AKTİF ya da İPTAL | Teklifsiz de açılabilir. İptal edilen iş silinmez, numarası yeniden kullanılmaz |
| Revenue Line | Gelir Planı Satırı | İşin aylara dağıtılmış bir parçası: bir ay, bir tutar, bir durum (BEKLİYOR / TAHSİL EDİLDİ) | "Invoice" değildir |
| Allocation template | Dağıtım şablonu | Tek seferlik / N eşit taksit / aylık tekrarlı / elle | Plan değişince eski plan kalır, son plan geçerlidir |
| Collection | Tahsilat | Bir gelir planı satırının TAHSİL EDİLDİ olması | Gerçekleşmenin tek kaynağı |
| Overdue collection | Geciken tahsilat | BEKLİYOR + dönemi geçmiş satır | Ayrı durum değil, hesaplanır |
| Expense | Gider | Tarih, kategori, tutar, tekrar kuralı | — |
| Target | Hedef | Dönem (ay) × metrik; v1 metriği: tahsil edilen gelir | — |
| Actual | Gerçekleşme | Hedefe karşı tahsil edilen gelir | Elle girilmez |
| Scorecard (Karne) | Karne | Hesaplanan görünüm: hedef vs gerçekleşme, açık hat, gelir−gider, geciken tahsilat, projeksiyon | Varlık/tablo değildir |
| Pipeline | Teklif Hattı | Açık tekliflerin görünümü | — |
| Win rate | Kazanma oranı | Kazanılan ÷ (kazanılan + kaybedilen); vazgeçilen girmez. Sonuç çeyreğine göre, hem adetle hem tutarla | — |
| Public quote link | Public teklif bağlantısı | Token'lı, kimliksiz teklif görüntüleme/onay yüzeyi | İç API değildir |
| Rate limiting | Hız sınırı | Kötüye kullanıma karşı istek sınırı | — |
| Cache invalidation | Önbellek geçersiz kılma | Yazan komut sonrası ilgili karne anahtarlarını düşürme | — |
| EventLog | Olay günlüğü | Durum geçişi, revizyon, hedef değişikliği için salt-ekleme kayıt | Uygulama günlüğü (slog) değildir |

## Business rules
- **BR-1** Teklif kimliği `TKF-YYYY-NNN` (kurum başına sayaç). Durumlar: TASLAK → GÖNDERİLDİ → (REVİZYONDA ⇄ GÖNDERİLDİ)
  → KAZANILDI | KAYBEDİLDİ | VAZGEÇİLDİ. Tabloda olmayan geçiş reddedilir. Sonuçlardan yalnız KAZANILDI geri alınır (spec 0010): şirket sahibi gerekçe yazar, teklif
  GÖNDERİLDİ olur, varsa aktif işi iptal edilir; oran ve toplamlar teklif hiç kazanılmamış gibi hesaplanır.

  | Durum | Gönderildi işaretle | Revizyon ekle | Kazanıldı | Kaybedildi | Vazgeçildi |
  |---|---|---|---|---|---|
  | TASLAK | GÖNDERİLDİ | TASLAK kalır | — | — | VAZGEÇİLDİ |
  | GÖNDERİLDİ | — | REVİZYONDA | KAZANILDI | KAYBEDİLDİ | VAZGEÇİLDİ |
  | REVİZYONDA | GÖNDERİLDİ | REVİZYONDA kalır | — | KAYBEDİLDİ | VAZGEÇİLDİ |

- **BR-2** Revizyon ayrı kayıt değil, aynı teklifin sürüm zinciridir (R0, R1, …). Salt-ekleme: eski sürüm silinmez ya da
  değiştirilmez; son sürüm geçerlidir.
- **BR-3** KAYBEDİLDİ zorunlu bir kayıp nedeni koduyla kapanır (fiyat / rakip / zamanlama / diğer); kazanma oranı raporunu besler.
- **BR-4** Teklif KAZANILDI olunca iş açılır. Sözleşme tutarı son sürümün tutarıdır; gelir planı satırları dağıtım
  şablonuna göre oluşur. Şablonlar: tek seferlik / N eşit taksit / aylık tekrarlı (bitiş ayı) / elle. Teklif, işi ve planı tek onayla
  birlikte kaydedilir; bir teklifin en çok bir aktif işi olur.
  - Taksit 2–60, aylık tekrar 2–60 ay, elle 1–60 satır. Tutarlar tam liradır; bölünemeyen liralar ilk aylara birer birer eklenir.
  - Ay, içinde bulunulan aydan 12 ay öncesi ile 24 ay sonrası arasında başlar (eski planın ilk ayı daha eskiyse o aydan) ve plan ilk aydan en çok 59 ay sonra biter.
  - Aktif işin planı değiştirilebilir, sözleşme tutarı değişmez. Tahsilatı olan işin planı değişmez, işi iptal edilmez ve kazancı geri alınmaz.
  - Tekliften açılan iş yalnız kazanç geri alınarak iptal olur; teklifsiz işi şirket sahibi gerekçeyle iptal eder.
  - Kısmi tahsilatta satır ikiye bölünecek (B-4 kararı): bir satırın hep tek durumu olur. Bölme tahsilat spec'indedir.
- **BR-5** İş doğrudan (teklifsiz) açılabilir; `quote_id` boş olabilir. Zincir zorunlu değildir.
- **BR-6** GECİKTİ ayrı durum değildir: BEKLİYOR + dönemi geçmiş = GECİKTİ (hesaplanır). Karne tabloları sorgu/görünümdür;
  ayrı tablo tutulmaz.
- **BR-7** Gerçekleşme = tahsilat (nakit esaslı): yalnızca TAHSİL EDİLDİ satırlardan gelir; elle girilmez.
- **BR-8** Hedef: dönem (ay) × metrik. Çeyrek ve yıl hedefi ay hedeflerinin toplamıdır; ayrıca elle çeyrek hedefi
  girilebilir, fark uyarıyla gösterilir. Hedef değişikliği tarihçeli tutulur (kim, ne zaman, eski değer).
- **BR-9** Ay kapanışı bir görünümdür; kilitleme yoktur. Geçmiş ay düzeltilebilir ve EventLog kaydeder.
- **BR-10** Tutarlar KDV hariç yönetim rakamlarıdır, tek para birimi (kurum ayarı). Giriş/gösterim kuruşsuz varsayılır;
  saklama minör birimdedir (`docs/conventions.md`, Data rules).
- **BR-11** Durum geçişleri, revizyonlar ve hedef değişiklikleri EventLog'a salt-ekleme olarak yazılır.

## Key domain invariants
- **I-1 Tenant izolasyonu:** hiçbir sorgu ya da komut başka bir kurumun verisini okuyamaz, yazamaz ya da varlığını sızdıramaz
  (başka kiracının kaydı = 404).
- **I-2** Teklif sürümleri, EventLog ve hedef tarihçesi asla güncellenmez ya da silinmez.
- **I-3** Gerçekleşme hiçbir yerde elle girilmez ve yalnızca TAHSİL EDİLDİ satırlardan türetilir.
- **I-4** Para `float` ile temsil edilmez; tutarlar tamsayı minör birimdir.
- **I-5** Her gelir planının satır toplamı sözleşme tutarına eşittir, elle dağıtımda da (artan lira deterministik dağıtılır; veritabanı işlem biterken denetler).
- **I-6** Public onay işlemi tutar/revizyon özetini gösterir ve onaydan sonra onay kaydı değiştirilemez; onay IP + zaman damgasıyla EventLog'a yazılır.
- **I-7** Karne rakamları kaynak tablolardan hesaplanır; önbellek yalnızca hız içindir ve yazan her komutta ilgili anahtarlar düşürülür.

## Sensitive areas
Aşağıdakilerden birine dokunan her spec Constraints bölümünde `Sensitive area: <ad>` yazar.
1. **Tenant izolasyonu ve erişim kontrolü** — tenant filtresi, RLS, RBAC matrisi, BOLA/IDOR.
2. **Public teklif bağlantısı** — token üretimi/saklama, süre, onayın değişmezliği, rate limiting. İnternete açık tek yüzey.
3. **Kimlik doğrulama ve oturum** — parola, JWT/yenileme, OIDC girişi, brute force eşiği.
4. **Para ve hedef zinciri** — tahsilat → gerçekleşme, dağıtım şablonları, revizyon salt-eklemesi, hedef hesapları, karne rakamları.

## Açık kararlar
PDF §12'deki dokuz bilinçli belirsizlik (gerçekleşme esası, ay kilidi, kısmi tahsilat, ek hedef metrikleri, yıllara yayılan işler,
fiyatlama, KDV görünümü, public onayın hukuki değeri, rate limit eşikleri) çözülene kadar yukarıdaki kurallar geçerlidir;
ilgili bir spec bunlardan birine dokunursa dur ve insana sor. Ertelenenler `specs/backlog.md` içindedir.
