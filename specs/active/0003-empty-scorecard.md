# Spec 0003 — Boş karne ekranı

- Status: Approved
- Mode: lite
- Plan: `specs/plans/0003-plan.md`
- Self-critique: done
- Sıra: walking skeleton'un 3/3'ü. Önkoşul: 0002 yayında.

## Intent
Giriş yapan şirket sahibi, yöneticisi ya da çalışanı, şirketinin karnesini açar ve henüz hiç veri girilmemişken bile anlamlı, güvenilir
bir ekran görür: dört kahraman sayı, grafik ve listeler boş hallerini açıkça söyler. Bu ekran, ürünün açılış ekranının iskeletidir;
sonraki dilimler (teklif, iş, gelir, hedef) bu ekranı gerçek veriyle doldurur. Başarı: ekran kuruma özel olarak sunucudan gelir (başka
şirketin verisi asla görünmez), tüm durumlar (boş, yükleniyor, hata, oturum sona erdi) tanımlı davranır ve telefonda okunur. Bilinçli
olarak yapılmayanlar: gerçek rakamlar, hedef girişi, teklif/iş/gider ekranları, haftalık e-posta özeti, önbellek.

## Requirements
- Giriş yapmış kullanıcı Karne ekranını görür; dört rolün (sahip, satış, finans, görüntüleyici) tümü Karne'yi okuyabilir.
- Ekran, kullanıcının kendi şirketinin karnesini sunucudan alır. Şirkette hiç veri yokken toplamlar boş (sıfır ya da "—") gelir; başka bir şirketin verisi hiçbir koşulda görünmez.
- Ekranın başlığında kullanıcının adı, rolü ve şirket adı, çeyrek bilgisi ve çıkış bağlantısı yer alır.
- Veri yokken dört kahraman sayı (çeyrek hedefi/gerçekleşen, açık teklif hattı, bu ay gelir−gider, geciken tahsilat) "—" ve açıklayıcı bir alt yazı gösterir; hedef-gerçekleşme grafiği, geciken tahsilatlar ve gider dağılımı kendi boş durum mesajlarını gösterir.
- Veri alınırken yükleniyor durumu, alınamazsa hata durumu (destek koduyla ve "Tekrar dene" ile), oturum sona ermişse "Oturum sona erdi" durumu ve giriş ekranına yönlendirme gösterilir.
- Yan menüde yalnızca yapılmış ekranlar görünür; şimdilik yalnızca Karne.
- Ekran telefon genişliğinde tek sütunda okunur; masaüstünde mockup'taki düzende gösterilir.

## User experience
- Flow: giriş (0002) → Karne ekranı; kullanıcı ekranı okur, "Çıkış" ile oturumu sonlandırır.
- States: boş (varsayılan, veri yok) · yükleniyor · hata (destek kodu + Tekrar dene) · oturum sona erdi (giriş ekranına yönlendirme). "No permission" durumu yoktur: dört rolün tümü Karne'yi okur.
- Design reference: [Şirket Karnesi — Walking skeleton mockup](https://claude.ai/artifact/4Mby1hto9tsP9srwhXx79v), sabit sürüm `1797760678-5d44`. Artboard'lar: "3 · Karne, boş (masaüstü)", "4 · Karne, boş (telefon)", "5 · Karne durumları". Kaynak: Alan Tanım Dokümanı Ekran 1 (`docs/domain-brief-v2.pdf`). Tasarım sonradan değişirse bu bir spec değişikliğidir (R-08).
- Accessibility: tüm etkileşimli öğelere Tab ile erişilir, etiketler ve rol bilgisi doğru, metin kontrastı en az 4.5:1, durum değişiklikleri (yükleniyor, hata) ekran okuyucuya duyurulur.

## Constraints & out of scope
- Sensitive area: Tenant izolasyonu ve erişim kontrolü
- Out of scope: gerçek karne rakamları ve hesaplamaları, hedef/teklif/iş/gider ekranları, Redis önbelleği, haftalık e-posta özeti, k6 yük testi, performans hedefi (karne < 2 sn) ölçümü, diğer rollere özel görünümler.
- Karar (self-critique 11): başlıktaki çeyrek, kurumun saat diliminde bugünün tarihinin çeyreğidir.
- Karar (self-critique 12): kullanıcı adı ve rolü kullanıcı kaydından, şirket adı kurum kaydından gelir.
- Karar (self-critique 13): 767 px ve altı tek sütun, 768 px ve üstü yan menülü masaüstü düzenidir.
- Karar (self-critique 14): veri alma 10 saniyede yanıt vermezse ekran hata durumuna geçer.

## Acceptance criteria
- [ ] AC-1 — Giriş yapmış kullanıcı Karne ekranını görür; başlıkta kullanıcının adı, rolü, şirket adı ve çeyrek bilgisi (kurumun saat diliminde bugünün çeyreği) ile "Çıkış" bağlantısı bulunur; Çıkış oturumu sonlandırır ve giriş ekranına döner.
- [ ] AC-2 — Dört rolden her birinin kullanıcısı Karne'yi görebilir.
- [ ] AC-3 — Şirkette veri yokken dört kahraman sayı "—" ve kendi alt yazısını gösterir; hedef-gerçekleşme grafiği, geciken tahsilat listesi ve gider dağılımı kendi boş durum mesajlarını gösterir (mockup metinleriyle).
- [ ] AC-4 — Kurum B'de veri varken kurum A'nın kullanıcısı yalnızca kendi şirketinin (boş) karnesini görür; B'nin hiçbir değeri ekranda ya da yanıtta bulunmaz.
- [ ] AC-5 — Veri alınırken "Karne yükleniyor…" durumu gösterilir.
- [ ] AC-6 — Sunucu hatasında ya da veri 10 saniyede gelmezse "Karne yüklenemedi", destek kodu ve "Tekrar dene" gösterilir; "Tekrar dene" veriyi yeniden ister.
- [ ] AC-7 — Oturum sona erdiğinde "Oturum sona erdi" durumu gösterilir ve "Giriş ekranına git" ile giriş ekranına yönlenilir.
- [ ] AC-8 — Yan menüde yalnızca Karne vardır ve etkindir; henüz yapılmamış ekranlar menüde görünmez.
- [ ] AC-9 — 767 px ve altında (ör. 390 px) ekran tek sütundadır ve yatay kaydırma gerektirmez; 768 px ve üstünde mockup'taki yan menülü düzen kullanılır.
- [ ] AC-10 — Tüm etkileşimli öğelere Tab ile erişilir ve etiketlidir; yükleniyor ve hata durumları ekran okuyucuya duyurulur.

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
