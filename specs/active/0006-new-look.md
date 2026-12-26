# Spec 0006 — Giriş ve Karne'nin yeni görünümü (mini)

- Status: In progress
- Mode: lite
- Plan: `specs/plans/0006-plan.md`
- Self-critique: done
- Sensitive area: none
- Source: [GitHub #17](https://github.com/AhmetKoca32/company-scorecard-v2/issues/17)
- Design: [Şirket Karnesi: Ekranlar](https://claude.ai/artifact/Neh65AnmBz1G9kkww58uf2), sabit sürüm `1798321005-1e32`. Geçerli ekranlar: "Giriş", "Giriş, telefon", "Giriş durumları", "Karne, veri yok", "Karne, telefon", "Karne durumları". Maketteki diğer ekranlar 0005'e aittir.
- Supersedes: 0002/AC-11 (yalnız "tasarımdaki" görünüm; metinler ve davranış sürer), 0004/AC-4 (yalnız aşağıdaki başlıkların yazımı). 0002 ve 0004'ün tasarım bağlantılarının yerine yukarıdaki maket geçer.

## Intent
Uygulamayı gören biri "bu kurumsal bir ürün" demeli, ama sıkıcı bulmamalı. Giriş ve Karne ekranları, onaylanan koyu yeşil görünüme geçer. Yalnız
görünüş değişir; ekranların işleyişi aynı kalır. Müşteri ve teklif özelliğinden (0005) önce yapılır, çünkü o özellik aynı menüyü, renkleri ve
düğmeleri kullanacaktır.

## Changed behavior
- [ ] CB-1 — Giriş ekranı masaüstünde ve telefonda makete uyar: marka alanı, slogan ve form. Altı durum da yeni görünümdedir: yanlış bilgi, kilit, istek sınırı, sunucu hatası, oturum sona erdi, çıkış tamamlanamadı.
- [ ] CB-2 — Karne'nin boş hali masaüstünde ve telefonda makete uyar: koyu yeşil yan menü, çeyrek hedefinin öne çıktığı dört sayılı üst bant, altında beyaz kartlar. Yükleniyor ve hata durumları da yeni görünümdedir. Boş grafikteki eşit boydaki çubuklar süstür, ekran okuyucuya okunmaz.
- [ ] CB-3 — Karne başlıkları şöyle yazılır: "Q<n> hedef → gerçekleşen", "Açık teklif hattı", "Bu ay gelir − gider", "Geciken tahsilat", "Aylık hedef vs gerçekleşme — son 6 ay", "Geciken tahsilatlar", "Gider dağılımı — <Ay adı>" (ör. "Aralık", "Şubat"). Ürün adı iki ekranda da üç çubuklu logoyla "Şirket Karnesi" yazılır.
- [ ] CB-4 — Masaüstünde ad, rol, şirket adı ve "Çıkış" yan menünün altındadır; baş harf rozeti kalkar. Telefonda "Çıkış" en üstte, ad, rol ve şirket üst banttadır.
- [ ] CB-5 — Yazı tipi uygulamanın kendisinden gelir; ekran açılırken başka bir sunucuya istek gitmez. Yazı tipi yüklenemezse metin cihazın yazı tipiyle okunur kalır.

## Preserved behavior
- [ ] PB-1 — Giriş, hata, kilit, istek sınırı ve çıkış aynı çalışır: 0002/AC-11'in metinleri ve davranışı, 0004/AC-2 ve AC-8 sürer.
- [ ] PB-2 — Karne'nin içeriği aynıdır: dört rol görür, sayılar "—" kalır, alt yazılar ve boş durum metinleri değişmez, menüde yalnız Karne vardır (0004/AC-1, AC-3, AC-4, AC-9).
- [ ] PB-3 — Yükleniyor, hata, destek kodu ve "Tekrar dene" aynı çalışır ve ekran okuyucuya duyurulur (0004/AC-6, AC-7).
- [ ] PB-4 — 767 px ve altında tek sütun, 768 px ve üstünde yan menülü düzen kullanılır. 320, 390, 768 ve 1280 px'te iki ekranda da yatay kaydırma, kesilen ya da üst üste binen metin yoktur; 200 karakterlik şirket adı da buna dahildir.
- [ ] PB-5 — Tüm etkileşimli öğelere Tab ile erişilir, odak görünür, alanlar etiketlidir. Metin kontrastı bütün zeminlerde en az 4.5:1'dir.
- [ ] PB-6 — Var olan testler silinmez ve gevşetilmez; yalnız CB-3 ve CB-4'ün değiştirdiği beklentiler yeni haline çevrilir. Tek istisna: baş harf rozetini sınayan testler, rozet CB-4 ile kalktığı için onunla birlikte kalkar.

## Out of scope
- Müşteri, teklif ve "Teklif Hattı" ekranları (0005); gerçek karne rakamları.
- Giriş, oturum ve yetki kuralları; sunucu tarafı.
- Koyu tema, animasyon, şirkete özel logo ya da renk.

## Definition of Done
- [ ] `scripts/check` green
- [ ] Independent review done; real findings fixed, noise rejected with written rationale, deferred ones in `specs/backlog.md`
- [ ] Criterion ↔ evidence table complete for CB-* **and** PB-* (UI: before/after screenshots, agent-captured, judged at SHIP)
- [ ] Spec moved to `specs/done/` (immutable there)

## Scorecard (fill at ship — honest numbers make the process improvable)
| Metric | Value |
|---|---|
| Spec revisions | 0 |
| Fix rounds | 2 (1 review, 2 VERIFY turu) |
| Review findings: real / noise / deferred | 1 / 0 / 0 (bulguyu yapımcı bildirdi; VERIFY: 2 / 2 / 0) |
| Regressions introduced | 0 bilinen |
| Bugs escaped to production | 0 (ship anında; yayında değil) |
