# ADR 0005 — Karnenin kimlik bilgisine portla ulaşması ve `organizations` için RLS

- Status: Accepted
- Date: 2026-12-26

## Context
Karne ekranının başlığı kullanıcı adını, rolünü, şirket adını ve şirketin saat dilimini ister (spec 0004). Bu veri `identity` modülünündür.
`docs/architecture.md` kural 4 başka modülün yalnız `app` paketine, kural 6 ise `scorecard`'ın yalnız okumasına izin verir. Ayrıca çalışma rolü
`organizations` tablosunu hiç okuyamıyordu: ADR 0004 onu "RLS dışında" sayar, 0003 migrasyonu da yetki vermez.

## Decision
`scorecard/app` kendi `Headers` portunu tanımlar; `scorecard/infra` onu `identity/app.Service.Header` ile, yalnız o yöntemi içeren dar bir arayüz
üzerinden uygular. `scorecard/http`, kimlik doğrulamayı ve oturumdaki kullanıcıyı dışarıdan verilen iki işlevle alır; bağlama `cmd/api`'dedir.
Kural 6, `scorecard`'ın başka modülden kullanabileceği adların izin listesiyle sınanır.

`organizations` tablosuna RLS eklenir (`id = public.app_tenant_id()`, yalnız select) ve çalışma rolüne yalnız `id`, `name`, `timezone` sütunları açılır.
**Bu, ADR 0004'ün "RLS dışında kalanlar" listesinden `organizations`'ı çıkarır;** 0004'ün geri kalanı geçerlidir. `CheckRuntimeRole` bu tabloyu da denetler.

## Consequences
- Kazanç: uçtan uca testler üretimdeki bağdaştırıcıyı kullanır; `scorecard` kimliğin yazan komutlarına ulaşamaz. Başka kurumun adı bir sorgu hatasında
  bile görünmez. Üçüncü bir `SECURITY DEFINER` istisnası gerekmez.
- Maliyet: her yeni okuma için bir port, bir bağdaştırıcı ve izin listesine bir ad gerekir. `organizations`'a eklenen sütun, bir migrasyon yetki verene
  dek okunamaz; `select *` 42501 verir.
- Kalan risk: izin listesi adlara bakar; yalnız standart tiplerle yazılmış dar bir arayüz ondan kaçar (`docs/architecture.md`).

## Alternatives considered
- **Bağdaştırıcı `cmd/api` içinde:** `package main` içe aktarılamadığı için uçtan uca testler onun bir kopyasını sınardı.
- **Üçüncü bir `SECURITY DEFINER` fonksiyonu:** RLS istisnalarını artırırdı; tenant bağlamı zaten kurulu olduğu için gereksiz.
- **Tablo bazlı `select` yetkisi:** `created_at` ve ileride eklenecek her sütunu da açardı; 0003'ün "çalışma rolü kurumları okuyamaz" testini kırardı.
- **Başlık bilgisini giriş yanıtından almak:** yenilenen oturumda şirket adı yok; rol ve ad da eskiyebilirdi.

## Revisit triggers
- `scorecard` üçüncü bir modülden okumaya başlarsa (port sayısı ve sorgu sayısı yeniden değerlendirilir).
- Kurum ayar ekranı gelirse (çalışma rolüne `organizations` üzerinde yazma yetkisi ve politikası gerekir).
