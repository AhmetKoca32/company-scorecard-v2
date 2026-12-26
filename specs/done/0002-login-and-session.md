# Spec 0002 — Giriş ve oturum

- Status: Shipped
- Mode: lite
- Plan: `specs/plans/0002-plan.md`
- Self-critique: done
- Revision: 2 (2026-12-20, bağımsız review triage'ı; insan kabul etti; eski "Tenant'lı giriş" kimlik ve tenant diye ikiye bölündü)
- Sıra: walking skeleton'un 2/4'ü. Önkoşul: 0001 yayında. Sonraki: 0003 (tenant bağlama ve izolasyon), 0004.

## Intent
Bir şirketin çalışanı, e-posta ve parolasıyla güvenle giriş yapıp oturumunu sürdürebilmeli; yanlış girişler, kaba kuvvet denemeleri
ve çalınmış ya da süresi dolmuş oturumlar sistemi riske atmamalı. Başarı: giriş çalışır, yanlış ve kilitli durumlar hesap varlığını
sızdırmadan davranır, oturum kısa ömürlü, yenilenebilir ve çıkışta hemen geçersiz olur, güvenlik olayları kayıt altına alınır.
Şirket bağlamının nasıl kurulduğu ve veri izolasyonu 0003'te. Bilinçli olarak yapılmayanlar: kayıt ekranı (hesaplar bir kurulum
komutuyla açılır), Google/Microsoft girişi, parola sıfırlama, iki adımlı doğrulama.

## Requirements
- Kullanıcı e-posta ve parolasıyla giriş yapar. Başarılıysa oturum açılır; giriş yanıtı kullanıcının kurumunu ve rolünü bildirir. Dört rol (sahip, satış, finans, görüntüleyici) vardır.
- E-posta tüm kurumlarda tekildir; giriş yalnızca e-posta ve parola ile yapılır. E-posta eşleştirmesi büyük/küçük harfe duyarsızdır (Unicode büyük/küçük harf katlaması, dile bağlı değil) ve e-posta normalize edilerek saklanır.
- Başarısız girişte hangi bilginin yanlış olduğu söylenmez. Kayıtlı olmayan e-posta, yanlış parola ve devre dışı bırakılmış kullanıcı aynı durum kodunu ve aynı mesajı alır ve işlem süresi bunları ayırt ettirmez.
- Boş alan, geçersiz biçimli ya da çok uzun e-posta ve çok uzun parola, kimlik doğrulama denenmeden istemci hatası olarak reddedilir ve başarısız deneme sayılmaz.
- Art arda 5 başarısız denemeden sonra o e-posta 15 dakika kilitlenir; kilit, e-posta kayıtlı olsun olmasın aynı şekilde uygulanır. Kilitliyken doğru parola da reddedilir; kilit süresindeki denemeler süreyi uzatmaz. Başarılı giriş sayacı sıfırlar. Eşikler yapılandırılabilir.
- Giriş isteklerine IP başına dakikada en çok 10 deneme izni verilir; aşan istek 429 ve beklenecek süre bilgisiyle yanıtlanır. 429 alan istekler kilit sayacını artırmaz. İstemci IP'si yalnızca yapılandırılmış güvenilir bir ara sunucunun bildirdiği başlıktan okunur.
- Oturum kısa ömürlüdür (erişim 15 dakika) ve yenilenebilir (yenileme 7 gün). Yenileme bilgisi her kullanımda yenilenir; kullanılmış bir yenileme bilgisi tekrar sunulursa o oturumun tamamı iptal edilir. Eksik, bozuk ya da değiştirilmiş oturum bilgisiyle korumalı bir isteğe izin verilmez.
- Çıkış, o oturumu (erişim ve yenileme bilgisini) hemen geçersiz kılar; kullanıcının diğer oturumlarını etkilemez. Eşzamanlı oturum sayısında sınır yoktur.
- Parola Argon2id ile saklanır; parola ve oturum bilgisi günlüğe yazılmaz. Hesaplar bir kurulum komutuyla oluşturulur (kurum, kullanıcı, rol, parola; kullanıcıyı devre dışı bırakma dahil). Komut 12 karakterden kısa parolayı, çift e-postayı, geçersiz rolü ve olmayan kurumu reddeder.
- Başarısız giriş ve kilit olayları olay günlüğüne (EventLog) yazılır; e-posta kayda kısaltılmış bir özet olarak girer (düz e-posta, parola ve oturum bilgisi yok), alan uzunluğu sınırlıdır. Kayıtlı olmayan e-postayla yapılan deneme de kayıt altına alınır.

## User experience
- Flow: kullanıcı giriş sayfasını açar → e-posta ve parolayı girer → "Giriş yap" → başarılıysa Karne ekranına (0004) yönlenir.
- States (giriş ekranı): varsayılan · yanlış e-posta ya da parola (genel hata) · hesap geçici kilitli (15 dk, buton devre dışı) · istek sınırı aşıldı (429). Gönderilirken buton tekrar gönderilemez.
- Metinler (birebir): başlık "Giriş yap"; alan etiketleri "E-posta", "Parola"; buton "Giriş yap"; kilitliyken buton "Giriş yap (kilitli)"; alt not "Hesabınız yok mu? Şirket yöneticinizden hesap açmasını isteyin."; genel hata "E-posta ya da parola hatalı. Lütfen kontrol edip tekrar deneyin."; kilit "Çok fazla başarısız deneme. Hesabınız 15 dakika kilitlendi; sonra tekrar deneyin."; sınır "Kısa sürede çok fazla istek gönderildi. Bir dakika bekleyip tekrar deneyin.".
- Design reference: [Şirket Karnesi — Walking skeleton mockup](https://claude.ai/artifact/4Mby1hto9tsP9srwhXx79v), sabit sürüm `1797760678-5d44`. Artboard'lar: "1 · Giriş", "2 · Giriş hata durumları". Tasarım sonradan değişirse bu bir spec değişikliğidir (R-08); yukarıdaki metinler tasarımdan bağımsız doğrulama içindir.
- Accessibility: tüm alanlar etiketli, klavyeyle (Tab/Enter) tamamlanır, hata ve kilit mesajları ekran okuyucuya duyurulur, metin kontrastı en az 4.5:1.

## Constraints & out of scope
- Sensitive area: Kimlik doğrulama ve oturum
- Out of scope: kayıt ekranı, parola sıfırlama, Google/Microsoft ve kurumsal SSO, iki adımlı doğrulama, şirket bağlamının kurulması ve veri izolasyonu (0003), Karne ekranı (0004), diğer iş ekranları.
- Kısıt (güvenlik kuralları, `docs/security.md`): parola Argon2id; 404/429 gibi HTTP kodları sözleşmenin görünen parçasıdır.
- Split: proposed 0002 (giriş ve oturum) ve 0003 (tenant izolasyonu) ayrı; 0002 is kept as one spec with 11 criteria: one capability, authentication and session — Ahmet KOCA, 2026-12-20.
- Kararlar (self-critique): devre dışı kullanıcı giriş yapamaz; e-posta büyük/küçük harfe duyarsız; başarılı giriş sayacı sıfırlar; başarısız giriş ve kilit EventLog'a yazılır; eşzamanlı oturum sınırı yok; asgari parola 12 karakter; giriş sınırı dakikada 10 (IP başına). Review triage'ı: kilit e-posta anahtarıyla uygulanır (hesap varlığı sızmaz), yenileme bilgisi döner, çıkış hemen geçersiz kılar.

## Acceptance criteria
- [x] AC-1 — Doğru e-posta ve parolayla giriş başarılı olur ve giriş yanıtı kullanıcının kurumunu ve rolünü bildirir; dört rolden her birinin kullanıcısı giriş yapabilir.
- [x] AC-2 — Kayıtlı olmayan e-posta, yanlış parola ve devre dışı bırakılmış kullanıcı aynı durum kodunu ve aynı mesajı döndürür; kayıtsız e-posta için de parola doğrulaması aynı şekilde çalıştırılır; e-posta büyük/küçük harf farkından (Türkçe noktasız ı dahil, dile bağlı olmadan) etkilenmez.
- [x] AC-3 — Boş e-posta ya da parola, geçersiz biçimli e-posta, 254 karakterden uzun e-posta ve 128 karakterden uzun parola istemci hatasıyla reddedilir ve başarısız deneme sayılmaz.
- [x] AC-4 — 4 başarısız denemeden sonra doğru parola girişi başarılı olur ve sayacı sıfırlar; 5. başarısız deneme 15 dakika kilitler; kilitliyken doğru parola da reddedilir; kilit sırasındaki denemeler süreyi uzatmaz; süre dolunca giriş yeniden yapılabilir. Kayıtlı olmayan e-posta da 5. denemede aynı kilit yanıtını alır.
- [x] AC-5 — Bir IP'den dakikada 10 giriş isteği normal yanıtlanır, 11. istek 429 ve bekleme süresi bilgisi alır; 429 alan istekler kilit sayacını artırmaz; IP yalnızca yapılandırılmış güvenilir ara sunucunun başlığından okunur (güvenilmeyen kaynaktan gelen başlık yok sayılır).
- [x] AC-6 — Erişim oturumu 14:59'da geçerli, 15:00'da geçersizdir; eksik, bozuk ya da değiştirilmiş oturum bilgisiyle korumalı bir istek reddedilir.
- [x] AC-7 — Yenileme, yeni erişim ve yeni yenileme bilgisi verir; kullanılmış bir yenileme bilgisi tekrar sunulunca o oturumun tamamı iptal edilir; yenileme bilgisi 7 gün sonra, süresi dolmuş ya da geçersizse reddedilir.
- [x] AC-8 — Çıkıştan sonra o oturumun erişim ve yenileme bilgisi hemen geçersizdir; kullanıcının başka bir oturumu etkilenmez.
- [x] AC-9 — Parola veritabanında Argon2id özetidir (düz metin yok); kurulum komutu 12 karakterden kısa parolayı, çift e-postayı, geçersiz rolü ve olmayan kurumu reddeder ve kullanıcıyı devre dışı bırakabilir; günlük çıktısında parola ya da oturum bilgisi yer almaz.
- [x] AC-10 — Başarısız giriş ve kilit olayları (kayıtlı olmayan e-postayla yapılanlar dahil) olay günlüğüne e-postanın kısaltılmış özetiyle yazılır; kayıtta düz e-posta, parola ve oturum bilgisi bulunmaz ve alan uzunluğu sınırlıdır.
- [x] AC-11 — Giriş ekranı tasarımdaki durumları yukarıdaki metinlerle gösterir: varsayılan, genel hata, kilitli (buton devre dışı ve "Giriş yap (kilitli)"), 429; gönderilirken buton tekrar gönderilemez; alanlar etiketlidir, klavyeyle tamamlanır ve hata mesajları ekran okuyucuya duyurulur.

## Definition of Done
- [x] Every acceptance criterion mapped to proof (test or reproducible observation)
- [x] `scripts/check` green
- [x] Independent review done; real findings fixed, noise rejected with written rationale, deferred ones in `specs/backlog.md`
- [x] Docs / ADRs updated if behavior or architecture changed
- [x] Spec moved to `specs/done/` (it becomes immutable there)

## Scorecard (fill at ship — honest numbers make the process improvable)
| Metric | Value |
|---|---|
| Spec revisions | 2 |
| Fix rounds | 5 (5 review turu) |
| Review findings: real / noise / deferred | 6 / 2 / 7 (VERIFY: 12 / 4 / 2) |
| Regressions introduced | kayıt yok |
| Bugs escaped to production | kayıt yok |

Karne sonradan, 2026-12-26'da `specs/plans/0002-plan.md` triage kayıtlarından dolduruldu; tek seferlik istisna, onaylayan: Ahmet KOCA.
