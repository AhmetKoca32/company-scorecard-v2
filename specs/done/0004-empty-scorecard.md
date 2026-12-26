# Spec 0004 — Boş karne ekranı

- Status: Shipped
- Mode: lite
- Plan: `specs/plans/0004-plan.md`
- Self-critique: done
- Revision: 3 (2026-12-26, plan kontrolü tur 2, L-2: çıkış isteğinin başarısız olması UX'e ve AC-2'ye eklendi; insan kabul etti; önceki: 2, 2026-12-20, bağımsız review triage'ı, eski 0003 numarasıydı)
- Sıra: walking skeleton'un 4/4'ü. Önkoşul: 0002 ve 0003 yayında.

## Intent
Giriş yapan şirket sahibi, yöneticisi ya da çalışanı, şirketinin karnesini açar ve henüz hiç veri girilmemişken bile anlamlı, güvenilir
bir ekran görür: dört kahraman sayı, grafik ve listeler boş hallerini açıkça söyler. Bu ekran, ürünün açılış ekranının iskeletidir;
sonraki dilimler (teklif, iş, gelir, hedef) bu ekranı gerçek veriyle doldurur. Başarı: ekran kuruma özel olarak sunucudan gelir (başka
şirketin verisi asla görünmez), tüm durumlar (boş, yükleniyor, hata, oturum sona erdi) tanımlı davranır ve telefonda okunur. Bilinçli
olarak yapılmayanlar: gerçek rakamlar, hedef girişi, teklif/iş/gider ekranları, haftalık e-posta özeti, önbellek.

## Requirements
- Giriş yapmış kullanıcı Karne ekranını görür; dört rolün (sahip, satış, finans, görüntüleyici) tümü Karne'yi okuyabilir.
- Ekran, kullanıcının kendi şirketinin karnesini sunucudan alır. Şirkette hiç veri yokken toplamlar boş gelir ve "—" olarak gösterilir; başka bir şirketin verisi hiçbir koşulda görünmez.
- Ekranın başlığında kullanıcının adı, rolü (kullanıcı kaydından), şirket adı (kurum kaydından), çeyrek bilgisi ve çıkış bağlantısı yer alır. Çeyrek, kurumun saat diliminde bugünün tarihinin çeyreğidir; kurumda saat dilimi yoksa `Europe/Istanbul` kullanılır.
- Veri yokken dört kahraman sayı "—" ve açıklayıcı bir alt yazı gösterir; hedef-gerçekleşme grafiği, geciken tahsilatlar ve gider dağılımı kendi boş durum mesajlarını gösterir.
- Veri alınırken yükleniyor durumu gösterilir. Veri alınamazsa (sunucu hatası, ağ hatası ya da 10 saniyede yanıt gelmemesi) hata durumu gösterilir; destek kodu, o isteğin istek kimliğidir.
- Oturum bilgisi sessizce yenilenemezse "Oturum sona erdi" durumu gösterilir ve kullanıcı giriş ekranına yönlendirilir.
- Yan menüde yalnızca yapılmış ekranlar görünür; şimdilik yalnızca Karne.
- 767 px ve altı genişlikte ekran tek sütundadır ve okunur; 768 px ve üstünde yan menülü masaüstü düzeni kullanılır.

## User experience
- Flow: giriş (0002) → Karne ekranı; kullanıcı ekranı okur, "Çıkış" ile oturumu sonlandırır.
- States: boş (varsayılan, veri yok) · yükleniyor · hata (destek kodu + Tekrar dene) · oturum sona erdi (giriş ekranına yönlendirme) · çıkış tamamlanamadı (giriş ekranında uyarı + Tekrar dene). "No permission" durumu yoktur: dört rolün tümü Karne'yi okur.
- Metinler (birebir): başlık çubuğu "Karne — <yıl> Q<n>"; ana başlık "Çeyreğin durumu"; alt başlık "Henüz veri yok · tüm tutarlar KDV hariç"; kahraman sayılar "Q<n> HEDEF → GERÇEKLEŞEN" / "—" / "Hedef girilmedi", "AÇIK TEKLİF HATTI" / "—" / "Açık teklif yok", "BU AY GELİR − GİDER" / "—" / "Gelir ya da gider kaydı yok", "GECİKEN TAHSİLAT" / "—" / "Geciken tahsilat yok"; grafik "AYLIK HEDEF VS GERÇEKLEŞME — SON 6 AY" / "Henüz hedef ya da tahsilat yok" / "Hedefler ve tahsilatlar girildikçe grafik burada görünecek."; "GECİKEN TAHSİLATLAR" / "Geciken tahsilat yok."; "GİDER DAĞILIMI — <AY ADI>" / "Bu ay gider girilmemiş."; yükleniyor "Karne yükleniyor…"; hata "Karne yüklenemedi" / "Bir sorun oluştu. Lütfen tekrar deneyin. Sorun sürerse destek koduyla bize ulaşın." / "Destek kodu: req-<8 hane>" / "Tekrar dene"; oturum "Tekrar giriş yapın" / "Oturumunuzun süresi doldu. Güvenliğiniz için tekrar giriş yapmanız gerekiyor." / "Giriş ekranına git"; çıkış uyarısı "Çıkış tamamlanamadı. Bağlantınızı kontrol edip yeniden deneyin." / "Tekrar dene".
- Design reference: [Şirket Karnesi — Walking skeleton mockup](https://claude.ai/artifact/4Mby1hto9tsP9srwhXx79v), sabit sürüm `1797760678-5d44`. Artboard'lar: "3 · Karne, boş (masaüstü)", "4 · Karne, boş (telefon)", "5 · Karne durumları". Kaynak: Alan Tanım Dokümanı Ekran 1 (`docs/domain-brief-v2.pdf`). Tasarım sonradan değişirse bu bir spec değişikliğidir (R-08); yukarıdaki metinler tasarımdan bağımsız doğrulama içindir.
- Accessibility: tüm etkileşimli öğelere Tab ile erişilir, etiketler ve rol bilgisi doğru, metin kontrastı en az 4.5:1, durum değişiklikleri (yükleniyor, hata) ekran okuyucuya duyurulur.

## Constraints & out of scope
- Sensitive area: Tenant izolasyonu ve erişim kontrolü
- Sensitive area: Para ve hedef zinciri
- Out of scope: gerçek karne rakamları ve hesaplamaları, hedef/teklif/iş/gider ekranları, Redis önbelleği, haftalık e-posta özeti, k6 yük testi, performans hedefi (karne < 2 sn) ölçümü, diğer rollere özel görünümler.
- Split: proposed 0001 → 0004 dört spec; 0004 is kept as one spec with 11 criteria: one screen with its states — Ahmet KOCA, 2026-12-20.
- Kararlar (self-critique): çeyrek kurumun saat diliminde bugünün çeyreği; kullanıcı adı/rol kullanıcı kaydından, şirket adı kurum kaydından; 767/768 px eşiği; 10 sn zaman aşımı. Review triage'ı: "Oturum sona erdi" tetikleyicisi sessiz yenilemenin başarısız olmasıdır; boş toplamlar yalnızca "—"; destek kodu istek kimliği.

## Acceptance criteria
- [x] AC-1 — Giriş yapmış kullanıcı Karne ekranını görür; başlıkta kullanıcının adı, rolü, şirket adı, çeyrek bilgisi ve "Çıkış" bağlantısı bulunur; çeyrek kurumun saat diliminde hesaplanır (31 Aralık 23:30 UTC, `Europe/Istanbul` kurumunda yeni yılın ilk çeyreğidir).
- [x] AC-2 — "Çıkış" oturumu sonlandırır ve giriş ekranına döner; çıkış isteği başarısız olursa giriş ekranında "Çıkış tamamlanamadı. Bağlantınızı kontrol edip yeniden deneyin." uyarısı ve "Tekrar dene" gösterilir ve ekran okuyucuya duyurulur.
- [x] AC-3 — Dört rolden her birinin kullanıcısı Karne'yi görebilir.
- [x] AC-4 — Şirkette veri yokken dört kahraman sayı "—" ve yukarıdaki alt yazılarını gösterir; grafik, geciken tahsilat listesi ve gider dağılımı yukarıdaki boş durum metinlerini gösterir.
- [x] AC-5 — Kurum B'de veri varken kurum A'nın kullanıcısı yalnızca kendi şirketinin (boş) karnesini görür; B'nin şirket adı, kullanıcı adları ve hiçbir değeri ekranda ya da yanıtta bulunmaz.
- [x] AC-6 — Veri alınırken "Karne yükleniyor…" gösterilir ve ekran okuyucuya duyurulur.
- [x] AC-7 — Sunucu hatasında, ağ hatasında ve 10 saniyede yanıt gelmemesinde "Karne yüklenemedi", `req-` ile başlayan 8 haneli destek kodu ve "Tekrar dene" gösterilir ve ekran okuyucuya duyurulur; "Tekrar dene" veriyi yeniden ister.
- [x] AC-8 — Oturum bilgisi sessizce yenilenemediğinde "Tekrar giriş yapın" durumu gösterilir ve "Giriş ekranına git" giriş ekranına yönlendirir; yenilenebildiği sürece kullanıcı bu durumu görmez.
- [x] AC-9 — Yan menüde yalnızca Karne vardır ve etkindir; henüz yapılmamış ekranlar menüde görünmez.
- [x] AC-10 — 767 px ve altında (ör. 390 px) ekran tek sütundadır ve yatay kaydırma gerektirmez; 768 px ve üstünde yan menülü düzen kullanılır.
- [x] AC-11 — Tüm etkileşimli öğelere Tab ile erişilir ve etiketlidir; metin kontrastı en az 4.5:1'dir.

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
| Fix rounds | 3 (4 review turu) |
| Review findings: real / noise / deferred | 9 / 1 / 3 (VERIFY: 0 / 2 / 0) |
| Regressions introduced | 0 bilinen |
| Bugs escaped to production | 0 (ship anında; yayında değil) |
