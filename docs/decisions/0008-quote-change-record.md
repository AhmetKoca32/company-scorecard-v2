# ADR 0008 — Teklif değişiklik kaydı ve sürüm denetimi

- Status: Accepted; "sonuç değişmez" maddesi [ADR 0010](0010-one-transaction-across-modules.md) ile daraldı ("Kazanıldı" geri alınabilir)
- Date: 2026-12-27

## Context
Teklif açıldıktan sonra işaretlenir, revizyon alır ve sonuçlanır (spec 0007). İki kişi aynı teklifi aynı anda değiştirebilir; yanıtı kaybolan bir istek
yeniden gönderilebilir (AC-17, AC-18). Durum karşılaştırmak yetmez: "Revizyonda" iken eklenen ikinci revizyon durumu değiştirmez ama tutarı değiştirir.
Sonuç geri alınamaz ve kazanma oranı sonuç tarihine dayanır; bu yüzden kimin neyi ne zaman değiştirdiği kalıcı olmalıdır.

## Decision
- **Her değişiklik `quote_changes` tablosunda bir satırdır:** işlem, eski ve yeni durum, geçerli sürüm, neden, not, kişi, zaman. Tablo salt-eklemedir.
  Son durum değişikliğinin ve sonucun tarihi buradan okunur; EventLog'dan hesap yapılmaz.
- **`quotes.version` her değişiklikte bir artar.** İstek, ekranda görülen sürümü taşır; `update … where version = <görülen>` satır bulamazsa hiçbir şey
  yazılmaz ve yanıt 409'dur. `quotes`, revizyon, `quote_changes` ve olay günlüğü tek işlemdedir.
- **Tekrar anahtarı (ADR 0006) değişiklik satırında durur** ve web'de (işlem, görülen sürüm) çiftine bağlıdır. Aynı içerik 200 ile, araya başka değişiklik
  girmiş olsa da isteğin kendi değişikliğini ve güncel ayrıntıyı döndürür; farklı içerik 409'dur. Sunucu anahtara sürümden önce bakar.
- **Veritabanı da korur:** çalışma rolü `quotes`'ta yalnız `status` ve `version` sütununu günceller; tetikleyici sonuçlanmış satırın değişmesini ve
  sürümün birden farklı artmasını sahip rolüyle de reddeder.

## Consequences
- Kazanç: eski ekrandan gelen işlem başkasının değişikliğini ezemez; kaybolan yanıt ikinci revizyonu doğurmaz; sonuç, uygulama kodu yanılsa da değişmez.
- Maliyet: teklifi değiştiren her yeni işlem `version` taşımalı ve `quote_changes`'e satır yazmalıdır. Durum iki yerde durur (`quotes.status` ve son
  değişiklik); tek işlem ikisini eşit tutar.
- 0007'den önce açılmış teklifin değişiklik satırı yoktur; durum tarihi açılışıdır.
- Yanlış sonuçlandırmayı geri almak yeni bir migrasyon ister (B-33).

## Alternatives considered
- **Yalnız durumu karşılaştırmak:** durumu değiştirmeyen revizyonu kaçırır.
- **Ekran açıkken satırı kilitlemek:** bırakılmayan kilit ve süre yönetimi gerekirdi.
- **Durum ve tarihi EventLog'dan okumak:** günlük denetim içindir; iş ekranı onun metin biçimine bağlanırdı.
- **`quotes`'a sonuç sütunları eklemek:** ara değişikliklerin kaydı ve tekrar anahtarı için yine ayrı bir yer gerekirdi.

## Revisit triggers
- Sonucun geri alınması istenirse (B-33).
- Aynı teklifte "değişti" uyarısı pilotta sık görülürse.
