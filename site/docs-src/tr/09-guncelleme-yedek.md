---
id: updates
title: Güncelleme, yedek ve geri dönüş
nav: Güncelleme, yedek, geri dönüş
description: Bekci'yi güvenle güncelleyin, sürümünü sabitleyin, otomatik yedekleri bulun, yedekleri sunucu dışına kopyalayın, geri yükleyin ve gerekirse eski sürüme dönün.
section: Bakım ve başvuru
order: 9
slug: guncelleme-yedek
---

## Sürüm etiketleri {#surum-etiketleri}

Bekci imajları Docker Hub'da [`kadirsungurlu/bekci`](https://hub.docker.com/r/kadirsungurlu/bekci/tags) adıyla (aynısı `ghcr.io/kadirsungurlu/bekci` adıyla GitHub Container Registry'de) amd64 ve arm64 için yayınlanır. Docker Hub'a yalnızca yayınlanmış sürümler gider; geliştirme derlemeleri (commit kısa kodu) yalnızca GHCR'dedir:

| Etiket | İçerik | Ne zaman |
|---|---|---|
| `latest` | En son yayınlanmış kararlı sürüm | Her zaman son kararlı sürümü istiyorsanız |
| `postgres` | Kullanımdan kalkıyor: son kararlı sürüm, gömülü PostgreSQL 18 | Yalnız var olan gömülü kurulumlar |
| `1.0.0`, `1.0` | Belirli bir sürüm | Sürümü sabitlemek ve geri dönmek için (önerilen) |
| `1.0.0-postgres`, `1.0-postgres` | Kullanımdan kalkıyor: belirli bir sürüm, gömülü PostgreSQL | Yalnız var olan gömülü kurulumlar |
| `ghcr.io/kadirsungurlu/bekci:2718268`, `…:postgres-2718268` | Belirli bir geliştirme derlemesi (commit kısa kodu); yalnızca GHCR'de, ana dalın her derlemesinde | Günlükte gördüğünüz bir geliştirme derlemesine dönmek için |

`1.0` gibi iki parçalı etiketler o serinin en son yamasını izler (ör. `1.0.1` çıkınca `1.0` onu gösterir).

> [!IMPORTANT]
> SQLite ya da gömülü PostgreSQL'den varsayılan kuruluma geçmek için etiketi değiştirmek yetmez; [Veritabanı ve taşıma](/docs/veritabani/) rehberini izleyin.

## Sürüm notları {#surum-notlari}

### 1.11.0 {#surum-1-11-0}

- **300'den fazla yeni izleyici türü:** çoğu deneyseldir; formda "Deneysel" rozetiyle görünür. Liste ve anlamı: [Deneysel tipler](/docs/ilk-adimlar/#deneysel).
- **Diğer yenilikler:** çok adımlı API denetimi, gelen uyarılar, olay birleştirme, toplu kesinti özeti, komut paleti, TV ekranı, iOS bildirimleri. Tam liste [GitHub'daki sürüm notunda](https://github.com/kadirsungurlu/bekci/releases/tag/v1.11.0).
- **Yükseltme:** veritabanı şeması 57'den 122'ye geçer, işlem saniyeler sürer. PostgreSQL'de otomatik migration yedeği alınmaz; önce [`pg_dump` ile döküm alın](#harici-postgresql). Eski ajan yeni panelle çalışır.
- **Geri dönüş:** şema yükseldikten sonra 1.10.0 açılmaz. Yükseltme öncesi dökümü [geri yükleyin](#harici-postgresql), sonra 1.10.0 etiketini kullanın; dökümden sonraki veri kaybolur.

### 1.8.0 {#surum-1-8-0}

- **Canlı topoloji yenilendi:** sorun çizelgesi; sunucu, kontrol noktası, kanal ve monitör sütunları; ilişki görünümü, arama, gruplama, klavye kullanımı ve telefon görünümü. Bkz. [Canlı topoloji](/docs/ilk-adimlar/#topoloji).
- **Monitör ile sunucu bağı:** monitör formunda [Çalıştığı sunucu](/docs/ilk-adimlar/#calistigi-sunucu) alanı.
- **Üst bilgi alanları:** kontrol noktalarına ve sunuculara rol, bölge, sağlayıcı ve kod yazılabilir.
- **Kanal teslim sayaçları:** son gönderim, son hata ve saatlik gönderim sayısı.
- **Yükseltme:** veritabanı şeması 47'den 50'ye geçer, işlem saniyeler sürer. Önce yedek alın; PostgreSQL'de otomatik migration yedeği alınmaz. Eski ajan yeni panelle çalışır. Şema yükseldikten sonra 1.7.0 açılmaz; geri dönmek için yükseltme öncesi dökümü geri yükleyin, sonra eski etiketi kullanın.

Önceki sürümler: [GitHub'daki sürümler](https://github.com/kadirsungurlu/bekci/releases).

## Güncellemeden önce {#once}

1. **Yedek alın.** Aşağıdaki [tam yedek](#tam-yedek) en güvenlisidir. SQLite kullanıyorsanız Bekci veritabanı yapısını değiştiren güncellemelerden önce kendisi de yedek alır ([otomatik yedekler](#otomatik-yedekler)).
2. **Sürüm notlarına bakın:** [GitHub'daki sürümler](https://github.com/kadirsungurlu/bekci/releases).

## Güncelleme {#guncelleme}

:::tabs key=kurulum label="Kurulum yolu"
@tab Docker Compose
```bash
cd /opt/bekci
docker compose pull
docker compose up -d
```

[Caddy'li kurulumda](/docs/kurulum/caddy/) da komutlar aynıdır.
@tab docker run
```bash
docker pull kadirsungurlu/bekci:latest
docker stop bekci && docker rm bekci
```

Ardından konteyneri ilk kurulumdaki `docker run` komutuyla (aynı `-v bekci-data:/data` ve `-e` değerleriyle) yeniden başlatın ([Docker rehberi](/docs/kurulum/docker/#base-url)).
@tab Coolify
Uygulamanın sayfasında **Redeploy** (ya da **Deploy**) düğmesine basın. Sabit bir sürüm kullanıyorsanız önce etiketi yeni sürümle değiştirin ([Coolify rehberi](/docs/kurulum/coolify/#guncelleme)).
:::

> [!CHECK]
> Günlükte yeni bir başlama satırı görmelisiniz (`docker compose logs bekci | grep "Bekci başladı"`). `sürüm=` alanı çalışan sürümdür (ör. `1.3.0`; GHCR commit imajlarında kısa kod, ör. `2718268`); güncellemeden sonra değişmiş olmalı:
>
> ```text
> level=INFO msg="Bekci başladı" sürüm=… adres=:8080 veri=/data
> ```
>
> Veritabanı yapısı değiştiyse hemen üstünde `msg="migration öncesi yedek alındı"` ve `msg="migration uygulandı"` satırları da olur.

## Sürümü sabitleme {#surum-sabitleme}

`latest` etiketi her `pull` komutunda en yeni sürümü getirir. Güncellemenin ne zaman yapılacağına siz karar vermek istiyorsanız belirli bir sürüm etiketi kullanın:

- **Docker Compose:** `docker-compose.yml` dosyasında `image: kadirsungurlu/bekci:latest` satırını `image: kadirsungurlu/bekci:⟦1.0.0⟧` yapın.
- **Caddy'li kurulum:** `/opt/bekci/.env` dosyasında `UPTIME_TAG=⟦1.0.0⟧` yazın (gömülü PostgreSQL için `1.0.0-postgres`).
- **Coolify:** **Tag** alanına `1.0.0` yazın.

Yeni sürüme geçmek için etiketi değiştirip `docker compose up -d` çalıştırın (Coolify'da yeniden dağıtın).

## İmajı doğrulama {#imaj-dogrulama}

1.11.0 ve sonraki sürüm imajları yayın sırasında [cosign](https://docs.sigstore.dev/) ile imzalanır (anahtarsız: imza GitHub Actions kimliğine bağlıdır ve Sigstore günlüğüne yazılır). İmajlarda SBOM ve SLSA provenance kaydı da vardır. Çekeceğiniz imajın bu depodaki yayın iş akışından çıktığını şöyle doğrularsınız:

```sh
cosign verify kadirsungurlu/bekci:⟦1.11.0⟧ \
  --certificate-identity-regexp '^https://github.com/kadirsungurlu/bekci/\.github/workflows/imajlar\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Komut başarılıysa imzayı ve imaj özetini (`sha256:...`) yazar. Tam sabitleme isterseniz Compose dosyasında etiket yerine bu özeti kullanabilirsiniz: `image: kadirsungurlu/bekci@sha256:⟦...⟧`. Aynı yöntem veritabanı imajı için de geçerlidir (`docker buildx imagetools inspect timescale/timescaledb:2.31.0-pg18` özeti gösterir).

## Otomatik yedekler {#otomatik-yedekler}

Bekci iki tür yedeği kendisi alır. İkisi de veri biriminin içinde, `/data/backups/` klasöründedir.

| Yedek | Dosya adı | Ne zaman |
|---|---|---|
| Gece yedeği (SQLite) | `uptime-2026-09-28.db` | Günde bir kez, saat 03:00'ten (`TZ` saat dilimine göre) sonra; varsayılan olarak son 7 tanesi tutulur. Bekci 03:00'ten sonra başlatıldıysa o günün yedeği birkaç dakika içinde alınır |
| Gece yedeği (PostgreSQL) | `uptime-2026-09-28.dump` | Aynı şekilde, `pg_dump` biçiminde |
| Güncelleme öncesi yedek (SQLite) | `pre-migrate-v16-to-v17-20260928-030000.db` | Yeni sürüm veritabanı yapısını değiştirecekse, değiştirmeden hemen önce |

- Kaç gece yedeği tutulacağını **Ayarlar → Genel → Gece yedeği sayısı** ile değiştirebilirsiniz (0 gece yedeğini kapatır).
- Güncelleme öncesi yedek alınamazsa (ör. disk dolu) güncelleme uygulanmaz ve Bekci açılmaz; yer açınca açılır. Bu dosyalar kendiliğinden silinmez; eski olanları elle silebilirsiniz.
- **PostgreSQL** kullanıyorsanız gece yedeği imajdaki `pg_dump` ile `/data/backups` altına yazılır. TimescaleDB dökümünü geri yüklemek için [ek adımlar](/docs/veritabani/#yedek) gerekir.

Yedekleri listelemek için:

```bash
docker exec bekci ls -la /data/backups
```

Konteynerin adı Compose kurulumunda `bekci-bekci-1`'dir; ya da `/opt/bekci` içindeyken `docker compose exec bekci ls -la /data/backups`.

> [!WARNING] Yedekler sunucu dışına da kopyalanmalı
> Otomatik yedekler aynı diskte durur: sunucu ya da disk giderse yedekler de gider. Düzenli olarak başka bir yere kopyalayın.

## Yedekleri sunucu dışına kopyalama {#disari-kopyalama}

Yedek klasörünü konteynerden sunucuya kopyalayın:

```bash
cd /opt/bekci
docker compose cp bekci:/data/backups ./bekci-yedekler
```

(`docker run` kurulumunda: `docker cp bekci:/data/backups ./bekci-yedekler`.)

Sonra **kendi bilgisayarınızdan** sunucudan indirin:

```bash
scp -r ⟦root@SUNUCU-IP⟧:/opt/bekci/bekci-yedekler ./
```

Bu adımları bir cron işiyle ya da yedekleme aracınızla (restic, rsync, sağlayıcınızın yedekleme hizmeti…) otomatikleştirmenizi öneririz.

### Tam yedek (tüm veri birimi) {#tam-yedek}

Veritabanıyla birlikte tüm veri birimini tek bir dosyaya almak için Bekci'yi kısa süreliğine durdurun (veritabanı açıkken kopyalanan dosya tutarsız olabilir):

```bash
cd /opt/bekci
docker compose stop bekci
docker run --rm -v bekci_bekci-data:/data -v "$PWD":/yedek alpine \
  tar czf /yedek/bekci-data-$(date +%F).tgz -C /data .
docker compose start bekci
```

Birim adı Compose kurulumunda `bekci_bekci-data`, `docker run` kurulumunda `bekci-data`'dır (`docker volume ls` ile görebilirsiniz). Komut `/opt/bekci/bekci-data-2026-09-28.tgz` gibi bir dosya oluşturur.

## Geri yükleme {#geri-yukleme}

:::tabs key=geri-yukleme label="Yedek türü"
@tab SQLite yedeğinden
Bir gece yedeğini ya da güncelleme öncesi yedeği geri yüklemek için:

```bash
cd /opt/bekci
docker compose exec bekci ls /data/backups          # dosya adını seçin
docker compose stop bekci
docker run --rm -v bekci_bekci-data:/data alpine sh -c \
  'cd /data && cp backups/⟦uptime-2026-09-28.db⟧ uptime.db && rm -f uptime.db-wal uptime.db-shm && chown 1000:1000 uptime.db'
docker compose start bekci
```

`uptime.db-wal` ve `uptime.db-shm` dosyaları eski veritabanına aittir; silinmeleri gerekir. `docker run` kurulumunda birim adı `bekci-data`, durdurma ve başlatma komutları `docker stop bekci` ve `docker start bekci`'dir.
@tab Tam yedekten (.tgz)
```bash
cd /opt/bekci
docker compose stop bekci
docker run --rm -v bekci_bekci-data:/data -v "$PWD":/yedek alpine sh -c \
  'find /data -mindepth 1 -delete && tar xzf /yedek/⟦bekci-data-2026-09-28.tgz⟧ -C /data'
docker compose start bekci
```

Bu, birimin mevcut içeriğini tamamen siler ve yedektekiyle değiştirir.
@tab Gömülü PostgreSQL
`postgres` imajında gece yedekleri `uptime-…dump` dosyalarıdır. Güncellemeden önce elle döküm alın:

```bash
docker exec ⟦bekci⟧ pg_dump -h /run/postgresql -U postgres --format=custom --file=/data/backups/elle.dump uptime
```

Geri yükleme, konteyner çalışırken:

```bash
docker exec ⟦bekci⟧ createdb -h /run/postgresql -U postgres uptime_yeni && \
docker exec ⟦bekci⟧ pg_restore -h /run/postgresql -U postgres --exit-on-error --no-owner -d uptime_yeni /data/backups/⟦uptime-2026-09-28.dump⟧ && \
docker exec ⟦bekci⟧ dropdb -h /run/postgresql -U postgres --force uptime && \
docker exec ⟦bekci⟧ psql -h /run/postgresql -U postgres -d postgres -c "ALTER DATABASE uptime_yeni RENAME TO uptime"
docker restart ⟦bekci⟧
```

Döküm önce `uptime_yeni` adlı boş bir veritabanına yüklenir; ancak hatasız biterse eskisinin yerine geçer. Bir adım hata verirse sonrakiler çalışmaz, mevcut veritabanınız yerinde kalır; `uptime_yeni` oluştuysa yeniden denemeden önce `docker exec ⟦bekci⟧ dropdb -h /run/postgresql -U postgres uptime_yeni` ile silin. Diskte iki kopyalık yer gerekir.

`pg_restore --clean` kullanmayın: yeni sürümün eklediği tablolar yerinde kalır, eski ve yeni veri karışır, sonraki güncellemede Bekci açılmayabilir. Eski sürüme dönüyorsanız son satırdaki `docker restart` komutunu çalıştırmayın; konteyneri durdurup aynı `/data` birimiyle eski etiketten (ör. `1.10.0-postgres`) yeniden oluşturun.
@tab Harici PostgreSQL {#harici-postgresql}
Gece yedeğine ek olarak `pg_dump` ile elle de yedek alabilirsiniz. [Docker Compose rehberindeki](/docs/kurulum/docker-compose/) kurulum için yedek:

```bash
cd /opt/bekci
docker compose exec -T db pg_dump -U bekci --format=custom bekci > bekci-$(date +%F).dump
```

Geri yükleme:

```bash
cd /opt/bekci
docker compose exec -T db pg_restore --list < ⟦bekci-2026-09-28.dump⟧ > /dev/null && echo OK
docker compose stop bekci
docker compose exec -T db dropdb -U bekci --force bekci
docker compose exec -T db createdb -U bekci bekci
docker compose exec -T db psql -U bekci -d bekci -c "CREATE EXTENSION IF NOT EXISTS timescaledb" -c "SELECT timescaledb_pre_restore()"
docker compose exec -T db pg_restore -U bekci --no-owner -d bekci < ⟦bekci-2026-09-28.dump⟧
docker compose exec -T db psql -U bekci -d bekci -c "SELECT timescaledb_post_restore()"
docker compose start bekci
```

İlk komut dökümün okunabildiğini denetler; `OK` yazmıyorsa devam etmeyin. Sonrası mevcut veritabanını siler ve dökümden yeniden kurar. TimescaleDB'de `pg_restore --clean` ya da `-j` kullanmayın: ölçüm geçmişi eksik kalır. TimescaleDB eklentisi olmayan PostgreSQL'de iki `psql` satırını atlayın. Eski sürüme dönüyorsanız son satırdan önce `image:` etiketini değiştirin ve `docker compose start` yerine `docker compose up -d` çalıştırın.
:::

> [!CHECK]
> Geri yüklemeden sonra panele girin: monitörleriniz yedeğin alındığı andaki hâliyle görünmeli.

### Ayarların JSON yedeği {#json-yedek}

**Ayarlar → Yedekle / Geri yükle → Yedeği indir**, monitörleri (konum ayarları kontrol noktası adıyla, SLA hedefleriyle), bildirim kanallarını, etiketleri, durum sayfalarını ve ayarları tek bir JSON dosyasına aktarır. Kontrol geçmişi, işlem kaydı, kontrol noktaları ve sunucular dahil değildir; geri yüklemede konumlar aynı adlı kontrol noktasına bağlanır, eşleşmeyenler not düşülerek atlanır. Bu dosyayı başka bir Bekci kurulumuna (SQLite ya da PostgreSQL fark etmez) aynı bölümdeki **Geri yükle** ile aktarabilirsiniz.

İki seçenek vardır:

- **Kullanıcıları dahil et:** hesaplar rolleri, e-postaları, müşteri kısıtları (monitörler ve etiket kuralları) ve **şifre özetleriyle** (bcrypt; şifrenin kendisi değil) dosyaya girer. Geri yüklemede kullanıcılar her zaman birleştirilir: var olan kullanıcı adı atlanır, yenisi eklenir ve eski şifresiyle giriş yapar. **2FA sırlarını da dahil et** seçilirse TOTP sırrı ve kurtarma kodu özetleri de taşınır; seçilmezse aktarılan kullanıcılar iki adımlı doğrulaması kapalı gelir. Değiştir modu kullanıcıları silmez; var olan kullanıcıların monitör/etiket kısıtları, sunucu ve kontrol noktası bildirim bağları, bakım pencerelerinin monitörleri ve etiketleri, durum sayfalarının webhook aboneleri, gelen uyarı adresleri ve sistem e-posta kanalı aynı adlı kayıtlara göre korunur. Bakım pencereleri dosyaya girer: monitörlerle dosyadaki kimlikleriyle, etiket ve sunucularla adlarıyla bağlanır; aynı başlık ve takvimde bir pencere zaten varsa eklenmez, kurulumda olmayan sunucu bağı atlanır ve önizlemede yazılır. Gelen uyarı adresleri taşınmaz (belirteç yalnız özeti olarak saklanır): yeni kurulumda yeni adres üretip gönderen sisteme verin. Durum sayfası webhook ve Slack aboneleri sayfayla birlikte, imza sırlarıyla dosyaya girer; sayfaya adresiyle (slug) bağlanır, sayfada aynı adres zaten varsa eklenmez. Alıcı taraf imzayı aynı sırla doğrulamaya devam eder. Oturumlar ve API anahtarları yedeğe girmez.
- **Durum sayfası aboneleri:** onaylı ve onay bekleyen e-posta aboneleri (onay/kayıt tarihi, dil) ve sayfanın abonelik ayarı yedeğe her zaman girer. Geri yüklemeden sonra eski e-postalardaki çıkış bağlantıları ve süresi dolmamış onay bağlantıları çalışmaya devam eder. Abonesiz eski yedekler sorunsuz yüklenir. Eski adla (`uptime-kadir`) alınmış yedekler de geri yüklenebilir.
- **Dosyayı şifrele:** dosya parola ile şifrelenir (Argon2id ile türetilen anahtar, AES-256-GCM). Şifreli dosya yine JSON'dur ama içerik okunamaz; geri yüklerken **Yedek şifresi** alanına aynı parolayı yazarsınız. Parolayı kaybederseniz yedek kullanılamaz. Şifrelenmemiş yedek bildirim token'larını, webhook imza sırlarını, SMTP şifrelerini ve (seçtiyseniz) şifre özetlerini açık hâlde içerir; güvenli bir yerde saklayın.

Komut satırından aynı yedek `curl -H "Authorization: Bearer upk_…" -X POST -d '{"users":true,"password":"…"}' https://⟦bekci.ornek.com⟧/api/export` ile alınabilir (`GET /api/export` kullanıcısız düz yedeği verir).

## Başka araçlardan içe aktarma {#ice-aktarma}

**Ayarlar → Yedekle / Geri yükle** sayfasında başka izleme araçlarından aktarma kartları vardır. Hepsi önce **Önizle** ile çalışır: neyin ekleneceği, neyin atlanacağı ve hangi değerin değiştirildiği satır satır listelenir; **İçe aktar** ancak önizlemeden sonra açılır. Aktarma hep birleştirme kipindedir: var olan izleyicileriniz silinmez. Aynı adlı izleyici denetlenmez; aynı aktarmayı iki kez yaparsanız izleyiciler iki kez eklenir. Etiketler adla eşleşir, var olan etiket kullanılır. Bildirim kanallarını aktarmadan sonra izleyicilere bağlayın.

**UptimeRobot:** UptimeRobot'ta **Integrations & API → API** bölümünden **Read-only API key** oluşturup karta yapıştırın. Anahtar kaydedilmez, yalnız o istekte kullanılır. Aktarılanlar:

- HTTP(S) ve anahtar kelime monitörleri (yöntem, temel kimlik bilgisi, özel başlıklar, anahtar kelimenin olmaması ve büyük/küçük harf ayarı dahil) → HTTP izleyicisi,
- ping → ping, port → TCP (HTTP, FTP, SMTP gibi hazır port türleri kendi port numarasıyla),
- heartbeat → push izleyicisi; **yeni push adresi** oluşturulur, cron işlerinizdeki UptimeRobot adresini yenisiyle değiştirin.

Duraklatılmış monitörler durdurulmuş eklenir. Kontrol aralığı Bekci'nin sınırları dışındaysa en yakın değere çekilir ve önizlemede not düşülür. Uyarı kişileri (alert contacts), bakım pencereleri, durum sayfaları ve geçmiş aktarılmaz; desteklenmeyen türler (ör. DNS, UDP) atlanır. En çok 5000 monitör okunur.

**Healthchecks.io:** Healthchecks'te proje ayarlarındaki **API Access** bölümünden bir API anahtarı (salt okunur yeterli) oluşturup karta yapıştırın; kendi Healthchecks kurulumunuz varsa **Kendi kurulumunuzun adresi** alanına onun adresini yazın (boşsa healthchecks.io). Her denetim bir push izleyicisi olur:

- basit zamanlamada **Period** kontrol aralığı, cron zamanlamasında cron ifadesi ve saat dilimi taşınır,
- **Grace** tolerans olur (Bekci'nin üst sınırını aşan değer düşürülür, not düşülür),
- açıklama ve etiketler taşınır, duraklatılmış denetimler durdurulmuş eklenir.

Bekci'nin çözemediği cron ifadeleri atlanır ve önizlemede gösterilir. Bildirim kanalları (integrations), ping geçmişi ve ping gövdesi filtreleri aktarılmaz. Her izleyiciye **yeni push adresi** verilir: işlerinizdeki `hc-ping.com/...` adresini Bekci'nin adresiyle değiştirin. Bekci push yolları Healthchecks ile uyumludur (`/start`, `/fail`, çıkış kodu), bu yüzden yalnız adres değişir.

**Better Stack Uptime:** Better Stack'te **Settings > API tokens** bölümünden bir takım API belirteci kopyalayıp **Better Stack'ten içe aktar** kartına yapıştırın; belirteç kaydedilmez. HTTP (durum, beklenen durum kodu), anahtar kelime ve anahtar kelime yokluğu monitörleri HTTP izleyicisine, ping ve TCP monitörleri karşılığına, heartbeat'ler push izleyicisine (süre ve tolerans ile) çevrilir. Aralık, zaman aşımı, beklenen durum kodları, yöntem, gövde, başlıklar, SSL doğrulama ve yönlendirme ayarı taşınır; duraklatılmışlar durdurulmuş eklenir. UDP, DNS, SMTP/IMAP/POP ve Playwright monitörleri atlanır ve önizlemede gösterilir; bildirim kuralları (on-call, eskalasyon), bölgeler, durum sayfaları ve geçmiş aktarılmaz. Heartbeat'ler **yeni push adresi** alır: işlerinizdeki Better Stack adresini Bekci'nin adresiyle değiştirin.

**Uptime Kuma:** Kuma'da **Ayarlar → Yedekle → Dışa aktar** ile aldığınız JSON dosyasını (Kuma 1.x) ya da veri klasöründeki `kuma.db` dosyasını yükleyin (en fazla 200 MB; `kuma.db`'yi Kuma durdurulmuşken kopyalayın). Monitörler, bildirim kanalları ve etiketler aktarılır; geçmiş, durum sayfaları ve bakım pencereleri aktarılmaz. Push adresleri korunur: cron işlerinde yalnız sunucu adını değiştirin.

Komut satırından aynı aktarma API anahtarıyla yapılabilir; `?dry_run=1` önizleme verir:

```bash
curl -H "Authorization: Bearer upk_…" -H "Content-Type: application/json" -X POST \
  -d '{"api_key":"⟦UPTIMEROBOT_ANAHTARI⟧"}' "https://⟦bekci.ornek.com⟧/api/import/uptimerobot?dry_run=1"
curl -H "Authorization: Bearer upk_…" -H "Content-Type: application/json" -X POST \
  -d '{"api_key":"⟦HC_ANAHTARI⟧","base_url":""}' "https://⟦bekci.ornek.com⟧/api/import/healthchecks?dry_run=1"
```

İzleyicileri hesap tablosuyla toplu eklemek için aynı sayfadaki **Toplu monitör (CSV)** kartını kullanın.

## Eski sürüme dönme {#geri-donus}

Yeni sürümde bir sorun çıkarsa eski sürümün etiketine dönebilirsiniz:

1. Döneceğiniz etiketi bulun: yayınlanan sürümler (ör. `1.0.0`) [Docker Hub'da](https://hub.docker.com/r/kadirsungurlu/bekci/tags) listelenir. Günlükteki eski `sürüm=` değeri yayınlanmış bir sürümse (ör. `1.2.0`) doğrudan etiket olarak kullanılır; bir geliştirme derlemesine (kısa kod, ör. `0ae7b6d`) dönmek için `ghcr.io/kadirsungurlu/bekci:0ae7b6d` (yalnızca GHCR).
2. **Yeni sürüm veritabanını yükselttiyse** (günlükte `migration uygulandı` satırı varsa) eski sürüm yeni veritabanını açamayabilir. Önce güncelleme öncesi yedeği [geri yükleyin](#geri-yukleme): SQLite'ta `pre-migrate-…db` dosyası, PostgreSQL'de güncellemeden önce `pg_dump` ile aldığınız döküm. Bu yedekten sonraki değişiklikler kaybolur.
3. Etiketi eski sürüme çevirip başlatın, ör. `image: kadirsungurlu/bekci:⟦1.0.0⟧` ve `docker compose up -d`.

## PostgreSQL ana sürüm yükseltmesi {#postgresql-yukseltme}

Bu bölüm yalnızca gömülü PostgreSQL'li `postgres` imajı içindir. Bekci'nin ileride PostgreSQL'in yeni bir ana sürümüne (ör. 18'den 19'a) geçmesi durumunda veri klasörü doğrudan açılamaz. Bu durumda konteyner başlamaz ve günlüğüne `HATA: PostgreSQL ana sürümü uyuşmuyor.` başlıklı, adım adım bir açıklama yazar. Özetle:

1. Konteyneri durdurun ve **eski** imaja (eski PostgreSQL sürümünü içeren etikete) dönün.
2. Eski imaj çalışırken yedek alın ve dosyayı sunucu dışına da kopyalayın:

   ```bash
   docker exec ⟦bekci⟧ pg_dump -h /run/postgresql -U postgres --format=custom --file=/data/backups/tasima.dump uptime
   ```

3. Konteyneri durdurun ve `/data/postgres` klasörünü silmek yerine yeniden adlandırın (ör. `/data/postgres-18-eski`).
4. Yeni imajı başlatın; boş bir veritabanı oluşur.
5. Yedeği geri yükleyip konteyneri yeniden başlatın:

   ```bash
   docker exec ⟦bekci⟧ createdb -h /run/postgresql -U postgres uptime_yeni && \
   docker exec ⟦bekci⟧ pg_restore -h /run/postgresql -U postgres --exit-on-error --no-owner -d uptime_yeni /data/backups/tasima.dump && \
   docker exec ⟦bekci⟧ dropdb -h /run/postgresql -U postgres --force uptime && \
   docker exec ⟦bekci⟧ psql -h /run/postgresql -U postgres -d postgres -c "ALTER DATABASE uptime_yeni RENAME TO uptime"
   docker restart ⟦bekci⟧
   ```

6. Her şey yolundaysa eski klasörü silin.

## Başka bir sunucuya taşıma {#tasima}

1. Eski sunucuda [tam yedek](#tam-yedek) alın ve dosyayı yeni sunucuya kopyalayın.
2. Yeni sunucuya Bekci'yi aynı yolla kurun, başlatmadan önce ya da durdurup yedeği [geri yükleyin](#geri-yukleme).
3. Alan adının DNS kaydını yeni sunucuya çevirin.

Adres aynı kaldığı için sunucu ajanları yeniden kurulmadan bağlanır: IP kilidi panelin değil, ajanın IP adresine bakar.
