# ADR 0007 — Plan onayında oturum sınırı ve bilinçli bozma kaydının yeniden kullanımı

- Status: Accepted
- Date: 2026-12-27

## Context
0004, 0005 ve 0006 birlikte yaklaşık 80 $ tuttu (API liste fiyatıyla, fatura değil). Maliyetin yaklaşık %71'i uzayan ana oturumlardan, %29'u alt
ajanlardan geldi: her adım, sohbetin bütün geçmişini yeniden okur. Ayrıca bilinçli bozmalar önce yapımda, sonra her VERIFY turunda baştan koşuldu.
ANEW'in iki kuralı buna izin verir ya da bunu ister:
- `docs/decisions/anew/ANEW-0002-segments-always-stop.md`: lite modda zincir, kapılarda sorarak aynı oturumda plandan yapıma geçer.
- `prompts/verify.md`: hassas alanda her kriter bir bozmayla kanıtlanır; sonraki turda eski kaydın kullanılıp kullanılamayacağını söylemez.

ANEW projenin çekirdeğidir; onun kuralını daraltan karar burada yazılır (spec 0008, `specs/plans/0008-plan.md` Q-2).

## Decision
İki kural daraltılır; metinleri `docs/working-rules.md`'dedir ve yalnız bu iki konuda ANEW metninin yerine geçer:
- **(a) Oturum sınırı, ANEW-0002'yi daraltır.** Plan onayı commit'lenince ajan her akışta durur; yapım yeni oturumda başlar. İnsan o anda açıkça isterse
  aynı oturumda sürer.
- **(b) Bozma kaydı, `prompts/verify.md`'yi daraltır.** Kayıtlı bir bozma sonraki VERIFY turunda yalnız dört durumdan biri varsa yinelenir. Kurum
  izolasyonu ve erişim kontrolü her turda yinelenir.

Değişmez kurallar, onay kapıları ve `docs/testing.md` aynı kalır.

## Consequences
- Kazanç: yapım, spec ve plan sohbetini taşımadan başlar; değişmeyen kodun bozmaları yeniden koşulmaz. Hedef spec başına en çok 20 $ (bugün yaklaşık 27 $).
- Maliyet: insan her spec'te bir kez yeni oturum açar. Dosyaya yazılmamış bir karar yeni oturumda kaybolur; bu yüzden kararlar onaydan önce yazılır.
- Risk: eski kayda güvenmek gerçek bir gerilemeyi saklayabilir. Belirsizlik yinelemeye yazılır; son kodda tam kontrol ve canlı koşu kalır.
- ANEW'in ortak dosyalarına birer gönderme cümlesi eklendi; `/upgrade` aynı dosyayı değiştirirse elle birleştirilir.

## Alternatives considered
- **Yalnız `AGENTS.md`'ye bir öncelik cümlesi:** daha az dosya değişirdi, ama komut metinleri "go on" demeyi sürdürür ve ajan iki çelişen talimat okurdu.
- **Her aşamadan sonra yeni oturum (strict mod):** her kapıda insana iş çıkarır; tek geliştirici için gereksiz.
- **Geçmişi özetleyip aynı oturumda sürmek:** özet de her adımda yeniden okunur ve neyin düştüğü görülmez.
- **Bozmaları her turda baştan koşmak (bugünkü):** en güvenlisi, ama kodu değişmeyen kriterde yeni bilgi vermez.

## Revisit triggers
- 0007 ve ondan sonraki ürün spec'i birleşince sonuç ölçülür (`specs/backlog.md` B-32).
- Bu kurallardan biri yüzünden kaçtığı anlaşılan bir hata: kuralın kaldırılması önerilir. (a) ya da (b) kaldırılırsa bu ADR yeni bir ADR ile geçersiz
  kılınır.
