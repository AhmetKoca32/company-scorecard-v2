# Spec 0009 — Aynı anda iki işi ayrı worktree'lerde yürütmek

- Status: Shipped
- Mode: lite
- Plan: `specs/plans/0009-plan.md`
- Self-critique: done
- Revision: 1 (2026-12-27, ilk taslak; portlar ve veritabanı, migrasyon sırası, ortak dosyalar, `.env` ve kurulum konularındaki öneriler taslaktan önce, altı özeleştiri kararı onayla birlikte kabul edildi)
- Sıra: 0007 ile aynı anda yürür. 0007 ve 0008'in "0009" dediği "İş ve gelir planı" sıradaki boş numarayı alır.

## Intent
Projeyi yürüten kişi, bir iş inceleme ya da onay beklerken ikinci bir işi ilerletmek ister. Her iş kendi klasöründe, dalında ve oturumunda yürür;
aynı anda en çok iki iş açıktır. Başarı: iki iş birbirinin dosyasını, verisini ya da tarayıcı oturumunu bozmaz ve `main`'e sırayla, bugünkü
denetimlerle girer. Kural proje belgelerinde durur; yeni bir oturum onu yalnız dosyaları okuyarak uygular. Bilinçli olarak yapılmayanlar: kurulum
betiği, ikiden fazla paralel iş, onay kapılarında ya da birleştirme yetkisinde değişiklik.

## Requirements
- **Sınır.** Aynı anda en çok iki iş açıktır. İş, kendi dalı olan her çalışmadır: özellik, değişiklik, refactor, hata düzeltmesi ve küçük değişiklik.
  Worktree'si açılınca başlar, birleşince ya da insan vazgeçince biter; onay bekleyen iş de sayılır. İki iş açıkken üçüncüsü istenirse ajan worktree
  açmaz, açık işleri gösterir ve hangisinin bekleyeceğini sorar. Tek istisna canlı ortamdaki acil olaydır (`workflows/incident.md`): sınırı aşabilir.
- **Yer.** Her iş, deponun yanındaki `company-scorecard-v2-worktrees/<spec-no>-<ad>` klasöründe, güncel `origin/main`'den açılan kendi dalında yürür.
  Spec numarası olmayan işte klasör adı, dal adının son bölümüdür. Bir oturum yalnız kendi worktree'sine yazar. Ana klasör yalnız bakılan kopyadır,
  orada iş yapılmaz. 0007 ana klasörde başladığı için orada biter.
- **Başlamadan önce.** İkinci işin planı onaya gelmeden dosya listesi, açık olan diğer işin planıyla karşılaştırılır ve sonuç plana yazılır:

  | Kesişme | Karar |
  |---|---|
  | Yok | Paralel yürür |
  | Yalnız ortak belgeler ya da bağlama dosyaları (`cmd/api` gibi) | Paralel yürür, sırayla birleşir |
  | Aynı modül ya da aynı davranış | İkincinin yapımı, ilki birleşene kadar başlamaz |
  | İkinci iş, ilkinin birleşmemiş koduna dayanıyor | İkincinin yapımı, ilki birleşene kadar başlamaz |

  Diğer işin planı henüz yoksa karşılaştırma, planı sonra yazılan işte yapılır.
- **Migrasyon.** Açık işlerden yalnız biri migrasyon yazar. Diğerinin de ihtiyacı çıkarsa o adım, ilki birleşene kadar bekler; migrasyon numarası
  ancak ondan sonra, güncel `origin/main`'e bakılarak verilir.
- **Yerel ortam.** İki uygulama aynı anda açık olabilir ve birbirini etkilemez:

  | | Birinci yer | İkinci yer |
  |---|---|---|
  | Tarayıcı adresi | `http://localhost:5173` | `http://127.0.0.1:5174` |
  | API portu | 8080 | 8081 |
  | Veritabanı | `scorecard` | `scorecard_2` |

  İş, başlarken boş olan yeri alır ve bitene kadar değiştirmez. Adresler bilerek farklıdır: tarayıcı çerezi porta göre ayırmaz, aynı adreste iki
  uygulama birbirinin oturumunu düşürür. Web uygulaması kendi API'sine bağlanır; hiçbir ayar verilmezse bugünkü adresler geçerlidir.
- **Veritabanı.** İki veritabanı aynı yerel PostgreSQL sunucusundadır. İkinci worktree'de `docker compose` çalıştırılmaz: iki klasör aynı compose projesi
  sayılır ve `down -v` diğerinin verisini silebilir.
- **Kurulum.** Belgede sırayla uygulanan kısa bir adım listesi vardır: worktree, paketler, `.env`, veritabanı, çalıştırma. `.env` dosyasını insan
  kopyalar ve yerine göre portu ve veritabanı adını değiştirir; ajan dosyanın içeriğini okumaz ve yazdırmaz.
- **Birleştirme.** İşler `main`'e tek tek, PR ile girer; birleştiren insandır. Biri birleşince açık kalan iş `origin/main`'i kendi dalına
  birleştirir (rebase yok) ve tam kontrolü yeniden koşar. İki tam kontrol yerelde aynı anda koşulmaz.
- **Numaralar.** Spec ve ADR numarası dosyaya yazılmadan önce `./scripts/number` ile ayrılır; elle verilmez.
- **Kapanış.** PR birleşince ya da işten vazgeçilince worktree ve işin yerel verisi, insanın onayıyla kaldırılır. Kaydedilmemiş ya da gönderilmemiş
  değişiklik varsa ajan önce onu gösterir ve silmez.
- **Kalıcılık.** Kuralın tek metni `docs/working-rules.md`'dedir; `docs/git.md` ona gönderme yapar, gerekçesi bir ADR'dedir.

## User experience
none — no user interface

## Constraints & out of scope
- Sensitive area: none. Uygulamanın yetki, oturum ve para davranışı değişmez.
- ANEW'in değişmez kuralları (`AGENTS.md`), onay kapıları, PR zorunluluğu ve birleştirmenin insanda olması (ADR 0002) aynı kalır.
- Kod değişikliği yalnız web geliştirme sunucusunun API adresini ayarlanabilir yapmaktır. Üretim derlemesi değişmez.
- `scripts/` altındaki dosyalar değişmez (`/upgrade` ile çakışır). Sınır bu yüzden araçla zorlanmaz; ajan `git worktree list` ile bakar.
- Bu iş yürürken 0007'nin sürdüğü ana klasöre yazılmaz.
- Kapsam dışı: kurulum betiği (liste zahmetli çıkarsa ayrı iş), ikiden fazla paralel iş, migrasyon numarası çakışmasını yakalayan denetim, uzak
  ya da bulut çalışma ortamı.
- Split: tek spec, 10 kriter; tek bir çalışma kuralını anlatır, bölünmesi önerilmedi.

## Acceptance criteria
- [x] AC-1 — `docs/working-rules.md` iki iş sınırını, neyin iş sayıldığını, işin ne zaman başlayıp bittiğini, üçüncü iş istenince ne yapılacağını ve
  acil olay istisnasını yazar.
- [x] AC-2 — Belge worktree'nin yerini, `origin/main`'den açıldığını, oturumun yalnız kendi worktree'sine yazdığını ve ana klasörde iş yapılmadığını yazar.
- [x] AC-3 — Dört satırlık kesişme tablosu belgededir ve karşılaştırma sonucunun plana yazılmasını ister.
- [x] AC-4 — Belge açık işlerden yalnız birinin migrasyon yazdığını ve diğerinin ne zaman numara alacağını yazar.
- [x] AC-5 — İki uygulama aynı anda, tablodaki adres, port ve veritabanlarıyla çalışır. Aynı tarayıcıda ikisine de giriş yapılır; sayfalar yenilenince iki
  oturum da açık kalır ve birinde eklenen kayıt diğerinde görünmez.
- [x] AC-6 — Hiçbir ayar verilmezse web uygulaması bugünkü gibi 5173'te açılır ve 8080'deki API'ye bağlanır.
- [x] AC-7 — Kurulum listesi temiz bir worktree'de baştan sona uygulanınca uygulama açılır. Liste `.env`'i insanın kopyaladığını ve ikinci worktree'de
  `docker compose` çalıştırılmayacağını nedeniyle yazar.
- [x] AC-8 — Belge sırayla birleştirmeyi, açık kalan işin `origin/main`'i birleştirip tam kontrolü yeniden koşmasını ve kapanış adımlarını, kaydedilmemiş ya
  da gönderilmemiş değişikliğin korunması dahil, yazar.
- [x] AC-9 — `docs/git.md` kurala gönderme yapar, ADR kabul edilmiştir ve hiçbir proje belgesi kuralla çelişmez.
- [x] AC-10 — Korunan: `AGENTS.md`'nin değişmez kuralları ve onay kapıları aynıdır; `internal/`, `cmd/`, `migrations/` ve `scripts/` altında hiçbir dosya değişmez.

## Definition of Done
- [x] Every acceptance criterion mapped to proof (test or reproducible observation)
- [x] `scripts/check` green
- [x] Independent review done; real findings fixed, noise rejected with written rationale, deferred ones in `specs/backlog.md`
- [x] Docs / ADRs updated if behavior or architecture changed
- [x] Spec moved to `specs/done/` (it becomes immutable there)

## Scorecard (fill at ship — honest numbers make the process improvable)
| Metric | Value |
|---|---|
| Spec revisions | 1 (ilk taslak onaylandı; plan 2 denetim turu gördü) |
| Fix rounds | 1 (1 review, 1 VERIFY turu) |
| Review findings: real / noise / deferred | 3 / 0 / 1 (VERIFY: 0 / 0 / 0) |
| Regressions introduced | 0 bilinen |
| Bugs escaped to production | 0 (ship anında) |
