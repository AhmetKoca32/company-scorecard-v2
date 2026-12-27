# Çalışma kuralları

> Bu projenin oturum, bilinçli bozma ve model kuralları. Amaç: spec başına token maliyetini düşürmek, denetimi zayıflatmadan (spec 0008).
> **Öncelik.** Bu belge ANEW metninin yerine yalnız iki konuda geçer: (a) plan onayından sonraki oturum sınırı, (b) sonraki VERIFY turunda hangi
> bozmanın yinelendiği. Değişmez kuralları (`AGENTS.md`), onay kapılarını ve `docs/testing.md`'yi hiçbir durumda geçersiz kılmaz.
> Gerekçe ve geri alma: `docs/decisions/0007-session-boundary-and-break-reuse.md`.

## 1. Oturum sınırı
- Her yeni spec yeni oturumda başlar.
- Hangi akışta olursa olsun plan onayı commit'lenince ajan durur ve hazır mesajı verir. Onayı kimin verdiği (insan ya da `auto`) fark etmez.
- Sınır, yapımı açan onay içindir ve o onayı kaydeden oturumu bağlar. Hazır mesajdaki komutla açılan oturum durmadan yapıma başlar; yapım ya da
  düzeltme sırasındaki yeniden onay oturumu bölmez.
- İnsan o anda açıkça "bu oturumda devam et" derse aynı oturumda sürer.
- Sohbet geçmişini tümüyle boşaltmak yeni oturum sayılır; özetleyip sürdürmek sayılmaz.
- Ajan bu iki an dışında yeni oturum önermez. Uzayan yapımda bağlam kayarsa R-09 geçerlidir.
- Bağımsız incelemenin ve VERIFY'ın ayrı oturumu ya da alt ajanı bu kuralın dışındadır ve bugünkü gibi zorunludur.

Hazır mesaj:

> Plan <NNNN> onaylandı (@<sha>). Yeni oturum aç ya da sohbeti tümüyle boşalt, sonra şunu yaz: <komut>

| Akış | Komut |
|---|---|
| Özellik, değişiklik | `/build <NNNN>`; zincir sürsün istenirse `/new-feature <NNNN>` |
| Refactor | `/refactor <NNNN>, 4. adımdan devam` |

## 2. Dosyadan devam
- Yeni oturum yalnız dosyaları okuyarak işe başlayabilir.
- Sonraki adımı etkileyen her sohbet kararı, onay istenmeden önce spec'e ya da plana yazılır. Hazır mesajdan önceki denetim bunu yalnız doğrular.
- Onaydan sonra çıkan karar planda `## Amendments` altına A-n satırıyla, spec'te revizyon ve yeniden onay ile girer.
- Hiçbir karar oturum bitmeden dosya dışında kalmaz.

## 3. Bilinçli bozma
**Kim yapar.** Kanıt sayılan bozmayı VERIFY yapar. Bu yüzden yapım bozmaları toplu olarak koşmaz; yalnız kuşkulu bulduğu bir testi sınamak için bozma
yapabilir, bu kanıt sayılmaz.

**Kayıt.** Planın `## Build evidence` bölümünde `### Deliberate breaks` başlığı altında, her bozma bir satır. `Commit`, bozmanın denendiği koddur; örnek satır spec 0005'tendir:

| Criterion | Break | Red test | Commit |
|---|---|---|---|
| AC-9 | politika `using (true)` olur | `TestIntegrationQuoteTablesAreTenantBound` | `c23652f` |

QA salt okunurdur: satırları raporunda verir. VERIFY turunu kaydeden onları birebir kopyalar ve tur kaydıyla birlikte commit'ler.

**Sonraki VERIFY turu.** Kayıtlı bir bozma, aşağıdakilerden biri olmadıkça yinelenmez; tabloda ilk commit'iyle durur:

1. bozulan kod, onu kanıtlayan test ya da testin yardımcı dosyaları o commit'ten sonra değişti;
2. veritabanı geçişi, paket sürümü ya da kontrol yapılandırması değişti;
3. etkilenip etkilenmediği belirsiz;
4. kriter kurum izolasyonu ya da erişim kontrolüyle ilgili: bunlar her VERIFY turunda yinelenir.

Denetim `git diff --name-only <commit> HEAD` ile yapılır. Commit'i bulunamayan ya da `HEAD`'in atası olmayan satır belirsiz sayılır ve yinelenir.

**Canlı koşu (projenin ek kuralı).** Uygulama davranışı değişen her spec'te VERIFY, son kodda canlı koşu yapar: uygulama yerelde, her koşuda yeni açılan
geçici bir veritabanıyla çalıştırılır; üretim ortamı ve kalıcı veri kullanılmaz; değişen akış baştan sona denenir. Bozma yinelenmese de canlı koşu atlanmaz.

**Korunan kanıt kuralları** burada yeniden yazılmaz: kriter başına bozma `prompts/verify.md`'de, tam kontrol `docs/testing.md`'de, düzeltme turlarının
yeniden incelenmesi `workflows/README.md`'dedir. Bu konularda kaynak metin geçerlidir.

## 4. Model düzeyi
İlk sözcük model düzeyi, ikincisi düşünme düzeyidir. Hangi modelin hangi düzey olduğu yerel ayarda durur; bu belge model adı yazmaz.

| İş | Hassas alan | Diğer |
|---|---|---|
| Spec, plan yazma | ana · yüksek | ana · orta |
| Plan denetimi | en güçlü · yüksek | ana · orta |
| Kodlama ve düzeltme | ana · yüksek | ekonomik · orta |
| İlk inceleme | en güçlü · yüksek | ana · yüksek |
| Düzeltme sonrası inceleme | ana · yüksek | ana · orta |
| VERIFY | ana · orta | ana · orta |
| Ekran görüntüsü, belge taslağı | ekonomik · düşük | ekonomik · düşük |
| Arama, günlük süzme | hafif · düşük | hafif · düşük |

- İnceleyenin model düzeyi yazandan düşük olamaz. Yazan, tablodakinden yüksek bir düzeyle çalıştıysa inceleyen de yükselir. Kural ilk sözcük içindir,
  düşünme düzeyi için değil.
- Aracın model seçtirmediği yerde tablo öneridir, iş durmaz.
