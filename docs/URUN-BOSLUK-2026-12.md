# Ürün boşluk analizi (2026-12-15, ÜRÜN-1)

Amaç: güvenlik turundan sonra kuyruğu besleyecek, rakiplerde olup Bekci'de olmayan özellikleri bulmak.
Yöntem: Bekci kodundan özellik envanteri (internal/check kayıtları, notify/kanal, store alanları; grep, 2026-12-15 gelistirme d8ae189)
+ rakiplerin özellik/sürüm sayfaları (web araması 2026-12-15; kaynaklar en altta). Rakip iddiaları çoğunlukla üreticinin kendi sayfası, bağımsız doğrulama yok.

## Bekci'de zaten olanlar (eksik sanılmasın)
- İzleyici türleri: http (anahtar kelime, JSONPath, OAuth, mTLS, vekil), tcp, ping, dns, tlscert, smtp, grpc, websocket, mqtt, snmp,
  mysql, mssql, postgres, mongodb, redis, docker, push (tolerans grace_sec), group. Alan adı bitiş tarihi (whois) monitör alanında.
- Bildirim: 20+ kanal (Telegram, Slack/Teams/Matrix/Mattermost, PagerDuty, Opsgenie, Twilio, NetGSM, Signal, web push, iOS), sessiz saatler,
  yükseltme (escalation), yedek kanal, onay/erteleme.
- Durum sayfası: özel alan adı + otomatik HTTPS, abonelik, RSS, parola, duyurular, bakım (tekrarlı).
- Sunucu ajanı: metrik, envanter, güvenlik, olaylar, disk tahmini, eklenti + yerleşik denetimler (Pro hosting: mailq, mysql, mssql, web, dosya, mount, süreç).
- Çok konum + mesh, OOB hat, salt okunur API + CLI, Kuma/UptimeRobot içe aktarma, SLA raporu (Pro), mobil uygulama.

## Boşluklar
| # | Özellik | Kimde var | Bekci durumu | Öncelik | Gerekçe |
|---|---|---|---|---|---|
| 2 | Monitör bağımlılığı (üst kapalıyken alt bildirimi bastır) | Better Stack, PRTG/Zabbix, Hetrix (kısmi) | yok (group var, bastırma yok) | P0 | Bir ağ/sunucu düşünce onlarca bildirim; günlük gürültü |
| 3 | Push için cron ifadesi + saat dilimi | Better Stack heartbeat, Healthchecks.io | yalnız aralık + tolerans | P0 | Yedek/cron işleri "her gün 03:00" düzeninde |
| 4 | RBL kara liste denetimi (IP / gönderen alan adı) | HetrixTools (ana ürünü), MXToolbox | yok | P0 | Hosting kitlesi (Pro hosting denetimleri) için günlük ihtiyaç |
| 5 | HTTP yanıt başlığı + yanıt süresi doğrulaması | Checkly, Better Stack | yok (anahtar kelime/JSON var, başlık yok) | P0 | Önbellek/yönlendirme/güvenlik başlığı kontrolü |
| 6 | NTP izleyicisi (sapma ms) | Uptime Kuma 2.5 | yok | P0 | Saat sapması TLS/2FA/log bozar; küçük iş |
| 7 | SFTP/FTP(S) izleyicisi | Uptime Kuma 2.x (SFTP), UptimeRobot (port) | yok | P0 | Hosting müşterilerinde yaygın |
| 8 | Durum sayfası özel CSS | Uptime Kuma, Better Stack | yok | P0 | Marka uyumu en sık istenen ayar |
| 9 | Olay sonrası (postmortem) + iç not | Better Stack, Statuspage | yok (yalnız genel güncellemeler) | P0 | Olay kaydını kapatmak için |
| 10 | IPv4/IPv6 zorlama (http/tcp/ping) | UptimeRobot, Hetrix | yok | P0 | Çift yığında yalnız v6 kırılması gizli kalıyor |
| 11 | Nöbet çizelgesi (rotasyon, devralma) - tasarım | Better Stack, PagerDuty | yok | P0 (tasarım) | Ekipler için; önce tasarım belgesi |
| 12 | RabbitMQ yönetim API izleyicisi | Uptime Kuma 2.0 | yok | P1 | Niş |
| 13 | UDP port / SIP OPTIONS | Uptime Kuma 2.1 | yok | P1 | Niş (VoIP) |
| 14 | Kafka üretici izleyicisi | Uptime Kuma | yok | P1 | Niş |
| 15 | Çok adımlı API denetimi (adım çıktısını sonrakinde kullan) | Checkly, Better Stack | yok | P1 | Büyük iş, önce tasarım |
| 16 | Anlık dış konumdan deneme (Globalping benzeri) | Uptime Kuma 2.1, Better Stack | yok (yalnız kendi ajanlarımız) | P1 | Dış hizmete bağımlılık; karar gerekir |
| 17 | Microsoft SNDS bağlantısı (RBL ile) | HetrixTools | yok | P1 | 4'ten sonra |

Bilinçli olarak dışarıda: gerçek tarayıcı (Playwright) denetimi (Bekci'den migration 9 ile kaldırıldı), log yönetimi (ürün kapsamı dışı).

## Kaynaklar
- Better Stack: https://betterstack.com/uptime , https://betterstack.com/better-uptime/incident-management
- Uptime Kuma 2.x: https://linuxiac.com/uptime-kuma-2-0-arrives-with-mariadb-support-modern-ui-refresh/ , 2.1 ve 2.5 haberleri (linuxiac), https://newreleases.io/project/github/louislam/uptime-kuma/release/2.0.0
- HetrixTools: https://hetrixtools.com/blacklist-monitor , https://hetrixtools.com/feature/server-monitor/
