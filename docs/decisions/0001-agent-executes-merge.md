# ADR 0001 — Merge'ü ajan yürütür; karar insanda kalır

- Status: Superseded by ADR-0002
- Date: 2026-12-20

## Context
ANEW'de ship kapısı ve merge insana aittir: ajan "never ships, merges" (`docs/roles/qa.md`, `docs/commands.md`) ve
`Approvals: auto` bile ship'i insanda bırakır ([ANEW-0013](anew/ANEW-0013-auto-gates.md)). Bu projede tek geliştirici var; her
PR için GitHub'da elle "Squash and merge" yapmak, kısa ve düşük riskli işlerde süreyi gereksiz uzatıyor. Öte yandan
üreten tarafın kendi işini onaylaması riskini (AGENTS.md kural 3) ve hassas alanların (`docs/domain.md`) insan kapısını
korumak gerekiyor. Depoda `main` için branch protection henüz tanımlı değil.

## Decision
Merge'ün **yürütülmesi** ajana devredilir, **kararı** insanda kalır. İki sınıf vardır:

1. **Sürekli yetki:** `chore/` ve `trivial/` dallarının PR'ları, aşağıdaki şartların **hepsi** sağlandığında ajan tarafından
   squash-merge edilir:
   - PR hassas alana (`docs/domain.md`, Sensitive areas) dokunmaz ve açık Critical bulgu yoktur;
   - son commit'te tüm CI işleri yeşil ve PR `mergeable` durumundadır;
   - bağımsız gözden geçirme (ayrı oturum ya da salt-okunur alt ajan, dosyalardan çalışarak) yapılmış ve sonucu PR'a yazılmıştır;
   - insan o PR için itiraz etmemiş ya da "bekle" dememiştir.
2. **Her merge için insanın açık sözü:** `feature/`, `fix/`, `refactor/` PR'ları ve hassas alana dokunan her PR. İnsan ship
   kapısında sohbette açıkça onay verir (ör. "ship onaylıyorum", "merge et"); ajan o onaydan sonra merge'ü yürütür.

Merge her zaman `gh pr merge <N> --squash --delete-branch` ile ve ajanın yazdığı temiz bir squash mesajıyla yapılır (başlık = PR
başlığı; araç imzası ya da eşyazar satırı yok). Her merge'den sonra ajan tek satır rapor verir: PR, SHA, sağlanan şartlar.
Kapsamı genişletmek (ör. sınıf 1'e hassas alan eklemek) bu ADR'ın değişmesi ve insanın kararıdır.

## Consequences
- Kazanç: tek geliştiricinin merge beklemesi kalkar; kısa işler hızlı akar. Karar ve sorumluluk yine insandadır.
- Maliyet: merge, GitHub'da insanın hesabıyla görünür; denetim izi ayrı bir "ajan merge etti" bilgisi taşımaz (rapor ve PR kaydı bunu tamamlar).
- Maliyet: ANEW'in "ajan asla merge etmez" varsayılanından bilinçli bir sapmadır; ANEW yükseltmelerinde (`/upgrade`) bu ADR
  korunur, ilgili ANEW metni değiştirilmez.
- Risk: kırmızı CI'da ya da yanlış sırayla merge. Azaltma: şartların açık listesi; branch protection ayrıca açılır
  (`main` için PR ve yeşil `check`/`doctor` zorunlu, yalnızca squash-merge) ve ajanı da bağlar.
- Geri alma yalnızca `git revert` iledir (force-push ve geçmiş yeniden yazma yasak, `docs/git.md`).

## Alternatives considered
- **Her merge'ü insan yapar (ANEW varsayılanı):** en güvenli, ama bu proje için sürtünmesi yüksek. Küçük işlerde değeri düşük.
- **Her merge için "merge #N" yazılır, ajan yürütür:** karar insanda, ama sınıf 1 işlerinde gereksiz mesaj. Sınıf 2'de aynen korunur.
- **Her şey için sürekli yetki (hassas alanlar dahil):** reddedildi. Hassas alanların insan kapısını ve kural 3'ü zayıflatır.

## Revisit triggers
- Ekibe ikinci bir geliştirici katılırsa (gerçek bir gözden geçiren varsa devredilen kapsam yeniden değerlendirilir).
- Yetkiyle yapılan bir merge sonradan geri alınırsa (R-11).
- Branch protection açıldıktan sonra şartların bir kısmı platformca zorlanıyorsa, listeyi sadeleştirmek için.
