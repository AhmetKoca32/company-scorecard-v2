# ADR 0009 — En çok iki paralel iş, her biri kendi worktree'sinde

- Status: Accepted
- Date: 2026-12-27

## Context
Bir iş inceleme ya da onay beklerken ikincisi ilerleyebilsin isteniyor. Tek klasörde bu, iki oturumun aynı dosyalara, aynı veritabanına ve aynı
portlara yazması demektir. 0007 ile 0009 aynı anda yürürken bu ihtiyaç görüldü. ANEW paralel iş konusunda kural koymaz; bu karar bir ANEW metnini
daraltmaz, boşluğu doldurur (spec 0009).

## Decision
- **En çok iki iş** aynı anda açıktır; her iş kendi worktree'sinde, dalında ve oturumunda yürür. Ana klasörde iş yapılmaz.
- **Açık işlerden yalnız biri migrasyon yazar.** Diğerininki, ilki birleşene kadar bekler.
- **İşler `main`'e sırayla girer.** Biri birleşince açık kalan iş `origin/main`'i alır ve tam kontrolü yeniden koşar. Birleştiren insandır (ADR 0002).

İki işin yerel ortamı adres, port ve veritabanıyla ayrılır; PostgreSQL sunucusu ortaktır. Adımların tek metni `docs/working-rules.md` 5. bölümdür.
Kural 0009 birleşince geçerli olur; 0007 ve 0009 ana klasörde bitti, bu iki iş geçiş istisnasıdır.

## Consequences
- Kazanç: bekleme süresi ikinci işe harcanır; iki iş birbirinin dosyasını, verisini ve tarayıcı oturumunu bozmaz.
- Maliyet: ikinci iş için elle kurulum (paketler, `.env`, veritabanı) ve kapanış; ikinci birleşen için bir tam kontrol daha. Migrasyon isteyen iki iş
  gerçekte tam paralel yürümez.
- Risk: sınır araçla zorlanmaz, ajan uymazsa aşılabilir. Yer, worktree'nin kilit notunda durur; not yazılmazsa yeni oturum insana sorar.
- `API_PORT` artık web geliştirme sunucusunun hedefini de belirler. Üretim derlemesi etkilenmez.
- `AGENTS.md` ve `docs/git.md`'ye birer gönderme cümlesi eklendi; `/upgrade` aynı dosyayı değiştirirse elle birleştirilir.

## Alternatives considered
- **Tek klasörde dal değiştirmek:** kurulum istemez, ama iki oturum aynı anda çalışamaz ve kaydedilmemiş değişiklikler karışır.
- **İkinci klon:** dosyaları ayırır, ama dallar ve açık işler tek yerden görünmez; worktree aynı ayrımı ortak depo ile verir.
- **İkinci yere ayrı compose projesi:** veriyi daha sert ayırır, ama ikinci bir sunucu, port ve hacim ister; ayrı veritabanı yeterlidir.
- **Kurulum betiği:** adımları kısaltır, ama liste denenmeden neyin otomatikleşeceği bilinmez; liste zahmetli çıkarsa ayrı iş olur.
- **Sınırı araçla zorlamak:** `scripts/` ANEW'in dosyalarıdır ve `/upgrade` ile çakışır; bir kez aşılmadan bu bedel ödenmez.

## Revisit triggers
- Sınır bir kez aşılırsa ya da iki işin migrasyon numarası çakışırsa: denetim yazılır.
- Kurulum listesi zahmetli çıkarsa: kurulum betiği.
- Ekibe ikinci bir geliştirici katılırsa: sınır ve yer sayısı yeniden tartılır.
