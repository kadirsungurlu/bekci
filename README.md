<div align="center">

<img src="web/public/favicon.svg" width="64" height="64" alt="">

# Bekci

**Web siteleri, servisler ve sunucular için tek imajlık, hafif ve Türkçe izleme sistemi.**

[![Docker Hub](https://img.shields.io/docker/v/kadirsungurlu/bekci?sort=semver&label=docker&color=0d9488&logo=docker&logoColor=white)](https://hub.docker.com/r/kadirsungurlu/bekci)
[![Go 1.27](https://img.shields.io/badge/Go-1.27-0d9488?logo=go&logoColor=white)](go.mod)
[![Lisans](https://img.shields.io/badge/lisans-AGPL--3.0-475569)](LICENSE)
[![Platformlar](https://img.shields.io/badge/platform-amd64%20%7C%20arm64-475569)](https://hub.docker.com/r/kadirsungurlu/bekci/tags)
[![Veritabanı](https://img.shields.io/badge/veritaban%C4%B1-PostgreSQL%20%2B%20TimescaleDB-475569)](#ortam-değişkenleri)
[![Arayüz](https://img.shields.io/badge/aray%C3%BCz-T%C3%BCrk%C3%A7e%20%7C%20English-475569)](#neden)

**Türkçe** · [English](README.en.md)

[bekci.app](https://bekci.app) · İletişim: [me@kadir.app](mailto:me@kadir.app)

<img src="docs/ekran/monitorler.png" alt="Monitör listesi: durum, yanıt süresi, son 24 saatin uptime çubukları ve genel özet" width="100%">

</div>

**Bekci** (bekçi), Go ile yazılmış, Sade arayüzü olan izleme sistemi: web
siteleri ve servisler için uptime kontrolü ve sunucular için kaynak takibi.
Tek Docker imajı, PostgreSQL +
TimescaleDB; yüzlerce monitörde de hızlı kalacak şekilde tasarlanmıştır.

## Neden?

- **Tek imaj, tek konteyner** — arayüz, API, kontrol motoru ve ajan programları
  (Linux amd64/arm64, Windows amd64) aynı imajda; ek servis gerekmez.
- **Hafif** — 10 monitör ve 3 sunucuda ~15 MB RAM.
- **PostgreSQL + TimescaleDB** — varsayılan kurulum; ölçümler sıkıştırılır, grafikler
  özetlerden gelir. Düz PostgreSQL de çalışır (önerilmez); SQLite ve `:postgres`
  imajı kullanımdan kalkıyor, `uptime migrate` ile taşınır.
- **Güvenli ajanlar** — token'lar özet (hash) olarak saklanır, IP kilidi, SHA-256
  ile doğrulanan ve kendiliğinden güncellenmeyen sabit sürüm.
- **Telefonda uygulama gibi (PWA)** — ana ekrana eklenir, canlı güncellenir.
- **Türkçe ve İngilizce arayüz** — kullanıcı başına dil; durum sayfaları ve bildirimler için ayrı dil ayarı, tarih ve sayı biçimleri dahil.
- **Kolay geçiş** — başka izleme araçlarının yedeklerinden ve hesaplarından içe aktarma.

## Hızlı başlangıç

```bash
docker run -d --name bekci --restart unless-stopped \
  -p 8080:8080 -v bekci-data:/data \
  -e BASE_URL=https://bekci.ornek.com \
  kadirsungurlu/bekci
```

`http://sunucu:8080` adresini açıp ilk yönetici hesabını oluşturun. Dışarıya
HTTPS ile açmak için önüne bir ters vekil (Caddy, Traefik, Nginx) koyun ya da
aşağıdaki [Compose kurulumunu](#docker-compose-bağımsız-sunucu) kullanın. İmaj:
[Docker Hub `kadirsungurlu/bekci`](https://hub.docker.com/r/kadirsungurlu/bekci)
(linux/amd64 ve linux/arm64). Coolify ve diğer kurulum yolları:
[Kurulum](#kurulum).

## Ekran görüntüleri

<table>
  <tr>
    <td width="50%" valign="top">
      <a href="docs/ekran/monitor-detay.png"><img src="docs/ekran/monitor-detay.png" alt="Monitör ayrıntısı"></a>
      <br><sub><b>Monitör ayrıntısı</b> — yanıt süresi grafiği, 24 saat / 7 / 30 / 90 gün uptime, SSL bitişi, olaylar</sub>
    </td>
    <td width="50%" valign="top">
      <a href="docs/ekran/olay.png"><img src="docs/ekran/olay.png" alt="Olay ayrıntısı"></a>
      <br><sub><b>Olay ayrıntısı</b> — kök neden, işlem geçmişi, gönderilen bildirimler ve kesinti anındaki istek/yanıt</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <a href="docs/ekran/sunucu-detay.png"><img src="docs/ekran/sunucu-detay.png" alt="Sunucu ayrıntısı"></a>
      <br><sub><b>Sunucu ayrıntısı</b> — CPU, bellek, ağ, disk G/Ç, yük ve bölüm doluluğu grafikleri</sub>
    </td>
    <td width="50%" valign="top">
      <a href="docs/ekran/durum-sayfasi.png"><img src="docs/ekran/durum-sayfasi.png" alt="Herkese açık durum sayfası"></a>
      <br><sub><b>Durum sayfası</b> — herkese açık, katlanabilir gruplar, 90 günlük geçmiş; sistem temasına uyar</sub>
    </td>
  </tr>
  <tr>
    <td colspan="2" valign="top">
      <a href="docs/ekran/sunucular.png"><img src="docs/ekran/sunucular.png" alt="Sunucu listesi"></a>
      <br><sub><b>Sunucular</b> — Linux ve Windows; CPU, RAM, en dolu disk, ağ, yük ve uyarılar tek bakışta</sub>
    </td>
  </tr>
  <tr>
    <td colspan="2" valign="top">
      <a href="docs/ekran/yeni-monitor.png"><img src="docs/ekran/yeni-monitor.png" alt="Yeni monitör: tip seçici"></a>
      <br><sub><b>Yeni monitör</b> — HTTP, TCP, Ping, DNS, veritabanları, Docker, Push, grup ve diğerleri</sub>
    </td>
  </tr>
  <tr>
    <td colspan="2" align="center">
      <a href="docs/ekran/mobil.png"><img src="docs/ekran/mobil.png" alt="Telefonda monitör listesi ve sunucu ayrıntısı"></a>
      <br><sub><b>Telefonda</b> — monitör listesi ve sunucu ayrıntısı (PWA olarak ana ekrana eklenebilir)</sub>
    </td>
  </tr>
</table>

<sub>Ekran görüntüleri kurgusal verilerle çalışan bir demo örneğinden alınmıştır.</sub>

## İçindekiler

- [Neden?](#neden)
- [Hızlı başlangıç](#hızlı-başlangıç)
- [Ekran görüntüleri](#ekran-görüntüleri)
- [Özellikler](#özellikler)
- [Kurulum](#kurulum)
  - [Coolify](#coolify)
  - [Docker Compose (bağımsız sunucu)](#docker-compose-bağımsız-sunucu)
  - [İmajlar ve sistem gereksinimi](#imajlar-ve-sistem-gereksinimi)
  - [Ortam değişkenleri](#ortam-değişkenleri)
- [Güncelleme, yedek ve geri dönüş](#güncelleme-yedek-ve-geri-dönüş)
- [Sunucu ajanı ve kontrol noktası](#sunucu-ajanı-ve-kontrol-noktası)
  - [Kurulum komutları](#kurulum-komutları)
  - [Ajan güncelleme](#ajan-güncelleme)
  - [Ajanı kaldırma](#ajanı-kaldırma)
  - [IP kilidi ve token](#ip-kilidi-ve-token)
  - [Sorun giderme](#sorun-giderme)
- [Push monitörü](#push-monitörü)
- [Şifre sıfırlama](#şifre-sıfırlama)
- [Güvenlik notları](#güvenlik-notları)
- [Geliştirme](#geliştirme)

## Özellikler

**Monitörler**
- HTTP(S) (method, başlık, gövde, basic auth / OAuth, kabul edilen kodlar,
  yönlendirme, mTLS, proxy), kelime ve JSON sorgusu kontrolü, TCP port, Ping,
  DNS, Push, Docker konteyneri, WebSocket, gRPC, veritabanları (PostgreSQL,
  MySQL/MariaDB, MSSQL, MongoDB, Redis), MQTT, SNMP ve diğerleri — tam liste
  "Yeni monitör" formunda
- SSL sertifika ve alan adı (RDAP) bitiş uyarıları, tekrar deneme, kesinti
  hatırlatması, ters mod
- Yavaş yanıt uyarısı: monitör başına eşik ve pencere; site açıkken yavaşlarsa
  "yavaş yanıt" olayı, normale dönünce düzelme bildirimi (uptime etkilenmez)
- Push monitöründe tolerans süresi (grace) ve tek tıkla adres yenileme
- Monitör grupları, etiketler, bakım pencereleri; ayrıntıda son 50 kontrol
  (zaman, sonuç, süre, mesaj, konum)
- Olay geçmişi ve ayrıntısı (kesinti anındaki istek/yanıt yakalaması — yalnızca
  yöneticiler görür), 24 saat / 7 / 30 / 90 gün uptime ve yanıt süresi grafikleri
- Uzak **kontrol noktaları**: monitörler birden çok konumdan aynı anda kontrol
  edilir, kesinti kuralı (herhangi biri / çoğunluk / hepsi); isteğe bağlı
  **kısmi erişim kesintisinde de bildirim**: monitör genel olarak çalışırken tek bir
  konum düşerse ayrı bir uyarı bildirimi, düzelince düzelme bildirimi (uptime etkilenmez)

**Sunucu takibi**
- CPU, RAM, disk (bağlama noktası başına), swap, yük, sıcaklık, ağ (Mbit/s),
  Docker konteynerleri; Linux ve Windows
- Uyarılar: çevrimdışı, CPU, RAM, disk, swap, yük, sıcaklık, ağ — pencere
  ortalamasıyla ve histerezisle (eşiğe ulaşınca tetiklenir, eşiğin biraz altına
  inince kapanır); isteğe bağlı uyarı / kritik eşikleri ve kanal başına
  seviye seçimi (ör. telefon yalnızca kritikte)
- Konteyner alarmı (belirli bir konteyner ya da herhangi biri durunca),
  yeniden başlatma tespiti (açılış zamanı değişince bildirim + kayıt) ve
  sunucuları kapsayan bakım pencereleri (planlı yeniden başlatmada sessizlik)

**Bildirimler**
- WhatsApp (WP API), Telegram, e-posta, Discord, Slack, Teams, Google Chat,
  Mattermost, Rocket.Chat, Webhook, ntfy, Gotify, Pushover, PagerDuty,
  Opsgenie ve diğerleri; her kanal için "örnek bildirim gönder"
- Kanal başına kurallar: olay türü süzgeci, sessiz saatler (yalnızca kritik /
  hiçbiri; ertelenen bildirim pencere bitince gider), gecikme ("N dakika
  sürerse bildir"), eskalasyon kanalı (N dakikadır açık her olay) ve dil;
  geçici hatada yeniden deneme
- Etikete göre bağlama: kanal bir etikete bağlanır, o etiketli her monitör
  (sonradan eklenenler dahil) kendiliğinden bildirir
- Kontrol noktası çevrimdışı kalınca kesinti / dönünce düzelme bildirimi
- HTML + düz metin e-posta; webhook'ta isteğe bağlı HMAC imzası
  (`X-Bekci-Signature`); tarayıcı bildirimi (Web Push, PWA)
- Olay onaylama ve susturma: onaylı ya da susturulmuş olayda hatırlatma ve
  eskalasyon gitmez; isteğe bağlı "onaylandı" bildirimi

**Durum sayfaları**
- Gruplar (katlanabilir), hedef adres gösterimi (yalnızca alan adı), son
  olaylar (gizlenebilir; 7/14/30/90 gün), çoklu uptime pencereleri, şifre
  koruması, özel alan adı (otomatik HTTPS, Caddy on-demand TLS), rozetler
- Elle açılan olaylar ve olay güncellemeleri (inceleniyor → neden bulundu →
  izleniyor → çözüldü), planlı bakım bloğu; hepsi RSS akışında

**Kullanıcılar**
- Roller (yönetici / editör / izleyici), yalnızca kendisine atanan
  monitörleri ve sunucuları (ya da bir etiketin monitörlerini) gören **müşteri
  hesapları**, iki adımlı doğrulama (2FA), API anahtarları, işlem kaydı
  (kullanıcı / işlem / tarih / metin süzgeçleri)
- Kullanıcı e-postası ve "şifremi unuttum" (sistem e-posta kanalıyla), OpenID
  Connect ile kurumsal giriş (Google, Microsoft, Keycloak, Authentik…; claim →
  rol eşlemesi), açık oturumlar listesi ve cihaz kapatma

**Diğer**
- Canlı güncellenen arayüz (SSE), koyu / açık tema, içe/dışa aktarma
  (isteğe bağlı kullanıcılarla ve parolayla şifreli), gece otomatik yedek,
  saklama süreleri (olay, istek/yanıt yakalaması, işlem kaydı)
- Olay listesinde süzgeçler ve CSV dışa aktarımı; OpenAPI 3.1 belgesi
  (`GET /api/openapi.json`)
- Prometheus `/metrics` ucu (monitör durumu, yanıt süresi, uptime, sunucu
  metrikleri, kontrol noktası durumu, açık olay sayıları);
  API anahtarıyla erişilir: `Authorization: Bearer upk_…` ya da Basic kimlik
  (kullanıcı `metrics`, şifre anahtar)
- Kontrol istekleri tanınabilir bir User-Agent ile gider
  (`Mozilla/5.0 (compatible; Bekci/<sürüm>; +<BASE_URL>)`; Ayarlar → Genel'den
  değiştirilebilir) — güvenlik duvarında tek kuralla tüm konumlara izin verin
- Telefonda uygulama gibi kullanım (PWA): iPhone'da Safari → Paylaş → **Ana
  Ekrana Ekle**; Android'de Chrome → **Uygulamayı yükle**

## Kurulum

Tek komutla kurulum için yukarıdaki [Hızlı başlangıç](#hızlı-başlangıç)
bölümüne bakın; aşağıda Coolify ve Compose ile kurulum, imaj etiketleri ve
ortam değişkenleri var.

### Coolify

- Önerilen: Build Pack **Docker Image**, imaj `kadirsungurlu/bekci:latest` (ya
  da sabit bir sürüm, ör. `kadirsungurlu/bekci:1.5.0`); kaynaktan derlemek
  isterseniz Build Pack **Dockerfile**. Port **8080**, health check `/healthz`
- Kalıcı depolama: **/data** (veritabanı ve `backups/` klasörü). Coolify'da
  **Volume** türünde ekleyin. Sunucudaki bir klasörü bağlamak (Directory Mount)
  isterseniz sahibi uid 1000 olmalı (`chown 1000:1000 <klasör>`); uygulama root
  olmayan kullanıcıyla çalışır.
- İlk açılışta arayüz yönetici hesabı oluşturmanızı ister.
- Güncellemede Coolify yeni konteyneri eskisi kapanmadan başlatır. Yeni
  konteyner veri klasörü kilidini bekler (bu sırada sağlıklı görünür), eskisi
  kapanınca 1–2 saniyede devralır; iki kopya aynı anda kontrol yapıp çift
  bildirim göndermez.

### Docker Compose (bağımsız sunucu)

`deploy/compose/` klasöründe uygulama + Caddy (Let's Encrypt ile otomatik
HTTPS, HSTS) hazır:

```bash
cd deploy/compose
cp .env.example .env        # UPTIME_DOMAIN ve ACME_EMAIL'i yazın
docker compose up -d
```

- Ayrıntılar (yedek, sürüm sabitleme, şifre sıfırlama) `docker-compose.yml`
  başındaki açıklamada.
- Taşıma: eski sunucudaki `/data` içeriğini yeni birime kopyalayıp DNS'i yeni
  sunucuya çevirmek yeterli; adres aynı kaldığı için ajanlar yeniden kurulmadan
  bağlanır (IP kilidi ana sunucunun değil ajanın IP'sine bakar).

### İmajlar ve sistem gereksinimi

| Etiket (`kadirsungurlu/bekci`) | İçerik |
|---|---|
| `:latest` | Son kararlı sürüm (önerilen) |
| `:postgres` | Kullanımdan kalkıyor: son kararlı sürüm, gömülü PostgreSQL 18 |
| `:1.2.3`, `:1.2`, `:1` / `:1.2.3-postgres`, `:1.2-postgres`, `:1-postgres` | Belirli bir sürüm ya da serinin en sonu (sabitleme / geri dönüş için) |
| `ghcr.io/kadirsungurlu/bekci:<kısa-sha>` / `:postgres-<kısa-sha>` | Belirli bir commit — yalnızca GitHub Container Registry'de (ana dal derlemeleri); Docker Hub'a yalnızca yayınlanmış sürümler gider |

Donanım önerisi (veritabanıyla): 100 monitör 4 GB RAM, 1.000 monitör 8-16 GB;
ayrıntı [Veritabanı ve taşıma](https://bekci.app/docs/veritabani/) belgesinde.
Uygulama 10 monitör ve 3 sunucuda ~15 MB RAM kullanır. İmaj linux/amd64 ve
linux/arm64 içindir; ajanlar için diğer platformların programları (Linux
amd64/arm64, Windows amd64) da içinde hazır gelir.

### Ortam değişkenleri

| Değişken | Varsayılan | Açıklama |
|---|---|---|
| `BASE_URL` | — | Dış adres, ör. `https://bekci.alanadi.com`. Bildirim bağlantıları ve ajan kurulum komutları bunu kullanır |
| `TZ` | `Europe/Istanbul` | Günlük özetler ve gece yedeği saati |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `MAX_CONCURRENT_CHECKS` | `50` | Aynı anda çalışacak en fazla kontrol |
| `BEAT_BATCH_MS` | `250` | Kontrol sonuçlarını bu süre (ms) içinde biriktirip tek işlemde yazar; 0 = her sonuç ayrı işlem |
| `DATA_DIR` | `/data` | SQLite veritabanı ve yedeklerin klasörü |
| `DATABASE_URL` | — | Verilirse **PostgreSQL** kullanılır: `postgres://kullanıcı:şifre@sunucu:5432/veritabanı?sslmode=disable`. Yedek bu durumda veritabanı tarafında alınmalıdır (Coolify yedekleri / `pg_dump`) |
| `ADDR` | `:8080` | Dinlenecek adres |
| `TRUSTED_PROXY` | — | Güvenilir ters vekil ağları (virgülle CIDR, ör. `172.18.0.0/16`). Ayarlıysa `X-Forwarded-For` yalnızca bu ağlardan gelen bağlantılarda kabul edilir; boşsa tüm özel/yerel adreslere güvenilir ve açılışta bir uyarı yazılır. Vekilsiz, doğrudan yayınlanan kurulumda `127.0.0.1/32` verin |
| `AGENT_DIR` | `/usr/local/share/uptime/agents` | Diğer platformların ajan programları (`uptime-windows-amd64.exe`, `uptime-linux-arm64`); imajda hazır gelir |
| `PROBE_IMAGE` | — | Verilirse kontrol noktası kurulum komutu programı indirmek yerine bu Docker imajını kullanır |
| `UPTIME_LOCK_WAIT` | `600` | İkinci bir kopya tek-örnek kilidini (SQLite: veri klasörü, PostgreSQL: veritabanı danışma kilidi) en fazla kaç saniye bekler (sonra hata ile çıkar). Aynı veritabanıyla tek kopya (replika) çalışır |

Sunucu ajanı ve kontrol noktasının değişkenleri (`PROBE_SERVER`, `PROBE_TOKEN`,
`METRICS`, `HOST_PROC`/`HOST_SYS`/`HOST_ETC`/`HOST_ROOT`, `DOCKER_HOST`) kurulum
komutunda hazır gelir: [bekci.app/docs/ortam-degiskenleri](https://bekci.app/docs/ortam-degiskenleri/#ajan).

## Güncelleme, yedek ve geri dönüş

- **Gece yedeği**: `/data/backups/` altında her gece alınır, eskiler
  döndürülür. Sunucu dışına da kopyalayın.
- **Güncelleme öncesi otomatik yedek** (SQLite): yeni sürüm veritabanı yapısını
  değiştirecekse önce `/data/backups/pre-migrate-v<eski>-to-v<yeni>-<zaman>.db`
  kopyası alınır. Yedek alınamazsa (ör. disk dolu) güncelleme uygulanmaz ve
  uygulama açılmaz; yer açılınca açılır. Bu dosyalar kendiliğinden silinmez.
- **Sürüm sabitleme / geri dönüş** (Compose): `.env`'de `UPTIME_TAG=1.2.3`
  (ya da `1.2.3-postgres`). Sorun olursa eski etikete dönün; yeni sürüm
  veritabanını yükselttiyse önce yedeği geri yükleyin.
- **PostgreSQL ana sürüm yükseltmesi** (`:postgres` imajı): veri klasörü başka
  bir ana sürümle oluşturulduysa konteyner açılmaz ve adımları günlüğe yazar.
  Özetle: eski imaja dönün →
  `docker exec <c> pg_dump -h /run/postgresql -U postgres --format=custom --file=/data/backups/tasima.dump uptime`
  → `/data/postgres` klasörünü yeniden adlandırın → yeni imajı başlatın →
  dökümü boş bir veritabanına geri yükleyip eskisinin yerine koyun
  ([komutlar](https://bekci.app/docs/guncelleme-yedek/#postgresql-yukseltme))
  → yeniden başlatın. `pg_restore --clean` kullanmayın.
- `:postgres` imajında aynı `/data`'yı iki konteyner aynı anda kullanamaz;
  PostgreSQL ya da uygulama beklenmedik şekilde kapanırsa konteyner de kapanır
  ve yeniden başlatılır.

## Sunucu ajanı ve kontrol noktası

Aynı `uptime` programı iki ayrı görevde çalışır; ikisi panelde ayrı kayıtlardır
ve birbirinin ekranında görünmez:

| | Sunucu ajanı | Kontrol noktası |
|---|---|---|
| Panelde | **Sunucular** → Sunucu ekle | **Ayarlar → Kontrol noktaları** → Yeni kontrol noktası |
| Görevi | Sunucunun CPU/RAM/disk/ağ/Docker metriklerini gönderir | Atanan monitörleri kendi konumundan kontrol edip sonuçları gönderir |
| Kurulum | Docker, Linux (systemd), Windows | Docker |
| Docker konteyneri / birimi | `uptime-agent` / `uptime-agent-bin` | `uptime-probe` / `uptime-probe-bin` |
| Ayar dosyası (token) | `/etc/uptime-agent.env` | `/etc/uptime-probe.env` |

Ajan veritabanı kullanmaz; ana sunucuya ulaşamazsa sonuçları bekletip sonra
gönderir. Desteklenen platformlar: Linux amd64 ve arm64, Windows amd64.

### Kurulum komutları

Komutu her zaman **panelden** kopyalayın: sunucu adresi, token ve programın
SHA-256 özeti komutun içine gömülüdür.

**Linux (Docker ve systemd):** komut çok satırlıdır ve **root** olarak
yapıştırılır (root değilseniz ilk satırı `sudo sh <<'UPTIME_KURULUM'` yapın).
Yapısı:

```bash
sh <<'UPTIME_KURULUM'
set -e
# root kontrolü
install -m 600 /dev/null /etc/uptime-agent.env      # token yalnızca root'a okunur
cat > /etc/uptime-agent.env <<'UPTIME_ENV'
PROBE_SERVER=https://bekci.alanadi.com
PROBE_TOKEN=upr_…
UPTIME_ENV
docker run -d --name uptime-agent --restart unless-stopped … --env-file /etc/uptime-agent.env -v uptime-agent-bin:/opt/uptime alpine:3 sh -c '…'
UPTIME_KURULUM
```

- Token hiçbir sürecin komut satırında (`ps`) görünmez; yalnızca 0600 izinli
  ayar dosyasındadır.
- Program sunucunun mimarisine göre (`uname -m`: x86_64 / aarch64) indirilir
  ve komuttaki **SHA-256** ile doğrulanır; uyuşmazsa kurulmaz.
- Docker konteynerleri ayrıcalıkları düşürülmüş çalışır (`--cap-drop ALL`,
  `no-new-privileges`, 256 MB bellek, süreç sınırı).
- **systemd** kurulumu: program `/usr/local/bin/uptime`, hizmet
  `uptime-agent` (`/etc/systemd/system/uptime-agent.service`), ayar
  `/etc/uptime-agent.env`. Durum: `systemctl status uptime-agent`, günlük:
  `journalctl -u uptime-agent`.
- Ana sunucu `http://` ise ayar dosyasına `PROBE_ALLOW_INSECURE=1` eklenir
  (ajan aksi halde şifresiz bağlantıyı reddeder).

**Windows:** PowerShell'i **Yönetici olarak çalıştır** ile açıp panelin
Windows sekmesindeki komutu yapıştırın.

- Program `C:\Program Files\Uptime\uptime.exe`, hizmet `uptime-agent`
  (otomatik başlar, hata olursa yeniden başlar).
- Ayar (token) `C:\Program Files\Uptime\agent.env`, günlük aynı klasörde
  `agent.log`; klasöre yalnızca SYSTEM ve Administrators erişebilir.
  Başlangıç hataları Windows Olay Günlüğü'ne de yazılır (Uygulama, kaynak
  `uptime-agent`).
- Windows'ta yük ortalaması yaklaşıktır (işlemci kuyruğu); sıcaklık ve Docker
  konteynerleri toplanmaz.

### DNS kesintisinde bağlantı

Ajan panelin alan adının son bilinen IP adreslerini program dizininde
`uptime.dns.json` dosyasında saklar (`PROBE_STATE_DIR` ile değiştirilir; saatte
bir yeniden çözülür). DNS çözülemezse ajan süre sınırı olmadan son bilinen IP
ile bağlanır; TLS sertifikası yine alan adıyla doğrulanır. Yalnızca panele
bağlantı için geçerlidir, kontroller etkilenmez.

### Ajan güncelleme

1.4.0 ve sonrasında kurulan ajanlar **kendini günceller**: Bekci'yi yükselttiğinizde
sunucu ajanları ve kontrol noktaları birkaç saniye içinde aynı sürüme geçer.
Ajan programı yalnızca **projenin imzası** (Ed25519, açık anahtar ajana gömülü)
doğrulanırsa kurar; ana sunucu ele geçirilse bile imzasız ya da değiştirilmiş
bir program kurulmaz ve ajan eski sürüme döndürülemez. Yeni sürüm panele
bağlanamazsa ajan eski programa döner.

- Genel ayar: **Ayarlar → Genel → Ajanları otomatik güncelle** (varsayılan açık);
  ajan başına sunucu ayarlarından / kontrol noktası düzenleme penceresinden.
- **Şimdi güncelle** ve **Tümünü güncelle** düğmeleri; durum sunucu sayfasında ve
  kontrol noktaları listesinde rozetle görünür.
- Ajan tarafında kapatmak için env dosyasına `AUTO_UPDATE=0`.
- Yalnızca resmi sürüm imajları imzalı ajan içerir; kaynaktan derlenen panel
  ajanlara güncelleme sunmaz.

1.4.0'den önce kurulmuş ajanlar (**Eski ajan**) bir kez elle yeniden kurulur:
panelden **güncel** kurulum komutunu alıp tekrar çalıştırın.

- **Docker:** önce eskisini kaldırın, sonra yeni komutu çalıştırın:
  ```bash
  docker rm -f uptime-agent; docker volume rm uptime-agent-bin     # sunucu ajanı
  docker rm -f uptime-probe; docker volume rm uptime-probe-bin     # kontrol noktası
  ```
- **systemd** ve **Windows:** yeni komutu doğrudan çalıştırın (program ve
  hizmet yenilenir).

Token yalnızca bir kez gösterildiği için komutu yeniden görmek için panelde
**yeni token** almanız gerekir; eski token geçersiz olur.

### Ajanı kaldırma

Önce panelden sunucuyu / kontrol noktasını silin (token geçersiz olur), sonra
sunucuda:

**Docker — sunucu ajanı**
```bash
docker rm -f uptime-agent
docker volume rm uptime-agent-bin
rm -f /etc/uptime-agent.env
```

**Docker — kontrol noktası**
```bash
docker rm -f uptime-probe
docker volume rm uptime-probe-bin
rm -f /etc/uptime-probe.env
```

**Linux (systemd)**
```bash
systemctl disable --now uptime-agent
rm -f /etc/systemd/system/uptime-agent.service /usr/local/bin/uptime /etc/uptime-agent.env
systemctl daemon-reload
```

**Windows** (Yönetici PowerShell)
```powershell
& "$env:ProgramFiles\Uptime\uptime.exe" service uninstall
Remove-Item -Recurse -Force "$env:ProgramFiles\Uptime"
```

`service uninstall` hizmeti durdurup siler, ayar dosyasını (token) ve Olay
Günlüğü kaynağını kaldırır; ikinci satır programı ve günlükleri siler. Eski
sürümlerden kalma `C:\ProgramData\Uptime\agent.env` dosyası da kurulum ve
kaldırmada silinir.

### IP kilidi ve token

- Ajan yalnızca kendi token'ı (`upr_…`) ile bağlanır; token sunucuda özet
  (hash) olarak saklanır.
- **IP kilidi** (yeni ajanlarda varsayılan açık): ilk bağlantının IP'si
  sabitlenir — IPv4 tam adres, IPv6 /64 blok olarak (ikisi ayrı ayrı; çift
  yığınlı sunucular sorun yaşamaz). Başka bir IP'den gelen istek reddedilir
  (403); token çalınsa bile başka makineden kullanılamaz.
- Sunucunun IP'si değişirse panelden ilgili sunucunun / kontrol noktasının
  ayarlarında **IP kilidini sıfırlayın**; bir sonraki bağlantı yeni IP'yi
  sabitler. Kilit aynı yerden kapatılabilir.
- Token sızdıysa panelden **yeni token** alın ve kurulum komutunu yeniden
  çalıştırın.

### Sorun giderme

| Belirti | Neden / çözüm |
|---|---|
| Ajan günlüğünde `403` | IP kilidi (sunucunun IP'si değişti → panelden IP kilidini sıfırlayın) ya da ajan panelde devre dışı |
| Ajan günlüğünde `401` | Token geçersiz (silinmiş ya da yenilenmiş) → panelden yeni token alıp komutu yeniden çalıştırın |
| `Program özeti uyuşmuyor` | Komut eski bir sürümden kalma (ana sunucu güncellendi) → panelden güncel komutu alın; Docker'da önce konteyneri ve birimi silin |
| Metrik yerine "konteyner içinde /proc bağlanmamış" | Ajan Docker'da host bağlamaları olmadan çalışıyor → komutu panelden olduğu gibi kullanın |
| Ajan `http://` adresi reddediyor | Ana sunucuyu HTTPS arkasına alın ya da ayar dosyasına `PROBE_ALLOW_INSECURE=1` ekleyin |

Günlükler: `docker logs uptime-agent` (ya da `uptime-probe`),
`journalctl -u uptime-agent`, Windows'ta `C:\Program Files\Uptime\agent.log`.

## Push monitörü

Cron işi veya betik, belirlenen aralıkta şu adresi çağırır; çağrı gelmezse
monitör DOWN olur:

```bash
curl -fsS "https://bekci.alanadi.com/api/push/<token>?status=up&msg=tamam&ping=120"
```

`status=down` ile hata da bildirilebilir.

## Şifre sıfırlama

Giriş yapılamıyorsa (iki imajda da aynı; uygulama çalışırken kullanılabilir):

```bash
docker exec -it <container> uptime sifre-sifirla <kullanıcı-adı>
```

Compose'da: `docker compose exec -it bekci uptime sifre-sifirla <kullanıcı-adı>`.
Yeni şifre standart girdiden okunur; tüm oturumlar kapatılır. İki adımlı
doğrulamayı da kapatmak için sona `--2fa-kapat` ekleyin.

## Güvenlik notları

- Şifreler bcrypt ile, ajan token'ları ve API anahtarları özet (hash) olarak
  saklanır; ajanlarda IP kilidi ve SHA-256 ile sürüm sabitleme vardır.
- HTTPS isteklerinde HSTS gönderilir; Compose'daki Caddy de gönderir.
- Monitörler iç ağ adreslerini de kontrol edebilir (bilerek; iç servisleri
  izlemek için). Bunun yerine veri sızıntısı kapatılmıştır: kesinti
  yakalamaları (istek/yanıt) yalnızca yöneticilere görünür, yanıt başlıkları
  sınırlıdır, hata mesajlarında uzak sunucunun yanıt gövdesi gösterilmez.
- Kayıtlı gizli alanlar (şifre, token, webhook adresi) arayüze maskeli döner;
  hedef adres ya da ona bağlı alanlar değişirse gizli değerin yeniden girilmesi
  istenir (mevcut şifre başka bir hedefe taşınamasın).
- Müşteri hesapları yalnızca kendisine atanan monitörleri ve sunucuları görür;
  canlı akış (SSE) erişimi düzenli olarak yeniden doğrular.

## Geliştirme

> Mimari, veri modeli ve tasarım kararları: [docs/PLAN.md](docs/PLAN.md).

```bash
# Go testleri (sunucuya Go kurmadan, geçici container'da)
docker run --rm -v "$PWD":/src -w /src golang:1.27 go test -race ./...

# Aynı testler PostgreSQL'e karşı (her test kendi geçici şemasında)
UPTIME_TEST_PG='postgres://postgres:parola@pg:5432/postgres?sslmode=disable' go test -race ./...

# Arayüz
cd web && npm ci && npm run check && npm run build

# İmajlar
docker build -t uptime .
docker build -f Dockerfile.postgres -t uptime:postgres .
```

CI (`.github/workflows/imajlar.yml`) her push'ta (`gelistirme`, `main`, `v*`
etiketleri) ve PR'da çalışır: Go testleri (SQLite ve PostgreSQL, `-race`),
Windows derleme kontrolü, `svelte-check`, iki imajın duman testi. İmajlar
yalnızca `main`'de ve `v*` etiketlerinde, hepsi geçince Docker Hub'a
(`kadirsungurlu/bekci`) ve GitHub Container Registry'ye amd64 + arm64 olarak
yayınlanır.

Yeni sürüm yayınlamak:

```bash
git tag v1.2.3 && git push origin v1.2.3
```

## Lisans

[GNU AGPL-3.0](LICENSE). Bekci'yi özgürce kullanabilir, değiştirebilir ve dağıtabilirsiniz; değiştirilmiş bir sürümü ağ üzerinden hizmet olarak sunarsanız kaynak kodunu da aynı lisansla paylaşmanız gerekir.
