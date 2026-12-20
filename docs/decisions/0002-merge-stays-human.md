# ADR 0002 — Merge insanda kalır (ANEW varsayılanına dönüş)

- Status: Accepted
- Date: 2026-12-20

## Context
[ADR 0001](0001-agent-executes-merge.md) merge'ün yürütülmesini ajana devretmişti: hassas olmayan `chore/` ve `trivial/` PR'ları
için sürekli yetki, diğerleri için insanın açık sözü. Amaç, tek geliştiricinin merge beklemesini kısaltmaktı. Karar kabul edildikten
sonra insan, bu sapmayı istemediğine karar verdi ve ANEW'in kendi kuralını tercih etti: ship ve merge insana aittir
(`docs/roles/qa.md`, `docs/commands.md`; [ANEW-0013](anew/ANEW-0013-auto-gates.md): `Approvals: auto` ship'i insanda bırakır).

## Decision
ADR 0001 geçersizdir. **Hiçbir PR'ı ajan merge etmez**; `chore/`, `trivial/`, `feature/`, `fix/` ve `refactor/` fark etmeksizin
merge insanın işidir (squash-merge, `docs/git.md`). Ajan PR'ı "merge'e hazır" getirir: CI'ın son commit'te yeşil olduğunu,
gate listesini, bağımsız gözden geçirme ve triage kaydını ve önerilen sırayı raporlar; dalı güncel tutmak (`origin/main`'i dala
birleştirmek, rebase değil) hazırlığın parçasıdır. Her PR'a, insanın merge ettikleri dahil, bağımsız gözden geçirme raporu eklenir.

## Consequences
- Kazanç: ANEW'in ship ve merge ayrımı ile kural 3 (üreten kendi işini onaylamaz) olduğu gibi geçerli; sapma ve onun
  bakım yükü kalmadı.
- Maliyet: her PR için tek tıklama insana düşer; küçük işlerde bu bir bekleme getirir.
- Branch protection ve yalnızca squash-merge ayarları (`main`: PR ve yeşil `check`/`doctor` zorunlu, dal güncel) kalır. ANEW'e
  aykırı değildir; ANEW'in istediği squash ve yeşil CI'ı platformda zorlarlar.
- Tarihçe: PR #5 ADR 0001'in yetkisiyle ajan tarafından merge edildi (`8eec93f`). Bu geri alınmaz; bu ADR yalnızca bundan sonrasını bağlar.

## Alternatives considered
- **ADR 0001'i yerinde silmek ya da düzenlemek:** reddedildi. ADR'lar kabulden sonra düzenlenmez (`docs/decisions/README.md`); bir
  dönem devir olduğu bilgisi kaybolurdu.
- **Yetkiyi daraltmak (yalnızca belge PR'ları):** reddedildi. İnsan sapmanın kendisinden vazgeçti; yarım bir istisna sınırı
  bulanıklaştırır.

## Revisit triggers
- Ekibe ikinci bir geliştirici katılırsa ve insan merge'ü yeniden devretmek isterse (yeni bir ADR, ADR 0001'in koşullarını da yeniden tartar).
