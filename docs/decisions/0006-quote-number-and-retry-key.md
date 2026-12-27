# ADR 0006 — Teklif numarası, tekrar anahtarı ve birleşik yabancı anahtarlar

- Status: Accepted
- Date: 2026-12-27

## Context
Teklifin görünen kimliği `TKF-YYYY-NNN` kurum ve yıl başına 001'den artar; aynı anda açılan iki teklif aynı numarayı almamalı, başarısız kayıt numara
harcamamalıdır. Teklif silinemez: yanıtı kaybolup yeniden gönderilen bir kayıt ikinci teklifi açarsa karnedeki toplam kalıcı olarak yanlış olur (spec 0005, AC-4,
AC-13). `quotes`, başka tablolara yabancı anahtarla bağlanan ilk kiracı tablolarını da getirir; PostgreSQL yabancı anahtarı RLS'siz denetler.

## Decision
- **Numara**, `quote_counters` tablosundaki (kurum, yıl) satırından gelir. Satır, teklifin yazıldığı işlemde artırılır; kilidi eşzamanlı açılışları sıraya
  koyar, geri alınan işlem numarayı da geri verir. Yıl kurumun saat dilimindedir. Sıralama metinle değil `created_at, year, seq` iledir.
- **Yazan istek `Idempotency-Key` (UUID) taşır.** Anahtar kurum + kullanıcı kapsamında, kaydın kendi satırında (`request_key`) durur. Sunucu ona rol
  denetiminden sonra, alan doğrulamasından önce bakar: aynı içerik ilk kaydı 200 ile, değişmiş içerik 409 ve ilk kayıtla döndürür. Yarışta tekillik
  kısıtı karar verir; kaybeden işlem geri alınır ve ilk kaydı okur.
- **Kiracı tabloları arasındaki yabancı anahtarlar `(organization_id, …)` birleşiktir;** hedef tabloda `unique (organization_id, id)` bulunur.

## Consequences
- Kazanç: numaralar boşluksuz ve tektir; kaybolan yanıt ikinci kaydı doğurmaz; başka kurumun satırına bağlanmak, uygulama kodu yanılsa da veritabanında imkânsızdır.
- Maliyet: aynı kurumun teklif açılışları sırayla yürür (bir işlem süresi kadar). Her yeni kiracı tablosu fazladan bir tekil dizin taşır. Yazan her yeni uç
  anahtarı ve "ilk denemede kaydedilmiş" durumunu ekranda da karşılamalıdır.
- Anahtar kayıtla birlikte süresiz kalır; ayrıca temizlenmez.

## Alternatives considered
- **PostgreSQL `sequence`:** kurum ve yıl başına ayrı dizi gerekirdi; geri alınan işlem numarayı harcar.
- **`max(seq) + 1`:** eşzamanlı iki açılış aynı numarayı okur; tekillik hatası ve yeniden deneme döngüsü gerekirdi.
- **Ayrı tekrar anahtarı tablosu ya da Redis:** kayıtla aynı anda yazıldığını ayrıca güvenceye almak gerekirdi; satırdaki sütun bunu bedelsiz verir.
- **Tekil yabancı anahtar ve yalnız uygulama denetimi:** tek savunma hattı kalırdı.

## Revisit triggers
- Bir kurumun teklif açılışları sayaç kilidinde gözle görülür beklerse (Excel aktarımı gibi toplu yazım).
- Teklif taşıma, silme ya da numara biçimi değişikliği istenirse.
