# ADR 0004 — Tenant izolasyonu: RLS ve iki veritabanı rolü

- Status: Accepted; işlem girişlerine `tenant.Atomically` eklendi ([ADR 0010](0010-one-transaction-across-modules.md))
- Date: 2026-12-20

## Context
Spec 0003 (tenant bağlama ve veri izolasyonu), başka kurumun verisinin uygulamadaki bir filtre hatasında bile görünmemesini
veritabanı düzeyinde ister (`docs/domain.md` I-1, `docs/architecture.md`). PostgreSQL satır bazlı güvenliği (RLS) **tablo sahibine ve
süper kullanıcıya uygulanmaz**; `FORCE ROW LEVEL SECURITY` sahibi bağlar ama süper kullanıcıyı ve (sahip olarak çalışan) `SECURITY
DEFINER` fonksiyonlarını da bağlayacağı için bilinçli istisnaları imkânsız kılar. Çalışma zamanı rolü sahip olursa ya da süper kullanıcı
olursa RLS sessizce hiçbir şey yapmaz; bu hata görünmez.

## Decision
İki rol kullanılır. **`scorecard`** (sahip) şemayı yaratır, migrasyonları ve `cmd/setup` aracını koşar, `SECURITY DEFINER`
fonksiyonlarının sahibidir. **`scorecard_app`** (çalışma zamanı) tabloları taşımaz, süper kullanıcı değildir, `BYPASSRLS` yoktur; yalnız
tablo bazında açık verilmiş en az yetkiyle çalışır (`alter default privileges` kullanılmaz: yeni tablo, bir migrasyon yetki verene dek
hiçbir şey alır). `users` üzerindeki politika `organization_id = public.app_tenant_id()` der; `app_tenant_id()` işlem yerel
`app.tenant_id` ayarını okur, kurulu değilse NULL döner ve hiçbir satır eşleşmez. Ayar yalnız `tenant.WithTx` / `tenant.Bind` ile
(`set_config(…, true)`) kurulur, değeri oturum satırından gelir, istekten asla. `api` başlarken çalışma havuzunu `CheckRuntimeRole` ile
denetler (süper kullanıcı, `BYPASSRLS`, `users` sahibi ya da bunların üyesi, RLS kapalı ya da politikasız ise kalkmaz); `setup`
`CheckAdminRole` ile sahibin URL'sini ister. Dağıtım iki URL taşır: `DATABASE_URL` (çalışma zamanı) ve `MIGRATE_DATABASE_URL` (sahip).

**RLS'in iki belgelenmiş istisnası**, ikisi de `SECURITY DEFINER`, `search_path = pg_catalog, pg_temp`, şema nitelikli adlar,
`revoke all … from public`, yalnız `scorecard_app`'e `execute`:
1. `identity_login_lookup(email)`: bağlam kurulmadan önce yapılan tek okuma; giriş için gereken sütunları döner, başka tabloya
   uzanmaz (spec 0003 Requirement 6).
2. `identity_is_foreign_user(uuid)`: bir 404'ü "başka kuruma ait" diye sınıflandırır (yalnız olay günlüğü için); yalnız boolean döner,
   kurumu `app_tenant_id()`'den içeride okur, bağlamsız çağrıda `false` döner (`<>` kullanılır, `IS DISTINCT FROM` değil).

RLS dışında kalanlar: `sessions`, `refresh_tokens`, `login_throttles`, `event_log`, `organizations`. Bunlar bağlamı türeten ya da
bağlam öncesi yazılan kimlik altyapısıdır ve 256 bit gizli özetle anahtarlıdır; bir katalog testi `organization_id`/`tenant_id` sütunlu
her tablonun ya RLS'li ya da gözden geçirilmiş izin listesinde olmasını zorlar.

## Consequences
- Kazanç: bir sorgu şirket koşulunu unutsa bile ya da bir uygulama hatası olsa bile `users` başka kurumun satırını vermez; yanlış
  rol yapılandırması servisi **başlatmaz**, izolasyonu sessizce kapatmaz.
- Maliyet: iki bağlantı bilgisi ve rolü yönetmek gerekir; rolü yaratmak dağıtım adımıdır (geliştirmede `deploy/initdb/01-roles.sh`).
  Rol yoksa migrasyon 0002 açık bir hatayla durur. Oturum okumaları istek başına bir ek işlem yapar (önce `sessions`, sonra tenant'a
  bağlı `users`).
- **Kalan riskler:** (a) fonksiyonlar sahip yetkisiyle koşar; **üretimde sahip rol süper kullanıcı olmamalıdır** (test düzeneğinde sahip
  süper kullanıcıdır, bu yüzden süper kullanıcı olmayan sahiple ayrıca sınanır). (b) Çalışma rolü `set_config` ile başka kurumu kendisi
  kurabilir: ele geçirilmiş bir çalışma rolü kimlik bilgisi ya da SQL enjeksiyonu, bir kimliğin kurum üyeliğini öğrenebilir (HTTP
  üzerinden değil). (c) Yabancı erişim olayı bloklamayan sınırlı bir kuyrukla yazılır; süreç çökerse ya da kuyruk taşarsa olay kaybolur
  (sayılır, günlüğe yazılır). (d) Yabancı ve var olmayan kimlik aynı iş yapılarak yanıtlanır; bozuk biçimli kimlik hiç sorgu yapmadığı
  için daha hızlıdır, bu varlık sızdırmaz. (e) FK denetimleri RLS'i atlar (PostgreSQL böyle çalışır).

## Alternatives considered
- **Yalnız uygulama koşulu (RLS yok):** tek bir unutulmuş `WHERE` izolasyonu kırar; spec'in "veritabanı düzeyinde zorlanır" şartını
  karşılamaz.
- **`FORCE ROW LEVEL SECURITY` ve tek rol:** süper kullanıcıyı bağlamaz; sahip olarak çalışan definer fonksiyonlarını da bağlar ve giriş
  aramasını (bağlam öncesi) imkânsız kılar.
- **RLS yalnız test düzenek tablosunda:** gerçek `users` tablosu yalnız uygulama koşuluyla kalırdı; Intent zayıflardı.
- **Giriş için bir "bağlamsız" politika (`current_setting` bayrağı):** yanlış bir `SET` bütün tabloyu açardı; fonksiyon bunu dar bir
  yüzeye indirir.

## Revisit triggers
- RLS dışındaki bir tabloya iş verisi (teklif, iş, gelir) eklenirse (izin listesi ve politika kararı yeniden gözden geçirilir).
- Çok sayıda kurumda oturum okuma yükü ölçülürse (ek işlem önbellekle azaltılır).
- Olay günlüğü kaybı kabul edilemez hâle gelirse (kuyruk yerine kalıcı bir dış kuyruk).
- Rol yönetimi bir platforma taşınırsa (IaC) bu ADR'deki dağıtım adımı güncellenir.
