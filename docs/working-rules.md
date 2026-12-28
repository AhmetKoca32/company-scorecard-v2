# Çalışma kuralları

> Bu projenin oturum, bilinçli bozma, model ve paralel iş kuralları. Amaç: spec başına token maliyetini düşürmek, denetimi zayıflatmadan (spec 0008);
> iki işi birbirini bozmadan aynı anda yürütmek (spec 0009, bölüm 5).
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

> Plan <NNNN> onaylandı (@<sha>). <klasör> klasöründe yeni oturum aç ya da bu oturum zaten oradaysa sohbeti tümüyle boşalt, sonra şunu yaz: <komut>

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

## 5. Paralel iş ve worktree
Gerekçe ve bedel: `docs/decisions/0009-parallel-worktrees.md`.

### 5.1 Sınır
- Aynı anda en çok iki iş açıktır. Kendi dalı olan her çalışma iş sayılır: özellik, değişiklik, refactor, hata düzeltmesi ve küçük değişiklik.
- İş, worktree'si açılınca başlar; birleşince ya da insan vazgeçince biter. Onay bekleyen iş de açıktır.
- Ajan worktree açmadan önce `git worktree list` ile bakar. İki iş açıkken üçüncüsü istenirse worktree açmaz; açık işleri gösterir ve hangisinin
  bekleyeceğini sorar.
- Tek istisna canlı ortamdaki acil olaydır (`workflows/incident.md`): sınırı aşabilir.

### 5.2 Yer
- Her iş, deponun yanındaki `company-scorecard-v2-worktrees/<spec-no>-<ad>` klasöründe, güncel `origin/main`'den açılan kendi dalında yürür. Spec
  numarası olmayan işte klasör adı, dal adının son bölümüdür (`fix/BR-012-login` → `BR-012-login`).
- Bir oturum yalnız kendi worktree'sine yazar.
- İşin her oturumu (yapım, inceleme, VERIFY) o işin worktree klasöründe açılır; hazır mesaj (bölüm 1) klasörün yolunu yazar.
- Ana klasör yalnız bakılan kopyadır; orada iş yapılmaz.

### 5.3 Başlamadan önce
İkinci işin planı onaya gelmeden dosya listesi, açık olan diğer işin planıyla karşılaştırılır. Sonuç, planın `## Risks & open questions` bölümüne
bir madde olarak yazılır. Diğer işin planı henüz yoksa karşılaştırma, planı sonra yazılan işte yapılır.

| Kesişme | Karar |
|---|---|
| Yok | Paralel yürür |
| Yalnız ortak belgeler ya da bağlama dosyaları (`cmd/api` gibi) | Paralel yürür, sırayla birleşir |
| Aynı modül ya da aynı davranış | İkincinin yapımı, ilki birleşene kadar başlamaz |
| İkinci iş, ilkinin birleşmemiş koduna dayanıyor | İkincinin yapımı, ilki birleşene kadar başlamaz |

### 5.4 Migrasyon
- Açık işlerden yalnız biri migrasyon yazar.
- Diğerinin de ihtiyacı çıkarsa o adım, ilki birleşene kadar bekler. Migrasyon numarası ancak ondan sonra, güncel `origin/main`'e bakılarak verilir.

### 5.5 Yerel ortam
| | Birinci yer | İkinci yer |
|---|---|---|
| Tarayıcı adresi | `http://localhost:5173` | `http://127.0.0.1:5174` |
| API portu | 8080 | 8081 |
| Veritabanı | `scorecard` | `scorecard_2` |

- **Yer seçimi.** İş, başlarken boş olan yeri alır ve bitene kadar değiştirmez. Yer, worktree'nin kilit notunda durur: `git worktree lock --reason "yer 2" <klasör>`.
  Yeni oturum onu `git worktree list --porcelain` ile okur. Listenin ilk satırı ana klasördür; iş sayılmaz ve yer tutmaz. Notu olmayan başka bir
  worktree varsa yer varsayılmaz, insana sorulur. `.env` okunmaz; dinlenen porta bakılarak da karar verilmez, çünkü uygulaması kapalı iş de yerini tutar.
  İki yer doluyken açılan acil olay işi yer almaz (kilit notu `"yer yok"`); uygulaması gerekiyorsa hangi yerin boşaltılacağı insana sorulur.
- **Adresler bilerek farklıdır.** Tarayıcı çerezi porta göre ayırmaz: aynı adreste açılan iki uygulama birbirinin oturumunu düşürür. Birinci yere
  yalnız `localhost`, ikinciye yalnız `127.0.0.1` yazılır.
- **Terminal.** Her yer kendi temiz terminallerinde çalışır: kabukta kalan `API_PORT`, `.env`'dekinin önüne geçer. Web, API'nin portunu worktree'nin
  kökündeki `.env`'den okur; ayar yoksa 8080'e bağlanır.
- **Veritabanı.** İki veritabanı aynı yerel PostgreSQL sunucusundadır. İkinci worktree'de `docker compose` çalıştırılmaz: iki klasör aynı compose
  projesi sayılır. `down -v` iki işin de verisini siler; başka bir iş açıkken hiçbir klasörden çalıştırılmaz.
  API açılışta `role scorecard_app does not exist` derse, başka bir iş açıkken iletideki `down -v` uygulanmaz; rolü insan elle yaratır
  (`CREATE ROLE` komutu `deploy/initdb/01-roles.sh` başındadır, parola `.env`'deki `DATABASE_URL` ile aynıdır).

### 5.6 Kurulum
1 ve 2. adım ana klasörden, kalanı worktree'nin kökünden koşulur. Örnekler ikinci yer içindir; `<pg>` PostgreSQL konteynerinin adıdır.

1. PostgreSQL açık mı bakılır. Kapalıysa insan var olanı açar: `docker start <pg>`. Hiç yoksa ana klasörden `docker compose -f deploy/compose.yml up -d`.
   ```sh
   docker ps -a --filter publish=5432
   ```
2. Worktree açılır ve yeri kaydedilir (birinci yerde `"yer 1"`):
   ```sh
   git fetch origin
   git worktree add --no-track -b <dal> ../company-scorecard-v2-worktrees/<ad> origin/main
   git worktree lock --reason "yer 2" ../company-scorecard-v2-worktrees/<ad>
   ```
3. Paketler: `npm --prefix web ci`
4. `.env` dosyasını **insan** kopyalar (ana klasördeki `.env`'den, yoksa `.env.example`'dan) ve düzenler. Ajan dosyanın içeriğini okumaz ve yazdırmaz.
   - İki yerde de: `AUTH_COOKIE_SECURE=false`; `LOG_HMAC_KEY` dolu.
   - Birinci yerde: `API_PORT=8080`, iki veritabanı adresinde (`DATABASE_URL`, `MIGRATE_DATABASE_URL`) ad `scorecard`.
   - İkinci yerde: `API_PORT=8081`, iki veritabanı adresinde ad `scorecard_2`.
5. Yalnız ikinci yerde veritabanı yaratılır. `scorecard_app` rolü sunucu genelindedir, yeniden yaratılmaz; şemayı API açılışta kurar.
   ```sh
   docker exec <pg> createdb -U scorecard scorecard_2
   ```
6. API ve web ayrı terminallerde açılır (birinci yerde web portu 5173):
   ```sh
   set -a; . ./.env; set +a; go run ./cmd/api
   ```
   ```sh
   npm --prefix web run dev -- --host 127.0.0.1 --port 5174 --strictPort
   ```
   Tarayıcıya birinci yerde `http://localhost:5173`, ikincide `http://127.0.0.1:5174` yazılır.
7. Veritabanı boşsa ilk kurum ve kullanıcı ayrı bir terminalde açılır. İlk komut kurumun kimliğini yazar; parola standart girdiden okunur.
   ```sh
   set -a; . ./.env; set +a
   go run ./cmd/setup org create --name "<kurum>"
   read -rs PAROLA; printf '%s\n' "$PAROLA" | go run ./cmd/setup user create --org <kurum-kimliği> --email <e-posta> --name "<ad>" --role owner; unset PAROLA
   ```

### 5.7 Birleştirme
- İşler `main`'e tek tek, PR ile girer; birleştiren insandır (`docs/decisions/0002-merge-stays-human.md`).
- Biri birleşince açık kalan iş `git fetch origin` ve `git merge origin/main` ile güncel `main`'i kendi dalına alır (rebase yok) ve tam kontrolü yeniden koşar.
- İki tam kontrol yerelde aynı anda koşulmaz.
- Spec ve ADR numarası, dosyaya yazılmadan önce `./scripts/number` ile ayrılır; elle verilmez (`docs/git.md`).

### 5.8 Kapanış
PR birleşince ya da işten vazgeçilince worktree ve işin yerel verisi kaldırılır.

1. Worktree'de kaydedilmemiş ve gönderilmemiş değişikliğe bakılır. Çıktı varsa ajan önce onu gösterir, durur ve silmez.
   ```sh
   git status --short
   git log --oneline HEAD --not --remotes
   ```
   Squash ile birleşip uzak dalı silinen işin commit'leri de gönderilmemiş görünür: birleşen PR'ın aynı commit'leri taşıdığı insana gösterilir.
2. İnsanın onayı alınır. Sonrakiler onaydan sonra, sırayla yapılır.
3. Bu işin API'si ve web'i durdurulur.
4. İkinci yerde veritabanı silinir: `docker exec <pg> dropdb -U scorecard scorecard_2`. Birinci yerde `scorecard` kalır; vazgeçilen iş ona migrasyon
   uyguladıysa sıfırlanıp sıfırlanmayacağı insana sorulur.
5. Ana klasörden, zorlamadan (`--force` yok) kaldırılır:
   ```sh
   git worktree unlock ../company-scorecard-v2-worktrees/<ad>
   git worktree remove ../company-scorecard-v2-worktrees/<ad>
   ```
