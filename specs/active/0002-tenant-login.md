# Spec 0002 — Tenant'lı giriş

- Status: Approved
- Mode: lite
- Plan: `specs/plans/0002-plan.md`
- Self-critique: done
- Sıra: walking skeleton'un 2/3'ü. Önkoşul: 0001 yayında. Sonraki: 0003.

## Intent
Bir şirketin çalışanı, e-posta ve parolasıyla giriş yapıp yalnızca kendi şirketinin bağlamında çalışabilmeli; başka bir şirketin
verisini hiçbir yoldan görememeli. Bu, çok kiracılı ürünün en kritik güvencesidir ve sonraki her ekranın zemini. Başarı:
giriş çalışır, yanlış ve kilitli durumlar güvenli davranır, oturum süreli ve sonlandırılabilir, şirket bağlantısı kullanıcıdan
türetilir, istemci değiştiremez ve veritabanı düzeyinde de zorlanır. Bilinçli olarak yapılmayanlar: kayıt ekranı (hesaplar bir
kurulum komutuyla açılır), Google/Microsoft girişi, parola sıfırlama, iki adımlı doğrulama, alt alan adıyla kurum çözümleme.

## Requirements
- Kullanıcı e-posta ve parolasıyla giriş yapar. Başarılıysa oturum açılır ve kullanıcı yalnızca kendi şirketinin (tenant) bağlamında çalışır. Dört rol (sahip, satış, finans, görüntüleyici) vardır ve giriş yapan kullanıcının rolü oturumda bilinir.
- Başarısız girişte hangi bilginin (e-posta ya da parola) yanlış olduğu söylenmez; kayıtlı olmayan bir e-posta ile yanlış parola aynı yanıtı verir.
- Art arda 5 başarısız denemeden sonra hesap 15 dakika kilitlenir (eşikler yapılandırılabilir). Kilitliyken doğru parola da reddedilir.
- Giriş ucuna kısa sürede eşiği aşan sayıda istek gelirse yavaşlatma (429) uygulanır; eşiğin altındaki kullanıcılar etkilenmez.
- Oturum kısa ömürlüdür (15 dakika) ve yenilenebilir. Süresi dolmuş ya da geçersiz oturumla korumalı bir isteğe izin verilmez. Çıkış yapınca oturum sonlanır ve yenileme kullanılamaz.
- Şirket bağlantısı yalnızca oturumdaki kullanıcıdan türetilir. İstemcinin istekle gönderdiği hiçbir değer şirketi değiştiremez.
- Şirket bağlamı kurulmamışsa kurumlara ait hiçbir veri okunamaz ya da yazılamaz. Bu, uygulamanın filtresi unutulsa bile veritabanı düzeyinde de geçerlidir.
- Başka şirkete ait bir kayda erişim, var olmayan bir kayıtla aynı yanıtı (404) verir. Kaydın varlığı sızdırılmaz.
- Hesaplar ve şirketler kayıt ekranıyla değil, bir kurulum komutuyla oluşturulur. Parola düz metin saklanmaz; parola ve oturum bilgisi günlüğe yazılmaz.

## User experience
- Flow: kullanıcı giriş sayfasını açar → e-posta ve parolayı girer → "Giriş yap" → başarılıysa Karne ekranına (0003) yönlenir.
- States (giriş ekranı): varsayılan · yanlış e-posta ya da parola (genel hata) · hesap geçici kilitli (15 dk, buton devre dışı) · istek sınırı aşıldı (429, bir dakika sonra dene). Gönderilirken buton tekrar gönderilemez.
- Design reference: [Şirket Karnesi — Walking skeleton mockup](https://claude.ai/artifact/4Mby1hto9tsP9srwhXx79v), sabit sürüm `1797760678-5d44`. Artboard'lar: "1 · Giriş", "2 · Giriş hata durumları". Tasarım sonradan değişirse bu bir spec değişikliğidir (R-08).
- Accessibility: tüm alanlar etiketli, klavyeyle (Tab/Enter) tamamlanır, hata mesajları ekran okuyucuya duyurulur, metin kontrastı en az 4.5:1.

## Constraints & out of scope
- Sensitive area: Kimlik doğrulama ve oturum
- Sensitive area: Tenant izolasyonu ve erişim kontrolü
- Out of scope: kayıt ekranı, parola sıfırlama, Google/Microsoft ve kurumsal SSO, iki adımlı doğrulama, alt alan adıyla şirket çözümleme, Karne ekranı (0003), diğer iş ekranları, rol yetki matrisinin Karne dışındaki hücreleri.
- Karar (self-critique 4): devre dışı bırakılmış kullanıcı giriş yapamaz; aldığı yanıt, yanlış parola ile aynı genel hatadır.
- Karar (self-critique 5): e-posta büyük/küçük harfe duyarsız eşleşir ve normalize edilerek saklanır.
- Karar (self-critique 6): başarılı girişte başarısız deneme sayacı sıfırlanır.
- Karar (self-critique 7): başarısız giriş ve kilit olayları olay günlüğüne (EventLog) yazılır; parola ve oturum bilgisi kayda girmez. Kayıtlı olmayan bir e-postayla yapılan deneme de kayıt altına alınır.
- Karar (self-critique 8): eşzamanlı oturum sayısında sınır yoktur; çıkış yalnızca o oturumu sonlandırır.
- Karar (self-critique 9): asgari parola uzunluğu 12 karakterdir ve kurulum komutunda zorunludur.
- Karar (self-critique 10): giriş isteklerinin varsayılan sınırı IP başına dakikada 10 denemedir; yapılandırılabilir.

## Acceptance criteria
- [ ] AC-1 — Doğru e-posta ve parolayla giriş başarılı olur; dört rolden her birinin kullanıcısı giriş yapabilir ve oturumda kendi kurumu ile rolü doğru okunur.
- [ ] AC-2 — Kayıtlı olmayan e-posta ile yanlış parola, kayıtlı e-posta ile yanlış parola ve devre dışı bırakılmış kullanıcı aynı durum kodunu ve aynı mesajı döndürür; e-posta büyük/küçük harf farkından etkilenmez.
- [ ] AC-3 — Art arda 5 başarısız denemeden sonra hesap 15 dakika kilitlenir; kilitliyken doğru parola da reddedilir; süre dolunca giriş yeniden yapılabilir; başarılı giriş başarısız deneme sayacını sıfırlar.
- [ ] AC-4 — Giriş ucuna eşiği (varsayılan IP başına dakikada 10) aşan hızda yapılan istekler 429 alır; eşiğin altındaki istekler normal yanıtlanır.
- [ ] AC-5 — Oturum 15 dakika sonra geçersiz olur ve korumalı istek reddedilir; yenileme oturumu uzatır; çıkıştan sonra eski yenileme bilgisi kullanılamaz; çıkış yalnızca o oturumu sonlandırır, kullanıcının başka bir oturumu etkilenmez.
- [ ] AC-6 — Kurum A kullanıcısı istekle (gövde, başlık ya da sorgu) kurum B'nin kimliğini gönderse de yalnızca kurum A bağlamında çalışır; kurum B'nin verisine erişemez.
- [ ] AC-7 — Şirket bağlamı kurulmamış bir veritabanı bağlantısı, uygulama filtresi olmadan da kurumlara ait tablolardan hiçbir satır okuyamaz ya da yazamaz.
- [ ] AC-8 — Başka kuruma ait bir kaydın kimliğiyle yapılan istek, var olmayan bir kimlikle yapılan istekle aynı 404 yanıtını verir.
- [ ] AC-9 — Parola veritabanında düz metin olarak bulunmaz; kurulum komutu 12 karakterden kısa parolayı reddeder; günlük çıktısında parola ya da oturum bilgisi yer almaz; başarısız giriş ve kilit olayları (kayıtlı olmayan e-postayla yapılanlar dahil) parolasız ve oturum bilgisiz olay günlüğüne yazılır.
- [ ] AC-10 — Giriş ekranı tasarımdaki durumları gösterir: varsayılan, genel hata, kilitli (buton devre dışı), 429; gönderilirken buton tekrar gönderilemez; alanlar etiketlidir ve klavyeyle tamamlanır.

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
