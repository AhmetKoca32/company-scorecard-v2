# ADR 0003 — Oturum için opak belirteçler (JWT yerine)

- Status: Accepted
- Date: 2026-12-20

## Context
`docs/security.md` oturumu "kısa ömürlü JWT (15 dk) + dönen yenileme token'ı" diye tarif ediyordu. Spec 0002 (giriş ve oturum)
planlanırken şunlar öne çıktı: çıkış yapıldığında erişim belirteci **hemen** geçersiz olmalı (AC-8); yenileme belirteci yeniden
kullanılırsa tüm oturum iptal edilmeli (AC-7); devre dışı bırakılan kullanıcının oturumu kesilebilmeli. Tek bir Go servisi ve tek
PostgreSQL var; belirteç doğrulaması zaten bir veritabanı okumasıdır.

## Decision
Erişim ve yenileme belirteçleri **opak**tır: `crypto/rand` ile 256 bit, base64url. Veritabanında yalnızca **SHA-256 özeti**
saklanır; belirteç düz hâliyle hiçbir yerde durmaz. Erişim belirteci 15 dakika, yenileme belirteci 7 gün geçerlidir ve her
yenilemede döner; kullanılmış bir yenileme belirtecinin yeniden sunulması oturumu iptal eder (güvenli taraf). Yenileme belirteci
`HttpOnly; SameSite=Strict; Path=/api/v1/auth` çerezinde, erişim belirteci yalnızca JSON yanıtında ve tarayıcı belleğinde taşınır.

## Consequences
- Kazanç: çıkış ve iptal anında etkilidir; imza anahtarı yönetimi, algoritma karışıklığı ve `alg=none` sınıfı hatalar yok;
  belirteç sızsa bile veritabanı sızıntısı belirteci vermez (yalnız özet var).
- Maliyet: her doğrulama bir veritabanı sorgusudur (indeksli, tek satır); servis ölçeklenirse bu yük önbellekle azaltılmalıdır.
  Belirteç kendi içinde bilgi taşımaz, bu yüzden başka bir servis onu bağımsız doğrulayamaz.
- `docs/security.md` buna göre güncellendi; JWT ifadesi kalktı.

## Alternatives considered
- **Kısa ömürlü JWT + yenileme belirteci:** doğrulama veritabanına gitmez, ama çıkışta erişim belirteci ömrü sonuna kadar geçerli
  kalırdı (AC-8'e aykırı) ve iptal için yine bir kara liste tablosu gerekirdi; JWT'nin kazancı kalmazdı.
- **Sunucu tarafı oturum çerezi (tek belirteç):** SPA ile çerez tabanlı oturum CSRF yüzeyini genişletirdi ve yenileme dönüşümünün
  yeniden kullanım tespiti olmazdı.

## Revisit triggers
- Doğrulama sorgusu gecikme bütçesini aşarsa ya da servis ikiden fazla örneğe bölünürse.
- Bir başka servisin belirteci bağımsız doğrulaması gerekirse (o zaman JWT ya da belirteç introspection yeniden tartılır).
