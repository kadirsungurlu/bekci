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

## 2. tur (2026-12-15, ÜRÜN-1)
1. turdaki 2-17 bitti (16 karar bekliyor). Envanter yeniden tarandı (gelistirme 706e68f: internal/check 30+ tür, notify/kanal, store/pages.go alanları,
api push ucu). Rakip bilgisi 1. turdaki kaynaklar + Healthchecks.io / Statuspage / Instatus belgeleri (üretici iddiası, bağımsız doğrulama yok).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 18 | Push başla/bitti sinyali, çalışma süresi, çıkış kodu | Healthchecks.io (/start, /fail, /{exit}), Better Stack heartbeat | yalnız ?status=down&msg&ping (api push işleyicisi) | P0 |
| 19 | Gelen uyarı: Alertmanager / Grafana webhook -> olay | Better Stack, PagerDuty | elle olay API'si var, hazır biçim yok | P0 (tasarım + 2 parça) |
| 20 | Durum sayfasında yanıt süresi grafiği | Better Stack, Uptime Kuma, Instatus | yok (PublicStatus/StatusView'da ping yok) | P0 |
| 21 | Durum sayfası gömülü rozet/widget (script + iframe) | Better Stack, Instatus, Statuspage | yalnız monitör rozeti (api/badges.go) | P0 |
| 22 | Planlı bakımın ICS takvim beslemesi (genel sayfa) | Statuspage, Instatus | yok (bakım yalnız sayfada) | P0 |
| 23 | Yanıt süresi sapması (taban p95'e göre yavaşlama) uyarısı | Checkly (degraded), Better Stack | yalnız sabit max_ms / SlowMs | P1 |
| 24 | Telegram/Slack'ten etkileşimli onay (Onayla/Ertele düğmesi) | Better Stack, PagerDuty, Opsgenie | onay yalnız panel/mobil | P1 (Telegram önce) |
| 25 | TLS sağlığı: en düşük TLS sürümü, eksik ara sertifika, OCSP iptal | HetrixTools, UptimeRobot SSL | tlscert yalnız bitiş/ad | P1 |
| 26 | Sayfa içeriği değişti uyarısı (gövde özeti) | UptimeRobot, HetrixTools | yok | P1 |
| 27 | Durum sayfası webhook/Slack aboneliği | Statuspage, Instatus | yalnız e-posta + RSS | P1 |
| 28 | CSV ile toplu monitör ekle/dışa aktar | UptimeRobot | JSON yedek + Kuma/UR içe aktarma | P1 |
| 29 | DNS: DNSSEC doğrulama + tüm NS'lerde tutarlılık | Better Stack (DNS), MXToolbox | dns tek çözümleyici + expected | P1 |

Bilinçli olarak dışarıda: gerçek tarayıcı (Playwright) denetimi (Bekci'den migration 9 ile kaldırıldı), log yönetimi (ürün kapsamı dışı).

## 3. tur (2026-12-16, ÜRÜN-1)
2. turdaki 18-29 bitti. Envanter yeniden tarandı (gelistirme, internal/check 40+ dosya, notify/kanal 25 sağlayıcı, store/pages.go Page alanları,
http/ping yapılandırma alanları). Rakip bilgisi 1.-2. tur kaynakları (üretici iddiası, bağımsız doğrulama yok).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 30 | Webhook özel gövde şablonu (değişkenli JSON/metin) | Uptime Kuma (custom body), Better Stack | webhookConfig yalnız url/method/headers/secret, gövde sabit | P0 |
| 31 | Süreli duraklatma (N saat sonra kendiliğinden devam) | Better Stack, UptimeRobot | yalnız pause/resume, monitors'ta bitiş zamanı yok | P0 |
| 32 | Ping kayıp yüzdesi + RTT eşiği | HetrixTools, PRTG | PingConfig yalnız host/count/ip_family; kayıp yalnız iletide | P0 |
| 33 | IMAP / POP3 denetimi (TLS/STARTTLS, isteğe bağlı giriş) | HetrixTools (servis), UptimeRobot (port) | yok (tlscert yalnız el sıkışma, smtp var) | P0 |
| 34 | Push: adla otomatik oluşturma (hesap anahtarı + slug) | Healthchecks.io (ping key + slug) | push yalnız izleyici belirteciyle | P1 |
| 35 | E-postayla kalp atışı (gelen posta = push) | Healthchecks.io | yok; gelen SMTP gerekir | P1 |
| 36 | Passkey / WebAuthn (giriş ya da 2FA) | Healthchecks.io, Better Stack (SSO) | yalnız TOTP + kurtarma kodu | P1 |
| 37 | Slack etkileşimli onay (Onayla/Ertele) | Better Stack, PagerDuty | yalnız Telegram (ÜRÜN-24); Slack genel adres ister | P1 |
| 38 | Sertifika şeffaflığı (CT) izleme: alana yeni sertifika çıkınca bildir | Cert Spotter, Hetrix (kısmi) | yok; dış CT kaynağı gerekir (karar) | P1 |
| 39 | Aylık uptime özeti e-postası (ücretsiz, basit) | UptimeRobot | yalnız Pro zamanlanmış rapor | P1 (Pro sınırı kararı) |
| 40 | Terraform sağlayıcısı | Better Stack, Checkly | yok (REST API var) | P1 (büyük) |

## 4. tur (2026-12-16, ÜRÜN-1)
3. turdaki 30-34 bitti (35-40 karar bekliyor). Envanter yeniden tarandı (gelistirme: internal/check 44 dosya, notify/kanal 25 sağlayıcı;
twilio.go yalnız Messages API, dns.go alanları host/server/port/record_type/expected/dnssec/all_ns, store/pages.go Page alanları, incidents_manual.go şablon yok).
Rakip bilgisi 1.-3. tur kaynakları + Statuspage/Instatus belgeleri (üretici iddiası, bağımsız doğrulama yok).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 41 | Sesli arama bildirimi (Twilio Calls, TwiML Say) | Better Stack, PagerDuty, Opsgenie | twilio kanalı yalnız SMS (Messages API) | P0 |
| 42 | DNS kaydı değişince bildir (beklenen değer vermeden) | HetrixTools, MXToolbox | dns yalnız expected eşleşmesi; değişiklik izi yok | P0 |
| 43 | Olay güncellemesi şablonları (hazır başlık/metin) | Statuspage, Instatus | elle olay formu boş metin (incidents_manual.go) | P0 |
| 44 | Durum sayfası ziyaretçi analitiği (Plausible/Umami/GA kimliği) | Uptime Kuma | yok; CSP + gizlilik kararı gerekir | P1 |
| 45 | RADIUS izleyicisi | Uptime Kuma | yok | P1 (niş, ISP) |
| 46 | Toplu kesinti özeti (aynı anda N izleyici düşünce tek bildirim) | Better Stack, PagerDuty (gruplama) | her izleyici ayrı bildirim; bağımlılık (ÜRÜN-2) yalnız tanımlıysa | P1 (tasarım) |
| 47 | HTTP NTLM kimlik doğrulama | Uptime Kuma | yalnız basic + OAuth | P1 (niş) |
| 48 | İzleyici başına SLA hedefi + hata bütçesi | Better Stack, Checkly | Pro SLA raporu var, hedef/bütçe yok | P1 (Pro sınırı) |
| 49 | Durum sayfası çok dilli içerik (başlık/açıklama/duyuru TR+EN) | Statuspage, Instatus | Page.lang tek dil | P1 |
| 50 | E-posta gidiş-dönüş denetimi (SMTP ile gönder, IMAP'ta bul) | MXToolbox Mailflow, Uptrends | smtp + imap ayrı ayrı var, gidiş-dönüş yok | P1 (hosting) |
| 51 | Oyun sunucusu sorgusu (Steam A2S / Minecraft) | Uptime Kuma (GameDig) | yok | P1 (niş) |
| 52 | Durum sayfası SMS abonesi (NetGSM/Twilio) | Statuspage | yalnız e-posta, RSS, webhook/Slack | P1 |

## 5. tur (2026-12-16, ÜRÜN-1)
4. turdaki 41-51 bitti (35-37, 40, 52, 16 karar bekliyor). Envanter yeniden tarandı (gelistirme f4dda8d, grep): store/subscribers.go PageSubscriber
bileşen alanı yok; AppSettings'te 2FA zorunluluğu, oturum süresi, IP izin listesi yok; api/audit CSV yok (olaylar CSV var, misc.go format=csv);
store/maintenance.go yalnız monitor_ids/all_monitors (etiket yok); push ucu yalnız msg sorgusu (misc.go, 250 harf), gövde saklanmaz; monitors.description
bildirim gövdesine girmez (notify/kanal); check/diag.go tek ping + DNS, traceroute yok; jira/github issue entegrasyonu yok.
Rakip bilgisi 1.-4. tur kaynakları + Healthchecks.io/Statuspage belgeleri (üretici iddiası, bağımsız doğrulama yok).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 53 | Durum sayfası abonesinin bileşen seçimi (yalnız seçtiği gruplar) | Statuspage, Instatus | abone tüm sayfaya (PageSubscriber'da bileşen yok) | P0 |
| 54 | 2FA zorunluluğu (yöneticiler / herkes; girişte kurulum dayatılır) | Better Stack, Statuspage (kurumsal) | yalnız isteğe bağlı TOTP | P0 |
| 55 | İşlem kaydı CSV dışa aktarma (süzgeçle) | Better Stack | yalnız arayüzde liste (GET /api/audit) | P0 |
| 56 | Bakımı etiketle seçme (etiketteki izleyiciler bakım anında) | Better Stack, Uptime Kuma (sayfaya göre) | yalnız tek tek izleyici ya da tümü | P0 |
| 57 | Push gövdesini saklama (cron çıktısının ilk 10 KB'ı) | Healthchecks.io | yalnız ?msg (250 harf) | P0 |
| 58 | İzleyici notu + runbook bağlantısı bildirimde | PagerDuty, Opsgenie | description var, bildirime girmez | P0 |
| 59 | Hata anında traceroute (tanıya eklenir) | Better Stack | diag tek ping + DNS | P1 (yetki/süre tasarımı) |
| 60 | Statuspage uyumlu genel JSON (summary.json) | Statuspage, Instatus | kendi genel JSON'u var, standart biçim yok | P1 |
| 61 | Oturum boşta zaman aşımı ayarı | kurumsal panellerde yaygın | sabit oturum süresi | P1 |
| 62 | Panel girişi IP izin listesi | kurumsal panellerde yaygın | yok (yalnız hız sınırı) | P1 (kilitlenme riski, tasarım) |
| 63 | Abone CSV içe aktarma (onaysız ekleme kararı, KVKK) | Statuspage | yalnız dışa aktarma (subscribers.csv) | P1 (karar) |
| 64 | Olaydan Jira / GitHub issue açma | Better Stack, PagerDuty | yok (webhook şablonuyla elle mümkün) | P1 |

## 6. tur (2026-12-16, ÜRÜN-1)
5. turdaki 53-64 bitti (+65/66 belge). Envanter yeniden tarandı (gelistirme 5b3b42e, grep): e-posta bildiriminde oturumsuz onay
bağlantısı yok (ack_token yok; onay yalnız panel/mobil/Telegram düğmesi); abonelere bakım yalnız oluşturulunca gider (api/subscribers_notify.go
subNotifyMaintenance "yeni bakım"), başlamadan önce hatırlatma yok; durum sayfası erişimi yalnız parola (store/pages.go password_hash),
panel oturumuna bağlı özel sayfa yok; izleyici şablonu yok (yalnız klonla); olay birleştirme yok; kullanıcı grubu/ekip yok
(Pro müşteri kapsamı var); SAML/LDAP yok (yalnız OIDC); ücretsiz haftalık özet yok (Pro zamanlanmış SLA raporu var);
Lighthouse/Web Vitals yok (tarayıcı izleyici migration 9 ile kaldırıldı); Better Stack/Healthchecks.io içe aktarma yok (backup: Kuma, UptimeRobot, CSV).
Rakip bilgisi önceki tur kaynakları (üretici iddiası, bağımsız doğrulama yok).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 67 | Bildirim e-postasında imzalı onay/ertele bağlantısı (oturumsuz, tek kullanımlık, süreli) | PagerDuty, Better Stack | onay yalnız panel/mobil/Telegram | P0 |
| 68 | Bakım hatırlatması: abonelere başlamadan önce (ör. 24 sa) + başladı/bitti iletisi | Statuspage, Instatus | yalnız oluşturulunca e-posta | P0 |
| 69 | Durum sayfası "yalnız panel kullanıcıları" erişimi (oturum/OIDC ile, parolasız) | Better Stack, Statuspage (audience) | yalnız ortak parola | P0 |
| 70 | İzleyici şablonları (kayıtlı varsayılanlardan yeni izleyici: aralık, kanallar, etiketler, konumlar) | Checkly (grup varsayılanı), Better Stack | yalnız klonla | P0 |
| 71 | Ücretsiz haftalık özet e-postası (uptime, olay sayısı, en yavaşlar) | UptimeRobot, HetrixTools | yok (Pro zamanlanmış SLA raporu var) | P1 (Pro ayrımı kararı) |
| 72 | Olay birleştirme (aynı kökten olayları tek olay altında) | Better Stack, PagerDuty | yok | P1 (tasarım) |
| 73 | Ekipler (kullanıcı grubu; kanal/izleyici/yükseltme ekibe bağlanır) | Better Stack, PagerDuty | yok (Pro müşteri kapsamı ayrı) | P1 (tasarım) |
| 74 | LDAP / Active Directory girişi | Zabbix, PRTG | yok (OIDC var) | P1 |
| 75 | SAML SSO | Better Stack, Statuspage | yok (OIDC var) | P1 (bağımlılık) |
| 76 | Lighthouse / Core Web Vitals izleyicisi | Checkly, Pingdom | yok (tarayıcı izleyici kaldırıldı) | P1 (karar: tarayıcı) |
| 77 | Better Stack / Healthchecks.io içe aktarma (API anahtarıyla) | Uptime Kuma topluluk araçları | yalnız Kuma, UptimeRobot, CSV | P1 |

## 7. tur (2026-12-17, ÜRÜN-1)
6. turdaki 67-71, 77 yapıldı; 72 parça parça bitti; 73 tasarım notu, 74-76 karar bekliyor. Envanter yeniden tarandı (gelistirme d446503, grep):
panelde genel arama / komut paleti yok (web/src'de Ctrl+K, metaKey, palet yok); kullanıcı yalnız yöneticinin verdiği parolayla eklenir
(api/users.go Password "sadece eklemede", davet bağlantısı yok); genel durum sayfasında noindex/robots seçeneği yok (yalnız api/ack_link.go);
başka hizmetin durum sayfasını izleyen tür yok (internal/check'te statuspage yok; bizim summary.json yalnız yayın tarafı public_statuspage.go);
ajan macOS derlenmiyor (CI yalnız linux + windows, metrics/source_other.go boş kaynak); GPU metriği yok; log dosyası deseni izleme yok;
içe aktarma uçlarının hata iletileri sabit Türkçe (api/backup.go writeError), EN arayüzde Türkçe görünüyor (77b notu).
Zaten olanlar (eksik sanılmasın): giden webhook HMAC imzası (X-Bekci-Signature), accepted_codes, retry_interval, max_redirects,
API anahtarı süresi, olay/işlem kaydı CSV, kişisel iletişim (api/user_contacts.go), Discord/ntfy/Gotify/Pushover/WhatsApp, Teams Adaptive Card.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 78 | Panelde genel arama / komut paleti (Ctrl+K: izleyici, sunucu, olay, durum sayfası, ayar sayfasına atla) | Better Stack, Grafana, Vercel | yok (grep) | P0 |
| 79 | Kullanıcı davet bağlantısı (e-postayla tek kullanımlık, kullanıcı kendi parolasını koyar) | Better Stack, UptimeRobot (takım) | yalnız yönetici parola verir | P0 |
| 80 | Durum sayfasını arama motorlarından gizle (noindex) seçeneği | Better Stack, Instatus | yok | P0 |
| 81 | Dış hizmet durum sayfası izleyicisi (Statuspage api/v2 summary.json: GitHub, Cloudflare, Atlassian vb.; isteğe bağlı bileşen) | Statuspage (third-party components), IsDown, Better Stack | yok | P0 |
| 82 | İçe aktarma hata iletilerinin EN çevirisi (dile göre) | - (kusur) | sabit Türkçe | P0 |
| 83 | Ajan macOS (darwin) derlemesi + temel metrikler | Netdata, Better Stack (ajan) | yok | P1 |
| 84 | GPU metrikleri (nvidia-smi: kullanım, bellek, sıcaklık) | Netdata, Datadog | yok | P1 |
| 85 | Ajan log dosyası deseni izleme (desen N kez geçince uyarı) | Better Stack Logs, Netdata, Zabbix | yok (eklenti ile elle) | P1 (tasarım) |
| 86 | Android uygulaması | Better Stack, UptimeRobot, Uptime Kuma (topluluk) | yalnız iOS | P1 (büyük) |
| 87 | SCIM kullanıcı sağlama | Better Stack, PagerDuty | yok (OIDC var) | P1 |
| 88 | Kanal başına hız sınırı (saatte en çok N ileti, aşınca özet) | PagerDuty, Opsgenie | toplu kesinti özeti var (46), kanal tavanı yok | P1 |

## 8. tur (2026-12-17, ÜRÜN-1)
7. turdaki 78-82 ve 88 yapıldı; 83-87 karar bekliyor. Envanter yeniden tarandı (gelistirme 3c20865, grep): olay istatistiği yok
(internal, web/src ve Pro'da mttr/mtta 0 eşleşme; incidents.acked_at migration 29'dan beri var, kullanılmıyor); izleyici ayrıntısında
uzun dönem takvim/ısı haritası yok (heatmap 0; SlaCard ve UptimeBars kısa pencere); GraphQL için ayrı denetim yok (http + jsonpath ile elle).
Zaten olanlar: RDAP alan adı süresi, özel CSS, durum sayfası dili, gRPC/MQTT/SNMP/WebSocket/Redis/Mongo türleri, jsonpath.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 89 | Olay istatistikleri: süzgece bağlı özet (toplam, açık, MTTA ortalama onay süresi, MTTR ortalama düzelme süresi, en çok olay çıkaran 5 izleyici) | PagerDuty Analytics, Better Stack, incident.io | yok (grep) | P0 |
| 90 | İzleyici takvim ısı haritası (365 gün günlük uptime) | UptimeRobot (yıllık rapor), Better Stack (üretici iddiası) | yok | P1 |
| 91 | GraphQL denetimi kolaylığı (200 + errors[] = kapalı, sorgu alanı) | Checkly, Better Stack | http + jsonpath ile elle | P1 |

## 9. tur (2026-12-17, ÜRÜN-1)
8. turdaki 89-91 yapıldı (89c, 90, 91 dahil). Envanter yeniden tarandı (gelistirme 2f3b165, grep):
parola girişini kapatıp yalnız OIDC zorlama yok (api/oidc.go ve store'da oidc_only/disable_password 0 eşleşme); genel durum sayfası olayları
yalnız pencere kadar gösterir (api/public_incidents.go IncidentsFor now-window, publicIncidentLimit), ayrı geçmiş arşivi yok;
kanal listesinde Splunk On-Call (VictorOps) ve SIGNL4 yok (notify/kanal Register listesi, 28 tür); ajan en çok kaynak kullanan süreçleri
göndermiyor (metrics'te top_proc/processes 0), başarısız systemd birimi uyarısı yok (inventory_linux.go cgroup tabanlı, durum yok);
gelen uyarı yalnız Alertmanager v4 + Grafana (incoming.Parse), özel JSON alan eşlemesi yok; LDAP izleyicisi yok (internal/check'te ldap 0);
elle durum verilen izleyici türü yok (monitorTypes.ts'te manual 0).
Zaten olanlar: OAuth2 istemci kimliği (http_extras.go oauthCache), mTLS istemci sertifikası, Telegram konu kimliği, Google Chat/Mattermost/
Rocket.Chat/Matrix/Opsgenie/PagerDuty, ağ/sıcaklık/swap/yük kuralları, tekrarlı bakım (cron), durum sayfasında uptime gizleme.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 92 | Yalnız SSO girişi: OIDC açıkken parola girişini kapat (kurtarma için ortam değişkeni ile geri açma, ilk kurulum hariç) | Better Stack (SSO enforce), Grafana, GitLab | yok (grep) | P0 |
| 93 | Durum sayfası olay geçmişi arşivi (/durum/{slug}/gecmis: ay ay, sayfalı, elle + otomatik olaylar) | Statuspage (/history), Instatus, Better Stack | yalnız pencere kadar | P0 |
| 94 | Splunk On-Call (VictorOps REST) ve SIGNL4 bildirim kanalları | Uptime Kuma, Better Stack | yok | P0 |
| 95 | Başarısız systemd birimi uyarısı (failed units, ad süzgeci) | Netdata, Zabbix, HetrixTools (servis izleme) | yok | P0 |
| 96 | Sunucu ayrıntısında en çok CPU/RAM kullanan 10 süreç (anlık) | HetrixTools, Netdata, Beszel | yok | P1 |
| 97 | Genel gelen webhook: özel JSON için alan eşlemesi (durum, başlık, parmak izi; Zabbix/Sentry/Datadog) | Better Stack (incoming webhook), PagerDuty Events v2 | yalnız AM + Grafana | P1 (tasarım) |
| 98 | LDAP izleyicisi (bind + arama, LDAPS/StartTLS) | Zabbix, PRTG | yok | P1 |
| 99 | DNS yayılım denetimi (birden çok genel çözümleyicide aynı yanıt) | dnschecker türü araçlar, Site24x7 | tek sunucu + all_ns (yetkili) | P1 |
| 100 | Prometheus/OpenMetrics hedefinden metrik eşiği (http türünde /metrics satırı seçimi) | Grafana Synthetic, Netdata | yok (jsonpath var) | P1 |
| 101 | Elle izleyici türü (durumu kullanıcı yukarı/aşağı ayarlar; dış süreçlerin durumu için) | Uptime Kuma 2.0 (Manual) | yok; elle olay var | P1 |

## 10. tur (2026-12-17, ÜRÜN-1)
9. turdaki 92-101 yapıldı (96w Windows süreçleri dahil). Envanter yeniden tarandı (gelistirme d923819, grep):
izleyici türleri (internal/check: snmp, mqtt, grpc, redis, mongodb, websocket, smtp, docker, kafka, ldap, manual, statuspage, prom ...) ve
kanallar (signal, whatsapp, gotify, pushover, teams, homeassistant, netgsm, twilio, signl4, splunkoncall, apprise, bark, line ...) geniş;
kalan boşluklar sunucu tarafında ve küçük kanal/sayfa ayrıntılarında. Kanıtlar:
sunucular (probes) rol/bölge/sağlayıcı alanı taşıyor (store/topology.go migration 50) ama pages/ServerList.svelte'de region/provider 0 eşleşme,
süzgeç/gruplama yok; ajan /proc/stat'ta Iowait ve Steal okuyor (metrics/source_linux.go:136) ama göndermiyor (metrics/types.go 0, servers/alerts.go
Metric listesinde yok); saat eşitleme durumu (adjtimex/timesync/ntp_offset) 0 eşleşme; durum sayfası kendi favicon'unu vermiyor
(PublicStatus.svelte, spa_status.go favicon 0); kanal listesinde Webex, AWS SNS, DingTalk, WeCom, Zulip 0; SSH komut denetimi yok
(check'te ssh yalnız sftp.go); kayıtlı süzgeç görünümü (saved_view/saved_filter) ve TV/duvar kipi (kiosk/wallboard) 0; conntrack ve TCP
yeniden iletim 0; HTTP önbellek kırıcı (cache_bust) 0.
Zaten olanlar: olay CSV (api/misc.go incidents csv), Docker konteyner kuralı (MetricContainer), disk okuma/yazma hızı (DiskReadBps),
alan adı süresi (rdap), hatırlatma (KindReminder), azami yönlendirme (max_redirects).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 102 | Sunucu listesinde rol/bölge/sağlayıcı süzgeci ve gruplama (veri zaten var) | HetrixTools (gruplar), Netdata (rooms), Zabbix (host group) | alanlar var, liste kullanmıyor | P0 |
| 103 | CPU iowait ve steal yüzdesi: tel alanı, ServerDetail grafiği, kural (iowait > N, steal > N) | Netdata, HetrixTools, Zabbix | okunuyor, gönderilmiyor | P0 |
| 104 | Sunucu saati eşitlenmemiş uyarısı (adjtimex STA_UNSYNC + maxerror; Windows w32tm durumu) | Netdata (timex alarmı), Zabbix | yok | P0 |
| 105 | Durum sayfası favicon'u sayfa logosundan (logo yoksa Bekci simgesi) | Statuspage, Instatus, Better Stack | yok | P0 |
| 106 | Cisco Webex ve AWS SNS bildirim kanalları | Grafana alerting contact points | yok | P0 |
| 107 | SSH komut izleyicisi (anahtarla bağlan, komut çıkış kodu/çıktı eşleşmesi, host key sabitleme) | Zabbix (ssh.run), PRTG, Checkmk | yok | P1 (güvenlik tasarımı) |
| 108 | İzleyici listesinde kayıtlı süzgeç görünümleri (kullanıcı başına) | Better Stack, Grafana | yok | P1 |
| 109 | TV / duvar ekranı kipi (kenar çubuğusuz, kendini yenileyen büyük durum ızgarası) | Better Stack (TV dashboard), Netdata | yok | P1 |
| 110 | conntrack tablo doluluğu ve TCP yeniden iletim oranı metrikleri | Netdata | yok | P1 |
| 111 | HTTP önbellek kırıcı sorgu parametresi | Uptime Kuma 2.x (sürüm notu, doğrulanmadı) | yok | P1 |
| 112 | DingTalk, WeCom, Zulip kanalları (webhook/apprise ile kısmen karşılanıyor) | Grafana, Uptime Kuma | yok | P1 (düşük) |

## 11. tur (2026-12-18, ÜRÜN-1)
10. turdaki 102-112 yapıldı (104w, 109b dahil; 107 SSH P1 kaldı). Envanter yeniden tarandı (gelistirme, grep):
kanallar 36 kayıt (notify Register: apprise..zulip; feishu/lark, threema, pagertree, alertmanager 0); sunucu kuralları
(servers/alerts.go: cpu, mem, swap, disk, load, temp, net, container, reboot, inode, zombies, failed_units, iowait, steal, clock, conntrack, tcp_retrans).
Kanıtlar: düzelme tek başarılı denetimde (engine/runner.go r.retries yalnız down yönünde, recovery/resolve_delay 0 eşleşme);
kararsızlık (flapping) algılama yok (flap yalnız abone e-postası collapseFlaps); ajan ağda yalnız BytesRecv/BytesSent okuyor
(metrics/source_linux.go:284, Errin/Dropin 0); RAID/ZFS (mdstat, zpool) 0 (yalnız scripts/eklentiler mdadm örneği, kurulum ister);
PSI (/proc/pressure) 0; file-nr 0; aylık trafik/bandwidth 0; tailscale yalnız arayüz süzgecinde (metrics/filters.go).
Zaten olanlar: yavaş yanıt (degraded) olayı (engine/slow.go), port açıldı/kapandı çizelgesi (servers/changes.go), sıcaklık kuralı (temp),
swap kuralı, rdap alan adı süresi.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 113 | Düzelme onayı: N ardışık başarılı denetimden sonra up / olay kapanır | Better Stack (recovery period), Checkly, Zabbix | yok, ilk başarıda kapanır | P0 |
| 114 | Kararsızlık (flapping) algılama: pencerede N durum değişimi -> tek olay, ara bildirimler bastırılır | Nagios, Checkmk, Zabbix | yok | P1 (113 sonrası) |
| 115 | Ağ arayüzü hata/düşürme oranı (rx/tx errors, drops) + kural | Netdata, Zabbix | yok | P0 |
| 116 | Yerleşik RAID (mdadm /proc/mdstat) ve ZFS havuz sağlığı: degraded -> olay + çizelge | HetrixTools (RAID), Netdata, Checkmk | yalnız eklenti örneği | P0 |
| 117 | PSI baskı metrikleri (/proc/pressure cpu/memory/io some avg60) + kural | Netdata | yok | P0 |
| 118 | Açık dosya tanıtıcısı doluluğu (file-nr) ve swap giriş/çıkış hızı | Netdata, Zabbix | yok | P1 |
| 119 | Aylık ağ trafiği toplamı ve 95. yüzdelik (faturalama) | HetrixTools, LibreNMS | yok | P1 |
| 120 | Feishu/Lark, Threema, PagerTree kanalları | Uptime Kuma | yok | P1 (düşük) |
| 121 | Alertmanager'a çıkış kanalı (POST /api/v2/alerts, düzelmede endsAt) | Grafana contact points | yok | P1 |
| 122 | Tailscale ping izleyicisi (ajan üstünden) | Uptime Kuma | yok | P1 (düşük) |
| 123 | İşletim sistemi destek sonu (EOL) uyarısı envanterdeki sürümden | (doğrulanmadı; endoflife.date verisi) | yok | P1 (karar: dış veri) |

## 12. tur (2026-12-18, ÜRÜN-1)
11. turdaki 113-121 yapıldı (122 Tailscale, 123 OS EOL P1 kaldı). Envanter yeniden tarandı (gelistirme, grep):
izleyici türleri 50+ (grpc, mqtt, websocket, snmp, redis, mongodb, smtp, docker dahil; mTLS http_extras.go, push grace_sec var);
sunucu kuralları (servers/alerts.go) 11. turdakilere ek fd, swap_io, psi_mem, psi_io, net_err, net_drop, raid.
Kanıtlar: disk G/Ç yalnız toplam bayt/sn (metrics/types.go disk_read_bps/disk_write_bps; diskstats io_ticks/await 0, disk kuralı yalnız doluluk);
Windows hizmet durumu 0 (metrics/*windows*.go içinde hizmet okuma yok; Linux'ta failed_units var);
konteyner cpu/mem/mem_limit tel'de var (metrics/types.go) ama kural yalnız çalışmıyor/yeniden başladı (MetricContainer; servers/ altında mem_limit yalnız rollup.go);
SPF/DMARC/DKIM 0 (internal/ altında dmarc eşleşmesi yok, rbl.go'daki spf yalnız spfbl.net listesi);
push gövdesinde anahtar sözcük süzgeci 0 (check/push.go keyword yok); operstate/bağlantı düştü 0; TCP durum sayıları (TIME_WAIT) 0;
smartctl 0 (yalnız scripts/eklentiler örneği); TLS sertifika parmak izi değişimi 0 (check/tlscert.go Fingerprint yok);
konteyner Health envanterde toplanıyor (metrics/inventory_collect.go:130) ama unhealthy için olay yok (servers/ eşleşme 0).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 124 | Disk meşguliyeti % ve ortalama G/Ç gecikmesi (await ms) disk başına + kural | Netdata, Zabbix | yalnız toplam bayt/sn | P0 |
| 125 | Windows hizmetleri: otomatik başlayan ama durmuş hizmet -> olay (Linux failed_units eşdeğeri, ad süzgeci) | Zabbix, Checkmk, PRTG | yok | P0 |
| 126 | Konteyner kaynak kuralı: bellek limitinin %'si, CPU % (veri tel'de var) | Netdata (cgroups), HetrixTools | yalnız durum kuralı | P0 |
| 127 | E-posta alan adı kayıtları: SPF ve DMARC var/geçerli, DKIM seçicisi, MX (yeni tür mailauth) | MXToolbox, HetrixTools (doğrulanmadı) | yok | P0 |
| 128 | Push gövdesinde başarı/başarısızlık anahtar sözcüğü (gövde 'ERROR' içeriyorsa down) | Healthchecks.io (keyword filter) | gövde saklanıyor, süzgeç yok | P1 |
| 129 | Konteyner healthcheck unhealthy -> olay (envanterdeki Health) | Netdata, Uptime Kuma (docker türü) | toplanıyor, olay yok | P1 |
| 130 | Ağ arayüzü bağlantısı düştü / hızı değişti (operstate, speed) çizelge + olay | Netdata, Zabbix | yok | P1 |
| 131 | TCP bağlantı durumu sayıları (ESTABLISHED, TIME_WAIT) + kural | Netdata, Zabbix | yok | P1 |
| 132 | Yerleşik SMART disk sağlığı (smartctl -H, yeniden ayrılmış sektör; HOST_ROOT chroot) | Netdata, Checkmk | yalnız eklenti örneği | P1 |
| 133 | TLS sertifikası beklenmeden değişti (parmak izi / düzenleyici değişimi) bildirimi | (doğrulanmadı; CT izleme #38 kısmen) | yok | P1 |

## 13. tur (2026-12-18, ÜRÜN-1)
12. turun tamamı yapıldı (124-133; 130w Windows dahil). 122 Tailscale, 123 OS EOL P1 kaldı. Envanter yeniden tarandı (gelistirme f60a3be, grep):
sunucu kuralları servers/alerts.go'da 40+ metrik (cpu..container_cpu, smart, net_link, tcp_*, disk_busy/await, güvenlik kuralları);
izleyici türleri 50+ (alan adı süresi, yavaş yanıt, NTP, oyun sunucusu, ters kip zaten var).
Kanıtlar: salt okunur yeniden bağlanan dosya sistemi 0 (internal/metrics ve servers içinde remount/readonly eşleşmesi yok; disk kuralı yalnız doluluk);
çekirdek hata satırları 0 (oom_linux.go /dev/kmsg'yi yalnız OOM için okuyor; "I/O error", "EXT4-fs error", "blocked for more", "segfault" eşleşmesi yok);
veritabanı replikasyon gecikmesi 0 (check/postgres.go, mysql.go, sql_common.go alanları host/port/db/query/expected/tls; pg_stat_replication, Seconds_Behind yok);
Redis rol/master_link/maxmemory 0 (check/redis.go); UPS (upsc/apcaccess) 0; LVM thin pool (lvs) 0; ipmitool 0;
başarılı SSH girişi bildirimi 0 (security yalnız başarısız sayıyor; testdata'da Accepted satırları var); sunucu genel IP değişimi 0 (public_ip yok).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 134 | Dosya sistemi salt okunura düştü (ro yeniden bağlama; /proc/mounts seçenekleri, izlenen bölümlerde) -> çizelge + kural | Zabbix (Linux şablonu "Filesystem has become read-only"), Netdata | yok | P0 |
| 135 | Çekirdek hata satırları: /dev/kmsg'de G/Ç hatası, dosya sistemi hatası, hung task, MCE, segfault sayısı -> HostEvent + kural kernel_err | Checkmk (logwatch), Netdata (systemd-journal) | yalnız OOM | P0 |
| 136 | PostgreSQL izleyicide replikasyon: yedekte gecikme sn (pg_last_xact_replay_timestamp), birincilde bağlı yedek sayısı alt sınırı | Zabbix PostgreSQL şablonu, Netdata, Datadog | yok | P0 |
| 137 | MySQL/MariaDB izleyicide replika: SHOW REPLICA STATUS IO/SQL çalışıyor + Seconds_Behind_Source eşiği | Zabbix MySQL şablonu, Netdata | yok | P0 |
| 138 | Redis izleyicide rol beklentisi + master_link_status + used_memory/maxmemory % eşiği | Netdata, Zabbix Redis | yok | P1 |
| 139 | UPS durumu (NUT upsc / apcupsd apcaccess): akü modunda, şarj %, kalan dk -> kural | Netdata (nut, apcupsd), Zabbix | yok | P1 |
| 140 | LVM thin pool veri/metadata doluluğu (lvs data_percent/metadata_percent, HOST_ROOT chroot) -> kural | Netdata (lvm) | yok | P1 |
| 141 | Başarılı SSH girişi bildirimi (root ya da yeni IP; karar: gürültü, isteğe bağlı) | HetrixTools (doğrulanmadı), Wazuh | yalnız başarısız giriş sayısı | P1 |
| 142 | IPMI/BMC sensörleri (ipmitool sdr: fan, PSU, sıcaklık) | Netdata (freeipmi), Checkmk | yok | P1 |
| 143 | Sunucu genel IP adresi değişti (karar: dış hizmete sorma, gizlilik) | HetrixTools (doğrulanmadı) | yok | P1 |

## 14. tur (2026-12-18, ÜRÜN-1)
13. turun yapılabilir maddeleri bitti (134-140, 142); 141 başarılı SSH girişi ve 143 genel IP karar olarak P1'de. Envanter yeniden tarandı (gelistirme 946be0d, grep):
sunucu kuralları 40+ (servers/alerts.go: ... container_mem/cpu/health, ro_fs, kernel_err, ups, lvm_thin, ipmi); izleyici türleri internal/check altında 50+.
Kanıtlar: konteyner yeniden başlama yalnız çizelge olayı (servers/changes.go EventContainerRestarted), kural yok;
dinleyen portlar envanterde var (metrics/inventory.go InvPort) ama "beklenen port dinlemiyor" kuralı yok;
PostgreSQL izleyici yalnız host/port/db/query/expected/sslmode + replikasyon (check/postgres.go; pg_stat_activity, max_connections yok);
Elasticsearch/OpenSearch 0, memcached izleyici 0 (internal/check), php-fpm 0, wireguard 0, haproxy yalnız envanter yol listesinde;
S3 nesne tazeliği 0 (sigv4 yalnız notify/kanal/sns.go).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 144 | Konteyner yeniden başlama döngüsü kuralı: pencerede N yeniden başlama (RestartCount farkı) -> olay, konu konteyner adı | Netdata (docker), Zabbix Docker şablonu | yalnız çizelge olayı | P0 |
| 145 | Beklenen port dinlemiyor kuralı: kuralda port listesi (ör. 443,3306), envanterdeki dinleyen soketlerde yoksa olay | Zabbix (net.tcp.listen), Checkmk | envanterde liste var, kural yok | P0 |
| 146 | PostgreSQL izleyicide bağlantı doluluğu % (pg_stat_activity / max_connections) ve en uzun işlem/boşta işlem süresi eşiği | Zabbix PostgreSQL şablonu, Netdata | yok | P0 |
| 147 | Elasticsearch/OpenSearch küme sağlığı izleyici türü (_cluster/health: status yellow/red, atanmamış shard) | Zabbix, Netdata, Datadog | yok (json anahtar sözcükle kısmen) | P0 |
| 148 | MySQL izleyicide bağlantı doluluğu % (Threads_connected / max_connections) (karar: Pro mysql denetimiyle çakışma) | Zabbix MySQL şablonu | Pro yerleşik denetimde var, izleyicide yok | P1 |
| 149 | Memcached izleyicisi (stats: çalışıyor, evictions artışı, isabet oranı) | Netdata, Zabbix | yok | P1 |
| 150 | php-fpm havuz durumu (status: listen queue, max children reached) (karar: Pro hosting denetimi) | Netdata, Zabbix | yok | P1 |
| 151 | S3 uyumlu depoda yedek tazeliği: önek altındaki en yeni nesnenin yaşı/boyutu | Cronitor benzeri (doğrulanmadı), Zabbix özel | yok | P1 |
| 152 | WireGuard eş tazeliği: son el sıkışma > N dk (ajan, wg show) | Netdata (wireguard) | yok | P1 |
| 153 | HAProxy arka uç durumu (stats CSV: DOWN sunucu sayısı) | Netdata (haproxy), Zabbix | yok | P1 |

## 15. tur (2026-12-18, ÜRÜN-1)
14. turun yapılabilir maddeleri bitti (144-147, 149, 151-153); 148 MySQL bağlantı % ve 150 php-fpm karar olarak P1'de. Envanter yeniden tarandı (gelistirme 6d05a01, grep):
sunucu kuralları 40+ (servers/alerts.go: ... container_restart, port_listen, wg_peer, temp dahil); izleyici türleri internal/check altında 55 (s3, haproxy, memcached, elasticsearch dahil).
Kanıtlar: MongoDB izleyici yalnız ping (check/mongodb.go RunCommand ping; hello/replSetGetStatus yok);
proxmox/ceph/kubernetes/etcd/keepalived/vrrp internal altında 0 (proxmox yalnız metrics/filters.go arayüz adı süzgecinde);
Redis izleyici yalnız key + expected değer, rol, bellek (check/redis.go; LLEN/XLEN uzunluk eşiği yok);
mailauth'ta MTA-STS/TLS-RPT 0; Kafka izleyici el yazımı protokol, tüketici grubu gecikmesi yok (check/kafka.go alanları brokers/topic/produce);
SSH yalnız SFTP içinde giriş ile host_key sabitleme (kimliksiz anahtar değişimi izleyicisi yok); Docker Swarm 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 154 | MongoDB izleyicide replika seti: hello ile birincil var mı / beklenen rol, replSetGetStatus ile sağlıksız üye sayısı ve en büyük gecikme sn | Zabbix MongoDB şablonu, Netdata (mongodb) | yalnız ping | P0 |
| 155 | Proxmox VE izleyici türü (API belirteci): düğüm çevrimiçi, seçili VM/CT çalışıyor mu, depolama doluluğu % | Zabbix Proxmox şablonu, Netdata (proxmox) | yok | P0 |
| 156 | Redis izleyicide kuyruk uzunluğu eşiği: anahtar türüne göre LLEN/XLEN/ZCARD/SCARD > N (Sidekiq/Celery/BullMQ kuyrukları) | Netdata (redis), Sidekiq/Celery izleme araçları | yok | P0 |
| 157 | E-posta alan adı denetiminde MTA-STS (_mta-sts TXT + https://mta-sts.<alan>/.well-known/mta-sts.txt, mode, mx eşleşmesi) ve TLS-RPT (_smtp._tls) | MXToolbox, Hardenize | yok | P0 |
| 158 | Kafka tüketici grubu gecikmesi (OffsetFetch + ListOffsets, bölüm toplamı > N) (el yazımı protokole iki istek) | Burrow, Netdata, Zabbix | yok | P1 |
| 159 | Keepalived/VRRP kayan IP: VIP hangi sunucuda (ajan arayüz adresleri), yer değiştirdi çizelge olayı, hiçbir yerde yok -> olay (karar: filo düzeyi kural) | Zabbix keepalived şablonu | yok | P1 |
| 160 | Ceph küme sağlığı (HEALTH_WARN/ERR, OSD down sayısı; ajan ceph -s -f json ya da mgr REST) | Netdata (ceph), Zabbix | yok | P1 |
| 161 | Kubernetes düğüm NotReady / pod CrashLoopBackOff (API belirteci) (karar: kapsam, ayrı ajan mı) | Better Stack, Datadog, Netdata | yok | P1 |
| 162 | SSH host anahtarı değişti izleyicisi (kimliksiz el sıkışma, parmak izi sabitleme, banner) | Zabbix (ssh.run), Nagios check_ssh | yalnız SFTP içinde girişle | P1 |
| 163 | Docker Swarm servis kopyaları (çalışan < istenen -> olay) | Netdata (docker swarm), Portainer | yok | P1 |

## 16. tur (2026-12-18, ÜRÜN-1)
15. turun yapılabilir maddeleri bitti (154-158, 160, 162, 163); 159 keepalived ve 161 Kubernetes karar olarak P1'de. Envanter yeniden tarandı (gelistirme 4dd46a3 sonrası, grep):
sunucu kuralları 50 (servers/alerts.go Metrics; ceph, swarm_replicas dahil), izleyici türleri internal/check altında 57 (ssh, proxmox dahil), bildirim kanalı 39 (notify/kanal Register).
Kanıtlar: OOM kaydı ajan tarafından toplanıyor ve zaman çizelgesine yazılıyor (metrics/oom.go, servers/changes.go EventOOM) ama hiçbir kural saymıyor (servers/alerts.go Metrics içinde oom yok; kernel_err süzgeci oom'u reddeder, kernelerr_test);
PostgreSQL/MySQL çoğaltma gecikmesi, ping kayıp % zaten var (postgres.go replica_max_lag_sec, mysql.go replica_check, ping.go max_loss_pct);
ZooKeeper, Nextcloud Talk, incident.io, Squadcast/Rootly, SMS sağlayıcısı (ClickSend/Vonage) internal altında 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 164 | OOM kuralı oom: pencerede bellek yetmediği için öldürülen süreç sayısı, süzgeç süreç adı, konu en çok öldürülen süreç | Netdata (oom_kill alarmı), Zabbix Linux şablonu | kayıt var, kural yok | P0 |
| 165 | Nextcloud Talk bildirim kanalı (bot, HMAC-SHA256 imzalı istek) | Apprise, Uptime Kuma | yok | P1 |
| 166 | incident.io bildirim kanalı (Alert Events HTTP API, deduplication_key ile çözülme) | Grafana, Better Stack | yok | P1 |
| 167 | ZooKeeper izleyici türü (ruok/mntr: zk_server_state, bekleyen istek, takipçi sayısı) | Zabbix ZooKeeper şablonu, Netdata | yok | P1 |
| 168 | Squadcast / Rootly bildirim kanalları (gelen webhook olay uçları) | Uptime Kuma (Squadcast), Grafana | yok | P1 |
| 169 | SMS sağlayıcısı (ClickSend/Vonage) (karar: hangi sağlayıcı, ücretli) | Uptime Kuma, Better Stack | yalnız Twilio, NetGSM | P1 |

## 17. tur (2026-12-18, ÜRÜN-1)
16. turun yapılabilir maddeleri bitti (164-168); 169 SMS sağlayıcısı karar olarak P1'de. Envanter yeniden tarandı (gelistirme 484551e, grep): sunucu kuralları 50, izleyici türleri internal/check altında 58, bildirim kanalı 41 dosya.
Kanıt (internal altında grep, test hariç dosya sayısı): vault 0, consul 0, etcd 0, nats 0, clickhouse 0, pgbouncer 0, fail2ban 0, crowdsec 0, cassandra 0, bimi 0. Genel HTTP + JSON denetimi var (http_asserts) ama Vault 429/503 kodlarını yedek/mühürlü anlamında kullanır; genel HTTP izleyicisi yedeği çalışmıyor, mühürlü sunucuyu yalnız kodla görür.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 170 | HashiCorp Vault / OpenBao izleyici türü (sys/health: başlatılmamış, mühürlü, yedek, etkin düğüm şartı) | Zabbix HashiCorp Vault şablonu, Netdata | yok | P0 |
| 171 | Consul izleyici türü (status/leader lider var mı, health/state/critical kritik denetim sayısı, ACL belirteci) | Zabbix Consul şablonu, Netdata | yok | P0 |
| 172 | PgBouncer izleyici türü (yönetim konsolu SHOW POOLS: cl_waiting, maxwait, havuz süzgeci) | Zabbix PgBouncer şablonu, Netdata | yok | P0 |
| 173 | etcd izleyici türü (/health, /metrics has_leader, leader_changes, db boyutu %) | Zabbix etcd şablonu, Netdata | yok | P0 |
| 174 | NATS izleyici türü (/healthz, /varz slow_consumers, bağlantı sınırı %) | Netdata nats, Zabbix | yok | P1 |
| 175 | ClickHouse izleyici türü (/ping, /replicas_status gecikmesi) | Zabbix ClickHouse şablonu, Netdata | yok | P1 |
| 176 | fail2ban sunucu kuralı (jail başına yasaklı IP sayısı; ajan fail2ban-client) | Netdata fail2ban | yok | P1 |
| 177 | CrowdSec sunucu kuralı (etkin karar sayısı, bouncer bağlı mı) (karar: yerel API kimliği) | Netdata crowdsec | yok | P1 |
| 178 | BIMI kaydı denetimi mailauth içinde (default._bimi TXT, l= SVG ve a= VMC adresi erişilebilir) | MXToolbox, EasyDMARC | yok (dkim var, bimi 0) | P1 |
| 179 | Cassandra izleyici türü (CQL yerel protokol, düğüm durumu) (karar: protokol kütüphanesi) | Zabbix Cassandra şablonu | yok | P1 |

## 18. tur (2026-12-19, ÜRÜN-1)
17. turun yapılabilir maddeleri bitti (170-175, 178); 176/177/179 karar olarak P1'de. Envanter yeniden tarandı (gelistirme b532a17, grep): izleyici dosyaları internal/check altında 71 (test hariç), bildirim kanalı dosyası notify/kanal altında 58.
Kanıt (internal altında grep, test hariç dosya sayısı): wsrep 0, galera 0, patroni 0, datfrozenxid 0, cluster_state 0, "api/v1/targets" 0, traefik 0 (yalnız metrics/inventory_collect.go içinde ad), pdns/powerdns 0, restic 0, borg 0, zenduty 0, ilert 0, influx 0. Redis Sentinel yok (auth.go eşleşmesi Go hata sabiti). Docker kapsayıcı sağlığı (docker.go unhealthy) zaten var.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 180 | MySQL/MariaDB izleyicide Galera küme denetimi (wsrep_ready ON, wsrep_local_state_comment Synced, wsrep_cluster_size alt sınırı, wsrep_cluster_status Primary) | Zabbix MySQL/Galera şablonu, Netdata mysql | yok (wsrep 0) | P0 |
| 181 | Redis izleyicide küme ve Sentinel: CLUSTER INFO cluster_state ok + başarısız slot; Sentinel kipi SENTINEL masters (asıl adı, odd/sdown, quorum) | Zabbix Redis şablonu, Netdata redis | yok (cluster_state 0) | P0 |
| 182 | PostgreSQL izleyicide işlem kimliği sarması yaşı (en büyük age(datfrozenxid), 2^31 sınırına %; autovacuum çalışmıyor uyarısı) | Zabbix PostgreSQL şablonu (pgsql.db.age), Netdata postgres | yok (datfrozenxid 0) | P0 |
| 183 | Patroni izleyici türü (REST /cluster: lider var mı, üye durumu running/streaming, en büyük gecikme MB, isteğe bağlı Basic) | Zabbix Patroni şablonu, Netdata | yok (patroni 0) | P0 |
| 184 | Prometheus hedef sağlığı izleyici türü (/api/v1/targets?state=active: health down hedef sayısı, iş süzgeci) | Grafana, Netdata | yok (prom_metric yalnız tek metrik) | P1 |
| 185 | Traefik izleyici türü (/ping, /api/overview routers/services errors ve warnings) | Netdata traefik, Zabbix | yok | P1 |
| 186 | PowerDNS (Authoritative/Recursor) izleyici türü (/api/v1/servers/localhost/statistics, X-API-Key: servfail oranı, gecikme) | Zabbix PowerDNS şablonu, Netdata | yok | P1 |
| 187 | restic/borg yedek tazeliği sunucu kuralı (son anlık görüntü yaşı) (karar: depo parolasının ajanda tutulması) | Netdata (restic yok, borg eklentisi), HetrixTools yok | yok | P1 |
| 188 | Zenduty ve ilert bildirim kanalları (gelen olay uçları, çözülme anahtarı) | Grafana (ilert), Better Stack (entegrasyonlar) | yok | P1 |
| 189 | InfluxDB izleyici türü (/health pass, v2 belirteç, isteğe bağlı Flux sorgusu boş mu) (karar: genel HTTP JSON yeterli mi) | Zabbix InfluxDB şablonu | yok (http_asserts ile kısmen) | P1 |

## 19. tur (2026-12-19, ÜRÜN-1)
18. turun yapılabilir maddeleri bitti (180-186); 187-189 P1 (karar). Envanter yeniden tarandı (gelistirme 1da3862): izleyici dosyaları internal/check altında 77 (test hariç).
Kanıt (internal altında grep -rli, test hariç dosya sayısı): nomad 0, beanstalk 0, couchdb 0, upstreams 0, json/v1 0, solr 0, supervisor 0, envoy 0, coredns 0, kong 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 190 | HashiCorp Nomad izleyici türü (/v1/status/leader boşsa down, /v1/nodes ready dışı düğüm sayısı sınırı, ACL belirteci X-Nomad-Token sır) | Zabbix Nomad şablonu, Netdata | yok (nomad 0) | P0 |
| 191 | Beanstalkd izleyici türü (stats / stats-tube: current-jobs-ready ve current-jobs-buried sınırı, tüp süzgeci) | Zabbix şablonu, Netdata beanstalk | yok (beanstalk 0) | P0 |
| 192 | CouchDB izleyici türü (/_up status ok, /_membership all_nodes ile cluster_nodes farkı, Basic kimlik) | Zabbix CouchDB şablonu, Netdata couchdb | yok (couchdb 0) | P0 |
| 193 | Caddy yönetim API izleyici türü (/reverse_proxy/upstreams: fails > 0 upstream sayısı sınırı, adres süzgeci) | Netdata (caddy), Prometheus caddy metrikleri | yok (upstreams 0) | P0 |
| 194 | BIND istatistik kanalı izleyici türü (/json/v1/server: iki denetim arası SERVFAIL oranı) | Zabbix BIND şablonu, Netdata bind | yok (json/v1 0) | P1 |
| 195 | Apache Solr izleyici türü (/solr/admin/cores?action=STATUS initFailures, çekirdek ping) | Zabbix Solr şablonu | yok (solr 0) | P1 |
| 196 | Supervisor XML-RPC izleyici türü (getAllProcessInfo: RUNNING dışı süreç) (karar: inet_http_server açılmalı, sunucu kuralı mı) | Netdata supervisord | yok (supervisor 0) | P1 |
| 197 | Envoy yönetim izleyici türü (/clusters health_flags sağlıksız uç sayısı) | Netdata envoy | yok (envoy 0) | P1 |
| 198 | CoreDNS izleyici türü (/health + /ready, isteğe bağlı metrik) (karar: http izleyici yeterli mi) | Netdata coredns | yok (http ile kısmen) | P1 |
| 199 | Kong Gateway izleyici türü (/status database.reachable, bağlantı sayıları) | Zabbix Kong şablonu | yok (kong 0) | P1 |

## 20. tur (2026-12-19, ÜRÜN-1)
19. turun yapılabilir maddeleri bitti (190-195, 197, 199); 196/198 P1 (karar). Envanter yeniden tarandı (gelistirme 0e84729): izleyici dosyaları internal/check altında 83 (test hariç).
Kanıt (internal altında grep -rli, test hariç dosya sayısı): connectors 0, jenkins 0, airflow 0, harbor 0, logstash 0, flink 0, pulsar 0, jolokia 0, typesense 0, meilisearch 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 200 | Kafka Connect izleyici türü (/connectors?expand=status: FAILED bağlayıcı ve görev sayısı sınırı, bağlayıcı süzgeci, Basic kimlik) | Zabbix Kafka Connect, Datadog, Netdata | yok (connectors 0) | P0 |
| 201 | Jenkins izleyici türü (/computer/api/json çevrimdışı ajan sayısı, kuyrukta bekleyen iş sınırı, API belirteci sır) | Zabbix Jenkins şablonu, Datadog | yok (jenkins 0) | P0 |
| 202 | Apache Airflow izleyici türü (/health metadatabase + scheduler/triggerer durumu, son kalp atışı yaşı) | Datadog Airflow, Zabbix | yok (airflow 0) | P0 |
| 203 | Harbor kayıt izleyici türü (/api/v2.0/health bileşen başına healthy dışı) | Zabbix Harbor şablonu | yok (harbor 0) | P0 |
| 204 | Logstash izleyici türü (/_node/stats ya da _health_report: pipeline durumu, olay kuyruğu doluluğu) | Zabbix, Datadog, Netdata logstash | yok (logstash 0) | P1 |
| 205 | Apache Flink izleyici türü (/jobs/overview FAILED/RESTARTING iş sayısı, görev yöneticisi sayısı) | Datadog Flink, Netdata | yok (flink 0) | P0 (yapıldı 2026-12-19) |
| 206 | Apache Pulsar izleyici türü (/admin/v2/brokers/health, isteğe bağlı konu backlog sınırı) (karar: talep) | Datadog Pulsar, Netdata pulsar | yok (pulsar 0) | P1 |
| 207 | ActiveMQ Artemis/Classic izleyici türü (Jolokia: kuyruk derinliği, tüketici sayısı) (karar: Jolokia bağımlılığı) | Zabbix ActiveMQ, Netdata activemq | yok (jolokia 0) | P1 |
| 208 | Typesense izleyici türü (/health ok, /stats.json gecikme) (karar: http yeterli mi) | Netdata | yok (typesense 0) | P1 |
| 209 | Meilisearch izleyici türü (/health available, görev kuyruğu başarısız sayısı) (karar: http yeterli mi) | Netdata | yok (meilisearch 0) | P1 |

## 21. tur (2026-12-19, ÜRÜN-1)
20. turun yapılabilir maddeleri bitti (200-205); 206-209 P1 (karar). Envanter yeniden tarandı (gelistirme 558abeb): izleyici dosyaları internal/check altında 87 (test hariç).
Kanıt (internal altında grep -rli, test hariç dosya sayısı): minio 1 (yalnız s3.go yorum satırı, küme sağlığı yok), keycloak 1 (yalnız api/oidc.go), gitlab 0, tomcat 0, argocd 0, nexus 0, squid 0, temporal 0, gitea 1 (yalnız check/promtargets.go yorum), grafana 8 (gelen uyarı ayrıştırıcısı, sağlık denetimi yok).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 210 | MinIO küme sağlığı izleyici türü (/minio/health/cluster 200/503 yazma çoğunluğu, ?maintenance=true ile bakım güvenliği, X-Minio-Write-Quorum iletide) | Zabbix MinIO, Datadog, Netdata | yok (minio yalnız s3 yorumu) | P0 |
| 211 | Keycloak izleyici türü (yönetim portu /health/ready checks[] DOWN olanlar, isteğe bağlı /metrics yok) | Zabbix Keycloak, Datadog | yok (keycloak yalnız oidc) | P0 |
| 212 | GitLab izleyici türü (/-/readiness?all=1 alt denetim başına status ok dışı, izinli IP gerekir) | Zabbix GitLab, Datadog GitLab | yok (gitlab 0) | P0 |
| 213 | Apache Tomcat izleyici türü (/manager/status?XML=true bağlayıcı başına meşgul iş parçacığı %, Basic kimlik) | Zabbix Tomcat, Datadog, Netdata tomcat | yok (tomcat 0) | P0 |
| 214 | Argo CD izleyici türü (/api/v1/applications Degraded/Missing sağlık ve OutOfSync sayısı, Bearer) (karar: kapsam k8s, ÜRÜN-161 ile) | Datadog Argo CD | yok (argocd 0) | P1 |
| 215 | Sonatype Nexus izleyici türü (/service/rest/v1/status/check bileşen healthy false) | Zabbix Nexus | yok (nexus 0) | P1 |
| 216 | Squid izleyici türü (cache_object mgr:info isabet oranı, dosya tanıtıcı) (karar: talep) | Zabbix Squid, Netdata squid | yok (squid 0) | P1 |
| 217 | Temporal izleyici türü (gRPC health frontend/history) (karar: grpc izleyici yeterli mi) | Datadog Temporal | yok (temporal 0) | P1 |
| 218 | Grafana izleyici türü (/api/health database ok) (karar: http + içerik yeterli mi) | Zabbix Grafana, Netdata | yok (grafana yalnız gelen uyarı) | P1 |
| 219 | Gitea/Forgejo izleyici türü (/api/healthz checks[] fail) (karar: http yeterli mi) | Netdata | yok (gitea yalnız yorum) | P1 |

## 22. tur (2026-12-19, ÜRÜN-1)
21. turun yapılabilir maddeleri bitti (210-213, 215); 214, 216-219 P1 (karar). Envanter yeniden tarandı (gelistirme 0a144a6): izleyici dosyaları internal/check altında 94 (test hariç).
Kanıt (internal altında grep -rli, .go, test hariç dosya sayısı): proxysql 0, cockroach 0, syncthing 0, adguard 0, pihole/pi-hole 0, hazelcast 0, emqx 0 (mqtt.go yalnız bağlantı), wazuh 0, fluent 0, loki 0, varnish 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 220 | ProxySQL izleyici türü (yönetim portu 6032 MySQL protokolü, stats_mysql_connection_pool ONLINE dışı arka uç sayısı > sınır, hostgroup süzgeci) | Zabbix ProxySQL, Datadog, Netdata proxysql | yok (proxysql 0) | P0 |
| 221 | CockroachDB izleyici türü (/health?ready=1 503 down, /_status/nodes canlı olmayan düğüm sayısı, Bearer/oturum) | Datadog CockroachDB, Zabbix | yok (cockroach 0) | P0 |
| 222 | Syncthing izleyici türü (X-API-Key, /rest/system/connections bağlı olmayan cihaz, /rest/folder/errors klasör hatası, /rest/db/status klasör durumu error) | Netdata, Uptime Kuma topluluk isteği | yok (syncthing 0) | P0 |
| 223 | AdGuard Home / Pi-hole izleyici türü (AdGuard /control/status protection_enabled + running, Pi-hole v6 /api/dns/blocking enabled; engelleme kapalıysa down) | Netdata pihole/adguard, Home Assistant | yok (adguard 0, pihole 0) | P0 |
| 224 | Hazelcast izleyici türü (/hazelcast/health/ready + cluster-state ACTIVE dışı, üye sayısı) (karar: talep) | Datadog Hazelcast | yok (hazelcast 0) | P1 |
| 225 | EMQX izleyici türü (/api/v5/nodes node_status stopped, bağlantı sayısı) (karar: mqtt izleyici yeterli mi) | Zabbix EMQX, Datadog | yok (emqx 0; mqtt.go yalnız bağlantı) | P1 |
| 226 | Wazuh yönetici izleyici türü (/agents?status=disconnected sayısı, JWT) (karar: güvenlik ürünü kapsamı) | Wazuh kendi panosu | yok (wazuh 0) | P1 |
| 227 | Fluent Bit izleyici türü (/api/v1/health + /api/v2/metrics çıkış başarısız yeniden deneme) (karar: talep) | Netdata fluentbit, Datadog | yok (fluent 0) | P1 |
| 228 | Grafana Loki izleyici türü (/ready, ring üyeleri Unhealthy) (karar: http yeterli mi) | Datadog Loki | yok (loki 0) | P1 |
| 229 | Varnish sunucu kuralı (varnishstat MAIN.backend_fail, sess_drop; ajan tarafı) (karar: ajan kapsamı) | Zabbix Varnish, Netdata varnish | yok (varnish 0) | P1 |

## 23. tur (2026-12-19, ÜRÜN-1)
22. turun yapılabilir maddeleri bitti (220-223); 224-229 P1 (karar). Envanter yeniden tarandı (gelistirme de5a238): izleyici dosyaları internal/check altında 98 (test hariç).
Kanıt (internal altında grep -rli, .go, test hariç dosya sayısı): clamav 0, rspamd 0, nextcloud 1 (yalnız notify/kanal/nextcloudtalk.go bildirim kanalı), pgpool 0, graylog 0, neo4j 0, truenas 0, opnsense 0, pfsense 0, asterisk 0, coturn 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 230 | ClamAV clamd izleyici türü (TCP 3310 VERSION, imza veritabanı yaşı sınırı, isteğe bağlı EICAR INSTREAM algılama denemesi) | Zabbix ClamAV, Netdata, Checkmk | yok (clamav 0) | P0 |
| 231 | Rspamd izleyici türü (denetleyici /stat, Password başlığı, reddedilen/eylem oranı, isteğe bağlı /ping) | Netdata rspamd, Zabbix | yok (rspamd 0) | P0 |
| 232 | Nextcloud izleyici türü (status.php maintenance/needsDbUpgrade, serverinfo NC-Token ile uygulama güncellemesi ve boş disk) | Nextcloud serverinfo, Netdata | yok (nextcloud yalnız bildirim kanalı) | P0 |
| 233 | Pgpool-II izleyici türü (SHOW POOL_NODES, down arka uç sayısı > sınır, birincil yoksa down, gecikme) | Zabbix Pgpool, Datadog | yok (pgpool 0) | P0 |
| 234 | Graylog izleyici türü (/api/system/lbstatus, işlem tamponu, bildirimler) (karar: http yeterli mi) | Datadog Graylog | yok (graylog 0) | P1 |
| 235 | Neo4j izleyici türü (/db/neo4j/cluster/available, kümede yazılabilir) (karar: talep) | Datadog Neo4j | yok (neo4j 0) | P1 |
| 236 | TrueNAS izleyici türü (/api/v2.0/pool status ONLINE dışı, etkin uyarılar, API anahtarı) (karar: API sürüm geçişi) | Zabbix TrueNAS, Netdata | yok (truenas 0) | P1 |
| 237 | OPNsense/pfSense ağ geçidi durumu (API anahtarı, gateway status down/loss) (karar: iki ayrı API) | Zabbix OPNsense, Netdata | yok (opnsense 0, pfsense 0) | P1 |
| 238 | Asterisk AMI/ARI izleyici türü (kayıtlı olmayan trunk, kanal sayısı) (karar: sip izleyici yeterli mi) | Zabbix Asterisk | yok (asterisk 0) | P1 |
| 239 | coturn TURN sunucusu izleyici türü (STUN binding + kimlikli TURN allocate) (karar: kimlik saklama) | Uptime Kuma topluluk isteği | yok (coturn 0) | P1 |

## 24. tur (2026-12-19, ÜRÜN-1)
23. turun yapılabilir maddeleri bitti (230-233); 234-239 P1 (karar). Envanter yeniden tarandı (gelistirme 2e75666): izleyici dosyaları internal/check altında 101 (test hariç).
Kanıt (internal altında grep -rli, .go, test hariç dosya sayısı): openvpn 1 (yalnız metrics/winfilters.go yorumu), unbound 1 (yalnız api/domains.go hata adı), couchbase 0, alertmanager 7 (yalnız gelen uyarı ve bildirim kanalı; Alertmanager sunucusunun kendi sağlığı yok), nsq 0 (izleyici yok; eşleşmeler başka sözcük), kibana 1 (yalnız elasticsearch.go yorumu), icecast 0, home assistant 0, unifi 0. Galera (mysql.go) ve Redis Sentinel (redis.go) zaten var.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 240 | OpenVPN yönetim arayüzü izleyici türü (TCP management, isteğe bağlı parola, `status 3` bağlı istemci sayısı alt/üst sınırı, istemci adı süzgeci) | Zabbix OpenVPN, Netdata openvpn | yok (openvpn yalnız yorum) | P0 |
| 241 | Unbound çözümleyici izleyici türü (remote-control control-use-cert no, `UBCT1 stats_noreset`, SERVFAIL oranı, istek listesi taşması) | Netdata unbound, Zabbix | yok (unbound yalnız hata adı) | P0 |
| 242 | Couchbase izleyici türü (/pools/default düğüm status healthy dışı, clusterMembership active dışı, yeniden dengeleme, Basic kimlik) | Datadog Couchbase, Zabbix | yok (couchbase 0) | P0 |
| 243 | Prometheus Alertmanager izleyici türü (/-/ready, /api/v2/status cluster.status ready, eş sayısı alt sınırı) | Datadog, Grafana | yok (yalnız gelen uyarı/kanal) | P0 |
| 244 | NSQ nsqd izleyici türü (/stats?format=json konu/kanal derinliği sınırı) (karar: talep) | Netdata nsqd, Datadog | yok (nsq 0) | P1 |
| 245 | Kibana izleyici türü (/api/status overall level available dışı) (karar: http + JSON beklentisi yeterli mi) | Datadog Kibana | yok (kibana yalnız yorum) | P1 |
| 246 | Icecast izleyici türü (/status-json.xsl yayın noktası yok down, dinleyici sınırı) (karar: talep) | Zabbix Icecast | yok (icecast 0) | P1 |
| 247 | Home Assistant izleyici türü (/api/ Bearer, kullanılamaz varlık sayısı) (karar: kapsam) | Uptime Kuma topluluk isteği | yok (0) | P1 |
| 248 | UniFi denetleyici izleyici türü (çevrimdışı cihaz sayısı) (karar: resmi olmayan API) | Zabbix UniFi | yok (unifi 0) | P1 |
| 249 | Docker Registry v2 izleyici türü (/v2/ 200/401, katalog) (karar: http yeterli mi) | Zabbix | yok | P1 |

## 25. tur (2026-12-19, ÜRÜN-1)
24. turun yapılabilir maddeleri bitti (240-243); 244-249 P1 (karar). Envanter yeniden tarandı (gelistirme b44caca): izleyici dosyaları internal/check altında 106 (test hariç).
Kanıt (internal altında grep -rli, .go, test hariç dosya sayısı): spark 0, hadoop 0, hdfs 0, trino 0, presto 0, scylla 0, druid 0, kea 3 (yalnız apikeys/mobile "key" eşleşmesi), otel 3 (yalnız metrics/security "hotel" değil, totel eşleşmesi; collector sağlığı yok), jaeger 0, aerospike 0, tidb 0, sentry 2 (yalnız süreç/dnscache sözcükleri). Cassandra 179 P1 (karar) olduğundan Scylla REST API ayrı ele alındı.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 250 | Apache Spark standalone master izleyici türü (/json/ status ALIVE değilse down, ALIVE işçi en az sınırı, DEAD işçi sayısı, isteğe bağlı uygulama süzgeci) | Datadog Spark, Zabbix | yok (spark 0) | P0 (yapıldı 2026-12-19) |
| 251 | Hadoop HDFS NameNode izleyici türü (/jmx FSNamesystemState NumDeadDataNodes, MissingBlocks, CapacityUsed %, güvenli kip) | Zabbix Hadoop, Datadog HDFS | yok (hdfs 0) | P0 |
| 252 | Trino / Presto koordinatör izleyici türü (/v1/info starting, /v1/cluster activeWorkers alt sınırı, başarısız sorgu) | Datadog Trino | yok (trino 0) | P0 |
| 253 | ScyllaDB REST API izleyici türü (/gossiper/endpoint/down düğüm sayısı, /storage_service/operation_mode NORMAL) | Datadog Scylla, Netdata | yok (scylla 0) | P0 |
| 254 | Apache Druid izleyici türü (/status/health, koordinatör loadstatus %) (karar: talep) | Datadog Druid | yok (druid 0) | P1 |
| 255 | ISC Kea DHCP izleyici türü (control agent statistic-get-all, havuz doluluk %) (karar: kurulum tabanı) | Zabbix Kea | yok | P1 |
| 256 | OpenTelemetry Collector / Jaeger sağlık uzantısı (13133) (karar: http yeterli mi) | Datadog | yok | P1 |
| 257 | Aerospike info protokolü izleyici türü (karar: talep) | Datadog Aerospike | yok (aerospike 0) | P1 |
| 258 | TiDB PD izleyici türü (/pd/api/v1/stores Down/Offline mağaza) (karar: talep) | Datadog TiDB | yok (tidb 0) | P1 |
| 259 | Sentry self-hosted izleyici türü (/_health/?full) (karar: http yeterli mi) | - | yok | P1 |

## 26. tur (2026-12-19, ÜRÜN-1)
25. turun yapılabilir maddeleri bitti (250-253); 254-259 P1 (karar). Envanter yeniden tarandı (gelistirme 676a4c5): izleyici dosyaları internal/check altında 110 (test hariç).
Kanıt (internal altında grep -rli, .go, test hariç dosya sayısı): celery 0, flower 0, seaweed 0, jitsi 0, colibri 0, videobridge 0, gearman 0, sidekiq 0, synapse 0, dovecot 0, drbd 0, pacemaker 0, corosync 0, thanos 0, chrony 0 (ntp izleyicisi var, chronyd kaynak durumu yok), strongswan 0, ipsec 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 260 | Celery (Flower API) izleyici türü (/api/workers?status=true çevrimdışı işçi sayısı, /api/queues/length kuyruk sınırı, Basic kimlik) | Datadog Celery, Netdata | yok (celery 0, flower 0) | P0 |
| 261 | SeaweedFS master izleyici türü (/cluster/status Leader, /dir/status boş birim yuvası alt sınırı) | Netdata | yok (seaweed 0) | P0 |
| 262 | Jitsi Videobridge izleyici türü (/about/health, colibri /colibri/stats stress_level, katılımcı) | Datadog Jitsi, Zabbix | yok (jitsi 0) | P0 |
| 263 | Gearman izleyici türü (yönetim protokolü status: işlev başına bekleyen iş ve işçi sayısı) | Zabbix, Nagios | yok (gearman 0) | P0 |
| 264 | Sidekiq izleyici türü (Redis anahtarları queue:*, retry/dead boyutu) (karar: Redis kuyruk anahtarları mı web uç mu) | Datadog Sidekiq | yok (sidekiq 0) | P1 |
| 265 | Matrix Synapse izleyici türü (/health, federation sürüm) (karar: http yeterli mi) | - | yok (synapse 0) | P1 |
| 266 | Dovecot doveadm HTTP API izleyici türü (karar: talep) | Zabbix | yok (dovecot 0) | P1 |
| 267 | DRBD / Pacemaker küme sağlığı ajan kuralı (karar: ajan kapsamı) | Zabbix, Netdata | yok (drbd 0, pacemaker 0) | P1 |
| 268 | chrony kaynak/senkron ajan kuralı (karar: ntp izleyicisi yeterli mi) | Netdata chrony | yok (chrony 0) | P1 |
| 269 | strongSwan IPsec tünel durumu (vici) (karar: ajan kuralı) | Zabbix | yok (strongswan 0) | P1 |

## 27. tur (2026-12-19, ÜRÜN-1)
26. turun yapılabilir maddeleri bitti (260-263); 264-269 P1 (karar). Envanter yeniden tarandı (gelistirme d09b4b8): izleyici dosyaları internal/check altında 114 (test hariç).
Kanıt (internal altında grep -rli, .go, test hariç dosya sayısı): pushgateway 0, push_time 0, garage 0, apisix 0, woodpecker 0, queue/info 0, headscale 0, authentik 0, artifactory 0, zerotier 0, freeipa 0, samba 0, technitium 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 270 | Prometheus Pushgateway izleyici türü (/-/healthy; /metrics push_time_seconds ile iş başına son itme yaşı sınırı, iş süzgeci) | Grafana/Alertmanager kuralları, Zabbix Prometheus şablonu | yok (pushgateway 0, push_time 0) | P0 |
| 271 | Garage (S3) izleyici türü (yönetim API /health ya da /v1/health: status healthy/degraded/unavailable, bağlı düğüm, bölüm çoğunluğu; Bearer belirteç) | Netdata Prometheus | yok (garage 0) | P0 |
| 272 | Apache APISIX izleyici türü (control API /v1/healthcheck: upstream düğümlerinden unhealthy sayısı, upstream süzgeci) | Datadog APISIX | yok (apisix 0) | P0 |
| 273 | Woodpecker CI izleyici türü (/healthz; /api/queue/info bekleyen iş ve çevrimiçi işçi, Bearer belirteç, pending sınırı, min_workers) | - | yok (woodpecker 0, queue/info 0) | P0 |
| 274 | Headscale sağlık + düğüm çevrimdışı (karar: http yeterli mi, API anahtarı) | - | yok (headscale 0) | P1 |
| 275 | authentik /-/health/ready + işçi (karar: http yeterli mi) | - | yok (authentik 0) | P1 |
| 276 | JFrog Artifactory /api/system/ping + depolama (karar: http yeterli mi) | Datadog Artifactory | yok (artifactory 0) | P1 |
| 277 | ZeroTier yerel servis /status + ağ durumu (karar: ajan kuralı, authtoken) | - | yok (zerotier 0) | P1 |
| 278 | FreeIPA / Samba AD replikasyon sağlığı (karar: ajan kuralı, ldap izleyicisi yeterli mi) | Zabbix | yok (freeipa 0, samba 0) | P1 |
| 279 | Technitium DNS API istatistik (karar: dns izleyicisi yeterli mi) | - | yok (technitium 0) | P1 |

## 28. tur (2026-12-19, ÜRÜN-1)
27. turun yapılabilir maddeleri bitti (270-273); 274-279 P1 (karar). Envanter yeniden tarandı (gelistirme 89e305c): izleyici dosyaları internal/check altında 118 (test hariç).
Kanıt (internal altında grep -rli, .go, test hariç dosya sayısı): n8n 0, sonarqube 0, prefect 0, teamcity 0, concourse 0, metabase 0, immich 0, jellyfin 0, verdaccio 0, dagster 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 280 | n8n izleyici türü (/healthz/readiness; API anahtarıyla /api/v1/executions?status=error son N dk başarısız yürütme sayısı sınırı, iş akışı süzgeci) | - | yok (n8n 0) | P0 |
| 281 | SonarQube izleyici türü (/api/system/health GREEN/YELLOW/RED, YELLOW varsayılan down değil; passcode ya da belirteç; kimliksiz /api/system/status UP) | Datadog SonarQube | yok (sonarqube 0) | P0 |
| 282 | Prefect izleyici türü (/api/health; /api/work_pools/filter NOT_READY havuz, /api/flow_runs/count Late sayısı sınırı; isteğe bağlı API anahtarı) | - | yok (prefect 0) | P0 |
| 283 | TeamCity izleyici türü (/app/rest/server; /app/rest/agents bağlı olmayan yetkili ajan, /app/rest/buildQueue kuyruk sınırı; Bearer belirteç) | Datadog TeamCity | yok (teamcity 0) | P0 |
| 284 | Concourse CI işçi durumu (/api/v1/workers stalled/landing; karar: belirteç akışı) | - | yok (concourse 0) | P1 |
| 285 | Metabase /api/health (karar: http yeterli mi) | - | yok (metabase 0) | P1 |
| 286 | Immich /api/server/ping + iş kuyrukları (karar: http yeterli mi, API anahtarı) | - | yok (immich 0) | P1 |
| 287 | Jellyfin /health + oturum (karar: http yeterli mi) | - | yok (jellyfin 0) | P1 |
| 288 | Verdaccio /-/ping + yukarı akış (karar: http yeterli mi) | - | yok (verdaccio 0) | P1 |
| 289 | Dagster GraphQL daemon sağlığı (karar: GraphQL istemcisi) | - | yok (dagster 0) | P1 |

## 29. tur (2026-12-19, ÜRÜN-1)
28. turun yapılabilir maddeleri bitti (280-283); 284-289 P1 (karar). Envanter yeniden tarandı (gelistirme 1b14502): izleyici dosyaları internal/check altında 122 (test hariç).
Kanıt (internal altında grep -rli, .go, test hariç dosya sayısı): redpanda 0, portainer 0, rundeck 0, zeebe 0, camunda 0, longhorn 0, thanos 0, questdb 0, netdata 0, vitess 0, bacula 0, bareos 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 290 | Redpanda izleyici türü (yönetim API 9644 /v1/cluster/health_overview: is_healthy false, nodes_down, leaderless/under-replicated bölüm sınırı; isteğe bağlı Basic) | Datadog Redpanda | yok (redpanda 0) | P0 |
| 291 | Portainer izleyici türü (/api/system/status; X-API-Key ile /api/endpoints Status 2 (down) ortam sayısı sınırı, ortam süzgeci) | - | yok (portainer 0) | P0 |
| 292 | Rundeck izleyici türü (/api/N/system/info, X-Rundeck-Auth-Token; execution mode passive down, son N dk failed yürütme sınırı, proje süzgeci) | - | yok (rundeck 0) | P0 |
| 293 | Camunda 8 / Zeebe izleyici türü (gateway REST /v2/topology: sağlıksız bölüm, beklenen broker sayısı; actuator /actuator/health/status) | Datadog Camunda | yok (zeebe 0, camunda 0) | P0 |
| 294 | Longhorn birim sağlığı (/v1/volumes degraded/faulted; karar: Kubernetes kapsamı, 161 ile birlikte) | Datadog Longhorn | yok (longhorn 0) | P1 |
| 295 | Thanos bileşen sağlığı (/-/ready; karar: http yeterli mi, store gateway listesi) | - | yok (thanos 0) | P1 |
| 296 | QuestDB /status + min sağlık (karar: http/pg yeterli mi) | - | yok (questdb 0) | P1 |
| 297 | Netdata etkin uyarılar (/api/v1/alarms CRITICAL sayısı; karar: ajanımızla çakışma) | - | yok (netdata 0) | P1 |
| 298 | Vitess tablet sağlığı (vtctld /api; karar: kapsam) | - | yok (vitess 0) | P1 |
| 299 | Bacula/Bareos son yedek işi (director konsolu; karar: protokol, 187 ile birlikte) | - | yok (bacula 0, bareos 0) | P1 |

## 30. tur (2026-12-20, ÜRÜN-1)
29. turun yapılabilir maddeleri bitti (290-293); 294-299 P1 (karar). Envanter yeniden tarandı (gelistirme c5b4820): izleyici dosyaları internal/check altında 126 (test hariç).
Kanıt (internal altında grep -rli, .go, test hariç dosya sayısı): maxscale 0, arangodb 0, ollama 0, mattermost 2 (yalnız bildirim kanalı notify/kanal/mattermost.go ve Kuma içe aktarma), hydra 0, kratos 0, jupyter 0, mailcow 0, freeswitch 0, gluster 1 (izleyici değil).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 300 | MariaDB MaxScale izleyici türü (REST API 8989 /v1/servers: Running olmayan ya da Down sunucu sayısı sınırı, Master yoksa down, sunucu süzgeci; Basic kimlik) | Datadog MaxScale | yok (maxscale 0) | P0 |
| 301 | ArangoDB izleyici türü (/_admin/server/availability; kümede /_admin/cluster/health GOOD olmayan düğüm sınırı; Basic ya da JWT) | Datadog ArangoDB | yok (arangodb 0) | P0 |
| 302 | Mattermost sunucu sağlığı (/api/v4/system/ping?get_server_status=true: status, database_status, filestore_status) | Datadog Mattermost | yok (yalnız bildirim kanalı) | P0 |
| 303 | Ollama izleyici türü (/api/version; beklenen model yüklü mü /api/tags, isteğe bağlı /api/ps bellekte model) | - | yok (ollama 0) | P0 |
| 304 | Ory Hydra/Kratos /health/ready (karar: http yeterli mi) | - | yok (hydra 0, kratos 0) | P1 |
| 305 | JupyterHub /hub/api sunucu/kullanıcı durumu (karar: kapsam) | - | yok (jupyter 0) | P1 |
| 306 | Mailcow kapsayıcı durumu (/api/v1/get/status/containers; karar: Docker izleyicisiyle çakışma) | - | yok (mailcow 0) | P1 |
| 307 | FreeSWITCH ESL kanal/kayıt sayısı (karar: protokol) | Datadog FreeSWITCH | yok (freeswitch 0) | P1 |
| 308 | GlusterFS birim/brick durumu (karar: CLI, ajan kuralı) | Datadog GlusterFS | yok (gluster izleyici 0) | P1 |
| 309 | Knot DNS / Knot Resolver istatistikleri (karar: dns izleyicisi yeterli mi) | - | yok | P1 |

## 31. tur (2026-12-20, ÜRÜN-1)
30. turun yapılabilir maddeleri bitti (300-303); 304-309 P1 (karar). Envanter yeniden tarandı (gelistirme ab4559c): izleyici dosyaları internal/check altında 130 (test hariç).
Kanıt (internal/check altında grep -rli -w, .go, test hariç dosya sayısı): yugabyte 0, yarn 0, hbase 0, nifi 0, fluentd 0, ignite 0, icinga 0, superset 0, zitadel 0, authelia 0, vaultwarden 0, guacamole 0, kudu 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 310 | YugabyteDB izleyici türü (yb-master 7000 /api/v1/health-check: dead_nodes, under_replicated_tablets sınırı; /api/v1/is-leader isteğe bağlı) | Datadog YugabyteDB | yok (yugabyte 0) | P0 |
| 311 | Hadoop YARN ResourceManager izleyici türü (/ws/v1/cluster/info state STARTED, haState; /ws/v1/cluster/metrics unhealthyNodes/lostNodes sınırı, en az activeNodes) | Datadog YARN | yok (yarn 0) | P0 |
| 313 | Apache NiFi izleyici türü (/nifi-api/flow/cluster/summary bağlı/toplam düğüm; /nifi-api/flow/status geçersiz/durmuş bileşen sınırı; Bearer) | - | yok (nifi 0) | P0 |
| 319 | Fluentd izleyici türü (monitor_agent /api/plugins.json: çıkış eklentisi buffer_queue_length, retry_count sınırı, eklenti süzgeci) | Datadog Fluentd | yok (fluentd 0) | P0 |
| 312 | HBase Master (JMX numDeadRegionServers; karar: JMX mi REST /status/cluster mi) | Datadog HBase | yok (hbase 0) | P1 |
| 314 | Apache Ignite küme durumu (karar: Ignite 2 REST modülü / Ignite 3 /management/v1/cluster/state) | Datadog Ignite | yok (ignite 0) | P1 |
| 315 | Icinga 2 API (karar: gelen uyarı türüyle çakışma) | - | yok (icinga 0) | P1 |
| 316 | Superset/Zitadel/Authelia/Vaultwarden sağlık uçları (karar: http + içerik yeterli mi) | - | yok (hepsi 0) | P1 |
| 317 | Apache Guacamole oturum/bağlantı durumu (karar: kimlik, kapsam) | - | yok (guacamole 0) | P1 |
| 318 | Apache Kudu master/tablet sunucusu sağlığı (karar: kapsam) | Datadog Kudu | yok (kudu 0) | P1 |

## 32. tur (2026-12-20, ÜRÜN-1)
31. turun yapılabilir maddeleri bitti (310, 311, 313, 319); 312, 314-318 P1 (karar). Envanter yeniden tarandı (gelistirme d9e1a1c): izleyici dosyaları internal/check altında 134 (test hariç).
Kanıt (internal/check altında grep -rli -w, test hariç dosya sayısı): storm 0, dgraph 0, centrifugo 0, tempo 0 (yalnız "Temporal" 217 P1), schema_registry 0, ravendb 0, bookkeeper 0, tarantool 0, livekit 0, zabbix 0 (docs'ta yalnız "Kimde var" sütununda).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 320 | Apache Storm izleyici türü (UI REST /api/v1/cluster/summary: supervisor en az sınırı, boş yuva; /api/v1/topology/summary ACTIVE olmayan topoloji, topoloji süzgeci) | Datadog Storm | yok (storm 0) | P0 |
| 321 | Dgraph izleyici türü (alpha /health?all instance başına status healthy dışı; zero /state grup üyeleri) | Datadog Dgraph | yok (dgraph 0) | P0 |
| 322 | Centrifugo izleyici türü (/health; API anahtarıyla /api/info düğüm sayısı en az sınırı, istemci sayısı) | - | yok (centrifugo 0) | P0 |
| 323 | Grafana Tempo izleyici türü (/ready; /status/services Running olmayan servis listesi) | Datadog Tempo | yok (tempo 0) | P0 |
| 324 | Confluent Schema Registry (/subjects erişimi, /mode READONLY) (karar: http + içerik yeterli mi) | Datadog Confluent | yok (schema_registry 0) | P1 |
| 325 | RavenDB küme topolojisi (/cluster/topology düğüm durumu) (karar: istemci sertifikası kimliği) | Datadog RavenDB | yok (ravendb 0) | P1 |
| 326 | Apache BookKeeper bookie durumu (/api/v1/bookie/state salt okunur) (karar: Pulsar 206 ile birlikte) | - | yok (bookkeeper 0) | P1 |
| 327 | Tarantool (karar: iproto/msgpack protokolü, talep) | - | yok (tarantool 0) | P1 |
| 328 | LiveKit sunucu durumu (karar: Twirp API + JWT imzası) | - | yok (livekit 0) | P1 |
| 329 | Zabbix sunucu API (problem.get önem sınırı) (karar: başka izleme sisteminden okuma, 315 Icinga ile birlikte) | - | yok (zabbix 0) | P1 |

## 33. tur (2026-12-20, ÜRÜN-1)
32. turun yapılabilir maddeleri bitti (320-323); 324-329 P1 (karar). Envanter yeniden tarandı (gelistirme b9dea6a): izleyici dosyaları internal/check altında 136 (test hariç).
Kanıt (internal/check altında grep -rli -w, test hariç dosya sayısı): vmalert 0 (victoriametrics 1: yalnız promtargets.go yorumu), qdrant 0, weaviate 0, milvus 0, gocd 0, drone 0, buildkite 0, kestra 0, airbyte 0, mimir 1 (yalnız promtargets.go yorumu).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 330 | VictoriaMetrics vmalert izleyici türü (/api/v1/rules: health err kural sayısı sınırı, grup süzgeci; /api/v1/alerts firing sayısı) | Datadog VictoriaMetrics | yok (vmalert 0) | P0 |
| 331 | Qdrant izleyici türü (/readyz; /cluster status, raft lideri, eş sayısı en az; /collections/{ad} status green dışı) | Datadog Qdrant | yok (qdrant 0) | P0 |
| 332 | Weaviate izleyici türü (/v1/.well-known/ready; /v1/nodes HEALTHY dışı düğüm sınırı) | Datadog Weaviate | yok (weaviate 0) | P0 |
| 333 | Milvus izleyici türü (:9091/healthz; /api/v1/health bileşen durumu) | Datadog Milvus | yok (milvus 0) | P0 |
| 334 | GoCD sunucu sağlığı (/go/api/v1/health, ajan durumu) (karar: talep) | - | yok (gocd 0) | P1 |
| 335 | Drone CI kuyruğu (karar: Woodpecker 273 yeterli mi) | - | yok (drone 0) | P1 |
| 336 | Buildkite ajan/kuyruk (karar: SaaS API, belirteç) | Datadog Buildkite | yok (buildkite 0) | P1 |
| 337 | Kestra yürütme hataları (karar: n8n/Prefect benzeri, talep) | - | yok (kestra 0) | P1 |
| 338 | Airbyte bağlantı eşitleme hataları (karar: talep) | Datadog Airbyte | yok (airbyte 0) | P1 |
| 339 | Grafana Mimir/Cortex halka durumu (/ingester/ring ACTIVE dışı) (karar: HTML sayfa, JSON yok) | Datadog Mimir | yok (mimir 1: yalnız yorum) | P1 |

## 34. tur (2026-12-20, ÜRÜN-1)
33. turun yapılabilir maddeleri bitti (330-333); 334-339 P1 (karar). Envanter yeniden tarandı (gelistirme 9b332f1): izleyici dosyaları internal/check altında 142 (test hariç).
Kanıt (internal/check altında grep -rli -w, test hariç dosya sayısı): doris 0, pinot 0, manticore 0, zammad 0, starrocks 0, chroma 0, teleport 0, stalwart 0, foundationdb 0, infisical 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 340 | Apache Doris izleyici türü (FE /api/health çevrim içi/toplam BE; isteğe bağlı /rest/v2/manager/node/frontends Alive) | Datadog Doris | yok (doris 0) | P0 |
| 341 | Apache Pinot izleyici türü (controller /health; /tables + /tables/{ad}/externalview ONLINE dışı parça) | Datadog Pinot | yok (pinot 0) | P0 |
| 342 | Manticore Search izleyici türü (/sql SHOW STATUS: küme node_state synced, uptime) | - | yok (manticore 0) | P0 |
| 343 | Zammad izleyici türü (/api/v1/monitoring/health_check?token= healthy + issues) | - | yok (zammad 0) | P0 |
| 344 | StarRocks (karar: Doris türü /api/health ile kapsanır mı) | Datadog StarRocks | yok (starrocks 0) | P1 |
| 345 | Chroma vektör DB (karar: /api/v2/heartbeat, http yeterli mi) | - | yok (chroma 0) | P1 |
| 346 | Teleport /readyz tanılama (karar: http yeterli mi) | Datadog Teleport | yok (teleport 0) | P1 |
| 347 | Stalwart posta sunucusu (karar: /healthz/ready, http yeterli mi) | - | yok (stalwart 0) | P1 |
| 348 | FoundationDB küme durumu (karar: yerel fdbcli status json, ajan denetimi) | Datadog FoundationDB | yok (foundationdb 0) | P1 |
| 349 | Infisical sır yöneticisi (karar: /api/status, http yeterli mi) | - | yok (infisical 0) | P1 |

## 35. tur (2026-12-20, ÜRÜN-1)
34. turun yapılabilir maddeleri bitti (340-343); 344-349 P1 (karar). Envanter yeniden tarandı (gelistirme 188c63a): izleyici dosyaları internal/check altında 146 (test hariç).
Kanıt (internal/check altında grep -rli, test hariç dosya sayısı; dosya adı da yok): ksql 0, quickwit 0, vespa 0, dnsdist 0, kapacitor 0, rethinkdb 0, tikv 0, databend 0, greptime 0, riak 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 350 | ksqlDB izleyici türü (/healthcheck isHealthy + bileşenler; isteğe bağlı SHOW QUERIES ERROR/UNRESPONSIVE sayısı) | Datadog Confluent Platform | yok (ksql 0) | P0 |
| 351 | Quickwit izleyici türü (/health/readyz; /api/v1/cluster hazır düğüm sayısı) | - | yok (quickwit 0) | P0 |
| 352 | Vespa izleyici türü (/state/v1/health status.code up; config sunucusu isteğe bağlı) | - | yok (vespa 0) | P0 |
| 353 | dnsdist izleyici türü (web API /api/v1/servers/localhost X-API-Key; arka uç state down sayısı) | Datadog dnsdist | yok (dnsdist 0) | P0 |
| 354 | Kapacitor (karar: /kapacitor/v1/ping + görev hataları, InfluxDB 1.x yığını eskiyor) | - | yok (kapacitor 0) | P1 |
| 355 | RethinkDB (karar: yönetici sorgusu için sürücü protokolü gerekir) | - | yok (rethinkdb 0) | P1 |
| 356 | TiKV (karar: TiDB PD 258 ile birlikte; PD /pd/api/v1/stores yeterli mi) | Datadog TiDB | yok (tikv 0) | P1 |
| 357 | Databend (karar: /v1/health, http yeterli mi) | - | yok (databend 0) | P1 |
| 358 | GreptimeDB (karar: /health + /v1/sql, http yeterli mi) | - | yok (greptime 0) | P1 |
| 359 | Riak KV (karar: /stats, ürün bakımda) | Datadog Riak | yok (riak 0) | P1 |

## 36. tur (2026-12-20, ÜRÜN-1)
35. turun yapılabilir maddeleri bitti (350-353); 354-359 P1 (karar). Envanter yeniden tarandı (gelistirme 2e1a0de): izleyici dosyaları internal/check altında 150 (test hariç).
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): vllm 0, triton 0, litellm 0, tyk 0, pyroscope 0, signoz 0, kopia 0, velero 0, netbox 0, telegraf 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 360 | vLLM izleyici türü (/health 200; /metrics vllm:num_requests_waiting > en çok bekleyen, isteğe bağlı model adı /v1/models) | Datadog vLLM | yok (vllm 0) | P0 |
| 361 | NVIDIA Triton izleyici türü (/v2/health/ready; isteğe bağlı model /v2/models/{ad}/ready) | Datadog Triton | yok (triton 0) | P0 |
| 362 | LiteLLM vekil izleyici türü (/health/readiness status + db; isteğe bağlı /health sağlıksız uç sayısı, anahtar) | - | yok (litellm 0) | P0 |
| 363 | Tyk ağ geçidi izleyici türü (/hello status pass/warn/fail + details bileşenleri) | Datadog Tyk | yok (tyk 0) | P0 |
| 364 | Grafana Pyroscope (karar: /ready, http yeterli mi) | - | yok (pyroscope 0) | P1 |
| 365 | SigNoz (karar: /api/v1/health, http yeterli mi) | - | yok (signoz 0) | P1 |
| 366 | Kopia yedek tazeliği (karar: sunucu API kimliği, restic/borg 187 ile birlikte) | - | yok (kopia 0) | P1 |
| 367 | Velero yedek durumu (karar: Kubernetes API, 161 kapsam kararı) | - | yok (velero 0) | P1 |
| 368 | NetBox (karar: /api/status/, http yeterli mi) | - | yok (netbox 0) | P1 |
| 369 | Telegraf (karar: health çıktı eklentisi, http yeterli mi) | - | yok (telegraf 0) | P1 |

## 37. tur (2026-12-20, ÜRÜN-1)
36. turun yapılabilir maddeleri bitti (360-363); 364-369 P1 (karar). Envanter yeniden tarandı (gelistirme 7d3a32a). Bu belgede de geçmeyen adaylar seçildi.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı; belgede grep -ic): text-generation 0/0, tgi 0/0, langfuse 0/0, unleash 0/0, openfga 0/0, flagsmith 0/0, surrealdb 0/0, alloy -/0, kanidm -/0, oauth2-proxy -/0, dremio 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 370 | Hugging Face TGI izleyici türü (/health 200, 503 model yükleniyor; isteğe bağlı /info model_id eşleşmesi) | Datadog TGI | yok (tgi 0) | P0 |
| 371 | Langfuse izleyici türü (/api/public/health status OK; isteğe bağlı failIfDatabaseUnavailable, sürüm iletiye) | - | yok (langfuse 0) | P0 |
| 372 | Unleash izleyici türü (/health health GOOD; isteğe bağlı /api/admin/... yok, kimliksiz) | - | yok (unleash 0) | P0 |
| 373 | OpenFGA izleyici türü (/healthz status SERVING; isteğe bağlı mağaza kimliği /stores/{id} Bearer) | - | yok (openfga 0) | P0 |
| 374 | Flagsmith (karar: /health, http yeterli mi) | - | yok (flagsmith 0) | P1 |
| 375 | SurrealDB (karar: /health, http yeterli mi) | - | yok (surrealdb 0) | P1 |
| 376 | Grafana Alloy (karar: /-/ready, bileşen sağlığı /api/v0/web/components) | - | yok (alloy 0) | P1 |
| 377 | Kanidm (karar: /status true/false, http yeterli mi) | - | yok (kanidm 0) | P1 |
| 378 | oauth2-proxy (karar: /ready, http yeterli mi) | - | yok (oauth2-proxy 0) | P1 |
| 379 | Dremio (karar: /apiv2/server_status, kimlik) | - | yok (dremio 0) | P1 |

## 38. tur (2026-12-20, ÜRÜN-1)
37. turun yapılabilir maddeleri bitti (370-373); 374-379 P1 (karar). Envanter yeniden tarandı (gelistirme 2535d9f). Bu belgede de geçmeyen adaylar seçildi.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı; belgede grep -ic): mlflow 0/0, hasura 0/0, pocketbase 0/0, directus 0/0, bentoml 0/0, "ray " 0/0, appwrite 0/0, windmill 0/0, openwebui 0/0, localai 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 380 | MLflow izleyici türü (kimliksiz /health gövdesi OK; isteğe bağlı /version sürümü iletiye) | - | yok (mlflow 0) | P0 |
| 381 | Hasura GraphQL Engine izleyici türü (/healthz OK; strict seçeneği ?strict=true, tutarsız üst veri 500 down) | - | yok (hasura 0) | P0 |
| 382 | PocketBase izleyici türü (/api/health code 200, message iletiye) | - | yok (pocketbase 0) | P0 |
| 383 | Directus izleyici türü (/server/health status ok; warn ayrı ileti, error down; isteğe bağlı yönetici belirteci ayrıntı) | - | yok (directus 0) | P0 |
| 384 | BentoML (karar: /readyz, http yeterli mi) | - | yok (bentoml 0) | P1 |
| 385 | Ray (karar: /api/gcs_healthz, düğüm sayısı) | - | yok (ray 0) | P1 |
| 386 | Appwrite (karar: /v1/health API anahtarı ister) | - | yok (appwrite 0) | P1 |
| 387 | Windmill (karar: /api/version, işçi sayısı kimlik ister) | - | yok (windmill 0) | P1 |
| 388 | Open WebUI (karar: /health status true, http yeterli mi) | - | yok (openwebui 0) | P1 |
| 389 | LocalAI (karar: /readyz, http yeterli mi) | - | yok (localai 0) | P1 |

## 39. tur (2026-12-20, ÜRÜN-1)
38. turun yapılabilir maddeleri bitti (380-383); 384-389 P1 (karar). Envanter yeniden tarandı (gelistirme b1b099b). Bu belgede de geçmeyen adaylar seçildi.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı; belgede grep -ic): paperless 0/0, "ory.kratos" 0/0, supabase 0/0, listmonk 0/0, strapi 0/0, outline 0/0, nocodb 0/0, logto 0/0, casdoor 0/0, "label.studio" 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 390 | Paperless-ngx izleyici türü (/api/status/ yönetici belirteci: veritabanı, uygulanmamış migration, Redis, Celery, arama dizini, sınıflandırıcı durumları) | - | yok (paperless 0) | P0 |
| 391 | Ory Kratos izleyici türü (/health/ready veritabanı dahil hazır; /health/alive ayrımı, isteğe bağlı /version) | - | yok (kratos 0) | P0 |
| 392 | Supabase (kendi barındırılan) izleyici türü (anon anahtarla /auth/v1/health, /rest/v1/, /storage/v1/status; hangi bileşenin düştüğü iletide) | - | yok (supabase 0) | P0 |
| 393 | Listmonk izleyici türü (/api/health data true; isteğe bağlı API kimliğiyle sürüm) | - | yok (listmonk 0) | P0 |
| 394 | Strapi (karar: /_health 204, http yeterli mi) | - | yok (strapi 0) | P1 |
| 395 | Outline (karar: /_health OK, http yeterli mi) | - | yok (outline 0) | P1 |
| 396 | NocoDB (karar: /api/v1/health, http yeterli mi) | - | yok (nocodb 0) | P1 |
| 397 | Logto (karar: /api/status 204, http yeterli mi) | - | yok (logto 0) | P1 |
| 398 | Casdoor (karar: /api/health, http yeterli mi) | - | yok (casdoor 0) | P1 |
| 399 | Label Studio (karar: /health UP, http yeterli mi) | - | yok (label studio 0) | P1 |

## 40. tur (2026-12-20, ÜRÜN-1)
39. turun yapılabilir maddeleri bitti (390-393); 394-399 P1 (karar). Envanter yeniden tarandı (gelistirme 4546032). Bu belgede de geçmeyen adaylar seçildi (zammad 343'te yapıldığı için elendi).
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı; belgede grep -ic): bookstack 0/0, chatwoot 0/0, frigate 0/0, gatus 0/0, mastodon 0/0, discourse 0/0, photoprism 0/0, krakend 0/0, miniflux 0/0, rocketchat 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 400 | BookStack izleyici türü (kimliksiz /status JSON: database, cache, session true değilse down, düşen bileşen iletide) | - | yok (bookstack 0) | P0 |
| 401 | Chatwoot izleyici türü (kimliksiz /api JSON: queue_services ve data_services ok değilse down; version iletiye) | - | yok (chatwoot 0) | P0 |
| 402 | Frigate NVR izleyici türü (/api/stats: kamera camera_fps 0 = kamera düştü, dedektör inference_speed eşiği, isteğe bağlı kamera süzgeci; sürüm iletiye) | - | yok (frigate 0) | P0 |
| 403 | Gatus izleyici türü (/api/v1/endpoints/statuses: son sonucu başarısız uç sayısı ve adları iletide, grup süzgeci; başka izleyiciyi tek izleyicide toplama) | - | yok (gatus 0) | P0 |
| 404 | Mastodon (karar: /health OK + /api/v2/instance sürüm, http yeterli mi) | - | yok (mastodon 0) | P1 |
| 405 | Discourse (karar: /srv/status ok, http yeterli mi) | - | yok (discourse 0) | P1 |
| 406 | PhotoPrism (karar: /api/v1/status operational, http yeterli mi) | - | yok (photoprism 0) | P1 |
| 407 | KrakenD (karar: /__health status ok, http yeterli mi) | - | yok (krakend 0) | P1 |
| 408 | Miniflux (karar: /healthcheck OK, http yeterli mi) | - | yok (miniflux 0) | P1 |
| 409 | Rocket.Chat (karar: /api/info success + sürüm, http yeterli mi) | - | yok (rocketchat 0) | P1 |

## 41. tur (2026-12-20, ÜRÜN-1)
40. turun yapılabilir maddeleri bitti (400-403); 404-409 P1 (karar). Envanter yeniden tarandı (gelistirme 705650d). Yapılandırılmış sağlık yanıtı veren, belgede geçmeyen adaylar seçildi; yalnız ping/OK dönenler P1.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı; belgede grep -ic): sonarr 0/0, radarr 0/0, prowlarr 0/0, plausible 0/1 (yalnız durum sayfası analitiği ÜRÜN-44), openproject 0/0, netbird 0/0, umami 0/1 (ÜRÜN-44), wikijs 0/0, vikunja 0/0, navidrome 0/0, seafile 0/0, zigbee2mqtt 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 410 | *arr izleyici türü (Sonarr/Radarr/Lidarr/Readarr/Prowlarr; X-Api-Key, /api/v3 ya da v1 /health sorun listesi: error down, warning iletide; /system/status sürüm) | - | yok (sonarr 0) | P0 |
| 411 | Plausible CE izleyici türü (kimliksiz /api/health: postgres, clickhouse, sites_cache) | - | yok (plausible yalnız analitik) | P0 |
| 412 | OpenProject izleyici türü (/health_checks/all.json okcomputer: success false denetim down) | - | yok (openproject 0) | P0 |
| 413 | NetBird izleyici türü (yönetim API /api/peers: bağlı olmayan eş sayısı, ad süzgeci) | - | yok (netbird 0) | P0 |
| 414 | Umami (karar: /api/heartbeat, http yeterli mi) | - | yok (umami yalnız analitik) | P1 |
| 415 | Wiki.js (karar: /healthz, http yeterli mi) | - | yok (wikijs 0) | P1 |
| 416 | Vikunja (karar: /api/v1/info sürüm, http yeterli mi) | - | yok (vikunja 0) | P1 |
| 417 | Navidrome (karar: /ping, http yeterli mi) | - | yok (navidrome 0) | P1 |
| 418 | Seafile (karar: /api2/ping pong, http yeterli mi) | - | yok (seafile 0) | P1 |
| 419 | Zigbee2MQTT (karar: MQTT bridge/state online, mqtt izleyicisi yeterli mi) | - | yok (zigbee2mqtt 0) | P1 |

## 42. tur (2026-12-20, ÜRÜN-1)
41. turun yapılabilir maddeleri bitti (410-413); 414-419 P1 (karar). Envanter yeniden tarandı (gelistirme 5972f85). Yapılandırılmış sağlık yanıtı veren, belgede geçmeyen adaylar seçildi; yalnız ping/OK dönenler P1.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı; belgede grep -ic): gotify 0/2 (yalnız bildirim kanalı), coder-session 0/0, healthchecks 0 (yalnız içe aktarma ve push karşılaştırması), redash 0/0, ntfy 0/1 (yalnız kanal), odoo 0/0, mealie 0/0, semaphore 0/0, nginx proxy 0/0; ghost yalnız http.go'da başka anlamda.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 420 | Gotify sunucu izleyici türü (kimliksiz /health: health + database green değilse down; /version sürüm) | - | yok (gotify yalnız kanal) | P0 |
| 421 | Coder izleyici türü (/api/v2/debug/health, Coder-Session-Token: healthy false ya da severity error down, sorunlu bölümler iletide; warning iletide) | - | yok (coder 0) | P0 |
| 422 | Healthchecks.io izleyici türü (API v3 /api/v3/checks/ X-Api-Key: status down sayısı > max_down down, ad/etiket süzgeci, adlar iletide; bulut ya da kendi barındırılan) | - | yok (yalnız içe aktarma) | P0 |
| 423 | Redash izleyici türü (/status.json api_key: veritabanı/redis/çalışan durumu, kuyruk uzunluğu sınırı) | - | yok (redash 0) | P0 |
| 424 | ntfy sunucu (karar: /v1/health healthy, http yeterli mi) | - | yok (ntfy yalnız kanal) | P1 |
| 425 | Odoo (karar: /web/health status pass, http yeterli mi) | - | yok (odoo 0) | P1 |
| 426 | Mealie (karar: /api/app/about sürüm, http yeterli mi) | - | yok (mealie 0) | P1 |
| 427 | Semaphore UI (karar: /api/ping pong, http yeterli mi) | - | yok (semaphore 0) | P1 |
| 428 | Nginx Proxy Manager (karar: /api/ status OK, http yeterli mi) | - | yok (0) | P1 |
| 429 | Ghost (karar: yönetici API site bilgisi, http yeterli mi) | - | yok (0) | P1 |

## 43. tur (2026-12-20, ÜRÜN-1)
42. turun yapılabilir maddeleri bitti (420-423); 424-429 P1 (karar). Envanter yeniden tarandı (gelistirme d4eb353). Yapılandırılmış sağlık/uyarı yanıtı veren, belgede geçmeyen adaylar seçildi; yalnız ping/OK dönenler P1.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı / belge 07 grep -ic): gitea 0/0, forgejo 0/0, argocd 0/0, graylog 0/0, netdata 0/0, zabbix 0/1, immich 0/0, authentik 0/0, jellyfin 0/0, vaultwarden 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 430 | Gitea/Forgejo izleyici türü (kimliksiz /api/healthz: status fail ya da checks içinde fail (database:ping, cache:ping) down, warn iletide; /api/v1/version sürüm) | - | yok (gitea/forgejo 0) | P0 |
| 431 | Argo CD izleyici türü (/api/v1/applications Bearer: health Degraded/Missing uygulama sayısı > max_unhealthy down, OutOfSync iletide (sync_down), proje/ad süzgeci) | - | yok (argocd 0) | P0 |
| 432 | Graylog izleyici türü (/api/system/indexer/cluster/health temel kimlik ya da belirteç: red down, yellow iletide (yellow_down); /api/system/lbstatus DEAD down) | - | yok (graylog 0) | P0 |
| 433 | Netdata izleyici türü (kimliksiz ya da Bearer /api/v1/alarms: CRITICAL uyarı varsa down, WARNING iletide (warn_down), uyarı adı süzgeci, adlar iletide) | - | yok (netdata 0) | P0 |
| 434 | Zabbix (karar: JSON-RPC problem.get önem eşiği; API sürümü 6/7 kimlik farkı, ayrı tasarım) | - | yok (zabbix check 0) | P1 |
| 435 | Immich (karar: /api/server/ping pong, http yeterli mi) | - | yok (0) | P1 |
| 436 | authentik (karar: /-/health/ready/ 204, http yeterli mi) | - | yok (0) | P1 |
| 437 | Jellyfin (karar: /health Healthy metni, http anahtar sözcük yeterli mi) | - | yok (0) | P1 |
| 438 | Vaultwarden (karar: /alive zaman damgası, http yeterli mi) | - | yok (0) | P1 |
| 439 | Sentry kendi barındırılan (karar: /_health/?full ayrıntısı, kimlik gereksinimi) | - | yok (sentry check 0) | P1 |

## 44. tur (2026-12-21, ÜRÜN-1)
43. turun yapılabilir maddeleri bitti (430-433); 434-439 P1 (karar). Envanter yeniden tarandı (gelistirme c8cf3bf). AdGuard/Pi-hole 223'te yapılmıştı (dnsfilter.go), elendi. Yapılandırılmış sağlık yanıtı veren, belgede geçmeyen adaylar seçildi.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı / belge 07 grep -ic): cloudflared 0/0, status-page/heartbeat (Uptime Kuma durum sayfası) 0/0, glances 0/0, traccar 0/0, plex 0/0, node-red 0/0, openhab 0/0, ntopng 0/0, wallabag 0/0, mosquitto 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 440 | Cloudflare Tunnel (cloudflared) izleyici türü (metrik adresinde /ready: readyConnections < min_connections down, beklenen 4 bağlantıdan az ise iletide (partial_down); /metrics build_info sürümü) | - | yok (cloudflared 0) | P0 |
| 441 | Uptime Kuma durum sayfası izleyici türü (GET /api/status-page/heartbeat/{slug}: son kalp atışı 0 olan izleyici sayısı > max_down down, bekleyen (2) iletide, bakım (3) sayılmaz; ad süzgeci) | - | yok (0; statuspage.go yalnız Atlassian) | P0 |
| 442 | Glances izleyici türü (REST /api/4/alert: bitmemiş CRITICAL uyarı down, WARNING iletide (warn_down); /api/4/system ana makine adı; v3 /api/3 geri dönüş) | - | yok (glances 0) | P0 |
| 443 | Traccar (karar: /api/devices çevrimdışı cihaz sayısı, oturum/belirteç kimliği) | - | yok (0) | P1 |
| 444 | Plex (karar: /identity yalnız sürüm, http yeterli mi) | - | yok (0) | P1 |
| 445 | Node-RED (karar: yönetici API kimlik gerektirir, /flows durumu yok; http yeterli mi) | - | yok (0) | P1 |
| 446 | openHAB (karar: /rest/things ONLINE/OFFLINE sayısı, API belirteci) | - | yok (0) | P1 |
| 447 | ntopng (karar: /lua/rest/v2 uyarı API'si sürüme bağlı) | - | yok (0) | P1 |
| 448 | Mosquitto $SYS konuları (karar: mqtt türüne ek mi ayrı tür mü) | - | yok (mqtt.go yalnız bağlantı) | P1 |
| 449 | Wallabag (karar: /api/info, http yeterli mi) | - | yok (0) | P1 |

## 45. tur (2026-12-21, ÜRÜN-1)
44. turun yapılabilir maddeleri bitti (440-442); 443-449 P1 (karar). Envanter yeniden tarandı (gelistirme a6f459e). Ev/küçük sunucu işletmecilerinin günlük kullandığı, yapılandırılmış durum yanıtı veren araçlar seçildi.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı / belge 07 grep -ic): scrutiny 0/0, changedetection 0/0, sabnzbd 0/0, speedtest 0/0, tautulli 0/0, onlyoffice 0/0, collabora 0/0, searxng 0/0, openobserve 0/0, audiobookshelf 0/0, komga 0/0, kavita 0/0, moonraker 0/0, octoprint 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 450 | Scrutiny (S.M.A.R.T. disk sağlığı) izleyici türü (kimliksiz GET /api/summary: device_status sıfır değilse disk başarısız, sayısı > max_failed down; max_temp aşan disk down; disk süzgeci) | - | yok (scrutiny 0) | P0 |
| 451 | changedetection.io izleyici türü (GET /api/v1/watch x-api-key: last_error dolu izleme sayısı > max_errors down, ilk 5 ad iletide; etiket süzgeci) | - | yok (changedetection 0) | P0 |
| 452 | SABnzbd izleyici türü (GET /api?mode=queue&output=json&apikey=: duraklatılmış kuyruk iletide (paused_down), boş disk < min_free_gb down; mode=warnings sayısı iletide) | - | yok (sabnzbd 0) | P0 |
| 453 | Speedtest Tracker (karar: /api/v1/results/latest Bearer, indirme/yükleme eşiği; sürüm farkları) | - | yok (0) | P1 |
| 454 | Tautulli (karar: cmd=server_status Plex bağlantısı, Plex 444 ile birlikte) | - | yok (0) | P1 |
| 455 | OnlyOffice / Collabora (karar: /healthcheck true, http yeterli mi) | - | yok (0) | P1 |
| 456 | SearXNG (karar: /healthz OK, http yeterli mi) | - | yok (0) | P1 |
| 457 | OpenObserve (karar: /healthz, http yeterli mi) | - | yok (0) | P1 |
| 458 | Audiobookshelf / Komga / Kavita (karar: yalnız sağlık ucu, http yeterli mi) | - | yok (0) | P1 |
| 459 | Moonraker / OctoPrint (karar: yazıcı durumu klippy_state/error, API anahtarı) | - | yok (0) | P1 |

## 46. tur (2026-12-21, ÜRÜN-1)
45. turun yapılabilir maddeleri bitti (450-452); 453-459 P1 (karar). Envanter yeniden tarandı (gelistirme 67072dc). Yedekleme ve kendi barındırılan dağıtım/izleme araçları seçildi.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı / belge 07 grep -ic): "proxmox backup"/pbs 0/0 (proxmox.go yalnız PVE /api2/json/cluster/resources), beszel 0/0, coolify 0/0 (belgede yalnız alan adı metni), duplicati 0/0, watchtower 0/0, dokploy 0/0, caprover 0/0, pterodactyl 0/0, overseerr 0/0, jellyseerr 0/0, tdarr 0/0, rclone 0/0, gluetun 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 460 | Proxmox Backup Server izleyici türü (API belirteci PBSAPIToken=; GET /api2/json/status/datastore-usage: kullanım > max_used_pct down; GET /api2/json/nodes/localhost/tasks?errors=1&since= son N saatte başarısız yedek/doğrulama/çöp toplama görevi down; datastore süzgeci) | - | yok (pbs 0) | P0 |
| 461 | Beszel izleyici türü (PocketBase kimliği: kullanıcı/parola ile /api/collections/users/auth-with-password, GET /api/collections/systems/records: status down olan sistem > max_down down, paused sayılmaz, ad süzgeci) | - | yok (beszel 0) | P0 |
| 462 | Coolify izleyici türü (GET /api/v1/applications Bearer: status exited/unhealthy/degraded uygulama > max_unhealthy down, ilk 5 ad iletide; /api/v1/version sürümü; ad süzgeci) | - | yok (coolify 0) | P0 |
| 463 | Duplicati (karar: oturum tabanlı API, 2.1 sürüm farkları; son yedek sonucu) | - | yok (0) | P1 |
| 464 | Watchtower (karar: /v1/metrics Bearer, prom metrik eşiği yeterli mi) | - | yok (0) | P1 |
| 465 | Dokploy / CapRover (karar: API biçimi, Coolify 462 ile birlikte) | - | yok (0) | P1 |
| 466 | Pterodactyl / Wings (karar: istemci API anahtarı, sunucu durumu) | - | yok (0) | P1 |
| 467 | Overseerr / Jellyseerr (karar: /api/v1/status, http yeterli mi) | - | yok (0) | P1 |
| 468 | Tdarr (karar: /api/v2/status, düğüm sayısı) | - | yok (0) | P1 |
| 469 | rclone rc / Gluetun (karar: core/stats hata sayısı; VPN durum ucu) | - | yok (0) | P1 |

## 47. tur (2026-12-21, ÜRÜN-1)
46. turun yapılabilir maddeleri bitti (460-462); 463-469 P1 (karar). Envanter yeniden tarandı (gelistirme 6b464d0). Ağ/altyapı izleme araçları ve ağ cihazı API'leri seçildi.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı / belge 07 grep -ic): librenms 0/0 (bu belgede yalnız 119 "Kimde var"), gotenberg 0/0, routeros 0/0, mikrotik 0/0, checkmk 0/0, centreon 0/0, synology 0/0, qnap 0/0, fortigate/fortios 0/0, omada 0/0, pgbackrest 0/0, barman 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 470 | LibreNMS izleyici türü (X-Auth-Token; GET /api/v0/devices?type=down: kapalı cihaz > max_down (0) down, ilk 5 ad iletide; isteğe bağlı açık uyarı sayısı /api/v0/alerts?state=1 iletide, alerts_down; ad süzgeci) | - | yok (librenms 0) | P0 |
| 471 | Gotenberg izleyici türü (kimliksiz GET /health: status up değilse ya da 503 down, details içinde down bileşen (chromium, libreoffice) iletide; /version sürümü) | - | yok (gotenberg 0) | P0 |
| 472 | MikroTik RouterOS v7 REST izleyici türü (Basic; GET /rest/system/resource: cpu-load > max_cpu down, boş bellek % < min_free_mem_pct down, sürüm + uptime iletide; arayüz süzgeci /rest/interface running=false down) | - | yok (routeros 0) | P0 |
| 473 | Checkmk (karar: REST API host/servis durumu sorgusu, sürüm farkları) | Checkmk | yok (0) | P1 |
| 474 | Centreon (karar: API v2 kimlik, kaynak durumu) | - | yok (0) | P1 |
| 475 | Synology DSM (karar: SYNO.API.Auth oturum, depolama havuzu/disk sağlığı) | - | yok (0) | P1 |
| 476 | QNAP QTS (karar: oturumlu CGI, havuz durumu) | - | yok (0) | P1 |
| 477 | FortiGate REST API (karar: belirteç, sistem kaynakları/HA durumu) | - | yok (0) | P1 |
| 478 | TP-Link Omada denetleyici (karar: OpenAPI istemci kimliği, çevrimdışı cihaz) | - | yok (0) | P1 |
| 479 | pgBackRest / Barman (karar: ajan tarafı komut, son yedek yaşı; eklenti yeterli mi) | - | yok (0) | P1 |

## 48. tur (2026-12-21, ÜRÜN-1)
47. turun yapılabilir maddeleri bitti (470-472); 473-479 P1 (karar). Envanter yeniden tarandı (gelistirme 87fa84d). Sanallaştırma/dağıtım altyapısı ve yedekleme seçildi; tek alanlı durum uçları (http + JSON beklentisi yeterli) P1.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı / belge 07 grep -ic): vcenter/vsphere/vmware/esxi 0/0, octopus 0/0, ovirt 0/0, urbackup 0/0, conductor 0/0, openstack 0/0, pritunl 0/0, tekton/flux 0/0, opensearch-dashboards 0/0, filebrowser/mailpit 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 480 | VMware vCenter izleyici türü (POST /api/session Basic, eski /rest yolu; /api/vcenter/host connection_state CONNECTED olmayan > max_down (0) down, ilk 5 ad; /api/appliance/health/system orange/red down, yellow iletide; sürüm; oturum DELETE ile kapatılır) | Zabbix VMware, PRTG | yok (vcenter 0) | P0 |
| 481 | Octopus Deploy izleyici türü (X-Octopus-ApiKey; /api/machines Unhealthy/Unavailable hedef > max_unhealthy down, devre dışı sayılmaz, ilk 5 ad; space süzgeci) | - | yok (octopus 0) | P0 |
| 482 | oVirt / OLVM izleyici türü (Basic, Accept JSON; /ovirt-engine/api/hosts up olmayan (bakım hariç) > max_down down; sürüm /ovirt-engine/api) | Zabbix oVirt | yok (ovirt 0) | P0 |
| 483 | UrBackup (karar: salt + pbkdf2 oturum el sıkışması, istemci son yedek yaşı) | - | yok (0) | P1 |
| 484 | Netflix/Orkes Conductor (karar: /health healthy tek alan, http yeterli mi) | - | yok (0) | P1 |
| 485 | OpenStack (karar: Keystone belirteci, Nova hizmet/hipervizör durumu) | Zabbix OpenStack | yok (0) | P1 |
| 486 | Pritunl (karar: API imzalı istek, sunucu çevrimiçi) | - | yok (0) | P1 |
| 487 | Tekton / Flux (karar: Kubernetes kapsamı, 161 ile) | - | yok (0) | P1 |
| 488 | OpenSearch Dashboards (karar: /api/status tek alan, 245 Kibana ile) | - | yok (0) | P1 |
| 489 | File Browser / Mailpit (karar: /health tek alan, http yeterli) | - | yok (0) | P1 |

## 49. tur (2026-12-21, ÜRÜN-1)
48. turun yapılabilir maddeleri bitti (480-482, 480b); 483-489 P1 (karar). Envanter yeniden tarandı (gelistirme 92dd7d0). Otomasyon/orkestrasyon ve yedekleme yönetimi seçildi; tek alanlı ya da oturum el sıkışması karmaşık olanlar P1.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı / belge 07 grep -ic): awx/ansible 0/0, rancher 0/0, veeam 0/0, nutanix 0/0, foreman 0/0, puppet 0/0, stackstorm 0/0, komodo 0/0, unraid 0/0, xenorchestra 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 490 | AWX / Ansible Automation Platform izleyici türü (Bearer ya da Basic; /api/v2/ping: kapasitesi 0 ya da hatalı örnek down; son N dk başarısız iş sayısı > max_failed down, ilk 5 ad; sürüm) | Zabbix (şablon yok, kullanıcı betiği) | yok (awx 0) | P0 |
| 491 | Rancher izleyici türü (Bearer; /v3/clusters state active olmayan ya da Ready koşulu False > max_down down, ilk 5 ad; küme süzgeci) | Zabbix Kubernetes | yok (rancher 0) | P0 |
| 492 | Veeam Backup & Replication REST izleyici türü (POST /api/oauth2/token parola; x-api-version; /api/v1/jobs/states lastResult Failed > max_failed down, Warning iletide; iş süzgeci) | PRTG Veeam, Zabbix Veeam | yok (veeam 0) | P0 |
| 493 | Nutanix Prism (karar: v3/v4 API seçimi, küme/ana makine sağlığı) | Zabbix Nutanix | yok (0) | P1 |
| 494 | Foreman / Satellite (karar: host global_status, rapor yaşı) | - | yok (0) | P1 |
| 495 | Puppet Server / PuppetDB (karar: /status/v1/services, düğüm son rapor yaşı) | - | yok (0) | P1 |
| 496 | StackStorm (karar: /api/v1/executions failed) | - | yok (0) | P1 |
| 497 | Komodo (karar: sunucu/yığın durumu API) | - | yok (0) | P1 |
| 498 | Unraid (karar: GraphQL API, dizi ve disk durumu) | - | yok (0) | P1 |
| 499 | Xen Orchestra (karar: JSON-RPC/REST, ana makine durumu; xcp ile) | - | yok (0) | P1 |

## 50. tur (2026-12-21, ÜRÜN-1)
49. turun yapılabilir maddeleri bitti (490-492); 493-499 P1 (karar). Envanter yeniden tarandı (gelistirme 794f011). Ev/küçük ofis altyapısı (NAS, güvenlik duvarı, Wi-Fi denetleyicisi) ve izleme/güvenlik araçlarının kendisi seçildi; oturum el sıkışması karmaşık ya da yerel API'si olmayanlar P1.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı / belge 07 grep -ic): truenas 0/0, opnsense 0/0, unifi 0/0, synology 0/0, pfsense 0/0, wazuh 0/0, icinga 0/0, checkmk 0/0, urbackup 0/0, artifactory 0/0, netbox 0/0, kopia 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 500 | TrueNAS izleyici türü (Bearer API anahtarı; /api/v2.0/pool status ONLINE olmayan ya da healthy false havuz > max_down down, ilk 5 ad; /api/v2.0/alert/list dismissed olmayan CRITICAL/ERROR sayısı > max_alerts down, WARNING iletide; sürüm /api/v2.0/system/version) | Zabbix TrueNAS, Netdata | yok (truenas 0) | P0 |
| 501 | OPNsense izleyici türü (Basic anahtar:gizli; /api/routes/gateway/status status_translated Online olmayan ağ geçidi > max_down down; /api/core/firmware/status güncelleme var iletide, upgrade_down ile down; ağ geçidi süzgeci) | Zabbix OPNsense (SNMP) | yok (opnsense 0) | P0 |
| 502 | UniFi Network izleyici türü (X-API-KEY, yerel Integration API /proxy/network/integration/v1/sites, /sites/{id}/devices state ONLINE olmayan cihaz > max_offline down, ilk 5 ad; site ve cihaz süzgeci) | Zabbix UniFi (topluluk), UptimeRobot yok | yok (unifi 0) | P0 |
| 503 | Synology DSM (karar: SYNO.API.Auth oturum + 2FA, depolama havuzu durumu) | Zabbix Synology (SNMP) | yok (0) | P1 |
| 504 | pfSense (karar: yerel REST API yok, paket gerekir; SNMP yeterli mi) | Zabbix (SNMP) | yok (0) | P1 |
| 505 | Wazuh manager (karar: JWT /security/user/authenticate, bağlantısı kopmuş ajan sayısı) | - | yok (0) | P1 |
| 506 | Icinga 2 (karar: /v1/status, /v1/objects/services sorunlu sayısı; geçiş aracı mı) | - | yok (0) | P1 |
| 507 | Checkmk (karar: REST sorunlu servis/ana makine sayısı) | - | yok (0) | P1 |
| 508 | UrBackup / Kopia (karar: son yedek yaşı; push ile karşılanıyor mu) | - | yok (0) | P1 |
| 509 | JFrog Artifactory / NetBox (karar: /api/system/ping, /api/status/; http yeterli mi) | Datadog Artifactory | yok (0) | P1 |

## 51. tur (2026-12-21, ÜRÜN-1)
50. turun yapılabilir maddeleri bitti (500-502); 503-509 P1 (karar). Envanter yeniden tarandı (gelistirme a834bb7). Başka bir izleme sisteminin özetini Bekci'ye taşıyan köprüler (PRTG, Nagios XI) ve ev/küçük ofis yönlendiricisi (OpenWrt) seçildi; izleme dışı envanter ya da ev uygulamaları P1.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı / bu belgede grep -ic): prtg 0/8 (yalnız "kimde var" sütununda), nagios 0/3 (aynı), openwrt 0/0, observium 0/0, glpi 0/0, snipe 0/0, qbittorrent 0/0, esphome 0/0, postal 0/0, cachet 0/0, statping 0/0, k3s 0/0, firezone 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 510 | PRTG izleyici türü (apitoken; /api/table.json?content=sensors&columns=objid,device,sensor,status,lastvalue, durum 5 Down / 13 Down onaylı / 14 kısmi Down sensör sayısı > max_down down, ilk 5 "cihaz / sensör"; 4 Warning ve 10 Unusual iletide, warn_down ile down; cihaz/grup süzgeci; sürüm /api/status.json) | Zabbix (geçiş), Datadog yok | yok (prtg 0) | P0 |
| 511 | Nagios XI izleyici türü (apikey; /nagiosxi/api/v1/objects/hoststatus current_state 1 DOWN/2 UNREACHABLE ana makine + servicestatus current_state 2 CRITICAL servis sayısı > max_down down, ilk 5 ad; problem_has_been_acknowledged ve bakımda olanlar sayılmaz (seçenek); 1 WARNING iletide; ana makine süzgeci) | Checkmk (geçiş), Icinga | yok (nagios 0) | P0 |
| 512 | OpenWrt izleyici türü (ubus JSON-RPC /ubus: session login kullanıcı+parola, system board + info: sürüm, çalışma süresi, yük, boş bellek %; network.interface dump up false arayüz (süzgeç, varsayılan wan) > 0 down; yeniden başlama algılama uptime düşüşü iletide; rpcd-mod/ACL ipucu 401/-32002) | Zabbix OpenWrt (topluluk) | yok (openwrt 0) | P0 |
| 513 | Observium / LibreNMS uyarıları (karar: Observium API yalnız ücretli sürümde; LibreNMS türü var mı kapsıyor mu) | - | yok (observium 0) | P1 |
| 514 | GLPI / Snipe-IT (karar: varlık envanteri, izleme değil; garanti/lisans bitişi uyarısı mı) | - | yok (0) | P1 |
| 515 | qBittorrent / Transmission (karar: ev kullanıcısı; WebUI oturumu, hata durumundaki torrent) | - | yok (0) | P1 |
| 516 | ESPHome cihazı (karar: yerel API protobuf + şifreleme; web_server /events yeterli mi) | Home Assistant | yok (0) | P1 |
| 517 | Postal posta sunucusu (karar: kuyruk/held sayısı için resmi API yok) | - | yok (0) | P1 |
| 518 | Cachet / Statping-ng (karar: izleme değil içe aktarma; durum sayfası taşıma aracı mı) | - | yok (0) | P1 |
| 519 | k3s / Firezone (karar: k3s = Kubernetes 161 kararına bağlı; Firezone 1.x bulut kontrol düzlemi) | - | yok (0) | P1 |

## 52. tur (2026-12-21, ÜRÜN-1)
51. turun yapılabilir maddeleri bitti (510-512); 513-519 P1 (karar). 51. turda PRTG ve Nagios XI köprüleri yapılınca "başka izleme sisteminden okuma" kararı (329, 434, 473, 506, 507'de bekleyen) uygulamada verilmiş oldu: aynı kalıpla en yaygın üç sistem P0'a alındı.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): zabbix 0, icinga 0, checkmk 0, synology 0, wazuh 0, fortigate 0, omada 0, netbox 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 520 | Zabbix izleyici türü (JSON-RPC api_jsonrpc.php; belirteç 6.4+ Authorization: Bearer, eskisinde auth alanı; problem.get severities >= min_severity, onaylılar seçenekle hariç, groupids süzgeci; sayı > max_down down, ilk 5 ad; apiinfo.version iletide) | Grafana Zabbix eklentisi | yok (zabbix 0) | P0 |
| 521 | Icinga 2 izleyici türü (REST /v1/objects/hosts ve services, Basic API kullanıcısı; DOWN + CRITICAL, warn_down, handled seçeneği; /v1/status sürüm) | Grafana, Thruk | yok (icinga 0) | P0 |
| 522 | Checkmk izleyici türü (REST /check_mk/api/1.0, otomasyon kullanıcısı Bearer; host ve service collections state; /version) | Grafana Checkmk eklentisi | yok (checkmk 0) | P0 |
| 523 | Synology DSM (karar: SYNO.API.Auth oturum + 2FA, depolama havuzu; 503 ile aynı) | - | yok (0) | P1 |
| 524 | Wazuh manager (karar: 505 ile aynı) | - | yok (0) | P1 |
| 525 | FortiGate REST (karar: 477 ile aynı, HA durumu) | - | yok (0) | P1 |
| 526 | TP-Link Omada (karar: 478 ile aynı) | - | yok (0) | P1 |
| 527 | NetBox / Observium / LibreNMS uyarı köprüsü (karar: 509, 513 ile aynı) | - | yok (0) | P1 |

## 53. tur (2026-12-21, ÜRÜN-1)
52. turun yapılabilir maddeleri bitti (520-522); 523-527 P1 (karar). Bu turda ev/küçük ofis sunucularında günlük kullanılan, daha önce "kapsam" ya da "API" kararında bekleyen üç sistem P0'a alındı: hepsinin resmi, belirteçli ve salt okunur kullanılabilen API'si var (Home Assistant uzun ömürlü belirteç, Unraid 7.2+ API anahtarı, OpenMediaVault RPC oturumu).
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): homeassistant 0, home_assistant 0, unraid 0, openmediavault 0, immich 0, jellyfin 0, plex 0, sentry 0, loki 0, thanos 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 530 | Home Assistant izleyici türü (GET /api/ Bearer uzun ömürlü belirteç "API running."; /api/config sürüm + konum adı; /api/states içinde unavailable/unknown varlık sayısı > max_unavailable down, ilk 5 entity_id; varlık süzgeci alan adı (sensor.) ya da sonda * önek; isteğe bağlı /api/config/core/check_config yok: salt okunur) | Uptime Kuma topluluk isteği (247), Homepage, Gatus | yok (homeassistant 0) | P0 |
| 531 | Unraid izleyici türü (7.2+ resmi GraphQL /graphql, x-api-key; array state STARTED değilse down, disk status DISK_OK olmayan > max_bad down, en yüksek sıcaklık > max_temp down; parite denetimi sürüyorsa iletide) | Homepage Unraid widget, Unraid Connect | yok (unraid 0; 498 karar: GraphQL artık resmi) | P0 |
| 532 | OpenMediaVault izleyici türü (/rpc.php Session.login, FileSystemMgmt.getList bağlı olmayan/dolu dosya sistemi > max_used_pct, Smart.getList kötü disk, RaidMgmt.getList degraded; System.getInformation sürüm) | Homepage OMV widget | yok (openmediavault 0) | P0 |
| 533 | Immich iş kuyrukları (karar: 435 ile aynı, API anahtarı) | - | yok (0) | P1 |
| 534 | Jellyfin / Plex / Tautulli (karar: 437, 444, 454 ile aynı) | - | yok (0) | P1 |
| 535 | Sentry self-hosted (karar: 259 ile aynı) | - | yok (0) | P1 |
| 536 | Grafana Loki ring (karar: 228 ile aynı) | - | yok (0) | P1 |
| 537 | Thanos bileşenleri (karar: 295 ile aynı) | - | yok (0) | P1 |
| 538 | Pingdom/StatusCake içe aktarma (karar: backup içe aktarıcıları; UptimeRobot ve Kuma var) | - | yok (0) | P1 |
| 539 | Synology DSM (karar: 523 ile aynı, 2FA) | - | yok (0) | P1 |

## 54. tur (2026-12-21, ÜRÜN-1)
53. turun yapılabilir maddeleri bitti (530-532); 533-539 P1 (karar). Bu turda daha önce "karar" diye bekleyen ve resmi, belirteçli, salt okunur API'si olan üç sistem P0'a alındı: ev/küçük ofis ağlarında yaygın Headscale (274), güvenlik ekiplerinin günlük kullandığı Wazuh (226) ve self-hosted kurulumların çoğunun önündeki Nginx Proxy Manager.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): headscale 0, wazuh 0, nginxproxymanager 0, proxy-hosts 0, technitium 0, authentik 0, netbox 0, tailscale 0, synology 0, mailcow 0, vaultwarden 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 540 | Headscale izleyici türü (GET /api/v1/node Bearer API anahtarı; online false düğüm > max_offline (0) down, ilk 5 ad; süresi dolmuş düğüm iletide/expired_down; kullanıcı/ad süzgeci sonda * önek; /health) | Homepage Headscale widget, Zabbix topluluk şablonu | yok (headscale 0; 274 karar: API resmi) | P0 |
| 541 | Wazuh izleyici türü (POST /security/user/authenticate Basic -> JWT; GET /agents?status=disconnected,never_connected sayısı > max_disconnected (0) down, ilk 5 ad; /manager/status durmuş çekirdek süreç down; sürüm /) | Zabbix Wazuh şablonu, Grafana | yok (wazuh 0; 226 karar) | P0 |
| 542 | Nginx Proxy Manager izleyici türü (POST /api/tokens kimlik -> belirteç; /api/nginx/proxy-hosts meta.nginx_online false > max_offline down; /api/nginx/certificates days_left < min_cert_days down; devre dışı sayılmaz) | Homepage NPM widget | yok (nginxproxymanager 0) | P0 |
| 543 | Technitium DNS (karar: 279 ile aynı; http yeterli mi) | - | yok (0) | P1 |
| 544 | authentik outpost/worker sağlığı (karar: 275 ile aynı) | - | yok (0) | P1 |
| 545 | NetBox (karar: 369 ile aynı, envanter mi izleme mi) | - | yok (0) | P1 |
| 546 | Tailscale API cihaz son görülme (karar: 122 ile aynı, bulut API) | - | yok (0) | P1 |
| 547 | Synology DSM (karar: 523/539 ile aynı, 2FA) | - | yok (0) | P1 |
| 548 | mailcow (karar: 306 ile aynı) | - | yok (0) | P1 |
| 549 | Vaultwarden (karar: 317 ile aynı, /alive yeterli mi) | - | yok (0) | P1 |

## 55. tur (2026-12-21, ÜRÜN-1)
54. turun yapılabilir maddeleri bitti (540-542); 543-549 P1 (karar). Bu turda daha önce "http yeterli mi" diye bekleyen ve resmi, belirteçli, salt okunur API'si olan üç sistem P0'a alındı: izleme yığınlarının neredeyse hepsinde bulunan Grafana (218; yalnız gelen uyarı vardı), kendi barındırılan fotoğraf arşivi Immich (286) ve medya sunucusu Jellyfin (287). Üçünde de http izleyicisi yalnız "sayfa açılıyor"u görür; veritabanı, uyarı kuralı, iş kuyruğu ve kütüphane taraması durumu API anahtarı ister.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): grafana 2 (yalnız incoming.go gelen uyarı ve tempo.go yorum), immich 0, jellyfin 0, loki 0, sentry 0, thanos 0, technitium 0, plex 0, emby 0, guacamole 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 550 | Grafana izleyici türü (kimliksiz GET /api/health database ok değilse down, sürüm; isteğe bağlı hizmet hesabı belirteciyle /api/prometheus/grafana/api/v1/rules firing kural sayısı > max_firing (0) down, ilk 5 ad; health error/nodata kurallar iletide, error_down; kural adı süzgeci sonda * önek) | Zabbix Grafana şablonu, Netdata | yok (grafana yalnız gelen uyarı; 218 karar) | P0 |
| 551 | Immich izleyici türü (GET /api/server/ping pong; x-api-key ile /api/jobs her kuyruğun failed sayısı > max_failed (0) down, bekleyen iletide; /api/server/version) | Homepage Immich widget | yok (immich 0; 286 karar) | P0 |
| 552 | Jellyfin izleyici türü (GET /health Healthy; X-Emby-Token ile /System/Info sürüm + HasPendingRestart iletide/restart_down; /ScheduledTasks kütüphane taraması Failed son sonuç down) | Homepage Jellyfin widget | yok (jellyfin 0; 287 karar) | P0 |
| 553 | Grafana Loki (karar: 228 ile aynı, /ready + ring) | - | yok (0) | P1 |
| 554 | Sentry kendi barındırılan (karar: 439 ile aynı) | - | yok (0) | P1 |
| 555 | Thanos / Mimir bileşen sağlığı (karar: prom_targets yeterli mi) | - | yok (0) | P1 |
| 556 | Plex Media Server (karar: plex.tv belirteci gerekir) | - | yok (0) | P1 |
| 557 | Emby (karar: Jellyfin ile ortak kod mu) | - | yok (0) | P1 |
| 558 | Apache Guacamole (karar: oturum belirteci, yalnız giriş denetimi) | - | yok (0) | P1 |
| 559 | Technitium DNS (karar: 543 ile aynı) | - | yok (0) | P1 |

## 56. tur (2026-12-21, ÜRÜN-1)
55. turun yapılabilir maddeleri bitti (550-552); 553-559 P1 (karar). Bu turda üç turdur "http yeterli mi" kararında bekleyen ve resmi, belirteçli, salt okunur API'si olan sistemler P0'a alındı: kimlik sağlayıcı authentik (275/544; /-/health yalnız süreç, outpost ve işçi kopması API ister), NAS'larda en yaygın Synology DSM (503/523/539/547; 2FA'sız ayrı salt okunur hesapla SYNO.API.Auth oturumu) ve kurumsal depo JFrog Artifactory (276; ping yalnız ayakta, depolama dolması API ister).
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): authentik 0, synology 0, artifactory 0, jfrog 0, technitium 0, guacamole 0, sentry 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 560 | authentik izleyici türü (kimliksiz GET /-/health/live/ ve /-/health/ready/ 200 değilse down; isteğe bağlı API belirteciyle /api/v3/outposts/instances/ her outpost'un /api/v3/outposts/instances/{id}/health/ kaydı yoksa ya da son görülme > max_outpost_age_min (5) down, ilk 5 ad; /api/v3/admin/system/ sürüm + işçi sayısı 0 ise down; outpost adı süzgeci) | Zabbix authentik şablonu | yok (authentik 0; 275/544 karar) | P0 |
| 561 | Synology DSM izleyici türü (SYNO.API.Auth login, 2FA hesabı açık iletiyle reddedilir; SYNO.Core.System info sürüm/sıcaklık; SYNO.Storage.CGI.Storage load_info havuz/birim durumu normal değilse ya da kullanım > max_used_pct (90) down, disk smart_status normal değilse down; logout) | Zabbix Synology SNMP, Netdata | yok (synology 0; 503/523 karar) | P0 |
| 562 | JFrog Artifactory izleyici türü (GET /api/system/ping OK değilse down; Bearer erişim belirteciyle /api/storageinfo dosya deposu kullanım yüzdesi > max_used_pct (90) down, en büyük 5 depo iletide; /api/system/version sürüm) | Datadog Artifactory | yok (artifactory 0; 276 karar) | P0 |
| 563 | Technitium DNS (karar: 279/543 ile aynı; dns izleyicisi yeterli mi) | - | yok (0) | P1 |
| 564 | Apache Guacamole (karar: 558 ile aynı) | - | yok (0) | P1 |
| 565 | Sentry self-hosted (karar: 259/554 ile aynı) | - | yok (0) | P1 |
| 566 | Plex / Emby (karar: 556/557 ile aynı) | - | yok (0) | P1 |
| 567 | mailcow (karar: 306/548 ile aynı) | - | yok (0) | P1 |
| 568 | Vaultwarden (karar: 317/549 ile aynı, /alive yeterli mi) | - | yok (0) | P1 |
| 569 | Tailscale bulut API (karar: 122/546 ile aynı) | - | yok (0) | P1 |

## 57. tur (2026-12-21, ÜRÜN-1)
56. turun yapılabilir maddeleri bitti (560-562); 563-569 P1 (karar). Bu turda üç tur ve daha fazla "karar" diye bekleyen, resmi salt okunur API'si olan sistemler P0'a alındı: FortiGate (477/525; kullanıcının kendi ağında da var, HA ve kaynak bilgisi yalnız REST API'de), Grafana Loki (228/536/553; /ready yalnız süreç, ring üyesi kopması API ister) ve EMQX (225; mqtt izleyicisi yalnız bağlantı, düğüm durması API ister).
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): fortigate 0, fortios 0, loki 0, emqx 0, xenorchestra 0, omada 0, netbox 0, kapacitor 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 570 | FortiGate izleyici türü (REST API yönetici belirteci Bearer; /api/v2/monitor/system/status sürüm/model; /api/v2/monitor/system/resource/usage CPU/bellek > max_cpu_pct/max_mem_pct (90) down; /api/v2/monitor/system/ha-peer HA etkinse eş sayısı < min_ha_peers down; belirteç iletiye sızmaz) | Zabbix FortiGate HTTP şablonu, PRTG | yok (fortigate 0; 477/525 karar) | P0 |
| 571 | Grafana Loki izleyici türü (GET /ready 200 değilse down; isteğe bağlı /ring JSON ya da /distributor/ring üyelerinden Unhealthy > max_unhealthy (0) down, ilk 5 ad; sürüm /loki/api/v1/status/buildinfo; isteğe bağlı X-Scope-OrgID) | Datadog Loki, Zabbix | yok (loki 0; 228/536/553 karar) | P0 |
| 572 | EMQX izleyici türü (v5 API anahtarı Basic; /api/v5/nodes node_status running değilse down, ilk 5 ad; bağlantı sayısı iletide, max_connections_pct; sürüm) | Zabbix EMQX, Datadog | yok (emqx 0; 225 karar) | P0 |
| 573 | Xen Orchestra (karar: 499 ile aynı) | - | yok (0) | P1 |
| 574 | TP-Link Omada (karar: 527 ile aynı) | - | yok (0) | P1 |
| 575 | NetBox (karar: envanter kaynağı mı izleyici mi) | - | yok (0) | P1 |
| 576 | Kapacitor (karar: 354 ile aynı) | - | yok (0) | P1 |
| 577 | InfluxDB (karar: 189 ile aynı) | - | yok (0) | P1 |
| 578 | Temporal (karar: 217 ile aynı) | - | yok (0) | P1 |
| 579 | Cassandra (karar: 179 ile aynı) | - | yok (0) | P1 |

## 58. tur (2026-12-21, ÜRÜN-1)
57. turun yapılabilir maddeleri bitti (570-572); 573-579 P1 (karar). Bu turda iki ve daha fazla turdur "karar" diye bekleyen, resmi salt okunur API'si olan ve küçük ekiplerde sık kurulan sistemler P0'a alındı: Technitium DNS (543/559/563; dns izleyicisi yalnız yanıtı görür, bölge/blok listesi güncelliği API ister), mailcow (548/567; smtp/imap izleyicisi kapsayıcı düşmesini ve kuyruğu göremez) ve Sentry self-hosted (554/565; http yalnız sayfayı görür, iç sistem denetimi API ister).
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): technitium 0, mailcow 0, sentry 0, guacamole 0, vaultwarden 0, tailscale 0, plex 0, emby 0, xenorchestra 0, omada 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 580 | Technitium DNS izleyici türü (API belirteci ?token=; /api/dashboard/stats/get?type=LastHour sorgu/hata (ServerFailure) oranı > max_fail_pct (5) down; /api/user/session/get sürüm; isteğe bağlı blok listesi son güncelleme yaşı > max_blocklist_age_h down; belirteç iletiye sızmaz) | Zabbix şablonu, Home Assistant | yok (technitium 0; 543/559/563 karar) | P0 |
| 581 | mailcow izleyici türü (X-API-Key salt okunur anahtar; /api/v1/get/status/containers state running değilse down, ilk 5 ad; /api/v1/get/mailq kuyruk > max_queue down; /api/v1/get/status/version sürüm) | Zabbix mailcow, Netdata | yok (mailcow 0; 548/567 karar) | P0 |
| 582 | Sentry self-hosted izleyici türü (GET /_health/ 200; Bearer org belirteci /api/0/internal/health/ ya da /_health/?full=1 problems listesi boş değilse down, ilk 5; isteğe bağlı /api/0/organizations/{org}/stats_v2 reddedilen olay oranı iletide) | Datadog Sentry, Zabbix | yok (sentry 0; 554/565 karar) | P0 |
| 583 | Apache Guacamole (karar: 558/564 ile aynı) | - | yok (0) | P1 |
| 584 | Vaultwarden (karar: /alive http yeterli mi) | - | yok (0) | P1 |
| 585 | Tailscale (karar: 122/546 ile aynı) | - | yok (0) | P1 |
| 586 | Plex (karar: 556/566 ile aynı) | - | yok (0) | P1 |
| 587 | Emby (karar: jellyfin türü yeterli mi) | - | yok (0) | P1 |
| 588 | Xen Orchestra (karar: 499/573 ile aynı) | - | yok (0) | P1 |
| 589 | TP-Link Omada (karar: 527/574 ile aynı) | - | yok (0) | P1 |

## 59. tur (2026-12-21, ÜRÜN-1)
58. turun yapılabilir maddeleri bitti (580-582); 583-589 P1 (karar). Bu turda üç ve daha fazla turdur "karar" diye bekleyen, resmi API'si olan sistemler P0'a alındı: Xen Orchestra (493/499/573/588; http yalnız arayüzü görür, havuzdaki ana makine ve VM durumunu REST API verir), TP-Link Omada (474/527/574/589; küçük işletme ağlarında yaygın, cihaz bağlantı durumu yalnız denetleyici API'sinde) ve InfluxDB (189/577; http /health yalnız süreci görür, başarısız görevler API ister).
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): xenorchestra 0, omada 0, influx 0, plex 0, guacamole 0, vaultwarden 0, tailscale 0, emby 0, netbox 0, kapacitor 0, temporal 0, cassandra 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 590 | Xen Orchestra izleyici türü (authenticationToken çerezi; /rest/v0/hosts?fields=name_label,power_state Running olmayan > max_down (0) down, ilk 5 ad; isteğe bağlı VM süzgeci /rest/v0/vms power_state Running olmayan; sürüm iletide yoksa atlanır) | Zabbix XO şablonu, Netdata | yok (xenorchestra 0; 499/573/588 karar) | P0 |
| 591 | TP-Link Omada izleyici türü (OpenAPI istemci kimliği + gizli: /openapi/authorize/token client_credentials; /openapi/v1/{omadacId}/sites, sites/{id}/devices status bağlı değil > max_offline (0) down, ilk 5 ad; site süzgeci; sürüm /api/info kimliksiz) | Zabbix Omada şablonu, Home Assistant | yok (omada 0; 527/574/589 karar) | P0 |
| 592 | InfluxDB izleyici türü (v2/v3: kimliksiz /health status pass değilse down, sürüm; isteğe bağlı belirteçle /api/v2/tasks?status=active son çalışma (latestCompleted/lastRunStatus failed) > max_failed (0) down, ilk 5 ad; v1 /ping 204 + X-Influxdb-Version) | Zabbix InfluxDB, Datadog | yok (influx 0; 189/577 karar) | P0 |
| 593 | Plex (karar: /identity http yeterli mi; 556/566/586) | - | yok (0) | P1 |
| 594 | Apache Guacamole (karar: 558/564/583 ile aynı) | - | yok (0) | P1 |
| 595 | Vaultwarden (karar: /alive http yeterli mi; 584) | - | yok (0) | P1 |
| 596 | Tailscale (karar: 122/546/585 ile aynı) | - | yok (0) | P1 |
| 597 | Emby (karar: jellyfin türü yeterli mi; 587) | - | yok (0) | P1 |
| 598 | NetBox (karar: 509/545/575 ile aynı; izleme değil envanter) | - | yok (0) | P1 |
| 599 | Kapacitor / Temporal / Cassandra (karar: 576/578/579 ile aynı) | - | yok (0) | P1 |

## 60. tur (2026-12-21, ÜRÜN-1)
59. turun yapılabilir maddeleri bitti (590-592); 593-599 P1 (karar). Bu turda üç ve daha fazla turdur bekleyen, resmi API'si olan ve http ile görülemeyen durum veren üç sistem P0'a alındı: Tailscale (122/546/569/585/596; ajansız cihaz bağlantısı ve anahtar süresi yalnız yönetim API'sinde), Kapacitor (354/576/599; görevin etkin ama çalışmıyor olması yalnız /kapacitor/v1/tasks yanıtında) ve Emby (557/587/597; Jellyfin türüyle aynı yapı ama yollar /emby önekli ve X-Emby-Token).
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): tailscale 0, kapacitor 0, emby 0, plex 0, guacamole 0, vaultwarden 0, netbox 0, temporal 0, cassandra 0, uptimekuma 0 (netdata 1, pihole 1, adguard 1: var).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 600 | Tailscale izleyici türü (API anahtarı ya da OAuth istemcisi Bearer; GET api.tailscale.com/api/v2/tailnet/{tailnet}/devices: connectedToControl false ya da lastSeen > max_offline_min (10) olan cihaz > max_offline (0) down, ilk 5 ad; keyExpiry < min_key_days (7) iletide/key_down; ad/etiket süzgeci; tailnet boşsa "-") | Netdata, Home Assistant | yok (tailscale 0; 122/546/585/596 karar) | P0 |
| 601 | Kapacitor izleyici türü (/kapacitor/v1/ping 204 + X-Kapacitor-Version; /kapacitor/v1/tasks status enabled iken executing false ya da error dolu > max_failed (0) down, ilk 5 id; görev süzgeci; Basic isteğe bağlı) | Zabbix InfluxDB/TICK, Datadog | yok (kapacitor 0; 576/599 karar) | P0 |
| 602 | Emby izleyici türü (kimliksiz /emby/System/Info/Public sürüm; isteğe bağlı X-Emby-Token ile /emby/System/Info HasPendingRestart (restart_down) + /emby/ScheduledTasks LastExecutionResult Failed/Aborted > max_failed (0) down, görev süzgeci; jellyfin.go yapısı) | Home Assistant, Tautulli benzeri | yok (emby 0; 587/597 karar) | P0 |
| 603 | Plex (karar: /identity http yeterli mi; 556/566/586/593) | - | yok (0) | P1 |
| 604 | Apache Guacamole (karar: etkin bağlantı sayısı izleme mi; 558/564/583/594) | - | yok (0) | P1 |
| 605 | Vaultwarden (karar: /alive http yeterli mi; 584/595) | - | yok (0) | P1 |
| 606 | NetBox (karar: izleme değil envanter; 509/545/575/598) | - | yok (0) | P1 |
| 607 | Temporal (karar: gRPC istemcisi bağımlılığı; 578/599) | - | yok (0) | P1 |
| 608 | Cassandra (karar: CQL sürücüsü bağımlılığı; 179/579/599) | - | yok (0) | P1 |
| 609 | Uptime Kuma (karar: /metrics monitor_status http prom_metric (ÜRÜN-100) ile yeterli mi) | - | yok (uptimekuma 0) | P1 |

## 61. tur (2026-12-21, ÜRÜN-1)
60. turun yapılabilir maddeleri bitti (600-602); 603-609 P1 (karar). Bu turda yedekleme tazeliği ve medya sunucusu boşlukları öne alındı: Kopia (364/508; son anlık görüntünün yaşı ve hata sayısı yalnız sunucu API'sinde), UrBackup (463/483/508; istemci başına son yedek zamanı yalnız web arayüzü JSON ucunda) ve Plex (443/556/566/586/593/603; etkin akış ve güncelleme durumu belirteçle görülür, /identity tek başına sürüm verir).
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): kopia 0, urbackup 0, plex 0, tautulli 0, guacamole 0, vaultwarden 0, pfsense 0, qnap 0, centreon 0, observium 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 610 | Kopia izleyici türü (kopia server denetim API'si Basic --server-control-username; GET /api/v1/control/sources, 404'te /api/v1/sources; kaynak başına lastSnapshot.startTime yaşı > max_age_h (26) ya da hiç anlık görüntü yok, rootEntry.summ.numFailed/errors > 0 olan kaynak > max_stale (0) down, ilk 5 user@host:path; kaynak süzgeci) | Healthchecks benzeri yedek tazeliği, Zabbix restic/borg | yok (kopia 0; 364/508 karar) | P0 |
| 611 | UrBackup izleyici türü (web arayüzü JSON x?a=login + x?a=status; istemci lastbackup yaşı > max_age_h (26) ya da file_ok/image_ok false olan istemci > max_stale (0) down, çevrimdışı iletide; istemci süzgeci) | Zabbix UrBackup şablonu (topluluk) | yok (urbackup 0; 463/483/508 karar) | P0 |
| 612 | Plex izleyici türü (X-Plex-Token; /identity sürüm, /status/sessions etkin akış iletide, /updater/status güncelleme iletide; isteğe bağlı max_sessions down; belirteç iletiye sızmaz) | Tautulli, Home Assistant | yok (plex 0; 556/566/586/593/603 karar) | P0 |
| 613 | Apache Guacamole (karar: etkin bağlantı sayısı izleme mi) | - | yok (0) | P1 |
| 614 | Vaultwarden (karar: /alive http yeterli mi) | - | yok (0) | P1 |
| 615 | pfSense (karar: resmi REST API yok, üçüncü taraf paket) | - | yok (0) | P1 |
| 616 | QNAP QTS (karar: belgelenmemiş CGI API) | - | yok (0) | P1 |
| 617 | Centreon (karar: Nagios XI/Icinga ile örtüşme) | - | yok (0) | P1 |
| 618 | Tautulli (karar: Plex 612 sonrası gerekli mi) | - | yok (0) | P1 |
| 619 | Observium (karar: LibreNMS ile örtüşme) | - | yok (0) | P1 |

## 62. tur (2026-12-21, ÜRÜN-1)
61. turun yapılabilir maddeleri bitti (610-612); 613-619 P1 (karar). Bu turda yedekleme tazeliği (Kopia/UrBackup sonrası en yaygın ev/KOBİ yedek aracı), internet hızı ve araç filosu boşlukları öne alındı: Duplicati (463; 2.1+ REST API'de iş başına son yedek ve son hata zamanı), Speedtest Tracker (453; son ölçümün indirme/yükleme/ping değerleri belirteçli API'de) ve Traccar (443; cihaz çevrimdışı durumu /api/devices'ta).
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): duplicati 0, speedtest 0, traccar 0, qbittorrent 0, transmission 0, nodered 0, ntopng 0, openhab 0, pterodactyl 0, watchtower 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 620 | Duplicati izleyici türü (2.1+ REST: POST /api/v1/auth/login parola -> AccessToken, GET /api/v1/backups; iş başına Backup.Metadata LastBackupDate yaşı > max_age_h (26) ya da hiç yedek yok = bayat, LastErrorDate son yedekten yeni = hatalı; > max_stale (0) down, ilk 5 ad; iş süzgeci; parola iletiye sızmaz) | Duplicati Monitoring (dupReport), Healthchecks | yok (duplicati 0; 463 karar) | P0 |
| 621 | Speedtest Tracker izleyici türü (Bearer API belirteci; GET /api/v1/results/latest indirme/yükleme Mbps + ping ms, min_download_mbps/min_upload_mbps/max_ping_ms altı/üstü down, son ölçüm yaşı > max_age_h bayat down; sürüm iletide) | Speedtest Tracker bildirimleri, Home Assistant | yok (speedtest 0; 453 karar) | P0 |
| 622 | Traccar izleyici türü (Basic ya da Bearer; GET /api/server sürüm, GET /api/devices status online olmayan (disabled hariç) > max_offline (0) down, ilk 5 ad; cihaz/grup süzgeci) | Traccar olay bildirimleri | yok (traccar 0; 443 karar) | P0 |
| 623 | qBittorrent/Transmission (karar: ev kullanımı, hata durumundaki torrent sayısı) | - | yok (0) | P1 |
| 624 | Node-RED (karar: /admin uç kimliği, akış hatası API'de yok) | - | yok (0) | P1 |
| 625 | ntopng (karar: Pro API anahtarı, uyarı sayısı) | - | yok (0) | P1 |
| 626 | openHAB (karar: Home Assistant ile örtüşme, şey durumu OFFLINE) | - | yok (0) | P1 |
| 627 | Pterodactyl (karar: düğüm sağlığı Wings'te, panel API vermiyor) | - | yok (0) | P1 |
| 628 | Watchtower (karar: HTTP API yalnız metrik, prom yeterli mi) | - | yok (0) | P1 |
| 629 | Apache Guacamole (karar: 613 ile birleşik, etkin bağlantı) | - | yok (0) | P1 |

## 63. tur (2026-12-22, ÜRÜN-1)
62. turun yapılabilir maddeleri bitti (620-622); 623-629 P1 (karar). Bu turda 623 (qBittorrent/Transmission) ve 628 (Watchtower) kararları açıldı: üçü de ev/KOBİ sunucularında yaygın, belgelenmiş HTTP API'si olan ve "sessizce bozulma" sorunu yaşayan araçlar (hatalı torrent, başarısız konteyner güncellemesi). Node-RED (akış hatası API'de yok), ntopng (Pro), openHAB (Home Assistant ile örtüşme), Pterodactyl (sağlık Wings'te), Guacamole, Vaultwarden, NetBox yine karar ister.
Kanıt (internal/check altında grep -rli, test hariç .go dosya sayısı): qbittorrent 0, transmission 0, watchtower 0, nodered 0, node-red 0, guacamole 0, vaultwarden 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 630 | qBittorrent izleyici türü (WebUI API v2: kullanıcı/parola verilirse POST /api/v2/auth/login SID çerezi, GET /api/v2/app/version, GET /api/v2/torrents/info durum error/missingFiles > max_errored (0) down, ilk 5 ad; stalledDL > max_stalled (0 kapalı) down; kategori süzgeci) | Uptime Kuma (yalnız HTTP), Homepage widget | yok (qbittorrent 0; 623 karar) | P0 |
| 631 | Transmission izleyici türü (RPC /transmission/rpc, 409 X-Transmission-Session-Id el sıkışması, Basic; session-get version, torrent-get error != 0 > max_errored (0) down, ilk 5 ad) | Homepage widget | yok (transmission 0; 623 karar) | P0 |
| 632 | Watchtower izleyici türü (GET /v1/metrics Bearer; watchtower_scans_failed artışı > max_failed down, tarama sayacı max_age_h boyunca artmazsa bayat down) | Watchtower bildirimleri | yok (watchtower 0; 628 karar) | P0 |
| 633 | Node-RED (karar: akış hatası API'de yok, yalnız /settings erişimi) | - | yok (0) | P1 |
| 634 | ntopng (karar: Pro API, uyarı sayısı) | - | yok (0) | P1 |
| 635 | openHAB (karar: Home Assistant ile örtüşme, şey durumu OFFLINE) | - | yok (0) | P1 |
| 636 | Pterodactyl Wings (karar: düğüm belirteci, /api/system) | - | yok (0) | P1 |
| 637 | Apache Guacamole (karar: etkin bağlantı, 613/629 ile birleşik) | - | yok (0) | P1 |
| 638 | Vaultwarden (karar: /alive yeterli mi, yönetici belirteci) | - | yok (0) | P1 |
| 639 | NetBox (karar: envanter kaynağı mı izleyici mi) | - | yok (0) | P1 |

## 64. tur (2026-12-22, ÜRÜN-1)
63. turun yapılabilir maddeleri bitti (630-632); 633-639 P1 (karar). Bu turda qBittorrent/Transmission ile başlayan indirme yığınının ("*arr" ailesi zaten var: sonarr, radarr, prowlarr, lidarr, sabnzbd) eksik kalan parçaları öne alındı: NZBGet (SABnzbd'nin karşılığı, belgelenmiş JSON-RPC), Bazarr (altyazı, *arr ile aynı sağlık API kalıbı) ve Matrix Synapse (kendi barındırılan sohbet; /health ve yönetici API'sinde federasyon hedefleri).
Kanıt (internal/check altında grep -rliE, test hariç .go dosya sayısı): nzbget 0, bazarr 0, synapse 0, matrix 0, homebridge 0, esphome 0, observium 0, snipeit 0, glpi 0, rocketchat 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 640 | NZBGet izleyici türü (JSON-RPC POST /jsonrpc, Basic Control ya da Restricted kullanıcı; version, status DownloadPaused/FreeDiskSpaceMB/RemainingSizeMB, history son window_h (24) saatte FAILURE/* > max_failed (0) down, ilk 5 ad; min_free_mb (0 kapalı), paused_down) | Homepage widget, Uptime Kuma (yalnız HTTP) | yok (nzbget 0) | P0 |
| 641 | Bazarr izleyici türü (X-API-KEY; GET /api/system/status sürüm, GET /api/system/health sorun sayısı > max_issues (0) down, ilk 5 ileti) | Homepage widget | yok (bazarr 0) | P0 |
| 642 | Matrix Synapse izleyici türü (kimliksiz /health OK + /_matrix/federation/v1/version sürüm; isteğe bağlı yönetici belirteciyle /_synapse/admin/v1/federation/destinations failure_ts dolu hedef sayısı > max_failing (0 kapalı) down) | Synapse Prometheus metrikleri | yok (synapse 0, matrix 0) | P0 |
| 643 | Homebridge (karar: UI API JWT, eklenti güncellemesi ve çocuk köprü durumu) | - | yok (0) | P1 |
| 644 | ESPHome (karar: cihaz başına yerel API, panel tarafında native API istemcisi gerekir) | - | yok (0) | P1 |
| 645 | Observium (karar: 513/523 LibreNMS köprüsü ile birlikte) | - | yok (0) | P1 |
| 646 | Snipe-IT/GLPI (karar: envanter, izleme değil) | - | yok (0) | P1 |
| 647 | Rocket.Chat (karar: /api/info yeterli, http ile örtüşme) | - | yok (0) | P1 |
| 648 | Node-RED (karar: 633 ile aynı) | - | yok (0) | P1 |
| 649 | Vaultwarden (karar: 638 ile aynı, /alive http yeterli) | - | yok (0) | P1 |

## 65. tur (2026-12-22, ÜRÜN-1)
64. turun yapılabilir maddeleri bitti (640-642); 643-649 P1 (karar). İndirme yığınında qBittorrent, Transmission, SABnzbd, NZBGet ve *arr ailesi var; eksik kalan yaygın parçalar öne alındı: Deluge (üçüncü büyük torrent istemcisi, Web JSON-RPC), aria2 (sunucularda yaygın indirme motoru, JSON-RPC) ve FlareSolverr (*arr dizinleyicilerinin bağımlı olduğu vekil; düşünce Prowlarr/Jackett sessizce boş döner).
Kanıt (internal/check altında grep -rliE, test hariç .go dosya sayısı): deluge 0, aria2 0, flaresolverr 0, jackett 0, autobrr 0, unpackerr 0, jdownloader 0, pyload 0, slskd 0, tdarr 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 650 | Deluge izleyici türü (Web JSON-RPC POST /json: auth.login parola, web.connected daemon bağlantısı, core.get_torrents_status state Error sayısı > max_errors (0) down ilk 5 ad, core.get_free_space min_free_mb (0 kapalı)) | Homepage widget, Uptime Kuma (yalnız HTTP) | yok (deluge 0) | P0 |
| 651 | aria2 izleyici türü (JSON-RPC /jsonrpc, token:<secret>; aria2.getVersion, getGlobalStat, tellStopped errorCode != 0 > max_errors down) | Homepage (AriaNg yok) | yok (aria2 0) | P0 |
| 652 | FlareSolverr izleyici türü (GET / msg + version, POST /v1 sessions.list oturum sayısı > max_sessions down) | Uptime Kuma (yalnız HTTP) | yok (flaresolverr 0) | P0 |
| 653 | Jackett (karar: dizinleyici sağlığı yalnız oturum çerezli yönetim API'sinde) | Homepage | yok (0) | P1 |
| 654 | autobrr (karar: /api/healthz/liveness http yeterli mi, IRC ağ durumu API anahtarıyla) | Homepage | yok (0) | P1 |
| 655 | Unpackerr (karar: yalnız Prometheus metrikleri, prom izleyicisi yeterli mi) | - | yok (0) | P1 |
| 656 | JDownloader (karar: My.JDownloader bulut API, yerel API kapalı) | Homepage | yok (0) | P1 |
| 657 | pyLoad (karar: sürüm 0.4/0.5 API farkı) | Homepage | yok (0) | P1 |
| 658 | slskd (karar: /api/v0/application, Soulseek bağlantısı) | Homepage | yok (0) | P1 |
| 659 | Tdarr (karar: düğüm/işçi durumu, belgelenmemiş API) | Homepage | yok (0) | P1 |

## 66. tur (2026-12-22, ÜRÜN-1)
65. turun yapılabilir maddeleri bitti (650-652); 653-659 P1 (karar). Medya/indirme yığını büyük ölçüde kapandı; bu tur hosting ve altyapı tarafındaki boşluklara döndü: WordPress (barındırılan sitelerin büyük kısmı; Site Health REST uçları loopback, HTTPS, arka plan güncellemesi gibi sorunları ayrı ayrı verir), BIND 9 (en yaygın yetkili DNS sunucusu; istatistik kanalı JSON) ve Mosquitto (en yaygın MQTT broker'ı; $SYS konuları istemci sayısı ve sürüm verir, genel mqtt türü eşik karşılaştıramaz).
Kanıt (internal/check altında grep -rliE, test hariç .go dosya sayısı): wordpress 0, bind9 0, mosquitto 0, matomo 0, mailu 0, maddy 0, haraka 0, wildfly 0, jboss 0, digest (HTTP Digest kimliği) 0, overseerr 0, tautulli 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 660 | WordPress izleyici türü (REST /wp-json/ site adı; uygulama parolası (Basic) ile /wp-json/wp-site-health/v1/tests/{background-updates,loopback-requests,https-status,dotorg-communication,authorization-header,page-cache}; status critical > down, recommended iletide; 401/403 ayrı ileti) | ManageWP, MainWP, Jetpack | yok (wordpress 0) | P0 |
| 661 | BIND 9 izleyici türü (statistics-channels GET /json/v1/server: sürüm, boot-time, config-time; açılıştan beri SERVFAIL / toplam sorgu oranı > max_servfail_pct (0 kapalı) down; yeniden başlama iletide) | Netdata, Zabbix şablonu | yok (bind9 0; dns türü yalnız yanıtı sınar) | P0 |
| 662 | Mosquitto izleyici türü ($SYS/broker/version, clients/connected, load/messages/received/1min; min_clients / max_clients (0 kapalı) dışında down; paho istemcisi, netguard) | Netdata, Zabbix şablonu | yok (mosquitto 0; mqtt türü yalnız konu/anahtar kelime) | P0 |
| 663 | Matomo (karar: arşivleme durumu için resmi API yok, API.getMatomoVersion http yeterli mi) | - | yok (0) | P1 |
| 664 | Mailu (karar: /health yalnız ön yüz, http yeterli mi) | - | yok (0) | P1 |
| 665 | Maddy / Haraka (karar: kuyruk için API yok, Prometheus metrikleri prom izleyicisiyle) | - | yok (0) | P1 |
| 666 | WildFly / JBoss EAP (karar: yönetim API'si HTTP Digest ister, Digest istemcisi yok) | Zabbix (JMX) | yok (wildfly 0, digest 0) | P1 |
| 667 | Overseerr / Jellyseerr (karar: 467 ile aynı, /api/v1/status restartRequired) | - | yok (0) | P1 |
| 668 | Tautulli (karar: 618 ile aynı) | - | yok (0) | P1 |
| 669 | WordPress eklenti güncellemeleri (karar: REST /wp/v2/plugins güncelleme bilgisini vermiyor; 660 sonrası) | ManageWP, MainWP | yok (0) | P1 |

## 67. tur (2026-12-22, ÜRÜN-1)
66. turun yapılabilir maddeleri bitti (660, 662; 661 ÜRÜN-194 `bind` ile mükerrer çıktı: bu turdan itibaren kanıta dosya adı listesi de bakıldı). Bu tur barındırma (hosting) panellerine döndü: müşteri sunucularının çoğu bir panel arkasında ve panelin kendi servis tablosu (web, posta, DNS, FTP, veritabanı) tek istekle "hangi servis durdu" sorusunu yanıtlıyor. Bekci'de yalnız ajan tarafı Pro hosting denetimleri (744-749) var; uzaktan panel API'si yok. Pro hosting denetimleriyle çakışmaz: onlar sunucuda ajan ister, bunlar yalnız panel API anahtarı ister.
Kanıt (internal/check altında grep -rliE, test hariç .go dosya sayısı / web lib/monitorTypes.ts eşleşmesi; internal/check dosya adları da tarandı): cpanel 0/0, whm 0/0, plesk 0/0, hestia 0/0, directadmin 0/0, cyberpanel 0/0, virtualmin 0/0, ispconfig 0/0, enhance 0/0, vaultwarden 0/0, authelia 0/0, mastodon 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 670 | cPanel/WHM izleyici türü (WHM API 1 GET /json-api/servicestatus?api.version=1, başlık `Authorization: whm <kullanıcı>:<API belirteci>`; installed+enabled+monitored olup running=0 olan servis down (ilk 5 ad iletide), services süzgeci (boş = izlenen tümü); metadata.result 0 ise reason iletide; 2087 öz imzalı sertifika için ignore_tls) | HetrixTools (cPanel servis izleme), WHM'nin kendi chkservd e-postası | yok (cpanel 0, whm 0) | P0 |
| 671 | Plesk izleyici türü (XML API POST /enterprise/control/agent.php `<server><get><services_state/><gen_info/></get></server>`, başlık KEY (gizli anahtar) ya da HTTP_AUTH_LOGIN/PASSWD; state stopped olan servis down, unknown iletide; services süzgeci; sürüm gen_info'dan) | Plesk Monitoring eklentisi, Zabbix topluluk şablonu | yok (plesk 0) | P0 |
| 672 | HestiaCP izleyici türü (POST /api/ cmd=v-list-sys-services arg1=json, access_key:secret_key ya da kullanıcı/parola; STATE running dışı servis down; services süzgeci) | - | yok (hestia 0) | P0 |
| 673 | DirectAdmin (karar: CMD_API_SHOW_SERVICES yanıt biçimi sürüme göre değişiyor, yeni JSON API /api/... belgesi yetersiz) | - | yok (0) | P1 |
| 674 | CyberPanel / Virtualmin (Webmin) (karar: CyberPanel API'si servis durumu vermiyor; Webmin RPC Perl, JSON yok) | - | yok (0) | P1 |
| 675 | ISPConfig (karar: remote API SOAP/JSON monitor_* yalnız yerel veritabanından, oturum gerekir) | - | yok (0) | P1 |
| 676 | Enhance (karar: orchestration API servis sağlığı uçları belgelenmemiş, http yeterli mi) | - | yok (0) | P1 |
| 677 | Vaultwarden / Authelia (karar: /alive ve /api/health yalnız ayakta mı; http + anahtar kelime yeterli) | - | yok (0) | P1 |
| 678 | Mastodon (karar: /health ayakta, Sidekiq kuyruğu için genel API yok; Prometheus dışa aktarıcısı prom ile) | - | yok (0) | P1 |
| 679 | Panel lisans bitişi (cPanel/Plesk lisans süresi; karar: 670/671 sonrası, ayrı eşik mi yoksa iletide mi) | HetrixTools | yok (0) | P1 |

## 68. tur (2026-12-22, ÜRÜN-1)
67. turun yapılabilir maddeleri bitti (670-672). Bu tur CI/CD çalıştırıcılarına döndü: kendi barındırılan çalıştırıcı (self-hosted runner) düşünce işler sessizce kuyrukta bekler, sağlık ucu yoktur; durumunu yalnız barındırıcının API'si bilir. Bekci'de Jenkins düğümleri (jenkins computer), Woodpecker, TeamCity var; GitHub/GitLab çalıştırıcısı ve iş akışı sonucu yok.
Kanıt (internal/check altında grep -rliE, test hariç .go dosya sayısı / web lib/monitorTypes.ts eşleşmesi; dosya adları da tarandı): "actions/runners" 0/0, "github.*runner" 0/0, runner (gitlab.go, gitea.go, woodpecker.go) 0, "azure devops|distributedtask" 0/0, bitbucket 0/0, circleci 0/0, buildkite 0/0, "workflow.*runs" 0/0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 680 | GitHub Actions çalıştırıcıları izleyici türü github_runners (GET /orgs/{o}/actions/runners ya da /repos/{o}/{r}/actions/runners, Bearer belirteç, sayfalama 100x10; çevrimdışı down, ad süzgeci, min_online otomatik ölçeklenen havuz için; GHES api_url) | Datadog CI Visibility, Better Stack (yok, webhook ile) | yok (0) | P0 |
| 681 | GitLab çalıştırıcıları izleyici türü (GET /api/v4/groups/:id/runners ya da /projects/:id/runners ya da /runners/all (yönetici), PRIVATE-TOKEN; status online dışı (offline/stale/never_contacted) down, paused hariç; ad/etiket süzgeci, min_online) | GitLab'ın kendi uyarısı yok, Prometheus gitlab_runner_* yalnız çalıştırıcı tarafında | yok (gitlab.go runner 0) | P0 |
| 682 | GitHub Actions iş akışı sonucu izleyici türü (GET /repos/{o}/{r}/actions/workflows/{dosya}/runs?branch=&status=completed&per_page=1; conclusion failure/timed_out/startup_failure down; en_eski_saat: son başarılı çalıştırma N saatten eskiyse down (gece işleri)) | Healthchecks (yalnız push ile), Cronitor | yok (0) | P0 |
| 683 | Azure DevOps ajan havuzu (GET _apis/distributedtask/pools/{id}/agents, PAT; status offline down) (karar: PAT kapsamı, bulut/sunucu sürüm farkı) | Azure Monitor | yok (0) | P1 |
| 684 | Gitea/Forgejo Actions çalıştırıcıları (karar: yönetici API /api/v1/admin/actions/runners yalnız 1.23+, Forgejo'da yok) | - | yok (gitea.go runner 0) | P1 |
| 685 | Bitbucket Pipelines çalıştırıcıları (karar: runners API resmi olarak belgelenmemiş) | - | yok (0) | P1 |
| 686 | CircleCI kendi barındırılan çalıştırıcı (karar: runner API yalnız kaynak sınıfı, son görülme var mı) | - | yok (0) | P1 |
| 687 | GitHub Actions kuyrukta bekleyen iş sayısı (karar: queued runs depo başına, kuruluş geneli için çok istek; 680 iletisine eklenebilir mi) | - | yok (0) | P1 |
| 688 | GitLab boru hattı sonucu (karar: 682 ile ortak tasarım; dal başına son pipeline status) | - | yok (0) | P1 |
| 689 | Drone/Harness CI (karar: Drone 2.x bakımda, Harness SaaS) | - | yok (0) | P1 |

## 69. tur (2026-12-22, ÜRÜN-1)
68. turun yapılabilir maddeleri bitti (680-682). Bu tur CI/CD'nin geri kalanı: boru hattı sonucu ve GitHub dışındaki çalıştırıcı havuzları. 68. turdan 688 (GitLab boru hattı, 682 ile aynı tasarım) ve 683 (Azure DevOps ajan havuzu; karar: PAT yalnız Agent Pools (read), Azure DevOps Services ve Server aynı _apis yolu, api-version 7.1/6.0) yükseltildi.
Kanıt (internal/check altında grep -rliE, test hariç .go / web lib/monitorTypes.ts): "pipelines" yalnız logstash.go (GitLab değil), gitlab_pipeline 0/0, azure 0/0, "distributedtask" 0/0, buildkite 0/0, bitbucket 0/0, circleci 0/0, "argo.?workflows" 0/0; jenkins.go yalnız düğüm + kuyruk (iş sonucu yok, "lastBuild|lastCompletedBuild" 0).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 690 | GitLab boru hattı sonucu izleyici türü gitlab_pipeline (GET /api/v4/projects/:id/pipelines?scope=finished&ref=, PRIVATE-TOKEN isteğe bağlı; failed down, canceled kapalıyken geçilir, max_age_h bayat) | Healthchecks/Cronitor (yalnız push) | yok (0) | P0 |
| 691 | Azure DevOps ajan havuzu azure_agents (GET {org}/_apis/distributedtask/pools/{id}/agents?api-version=7.1, Basic :PAT; status offline down, enabled false sayılmaz, ad süzgeci, min_online) | Azure Monitor | yok (0) | P0 |
| 692 | Buildkite ajanları buildkite_agents (GET api.buildkite.com/v2/organizations/{org}/agents, Bearer read_agents; connection_state connected dışı down, ad/meta süzgeci, min_online) | Buildkite'ın kendi panosu | yok (0) | P0 |
| 693 | Azure Pipelines derleme sonucu (karar: _apis/build/builds?definitions=&statusFilter=completed; 691 sonrası) | - | yok (0) | P1 |
| 694 | Bitbucket Pipelines sonucu (karar: uygulama parolası kalkıyor, API belirteci geçişi) | - | yok (0) | P1 |
| 695 | CircleCI boru hattı sonucu (karar: v2 insights API mi pipeline API mi) | - | yok (0) | P1 |
| 696 | Gitea/Forgejo Actions çalışma sonucu (karar: /repos/{o}/{r}/actions/runs yalnız Gitea 1.23+, Forgejo farkı) | - | yok (0) | P1 |
| 697 | Jenkins iş sonucu (karar: jenkins türüne iş süzgeci mi, ayrı tür mü; lastCompletedBuild result + timestamp) | - | yok (jenkins.go iş 0) | P1 |
| 698 | Argo Workflows başarısız iş akışı (karar: Argo CD ile ayrım, sunucu belirteci) | - | yok (0) | P1 |
| 699 | GitHub Actions kuyruk bekleme (karar: 687 ile aynı, depo başına queued runs yaşı) | - | yok (0) | P1 |

## 70. tur (2026-12-22, ÜRÜN-1)
69. turun yapılabilir maddeleri bitti (690-692). Bu tur boru hattı sonuçlarının kalanı: 69. turdan 697 (Jenkins iş sonucu; karar: ayrı tür jenkins_job, jenkins türü düğüm/kuyrukta kalır), 693 (Azure Pipelines; karar: 691 ile aynı PAT Basic, Build (Read)) ve 696 (Gitea/Forgejo Actions; karar: /repos/{o}/{r}/actions/runs, ucu olmayan sürümde 404 iletide) yükseldi.
Kanıt (internal/check altında grep -rlE, test hariç .go): "lastCompletedBuild|lastBuild" 0, "_apis/build" 0, "actions/runs" 0, circleci 0, "argo.?workflows" 0; jenkins.go yalnız /computer ve /queue.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 700 | Jenkins iş sonucu jenkins_job (GET /job/a/job/b/api/json?tree=builds[number,result,building,timestamp,duration]{0,20}, Basic kullanıcı:API belirteci; FAILURE down, UNSTABLE/ABORTED seçimli, süren ve NOT_BUILT geçilir, max_age_h bayat) | Zabbix Jenkins şablonu | yok (0) | P0 |
| 701 | Azure Pipelines derleme sonucu azure_pipeline (GET {org}/{proje}/_apis/build/builds?definitions=&statusFilter=completed&$top=20&api-version=7.1, Basic :PAT; failed down, partiallySucceeded seçimli, canceled geçilir, dal süzgeci, max_age_h) | Azure Monitor | yok (0) | P0 |
| 702 | Gitea/Forgejo Actions çalışma sonucu gitea_actions (GET /api/v1/repos/{o}/{r}/actions/runs?status=completed, token; failure down, iş akışı + dal süzgeci, max_age_h; 404 = sürüm desteklemiyor iletide) | - | yok (0) | P0 |
| 703 | Bitbucket Pipelines sonucu (karar: uygulama parolası kalkıyor, API belirteci geçişi) | - | yok (0) | P1 |
| 704 | CircleCI boru hattı sonucu (karar: v2 insights mi pipeline API mi) | - | yok (0) | P1 |
| 705 | Argo Workflows başarısız iş akışı (karar: Argo CD ile ayrım, sunucu belirteci) | - | yok (0) | P1 |
| 706 | GitHub Actions kuyruk bekleme (karar: depo başına queued runs yaşı, 687/699 ile aynı) | - | yok (0) | P1 |
| 707 | TeamCity derleme sonucu (karar: teamcity türüne iş süzgeci mi, ayrı tür mü) | - | teamcity.go yalnız ajan/kuyruk | P1 |
| 708 | Woodpecker boru hattı sonucu (karar: woodpecker türüne depo süzgeci mi) | - | woodpecker.go yalnız kuyruk | P1 |
| 709 | Drone CI derleme sonucu (karar: Drone bakımda mı, Woodpecker ile birleşik mi) | - | yok (0) | P1 |

## 71. tur (2026-12-22, ÜRÜN-1)
70. turun yapılabilir maddeleri bitti (700-702). Bu tur derleme sunucusu sonuçlarının kalanı: 70. turdan 707 (TeamCity derleme sonucu; karar: jenkins_job gibi ayrı tür teamcity_build, teamcity türü sunucu/ajan/kuyrukta kalır; belirteç boşsa /guestAuth), 708 (Woodpecker boru hattı sonucu; karar: ayrı tür, woodpecker türü kuyrukta kalır) ve 704 (CircleCI; karar: v2 pipeline API + workflow, Circle-Token) yükseldi.
Kanıt (internal/check altında grep -rlE, test hariç .go): "app/rest/builds" 0, "buildType:" 0, circleci 0, bitbucket 0; teamcity.go yalnız /app/rest/server, agents, buildQueue; woodpecker.go yalnız /api/queue/info.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 710 | TeamCity derleme sonucu teamcity_build (GET /app/rest/builds?locator=buildType:(id:X),state:finished,count:20[,branch:(name:B)][,canceled:any], Bearer ya da /guestAuth; FAILURE/ERROR down, statusText iletide, iptal seçimli, max_age_h) | Zabbix TeamCity şablonu | yok (0) | P0 |
| 711 | Woodpecker boru hattı sonucu woodpecker_pipeline (GET /api/repos/{id}/pipelines, depo adı -> /api/repos/lookup/{o}/{r}; failure/error down, killed seçimli, dal süzgeci, max_age_h) | - | woodpecker.go yalnız kuyruk | P0 |
| 712 | CircleCI boru hattı sonucu circleci_pipeline (GET /api/v2/project/{slug}/pipeline?branch=, son biten boru hattının /workflow listesi; failed/error/failing down, canceled seçimli, max_age_h) | - | yok (0) | P0 |
| 713 | Bitbucket Pipelines sonucu (karar: uygulama parolası kalkıyor, API belirteci geçişi; 703) | - | yok (0) | P1 |
| 714 | Argo Workflows başarısız iş akışı (karar: Argo CD ile ayrım; 705) | - | yok (0) | P1 |
| 715 | GitHub Actions kuyruk bekleme (karar: queued runs yaşı; 706) | - | yok (0) | P1 |
| 716 | Drone CI derleme sonucu (karar: Woodpecker ile ortak kod mu; 709) | - | yok (0) | P1 |
| 717 | GoCD boru hattı sonucu (karar: 334 GoCD türüyle birlikte) | - | yok (0) | P1 |
| 718 | Concourse iş sonucu (karar: 284 ile birlikte, fly belirteci) | - | yok (0) | P1 |
| 719 | Tekton PipelineRun sonucu (karar: Kubernetes API kapsamı, 161 ile) | - | yok (0) | P1 |

## 72. tur (2026-12-22, ÜRÜN-1)
71. turun yapılabilir maddeleri bitti (710-712). Bu tur derleme sonuçlarının kalanından kararı verilebilenler yükseldi: 716 (Drone; karar: Woodpecker ile ortak kod yok, API ayrıştı (depo kimliği, pipelines); ayrı tür drone_build, /api/repos/{o}/{r}/builds, Bearer), 715 (GitHub kuyruk bekleme; karar: ayrı tür github_queue, runs?status=queued en eski created_at > max_wait_min down; github_workflow sonucu ile karışmaz), 713 (Bitbucket; karar: uygulama parolası kalkıyor, Atlassian API belirteci e-posta:belirteç Basic ya da depo/çalışma alanı erişim belirteci Bearer, ikisi de desteklenir).
Kanıt (internal/check altında grep -rliE, test hariç .go): drone yalnız rbl.go (alakasız ad), "status=queued" 0, bitbucket yalnız circleci_pipeline.go (proje kısa adı), argoproj 0, concourse 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 720 | Drone derleme sonucu drone_build (GET /api/repos/{o}/{r}/builds?page=1&per_page=50, Bearer isteğe bağlı; çekme isteği sayılmaz, dal = target; failure/error down + commit iletisi, killed seçimli, max_age_h) | - | yok (0) | P0 |
| 721 | GitHub Actions kuyruk bekleme github_queue (GET /repos/{o}/{r}/actions/runs?status=queued, en eski bekleyen > max_wait_min down; GHES) | - | yok (0) | P0 |
| 722 | Bitbucket Pipelines sonucu bitbucket_pipeline (GET /2.0/repositories/{ws}/{repo}/pipelines?sort=-created_on, state.result FAILED/ERROR down, STOPPED seçimli, dal süzgeci, max_age_h; Basic e-posta:API belirteci ya da Bearer erişim belirteci) | - | yok (0) | P0 |
| 723 | Argo Workflows başarısız iş akışı (karar: Argo CD ile ayrım; 714) | - | yok (0) | P1 |
| 724 | GoCD boru hattı sonucu (karar: 334 GoCD türüyle birlikte; 717) | - | yok (0) | P1 |
| 725 | Concourse iş sonucu (karar: fly belirteci; 718) | - | yok (0) | P1 |
| 726 | Tekton PipelineRun sonucu (karar: Kubernetes API kapsamı, 161 ile; 719) | - | yok (0) | P1 |
| 727 | Harness CI yürütme sonucu (karar: ücretli SaaS, API anahtarı kapsamı) | - | yok (0) | P1 |
| 728 | AWS CodePipeline sonucu (karar: SigV4 imzası, bulut kimliği) | - | yok (0) | P1 |
| 729 | Google Cloud Build sonucu (karar: hizmet hesabı JWT, bulut kimliği) | - | yok (0) | P1 |

## 73. tur (2026-12-22, ÜRÜN-1)
72. turun yapılabilir maddeleri bitti (720-722). Bu tur derleme sonuçlarının kalanından kararı verilebilenler yükseldi: 724 (GoCD; karar: 334 GoCD kararı da bununla kapanır, ayrı tür gocd_pipeline, /go/api/pipelines/{ad}/history v1, aşama sonucu Failed down, Building geçilir, onay bekleyen aşama sayılmaz; Basic parola ya da Bearer erişim belirteci), 725 (Concourse; karar: fly belirteci yerine herkese açık boru hattında kimliksiz, özelde yerel kullanıcı parola akışı /sky/issuer/token; tür concourse_job), 723 (Argo Workflows; karar: Argo CD (argocd türü) uygulama eşitliğidir, Workflows ayrı tür argo_workflows, /api/v1/workflows/{ns} Failed/Error son çalışma, Bearer).
Kanıt (internal/check altında grep -rliw, test hariç .go): gocd 0, concourse 0, argoproj 0, tekton 0, harness 0, codepipeline 0, cloudbuild 0, semaphoreci 0, travis 0, appveyor 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 730 | GoCD boru hattı sonucu gocd_pipeline (GET /go/api/pipelines/{ad}/history, Accept v1; çalışan aşama Failed down, süren geçilir, Cancelled seçimli, max_age_h; Basic ya da Bearer, misafirde boş) | - | yok (0) | P0 |
| 731 | Concourse iş sonucu concourse_job (GET /api/v1/teams/{t}/pipelines/{p}/jobs/{j} finished_build.status failed/errored down, aborted seçimli; yerel kullanıcı belirteci) | - | yok (0) | P0 |
| 732 | Argo Workflows son çalışma argo_workflows (GET /api/v1/workflows/{ns}?listOptions.labelSelector=, status.phase Failed/Error down, şablon/etiket süzgeci, max_age_h; Bearer) | - | yok (0) | P0 |
| 733 | Tekton PipelineRun sonucu (karar: Kubernetes API kapsamı, 161 ile; 726) | - | yok (0) | P1 |
| 734 | Harness CI yürütme sonucu (karar: ücretli SaaS, API anahtarı kapsamı; 727) | - | yok (0) | P1 |
| 735 | AWS CodePipeline sonucu (karar: SigV4 imzası; 728) | - | yok (0) | P1 |
| 736 | Google Cloud Build sonucu (karar: hizmet hesabı JWT; 729) | - | yok (0) | P1 |
| 737 | Semaphore CI iş akışı sonucu (karar: API v1alpha belirteci, kuruluş alt alanı) | - | yok (0) | P1 |
| 738 | Travis CI derleme sonucu (karar: travis-ci.com API v3, ürün geleceği) | - | yok (0) | P1 |
| 739 | AppVeyor derleme sonucu (karar: Windows odaklı, hesap adı + belirteç) | - | yok (0) | P1 |

## 74. tur (2026-12-22, ÜRÜN-1)
73. turun yapılabilir maddeleri bitti (730-732). Bu tur derleme sonuçlarının kalanından kararı verilebilenler yükseldi: 738 (Travis CI; karar: ürün sürüyor (travis-ci.com), API v3 belgeli, belirteç `Authorization: token`, herkese açık depoda kimliksiz; tür travis_build), 739 (AppVeyor; karar: Windows .NET ekiplerinde yaygın, hesap adı + depo slug ve Bearer API anahtarı; tür appveyor_build), 737 (Semaphore CI; karar: kuruluş alt alanı + API belirteci, v1alpha pipelines; tür semaphore_pipeline). Tekton, Harness, CodePipeline, Cloud Build kararları sürüyor; Bitrise, Codemagic, Spinnaker eklendi.
Kanıt (internal/check altında grep -rliw, test hariç .go): travis 0, appveyor 0, semaphoreci 0, tekton 0, harness 0, codepipeline 0, cloudbuild 0, bitrise 0, codemagic 0, spinnaker 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 740 | Travis CI derleme sonucu travis_build (GET /repo/{sahip%2Fad}/builds, Travis-API-Version 3; failed/errored down, canceled seçimli, dal süzgeci, çekme isteği sayılmaz, max_age_h; token isteğe bağlı) | - | yok (0) | P0 |
| 741 | AppVeyor derleme sonucu appveyor_build (GET /api/projects/{hesap}/{slug}/history, Bearer; failed down, cancelled seçimli, dal süzgeci, max_age_h) | - | yok (0) | P0 |
| 742 | Semaphore CI iş akışı sonucu semaphore_pipeline (https://{kuruluş}.semaphoreci.com/api/v1alpha/pipelines?project_id=, Token; result failed/stopped, dal süzgeci, max_age_h) | - | yok (0) | P0 |
| 743 | Tekton PipelineRun sonucu (karar: Kubernetes API kapsamı, 161 ile; 733) | - | yok (0) | P1 |
| 744 | Harness CI yürütme sonucu (karar: ücretli SaaS, API anahtarı kapsamı; 734) | - | yok (0) | P1 |
| 745 | AWS CodePipeline sonucu (karar: SigV4 imzası; 735) | - | yok (0) | P1 |
| 746 | Google Cloud Build sonucu (karar: hizmet hesabı JWT; 736) | - | yok (0) | P1 |
| 747 | Bitrise derleme sonucu (karar: mobil CI, kişisel erişim belirteci) | - | yok (0) | P1 |
| 748 | Codemagic derleme sonucu (karar: mobil CI, API belirteci) | - | yok (0) | P1 |
| 749 | Spinnaker boru hattı yürütmesi (karar: Gate API kimlik kipi) | - | yok (0) | P1 |

## 75. tur (2026-12-22, ÜRÜN-1)
74. turun yapılabilir maddeleri bitti (740-742). Bu tur derleme sonuçlarının kalanından kararı verilebilenler yükseldi: Buildkite derleme sonucu (karar: buildkite_agents zaten var, aynı REST v2 ve belirteç, read_builds kapsamı; tür buildkite_build), 747 Bitrise (karar: mobil CI, kişisel erişim belirteci `Authorization: <belirteç>`, apps/{slug}/builds; tür bitrise_build), 748 Codemagic (karar: x-auth-token başlığı, /builds?appId=; tür codemagic_build). Tekton, Harness, CodePipeline, Cloud Build, Spinnaker kararları sürüyor; Bamboo ve Buddy eklendi.
Kanıt (internal/check altında grep -rliw, test hariç .go): buildkite_build 0 (yalnız buildkite_agents.go ajanlar), bitrise 0, codemagic 0, tekton 0, spinnaker 0, bamboo 0, buddy 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 750 | Buildkite derleme sonucu buildkite_build (GET /v2/organizations/{org}/pipelines/{p}/builds, Bearer read_builds; failed down, canceled seçimli, dal süzgeci, çekme isteği sayılmaz, max_age_h) | - | yok (0) | P0 |
| 751 | Bitrise derleme sonucu bitrise_build (GET /v0.1/apps/{slug}/builds, kişisel erişim belirteci; status 2 failed down, 3 aborted seçimli, dal süzgeci, max_age_h) | - | yok (0) | P0 |
| 752 | Codemagic derleme sonucu codemagic_build (GET /builds?appId=, x-auth-token; failed down, canceled seçimli, dal/iş akışı süzgeci, max_age_h) | - | yok (0) | P0 |
| 753 | Tekton PipelineRun sonucu (karar: Kubernetes API kapsamı, 161 ile; 743) | - | yok (0) | P1 |
| 754 | Harness CI yürütme sonucu (karar: ücretli SaaS, API anahtarı kapsamı; 744) | - | yok (0) | P1 |
| 755 | AWS CodePipeline sonucu (karar: SigV4 imzası; 745) | - | yok (0) | P1 |
| 756 | Google Cloud Build sonucu (karar: hizmet hesabı JWT; 746) | - | yok (0) | P1 |
| 757 | Spinnaker boru hattı yürütmesi (karar: Gate API kimlik kipi; 749) | - | yok (0) | P1 |
| 758 | Atlassian Bamboo derleme sonucu (karar: Data Center kullanımı, PAT) | - | yok (0) | P1 |
| 759 | Buddy.Works boru hattı sonucu (karar: SaaS + kurulu sürüm, belirteç kapsamı) | - | yok (0) | P1 |

## 76. tur (2026-12-22, ÜRÜN-1)
75. turun yapılabilir maddeleri bitti (750-752). Bu tur kalan derleme sonuçlarından kararı verilebilen iki madde yükseldi: 758 Bamboo (karar: Data Center/Server REST, kişisel erişim belirteci Bearer ya da kullanıcı + parola Basic, Jenkins işiyle aynı kalıp; tür bamboo_build) ve 759 Buddy.Works (karar: SaaS + kurulu sürüm aynı REST, kişisel belirteç; tür buddy_pipeline). Tekton (Kubernetes kapsamı), Harness (ücretli SaaS), CodePipeline (SigV4), Cloud Build (hizmet hesabı JWT) ve Spinnaker (Gate kimlik kipi) kararları sürüyor.
Kanıt (internal/check altında grep -rliw, test hariç .go, bu tur öncesi): bamboo 0, buddy 0, harness 0, codepipeline 0, cloudbuild 0, spinnaker 0, tekton 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 760 | Bamboo derleme sonucu bamboo_build (GET /rest/api/latest/result/{PROJ-PLAN}[/branch/{dal}]?expand=results.result; Bearer PAT ya da Basic; Failed down + test özeti, süren/Unknown geçilir, max_age_h) | - | yok (0) | P0 |
| 761 | Buddy.Works boru hattı sonucu buddy_pipeline (workspaces/{ws}/projects/{p}/pipelines/{id}/executions, Bearer; FAILED/TERMINATED down, süren geçilir, max_age_h) | - | yok (0) | P0 |
| 762 | Tekton PipelineRun sonucu (karar: Kubernetes API kapsamı, 161 ile; 753) | - | yok (0) | P1 |
| 763 | Harness CI yürütme sonucu (karar: ücretli SaaS, API anahtarı kapsamı; 754) | - | yok (0) | P1 |
| 764 | AWS CodePipeline sonucu (karar: SigV4 imzası; 755) | - | yok (0) | P1 |
| 765 | Google Cloud Build sonucu (karar: hizmet hesabı JWT; 756) | - | yok (0) | P1 |
| 766 | Spinnaker boru hattı yürütmesi (karar: Gate API kimlik kipi; 757) | - | yok (0) | P1 |

## 77. tur (2026-12-22, ÜRÜN-1)
76. turun yapılabilir maddeleri bitti (760-761). Bu tur kalan büyük bulut boru hatlarından kararı verilebilenler yükseldi: 764 AWS CodePipeline (karar: SigV4 imzası depoda zaten var (check/s3.go, notify/kanal/sns.go); JSON 1.1 ListPipelineExecutions, IAM erişim anahtarı + isteğe bağlı oturum belirteci; tür aws_codepipeline), 765 Google Cloud Build (karar: hizmet hesabı JSON anahtarı, golang.org/x/oauth2 zaten bağımlılık; projects/{p}/locations/{l}/builds?filter=trigger_id) ve 766 Spinnaker (karar: Gate API, kimliksiz ya da Basic/Bearer; X.509 ve OAuth yönlendirmesi kapsam dışı). Tekton (Kubernetes kapsamı) ve Harness (ücretli SaaS) kararları sürüyor.
Kanıt (internal/check altında git grep -liw, test hariç .go, bu tur öncesi): codepipeline 0, cloudbuild 0, spinnaker 0, tekton 0, harness 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 770 | AWS CodePipeline sonucu aws_codepipeline (POST JSON 1.1 ListPipelineExecutions maxResults 20, SigV4; Failed down + commit özeti, Stopped seçimli, süren/Superseded/Cancelled geçilir, max_age_h; konsol adresinden ad + bölge; cn bölgeleri) | Datadog, Grafana CloudWatch | yok (0) | P0 |
| 771 | Google Cloud Build sonucu (hizmet hesabı JWT -> erişim belirteci, builds.list filter trigger_id, FAILURE/TIMEOUT/INTERNAL_ERROR down, CANCELLED seçimli, max_age_h; 765) | Datadog | yok (0) | P0 |
| 772 | Spinnaker boru hattı yürütmesi (Gate GET /applications/{app}/pipelines?limit=20, boru hattı adı süzgeci; TERMINAL down, CANCELED seçimli, max_age_h; kimliksiz ya da Basic/Bearer; 766) | - | yok (0) | P0 |
| 773 | Tekton PipelineRun sonucu (karar: Kubernetes API kapsamı, 161 ile; 762) | - | yok (0) | P1 |
| 774 | Harness CI yürütme sonucu (karar: ücretli SaaS, API anahtarı kapsamı; 763) | - | yok (0) | P1 |

## 78. tur (2026-12-22, ÜRÜN-1)
77. turun yapılabilir maddeleri bitti (770-772). Bu tur 774 Harness kararı verildi: NG REST API herkese açık ve belgeli (SaaS app.harness.io, kurulu sürümde /gateway), kişisel ya da hizmet hesabı belirteci `x-api-key`, proje görüntüleme izni yeter; ücretli olması izleyiciyi engellemez (ücretsiz katman da aynı API). Tekton ve Flux Kubernetes API kapsamı kararı (161) ile bekler.
Kanıt (internal/check altında git grep -liw, test hariç .go, bu tur öncesi): harness 0, tekton 0, flux 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 780 | Harness boru hattı yürütmesi harness_pipeline (POST /pipeline/api/pipelines/execution/summary size 20, x-api-key; Failed/Errored/Expired/ApprovalRejected down + hata iletisi, Aborted seçimli, süren geçilir, dal süzgeci moduleInfo.ci.branch, max_age_h; arayüz adresinden kimlikler, kurulu sürümde /gateway; 774) | Datadog | yok (0) | P0 |
| 781 | Tekton PipelineRun sonucu (karar: Kubernetes API kapsamı, 161 ile; 773) | - | yok (0) | P1 |
| 782 | Flux Kustomization/HelmRelease hazır durumu (karar: Kubernetes API kapsamı, 161 ile) | - | yok (0) | P1 |

## 79. tur (2026-12-22, ÜRÜN-1)
78. turun yapılabilir maddeleri bitti (780). CI/CD alanında kararı verilebilen kalmadı (781-782 Kubernetes kapsamı, 161 ile bekler); bu tur 67. turun barındırma paneli kararlarına döndü. 673 DirectAdmin kararı verildi: eski API `CMD_API_SHOW_SERVICES` her sürümde var; yanıt biçiminin sürüme göre değişmesi hem JSON (`json=yes`) hem URL kodlu `ad=DURUM` okunarak karşılanır, kimlik yönetici + yalnız bu komuta izinli Login Key. 677 Vaultwarden/Authelia ve 678 Mastodon kod gerektirmez: `/alive`, `/api/health`, `/health` uçları yalnız ayakta mı sorusunu yanıtlıyor, http + anahtar kelime (Vaultwarden için Prometheus dışa aktarıcısı prom) yeterli; KAPANDI. ISPConfig (oturumlu JSON remote API, monitor_* yalnız yerel veritabanı) ve Enhance (servis sağlığı uçları belgelenmemiş) P1 kalır.
Kanıt (internal/check altında git grep -liw, test hariç .go, bu tur öncesi): directadmin 0, ispconfig 0, enhance 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 790 | DirectAdmin servis durumu directadmin (GET /CMD_API_SHOW_SERVICES?json=yes, Basic yönetici + Login Key; JSON ya da URL kodlu yanıt; ON/running dışı down, ilk 5 ad, services süzgeci, error=1 text iletide; 673) | HetrixTools | yok (0) | P0 |
| 791 | ISPConfig (karar: JSON remote API login + monitor_jobqueue/server_get, oturum belirteci; 675) | - | yok (0) | P1 |
| 792 | Enhance (karar: orchestration API servis sağlığı belgelenmemiş; 676) | - | yok (0) | P1 |
| 793 | Panel lisans bitişi (cPanel/Plesk; karar: ayrı eşik mi iletide mi; 679) | HetrixTools | yok (0) | P1 |

## 80. tur (2026-12-22, ÜRÜN-1)
79. turun yapılabilir maddesi bitti (790); 791-793 karar bekler. CI tarafında derleme sonucu türleri tamam; eksik olan barındırma/dağıtım platformlarının "son yayın başarılı mı" sorusu (Vercel, Netlify, Cloudflare Pages). Üçünün de belgeli REST API'si ve okuma belirteci var; HTTP izleyicisi site ayakta görünürken başarısız dağıtımı yakalayamaz (eski sürüm yayında kalır).
Kanıt (internal/check altında git grep -liw, test hariç .go, bu tur öncesi): vercel 0, netlify 0, cloudflare_pages 0, render 0, railway 0, heroku 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 800 | Vercel dağıtım sonucu vercel_deployment (GET /v6/deployments projectId limit 20 target=production, Bearer; ERROR down + commit iletisi, CANCELED seçimli, kuyruk/derleme geçilir, önizleme seçimli, dal süzgeci meta.*CommitRef, max_age_h; teamId/slug; panel adresinden ekip + proje) | Datadog (Vercel entegrasyonu), Checkly | yok (0) | P0 |
| 801 | Netlify dağıtım sonucu (GET /api/v1/sites/{site}/deploys, context production; state error down + error_message, max_age_h) | Datadog | yok (0) | P0 |
| 802 | Cloudflare Pages dağıtım sonucu (GET accounts/{hesap}/pages/projects/{ad}/deployments, latest_stage failure down, env production/preview) | - | yok (0) | P0 |
| 803 | Render servis dağıtımı (karar: API anahtarı tüm hesaba yetkili) | - | yok (0) | P1 |
| 804 | Railway / Heroku dağıtım (karar: GraphQL / Heroku ücretsiz katman yok) | - | yok (0) | P1 |

## 81. tur (2026-12-22, ÜRÜN-1)
80. turun yapılabilir maddeleri bitti (800-802). Bu tur 803 Render kararı verildi: Render API anahtarının salt okunur türü yok, ama izleyici yalnız GET yapar ve anahtar diğer sırlar gibi gizli alanda saklanır (Proxmox, Vault belirteçleri de geniş yetkili olabiliyor); belge bunu açıkça yazar. Aynı soru (son yayın başarılı mı) diğer PaaS'larda da açık.
Kanıt (internal/check altında git grep -liw, test hariç .go, bu tur öncesi): render 0, digitalocean 0, heroku 0, railway 0, flyio 0 (fly 1: ilgisiz metin).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 810 | Render dağıtım sonucu render_deploy (GET /v1/services/{srv}/deploys?limit=20, Bearer; build_failed/update_failed/pre_deploy_failed down + aşama + commit iletisi, live/deactivated başarılı, canceled seçimli, süren geçilir, max_age_h; srv-/crn- kimliği ya da dashboard adresi; 803) | - | yok (0) | P0 |
| 811 | DigitalOcean App Platform dağıtım sonucu (GET /v2/apps/{id}/deployments, phase ERROR/CANCELED, okuma kapsamlı belirteç) | Datadog | yok (0) | P0 |
| 812 | Heroku sürüm sonucu (Platform API GET /apps/{app}/releases Range, status failed; release phase hatası) | Datadog | yok (0) | P1 |
| 813 | Fly.io makine/uygulama durumu (karar: Machines API state mi GraphQL dağıtım mı) | - | yok (0) | P1 |
| 814 | Railway dağıtım (karar: GraphQL, 804) | - | yok (0) | P1 |

## 82. tur (2026-12-22, ÜRÜN-1)
81. turun yapılabilir maddeleri bitti (810, 811). Bu tur 812-814 kararları verildi: Heroku Platform API'si salt okunur belirteç (`--scope read`) veriyor, doğrudan yapılır; Fly.io için Machines REST API'si (GraphQL değil) seçildi: makine durumu + sağlık denetimleri, dağıtım sonucu ayrıca alınmaz; Railway yalnız GraphQL sunuyor, ama sorgu tek POST ve salt okunur (proje belirteci), yeni bağımlılık gerekmez.
Kanıt (internal/check altında git grep -liw, test hariç .go, bu tur öncesi): heroku 0, flyio 0, railway 0, koyeb 0, amplify 0, northflank 0, cloudrun 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 820 | Heroku sürüm sonucu heroku_release (GET /apps/{uygulama}/releases, Range version desc max 20, Accept vnd.heroku+json v3, Bearer; failed down + sürüm no + açıklama, pending geçilir, max_age_h; ad/UUID/dashboard adresi; 812) | Datadog | yok (0) | P0 |
| 821 | Fly.io makineleri (GET https://api.machines.dev/v1/apps/{app}/machines, Bearer read-only; started dışı (stopped/suspended hariç seçimli) + sağlık denetimi critical down, süreç grubu/bölge süzgeci, min_started; 813) | - | yok (0) | P0 |
| 822 | Railway dağıtım sonucu (POST backboard.railway.com/graphql/v2 deployments(first:20, input{serviceId, environmentId}), proje belirteci Project-Access-Token; FAILED/CRASHED down, REMOVED/SKIPPED geçilir, max_age_h; 814) | - | yok (0) | P0 |
| 823 | Koyeb dağıtım sonucu (GET /v1/deployments?service_id, status ERROR/UNHEALTHY) | - | yok (0) | P1 |
| 824 | AWS Amplify Hosting iş sonucu (ListJobs, SigV4; aws_codepipeline imzası yeniden kullanılır; karar: bölge + dal) | Datadog | yok (0) | P1 |
| 825 | Google Cloud Run hizmet hazır durumu (karar: hizmet hesabı JWT imzası, gcp ortak yardımcı) | Datadog | yok (0) | P1 |
| 826 | Azure App Service / Static Web Apps dağıtım (karar: Entra uygulama kimliği, azure ortak yardımcı) | Datadog | yok (0) | P1 |

## 83. tur (2026-12-22, ÜRÜN-1)
82. turun yapılabilir maddeleri bitti (820-822). Bu tur 823-826 kararları verildi: Koyeb düz REST (Bearer), doğrudan yapılır. AWS Amplify (ListJobs) aws_codepipeline'daki awsSignV4 ile, Cloud Run (run.googleapis.com v2 services, Ready koşulu) gcp_cloudbuild'deki gcpAccessToken (hizmet hesabı JWT) ile yeni bağımlılıksız yapılabilir: ikisi P0. Azure App Service / SWA Entra istemci kimliği akışı ister (azure_pipeline/azure_agents yalnız PAT kullanıyor, ortak Entra yardımcısı yok): P1 karar kalır.
Kanıt (internal/check altında git grep -li, test hariç .go, bu tur öncesi): koyeb 0, amplify 0, cloudrun 0, sigv4 adı 0 ama awsSignV4 codepipeline.go'da, gcpAccessToken cloudbuild.go'da, Entra/client_credentials 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 830 | Koyeb dağıtım sonucu koyeb_deploy (GET /v1/deployments?service_id&limit=20, Bearer; ERROR/ERRORING/UNHEALTHY/DEGRADED/STOPPED down + Koyeb iletisi ya da commit, HEALTHY/SLEEPING başarılı, STASHED ve süren geçilir, CANCELED seçimli, max_age_h; UUID ya da app.koyeb.com adresi; 823) | - | yok (0) | P0 |
| 831 | AWS Amplify Hosting iş sonucu (ListJobs /apps/{appId}/branches/{dal}/jobs, SigV4 awsSignV4; FAILED/CANCELLED down, max_age_h; 824) | Datadog | yok (0) | P0 |
| 832 | Google Cloud Run hizmet hazır durumu (GET run.googleapis.com/v2/projects/{p}/locations/{l}/services/{s}, gcpAccessToken; terminalCondition Ready dışı down + ileti, son revizyon trafiği; 825) | Datadog | yok (0) | P0 |
| 833 | Azure App Service / Static Web Apps (karar: Entra istemci kimliği client_credentials ortak yardımcısı; 826) | Datadog | yok (0) | P1 |

## 84. tur (2026-12-22, ÜRÜN-1)
83. turun yapılabilir maddeleri bitti (830-832). Dağıtım platformu sırası kendi kurulan PaaS'larla sürer: 465 (Dokploy / CapRover, Coolify 462 ile birlikte karar) bu tur kararlandı. Dokploy API'si x-api-key ile düz GET (deployment.all / allByCompose; durum running/done/error): P0. Scalingo dağıtımları (API belirteci auth.scalingo.com'da kısa ömürlü Bearer'a çevrilir, bölge uç noktası) yeni bağımlılıksız yapılabilir: P0. CapRover yalnız parola ile girişte belirteç veriyor (kalıcı API anahtarı yok) ve uygulama tanımında dağıtım sonucu tutmuyor: P1 karar. Clever Cloud API'si OAuth1 imzası ister: P1 karar.
Kanıt (internal/check altında git grep -li, test hariç .go, bu tur öncesi): dokploy 0, caprover 0, scalingo 0, clevercloud 0; coolify 1 (coolify.go, uygulama durumu, dağıtım sonucu değil).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 840 | Dokploy dağıtım sonucu dokploy_deploy (GET <panel>/api/deployment.all?applicationId ya da deployment.allByCompose?composeId, x-api-key; error down + hata iletisi ya da başlık, done başarılı, running beklenmez, önizleme sayılmaz, iptal seçimli, max_age_h; panel adresinden adres + tür + kimlik; 465) | - | yok (0) | P0 |
| 841 | Scalingo dağıtım sonucu (POST auth.scalingo.com/v1/tokens/exchange Basic :belirteç -> Bearer; GET api.<bölge>.scalingo.com/v1/apps/{app}/deployments; *-error/aborted down, success başarılı, max_age_h) | - | yok (0) | P0 yapıldı (scalingo_deploy) |
| 842 | CapRover uygulama durumu (karar: parola girişi /api/v2/login, kalıcı anahtar yok; 465) | - | yok (0) | P1 |
| 843 | Clever Cloud dağıtım sonucu (karar: OAuth1 imzası ya da API belirteci) | - | yok (0) | P1 |

## 85. tur (2026-12-23, ÜRÜN-1)
84. turun yapılabilir maddeleri bitti (840-841). 462'de kararı bekleyen Coolify için uygulama durumu türü (coolify) vardı, dağıtım sonucu yoktu: Coolify v4 API'si GET /api/v1/deployments/applications/<uuid> ile kuyruğu yalnız okuma belirteciyle veriyor (durum queued/in_progress/finished/failed/cancelled-by-user): P0, bu tur yapıldı. Upsun (Platform.sh) ortam etkinlikleri API belirteci auth.api.platform.sh'de kısa ömürlü Bearer'a çevrilerek okunur (Scalingo kalıbı): P0. Northflank servis derlemeleri Bearer ile düz GET: P0. Qovery (ortam dağıtım geçmişi, API sözleşmesi sık değişiyor) ve Sevalla/Kinsta uygulama dağıtımları (yeni API, kapsam belirsiz): P1 karar.
Kanıt (internal/check altında git grep -li, test hariç .go, bu tur öncesi): coolify 1 (coolify.go, uygulama durumu), upsun 0, platformsh 0, northflank 0, qovery 0, sevalla 0, kinsta 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 850 | Coolify dağıtım sonucu coolify_deploy (GET <panel>/api/v1/deployments/applications/<uuid>?skip=0&take=20, Bearer read; failed down + commit iletisi ya da kısa commit, finished başarılı, queued/in_progress beklenmez, çekme isteği sayılmaz, cancelled-* seçimli, max_age_h; panel adresinden adres + UUID; 462) | - | yok (coolify yalnız uygulama durumu) | P0 yapıldı (coolify_deploy) |
| 851 | Upsun (Platform.sh) ortam etkinliği sonucu (POST auth.api.platform.sh/oauth2/token grant api_token -> Bearer; GET /projects/{p}/environments/{e}/activities?type=environment.push...; result failure down, max_age_h) | - | yok (0) | P0 yapıldı (upsun_activity) |
| 852 | Northflank servis derleme/dağıtım sonucu (GET api.northflank.com/v1/projects/{p}/services/{s}/builds, Bearer; FAILURE down + commit, max_age_h) | - | yok (0) | P0 yapıldı (northflank_build) |
| 853 | Qovery ortam dağıtım geçmişi (karar: API sözleşmesi) | - | yok (0) | P1 |
| 854 | Sevalla/Kinsta uygulama dağıtımları (karar: API kapsamı) | - | yok (0) | P1 |

## 86. tur (2026-12-23, ÜRÜN-1)
85. turun yapılabilir maddeleri bitti (850-852). Bulut sağlayıcılarının kendi CI/CD hizmetlerinde CodePipeline (aws_codepipeline), Cloud Build (gcp_cloudbuild) ve Azure Pipelines vardı; AWS CodeBuild derleme sonucu yoktu. CodeBuild JSON 1.1 API'si mevcut awsSignV4 ile iki çağrıda okunur (ListBuildsForProject + BatchGetBuilds): P0, bu tur yapıldı. Elastic Beanstalk ortam sağlığı (DescribeEnvironments, sorgu API'si XML yanıt, Health Red/Grey, HealthStatus Severe/Degraded) aynı imzayla yapılabilir: P0. Firebase Hosting sürümleri (gcpAccessToken var, ama sürüm durumunda başarısızlık bilgisi yok, yalnız tazelik) ve Deno Deploy (API v2 geçişi sürüyor) karar ister: P1.
Kanıt (internal/check altında git grep -li, test hariç .go, bu tur öncesi): codebuild 0, elasticbeanstalk 0, firebase 0, deno 0; cloudbuild 2 (Google), codepipeline 1.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 860 | AWS CodeBuild derleme sonucu aws_codebuild (POST codebuild.<bölge>.amazonaws.com JSON 1.1 ListBuildsForProject DESCENDING + BatchGetBuilds ilk 20, SigV4; FAILED/FAULT/TIMED_OUT down + başarısız aşama + neden, IN_PROGRESS beklenmez, STOPPED seçimli, max_age_h; konsol adresinden proje + bölge) | - | yok (0) | P0 yapıldı (aws_codebuild) |
| 861 | AWS Elastic Beanstalk ortam sağlığı (GET elasticbeanstalk.<bölge>.amazonaws.com ?Action=DescribeEnvironments&Version=2010-12-01, SigV4, XML; Health Red down, Yellow seçimli, Status Terminated down) | - | yok (0) | P0 (yapıldı 2026-12-23) |
| 862 | Firebase Hosting sürüm tazeliği (karar: başarısızlık bilgisi yok) | - | yok (0) | P1 |
| 863 | Deno Deploy dağıtım sonucu (karar: API v2 geçişi) | - | yok (0) | P1 |

## 87. tur (2026-12-23, ÜRÜN-1)
86. turun yapılabilir maddeleri bitti (860-861). AWS tarafında CI/CD (CodePipeline, CodeBuild, Amplify) ve uygulama ortamı (Elastic Beanstalk) vardı; altyapı kodu yığınlarının sonucu (CloudFormation) ve konteyner hizmetlerinin dağıtım sonucu (ECS) yoktu. CloudFormation DescribeStacks, Beanstalk ile aynı sorgu API'si + XML + awsSignV4: P0, bu tur yapıldı. ECS DescribeServices (JSON 1.1 POST, CodeBuild gibi; deployments[].rolloutState FAILED, runningCount < desiredCount) aynı imzayla yapılabilir: P0. Lambda işlev durumu (GetFunctionConfiguration REST GET; State Failed/Inactive, LastUpdateStatus Failed) aynı imzayla: P0. Azure App Service / Container Apps (Azure AD istemci kimliği akışı, 833 ile ortak karar): P1.
Kanıt (internal/check altında git grep -li, test hariç .go, bu tur öncesi): cloudformation 0, DescribeServices 0, lambda 0, appservice 0, containerapp 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 870 | AWS CloudFormation yığın durumu aws_cloudformation (GET cloudformation.<bölge>.amazonaws.com ?Action=DescribeStacks&Version=2010-05-15, SigV4, XML; *_FAILED, ROLLBACK_COMPLETE, silinmiş down + StackStatusReason, UPDATE_ROLLBACK_COMPLETE seçimli, DRIFTED seçimli, *_IN_PROGRESS beklenir; ad, ARN ya da konsol adresi) | - | yok (0) | P0 yapıldı (aws_cloudformation) |
| 871 | AWS ECS hizmet dağıtımı (POST ecs.<bölge>.amazonaws.com JSON 1.1 DescribeServices, SigV4; PRIMARY dağıtım rolloutState FAILED down + rolloutStateReason, runningCount < desiredCount süre aşımında down, IN_PROGRESS beklenir; küme + hizmet ya da konsol adresi) | - | yok (0) | P0 yapıldı (aws_ecs) |
| 872 | AWS Lambda işlev durumu (GET lambda.<bölge>.amazonaws.com/2015-03-31/functions/{ad}/configuration, SigV4; State Failed/Inactive, LastUpdateStatus Failed down + StateReason) | - | yok (0) | P0 yapıldı (aws_lambda) |
| 873 | Azure App Service / Container Apps durumu (karar: Azure AD kimlik akışı, 833 ile birlikte) | - | yok (0) | P1 |

## 88. tur (2026-12-23, ÜRÜN-1)
87. turun yapılabilir maddeleri bitti (870-872). AWS tarafında CI/CD, uygulama ortamı, yığın, konteyner ve işlev durumu vardı; en çok kullanılan AWS bilgi kaynağı olan CloudWatch alarmları ve yönetilen veritabanı / sanal makine durumu yoktu. CloudWatch DescribeAlarms (sorgu API + XML + awsSignV4, CloudFormation ile aynı yol): mevcut AWS alarmlarını Bekci bildirim ve olay akışına taşır, P0, bu tur yapıldı. RDS DescribeDBInstances (aynı yol; DBInstanceStatus) P0. EC2 DescribeInstanceStatus (aynı yol; sistem/örnek durum denetimleri impaired, zamanlanmış olaylar) P0. ELB hedef sağlığı ve Route 53 sağlık denetimi: http izleyicisiyle çakışma kararı, P1.
Kanıt (internal/check altında git grep -li, test hariç .go, bu tur öncesi): cloudwatch 0, DescribeAlarms 0, DescribeDBInstances 0, DescribeInstanceStatus 0, DescribeTargetHealth 0, route53 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 880 | AWS CloudWatch alarm durumu aws_cloudwatch (GET monitoring.<bölge>.amazonaws.com ?Action=DescribeAlarms&Version=2010-08-01, SigV4, XML; ölçüm + bileşik; ALARM down + StateReason, INSUFFICIENT_DATA seçimli, bulunamayan ad down; ad listesi, önek (NextToken 5 sayfa) ya da konsol adresi) | Datadog/Grafana AWS entegrasyonları | yok (0) | P0 yapıldı (aws_cloudwatch) |
| 881 | AWS RDS DB örneği durumu (DescribeDBInstances; available dışı down, bakım/yedek beklenir) | Datadog, Zabbix AWS şablonu | yok (0) |P0 yapıldı (aws_rds) |
| 882 | AWS EC2 örnek durum denetimleri (DescribeInstanceStatus; impaired down, zamanlanmış olay bilgi) | Datadog, Zabbix AWS şablonu | yok (0) |P0 yapıldı (aws_ec2_status) |
| 883 | AWS ELB hedef sağlığı / Route 53 sağlık denetimi (karar: http izleyicisi ile çakışma) | Datadog | yok (0) | P1 |

## 89. tur (2026-12-23, ÜRÜN-1)
88. turun yapılabilir maddeleri bitti (880-882). AWS tarafında alarm, veritabanı, sanal makine, CI/CD ve işlev durumu var; ileti kuyruğu birikimi, yedek işleri ve iş akışı yürütmeleri yoktu. SQS GetQueueAttributes (sorgu API + XML + awsSignV4, EC2 ile aynı yol): bekleyen/işlenen ileti sınırı ve ölü mektup kuyruğu, P0, bu tur yapıldı. AWS Backup ListBackupJobs (REST JSON, SigV4; son işlerde FAILED/ABORTED/EXPIRED down, kasa/kaynak süzgeci) P0. Step Functions ListExecutions (JSON 1.0 protokolü, SigV4; son yürütme FAILED/TIMED_OUT/ABORTED down) P0. AWS Health DescribeEvents: Business/Enterprise destek planı ister, P1 karar.
Kanıt (internal/check altında git grep -li, test hariç .go, bu tur öncesi): GetQueueAttributes 0, ListBackupJobs 0, ListExecutions 0, DescribeEvents 0 (sqs 1: mosquitto.go, SQS ile ilgisiz).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 890 | AWS SQS kuyruk birikimi aws_sqs (GET sqs.<bölge>.amazonaws.com/<hesap>/<ad>/?Action=GetQueueAttributes&Version=2012-11-05, SigV4, XML; bekleyen max_messages, işlenen max_in_flight, ölü mektup kuyruğu dead_letter tek iletide down, bulunamayan kuyruk down; adres/ARN/konsol adresi) | Datadog, Zabbix AWS şablonu | yok (0) | P0 yapıldı (aws_sqs) |
| 891 | AWS Backup iş sonucu (ListBackupJobs; FAILED/ABORTED/EXPIRED down, kasa/kaynak türü süzgeci, max_age_h) | Datadog | yok (0) | P0 |
| 892 | AWS Step Functions yürütme sonucu (ListExecutions; FAILED/TIMED_OUT/ABORTED down, süren beklenmez, max_age_h) | Datadog | yok (0) | P0 |
| 893 | AWS Health olayları (DescribeEvents; karar: Business/Enterprise destek planı gerekir) | Datadog | yok (0) | P1 |

## 90. tur (2026-12-23, ÜRÜN-1)
89. turun yapılabilir maddeleri bitti (890-892). AWS tarafında kuyruk, yedek, iş akışı, alarm, veritabanı ve sanal makine var; yük dengeleyici hedef sağlığı, Route 53 sağlık denetimleri ve sertifika (ACM) yenileme durumu yoktu. ELB DescribeTargetHealth (sorgu API + XML + awsSignV4, SQS/EC2 ile aynı yol): sağlıklı hedef sayısı ve sağlıksız hedef neden kodu, P0, bu tur yapıldı. Route 53 GetHealthCheckStatus (REST XML, SigV4 us-east-1, hizmet route53; denetleyici bölgelerin kaçı başarısız) P0. ACM DescribeCertificate (JSON 1.1, SigV4 hizmet acm; durum ISSUED dışı, RenewalSummary PENDING_VALIDATION/FAILED, NotAfter yakın) P0. EKS düğüm grubu sağlığı (DescribeNodegroup health.issues) P1 karar: Kubernetes kapsamı (161) ile birlikte.
Kanıt (internal/check altında git grep -li, test hariç .go, bu tur öncesi): DescribeTargetHealth 0, GetHealthCheckStatus 0, DescribeCertificate 0, DescribeNodegroup 0 (acm 1: ilgisiz alt dize).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 900 | AWS ELB hedef grubu sağlığı aws_elb_targets (GET elasticloadbalancing.<bölge>.amazonaws.com/?Action=DescribeTargetHealth&Version=2015-12-01, SigV4, XML; min_healthy, unhealthy_ok, neden kodu + açıklama, initial/draining sayılmaz, unavailable sağlıklı; ARN ya da konsol adresi) | Datadog, Zabbix AWS şablonu | yok (0) | P0 yapıldı (aws_elb_targets) |
| 901 | AWS Route 53 sağlık denetimi durumu (GetHealthCheckStatus; başarısız denetleyici oranı, Route 53 denetim kimliği ya da konsol adresi) | Datadog | yok (0) | P0 |
| 902 | AWS ACM sertifika durumu (DescribeCertificate; ISSUED dışı, yenileme PENDING_VALIDATION/FAILED, bitişe gün sınırı) | Datadog | yok (0) | P0 |
| 903 | AWS EKS düğüm grubu sağlığı (DescribeNodegroup health.issues; karar: 161 Kubernetes kapsamıyla) | Datadog | yok (0) | P1 |

## 91. tur (2026-12-23, sira)

AWS yönetilen hizmet açığı sürüyor: önbellek (ElastiCache), ETL (Glue), toplu iş (Batch) ve veri taşıma (DMS) için durum izleyicisi yok. Datadog, New Relic ve CloudWatch alarmları bunları hazır izliyor; Bekci kullanıcısı bunun için ayrı bir AWS aracı kuruyor.

Kanıt (önce, `git grep -li` internal/check, test dosyaları hariç): DescribeReplicationGroups 0, DescribeCacheClusters 0, GetJobRuns 0, DescribeJobQueues 0, DescribeReplicationTasks 0, ListJobs 1 (amplify_job.go, ilgisiz).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 910 | AWS ElastiCache çoğaltma grubu durumu (DescribeReplicationGroups, parça durumu) | Datadog, New Relic, CloudWatch | YAPILDI: tür aws_elasticache (internal/check/elasticache.go) | P0 |
| 911 | AWS Glue iş çalıştırma sonucu (GetJobRuns, son çalışma FAILED/TIMEOUT) | Datadog, CloudWatch Events | yok (GetJobRuns 0) | P0 |
| 912 | AWS Batch başarısız iş (ListJobs jobStatus=FAILED, kuyruk durumu) | Datadog, CloudWatch | yok (DescribeJobQueues 0) | P0 |
| 913 | AWS DMS çoğaltma görevi durumu (DescribeReplicationTasks) | Datadog, CloudWatch | yok; az kullanıcı, karar | P1 |

## 92. tur (2026-12-23, sira)

AWS'de e-posta gönderimi ve akış/olay hizmetleri izlenmiyor: SES hesabı gözetime (PROBATION) alınınca ya da gönderim duraklatılınca uygulamaların e-postası sessizce durur; Datadog ve CloudWatch bunu hesap ölçümleriyle izliyor. MSK (Kafka) küme durumu ve DataSync aktarım sonucu da yok.

Kanıt (önce, `git grep -li` internal/check, test dosyaları hariç): `email/account` 0, `"ses"` 0, DescribeClusterV2 0, DescribeTaskExecution 0, DescribeStream 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 920 | AWS SES hesap gönderim durumu (GetAccount: SendingEnabled, EnforcementStatus, günlük kota) | Datadog, CloudWatch | YAPILDI: tür aws_ses (internal/check/ses.go) | P0 |
| 921 | AWS MSK küme durumu (DescribeClusterV2 State: ACTIVE dışı, HEALING, MAINTENANCE) | Datadog, New Relic | yok (DescribeClusterV2 0) | P0 (BİTTİ aws_msk) |
| 922 | AWS DataSync görev yürütme sonucu (ListTaskExecutions + DescribeTaskExecution, ERROR) | Datadog, CloudWatch Events | YAPILDI: tür aws_datasync (internal/check/datasync.go) | P0 (BİTTİ aws_datasync) |
| 923 | AWS Kinesis veri akışı durumu ve okuma gecikmesi (DescribeStreamSummary; gecikme CloudWatch ister) | Datadog, CloudWatch | yok; gecikme ayrı ölçüm, karar | P1 |

## 93. tur (2026-12-23, sira)

Kubernetes'i AWS'de çalıştıranların en sık sorduğu soru izlenmiyor: EKS kümesi ve yönetilen düğüm grupları (DEGRADED, AsgInstanceLaunchFailures, NodeCreationFailure) sessizce bozulunca podlar yer bulamaz; Datadog ve CloudWatch Container Insights bunu gösteriyor. DynamoDB tablo durumu/PITR ve Redshift küme durumu da yok.

Kanıt (önce, `git grep -li` internal/check, test dosyaları hariç): `node-groups` 0, DescribeNodegroup 0, DescribeTable 0, redshift 0; AWS OpenSearch yönetim API'si (DescribeDomain) 0 (genel küme sağlığı internal/check/elasticsearch.go ile var).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 930 | AWS EKS küme ve yönetilen düğüm grubu sağlığı (DescribeCluster + DescribeNodegroup health.issues) | Datadog, CloudWatch Container Insights | YAPILDI: tür aws_eks (internal/check/eks.go) | P0 |
| 931 | AWS DynamoDB tablo durumu ve sürekli yedek (DescribeTable TableStatus, GSI durumu; DescribeContinuousBackups PITR kapalı) | Datadog, AWS Config | yok (DescribeTable 0) | P0 |
| 932 | AWS Redshift küme durumu (DescribeClusters ClusterStatus, ClusterAvailabilityStatus, bakım) | Datadog, New Relic | YAPILDI: tür aws_redshift (internal/check/redshift.go) | P0 |
| 933 | AWS OpenSearch alan adı sağlığı (DescribeDomain Processing/UpgradeProcessing; küme rengi CloudWatch ClusterStatus.red ister) | Datadog, CloudWatch | yok; renk ayrı ölçüm, karar | P1 |

## 94. tur (2026-12-23, sira)

AWS'de konteyner ve dağıtım hattının kalan parçaları izlenmiyor: App Runner hizmeti başarısız dağıtımı sessizce geri alır (ROLLBACK_SUCCEEDED, eski sürüm çalışır), Amazon MQ aracı CRITICAL_ACTION_REQUIRED durumuna düşer, CodeDeploy dağıtımı Failed olur; Datadog ve CloudWatch bunları gösteriyor.

Kanıt (önce, `git grep -il` internal, test dosyaları hariç): apprunner 0, DescribeBroker 0, codedeploy 0; Transfer Family DescribeServer 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 940 | AWS App Runner hizmet durumu ve son işlem (DescribeService Status, ListOperations FAILED/ROLLBACK_*) | Datadog, CloudWatch | YAPILDI: tür aws_apprunner (internal/check/apprunner.go) | P0 |
| 941 | Amazon MQ aracı durumu (DescribeBroker BrokerState, ActionsRequired) | Datadog, CloudWatch | yok (DescribeBroker 0) | P0 (BİTTİ aws_mq) |
| 942 | AWS CodeDeploy dağıtım sonucu (ListDeployments + BatchGetDeployments, ErrorInformation) | Datadog, New Relic | yok (codedeploy 0) | P0 |
| 943 | AWS Transfer Family sunucu durumu (DescribeServer State) | Datadog | yok; kullanım az, karar | P1 |

## 95. tur (2026-12-23, sira)

AWS'de makine öğrenmesi, büyük veri ve dosya sistemi hizmetleri izlenmiyor: SageMaker çıkarım uç noktası Failed ya da OutOfService olur (uygulamanın tahmin çağrıları düşer), EMR kümesi TERMINATED_WITH_ERRORS ile kapanır, FSx dosya sistemi MISCONFIGURED/FAILED olur; Datadog ve CloudWatch bunları gösteriyor.

Kanıt (önce, `git grep -il` internal + web/src, test dosyaları hariç): sagemaker 0, DescribeEndpoint 0, elasticmapreduce 0, DescribeFileSystems 0; AWS Health DescribeEvents 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 950 | Amazon SageMaker uç noktası durumu (DescribeEndpoint EndpointStatus, FailureReason, üretim varyantı örnekleri) | Datadog, CloudWatch | YAPILDI: tür aws_sagemaker (internal/check/sagemaker.go) | P0 |
| 951 | Amazon EMR küme durumu (DescribeCluster State, StateChangeReason; TERMINATED_WITH_ERRORS) | Datadog, CloudWatch | yok (elasticmapreduce 0) | P0 |
| 952 | Amazon FSx dosya sistemi durumu (DescribeFileSystems Lifecycle MISCONFIGURED/FAILED) | Datadog, CloudWatch | yok (DescribeFileSystems 0) | P0 |
| 953 | AWS Health hesap olayları (DescribeEvents; Business/Enterprise destek planı ister, us-east-1) | Datadog, PagerDuty | yok; destek planı gerekir, karar | P1 |

## 96. tur (2026-12-23, sira)

AWS'de veri taşıma, dosya aktarımı, sanal masaüstü ve dizin hizmetleri izlenmiyor: DMS çoğaltma görevi failed olur ya da hatayla durur (CDC akışı kesilir, hedef veritabanı eskir), Transfer Family SFTP sunucusu OFFLINE/START_FAILED olur, WorkSpaces masaüstü UNHEALTHY/ERROR olur, Managed Microsoft AD dizini Impaired olur; Datadog ve CloudWatch bunları gösteriyor.

Kanıt (önce, `git grep -il` internal + web/src, test dosyaları hariç): DescribeReplicationTasks 0, AmazonDMS 0, TransferService 0, WorkspacesService 0, DescribeDirectories 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 960 | AWS DMS çoğaltma görevi durumu (DescribeReplicationTasks Status, StopReason, LastFailureMessage, TablesErrored) | Datadog, CloudWatch | YAPILDI: tür aws_dms (internal/check/dms.go) | P0 |
| 961 | AWS Transfer Family sunucu durumu (DescribeServer State OFFLINE/START_FAILED/STOP_FAILED) | Datadog, CloudWatch | yok (TransferService 0) | P0 |
| 962 | Amazon WorkSpaces masaüstü durumu (DescribeWorkspaces State UNHEALTHY/ERROR/IMPAIRED) | Datadog, CloudWatch | yok (WorkspacesService 0) | P0 |
| 963 | AWS Directory Service dizin durumu (DescribeDirectories Stage Impaired/Failed/Inoperable) | Datadog, CloudWatch | yok (DescribeDirectories 0); dizin başına küçük kullanım, karar | P1 |

## 97. tur (2026-12-23, sira)

AWS'de otomatik ölçekleme, dosya sistemi, akış teslimi ve küme düzeyi veritabanı izlenmiyor: Auto Scaling grubunda örnekler sağlıksız kalır ya da ölçekleme "kapasite yetersiz" ile başarısız olur (grup istenen kapasitenin altında kalır), EFS dosya sistemi ya da bağlama noktası error olur, Data Firehose teslim akışı CREATING_FAILED olur ya da şifreleme anahtarı nedeniyle durur, Aurora/DocumentDB kümesi failover ya da inaccessible-encryption-credentials durumuna düşer; Datadog ve CloudWatch bunları gösteriyor.

Kanıt (önce, `git grep -il` internal + web/src, test dosyaları hariç): DescribeAutoScalingGroups 0, DescribeScalingActivities 0, elasticfilesystem 0, DescribeDeliveryStream 0, DescribeDBClusters 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 970 | AWS EC2 Auto Scaling grubu sağlığı (DescribeAutoScalingGroups sağlıklı örnek / istenen kapasite, DescribeScalingActivities Failed) | Datadog, CloudWatch | YAPILDI: tür aws_autoscaling (internal/check/autoscaling.go) | P0 |
| 971 | Amazon EFS dosya sistemi durumu (DescribeFileSystems LifeCycleState, DescribeMountTargets) | Datadog, CloudWatch | yok (elasticfilesystem 0) | P0 |
| 972 | Amazon Data Firehose teslim akışı durumu (DescribeDeliveryStream DeliveryStreamStatus, FailureDescription) | Datadog, CloudWatch | yok (DescribeDeliveryStream 0) | P0 |
| 973 | Aurora/DocumentDB/Neptune küme durumu (DescribeDBClusters Status, üyeler) | Datadog, CloudWatch | yok (DescribeDBClusters 0); aws_rds yalnız örnek, karar: küme kipi mi ayrı tür mü | P1 |

## 98. tur (2026-12-23, sira)

AWS ağ bağlantısı ve yönetilen iş akışı ortamları izlenmiyor: Site-to-Site VPN'in iki IPsec tünelinden biri ya da ikisi düşer (şirket ağı ile VPC arası trafik kesilir ya da yedeklilik kaybolur), Amazon MWAA (Airflow) ortamı UNAVAILABLE ya da UPDATE_FAILED olur, AWS Network Firewall güvenlik duvarı kural eşitlemesinde takılır, Direct Connect bağlantısı down olur; Datadog ve CloudWatch bunları gösteriyor.

Kanıt (önce, `git grep -il` internal + web/src, test dosyaları hariç): DescribeVpnConnections 0, VgwTelemetry 0, mwaa 0, DescribeFirewall 0, network-firewall 0, DescribeConnections 0 (directconnect yalnız MongoDB metninde).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 980 | AWS Site-to-Site VPN tünel durumu (DescribeVpnConnections state + VgwTelemetry UP/DOWN, en az açık tünel) | Datadog, CloudWatch | YAPILDI: tür aws_vpn (internal/check/vpn.go) | P0 |
| 981 | Amazon MWAA (Airflow) ortam durumu (GetEnvironment Status, LastUpdate.Status/Error) | Datadog, CloudWatch | yok (mwaa 0); airflow türü yalnız kendi kurulan Airflow | P0 |
| 982 | AWS Network Firewall durumu (DescribeFirewall FirewallStatus Status, ConfigurationSyncStateSummary, uç nokta eşlemeleri) | Datadog, CloudWatch | yok (DescribeFirewall 0) | P0 |
| 983 | AWS Direct Connect bağlantı ve sanal arayüz durumu (DescribeConnections connectionState, DescribeVirtualInterfaces bgpPeers) | Datadog, CloudWatch | yok (DescribeConnections 0); karar: bağlantı mı sanal arayüz mü, BGP | P1 |

## 99. tur (2026-12-23, sira)

AWS yönetilen veritabanı kümeleri ve hesap düzeyi uyum/ağ durumu izlenmiyor: Aurora, DocumentDB ya da Neptune kümesi failed/inaccessible-encryption-credentials olur ya da yük devri sonrası yazıcısız kalır (aws_rds yalnız örneklere bakıyor, belge "Aurora küme durumu ayrı izlenmez" diyordu), AWS Config kuralı NON_COMPLIANT olur, Transit Gateway eki failed/rejected kalır, GuardDuty yüksek önemde bulgu üretir; Datadog ve CloudWatch bunları gösteriyor.

Kanıt (önce, `git grep -il` internal + web/src, test dosyaları hariç): DescribeDBClusters 0, DBCluster 0, DescribeComplianceByConfigRule 0, ConfigRule 0, TransitGateway 0, GuardDuty 0.

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 990 | AWS RDS DB kümesi durumu (Aurora, Multi-AZ küme, DocumentDB, Neptune; DescribeDBClusters Status + yazıcı örnek) | Datadog, CloudWatch | YAPILDI: tür aws_rds_cluster (internal/check/rdscluster.go) | P0 |
| 991 | AWS Config kural uyumu (DescribeComplianceByConfigRule NON_COMPLIANT kural sayısı, ad süzgeci) | Datadog, CloudWatch | yok (ConfigRule 0) | P0 |
| 992 | AWS Transit Gateway ve ek durumu (DescribeTransitGateways State, DescribeTransitGatewayAttachments failed/rejected) | Datadog, CloudWatch | yok (TransitGateway 0) | P0 |
| 993 | Amazon GuardDuty bulguları (ListFindings önem eşiği, arşivlenmemiş) | Datadog, Security Hub | yok (GuardDuty 0); karar: güvenlik bulgusu izleyici mi gelen uyarı mı | P1 |

## 100. tur (2026-12-23, sira)

AWS hesabındaki kimlik bilgisi ve anahtar yaşam döngüsü ile hibrit depolama ağ geçidi izlenmiyor: Secrets Manager otomatik döndürmesi başarısız olur (NextRotationDate geçer, AWSPENDING kalır) ya da sır silinmeye işaretlenir, KMS anahtarı Disabled/PendingDeletion olur (bağlı şifreli kaynaklar okunamaz), Storage Gateway SHUTDOWN/OFFLINE kalır, ECR imaj taramasında kritik bulgu çıkar; Datadog ve CloudWatch (EventBridge kuralları) bunları gösteriyor.

Kanıt (önce, `git grep -il` internal + web/src, test dosyaları hariç): DescribeSecret 0, secretsmanager 0, RotationEnabled 0, DescribeKey 0, DescribeGatewayInformation 0, ImageScanFindings 0 (KeyState yalnız ilgisiz api/push_slug.go pushKeyState).

| # | Özellik | Kimde var | Bekci durumu (kanıt) | Öncelik |
|---|---|---|---|---|
| 1000 | AWS Secrets Manager sır döndürme (DescribeSecret RotationEnabled, NextRotationDate gecikmesi, DeletedDate, en uzun yaş) | Datadog, CloudWatch/EventBridge | YAPILDI: tür aws_secrets (internal/check/awssecrets.go) | P0 |
| 1001 | AWS KMS anahtar durumu (DescribeKey KeyState Disabled/PendingDeletion/Unavailable/PendingImport, silme tarihi) | Datadog, CloudWatch | yok (DescribeKey 0) | P0 |
| 1002 | AWS Storage Gateway durumu (DescribeGatewayInformation GatewayState, HostEnvironment, yazılım güncellemesi) | Datadog, CloudWatch | yok (DescribeGatewayInformation 0) | P0 |
| 1003 | Amazon ECR imaj tarama bulguları (DescribeImageScanFindings önem eşiği) | Datadog, Inspector | yok (ImageScanFindings 0); karar: güvenlik bulgusu izleyici mi (993 ile birlikte) | P1 |

## Kaynaklar
- Better Stack: https://betterstack.com/uptime , https://betterstack.com/better-uptime/incident-management
- Uptime Kuma 2.x: https://linuxiac.com/uptime-kuma-2-0-arrives-with-mariadb-support-modern-ui-refresh/ , 2.1 ve 2.5 haberleri (linuxiac), https://newreleases.io/project/github/louislam/uptime-kuma/release/2.0.0
- 7. tur: Statuspage third-party components https://support.atlassian.com/statuspage/docs/add-third-party-components/ , IsDown https://isdown.app (üretici sayfaları, bağımsız doğrulama yok)
- 10. tur: Grafana contact points https://grafana.com/docs/grafana/latest/alerting/configure-notifications/manage-contact-points/ , Netdata timex/conntrack alarmları (health.d)
- 11. tur: Better Stack recovery period (betterstack.com/docs/uptime), Netdata health.d (net drops, pressure, mdstat, zfs), Grafana contact points (Alertmanager)
- 12. tur: Netdata health.d (disk util/await, cgroups, net operstate, tcp), Healthchecks.io belge (ping body keyword filter), Zabbix Windows şablonu (service.discovery)
- HetrixTools: https://hetrixtools.com/blacklist-monitor , https://hetrixtools.com/feature/server-monitor/
- 13. tur: Zabbix Linux/PostgreSQL/MySQL/Redis şablonları (read-only fs, replication lag), Netdata collectors (nut, apcupsd, lvm, freeipmi)
- 14. tur: Zabbix Docker/PostgreSQL/Elasticsearch şablonları (net.tcp.listen), Netdata collectors (docker, wireguard, haproxy, phpfpm, memcached)
- 15. tur: Zabbix MongoDB/Proxmox/keepalived şablonları, Netdata collectors (mongodb, proxmox, ceph, redis), RFC 8461 MTA-STS, RFC 8460 TLS-RPT, Burrow (Kafka lag)
- 16. tur: Netdata health.d (ram.conf oom_kill), Zabbix Linux/ZooKeeper şablonları, Apprise (Nextcloud Talk), incident.io Alert Events API
- 17. tur: Zabbix HashiCorp Vault/Consul/PgBouncer/etcd/ClickHouse şablonları, Netdata collectors (nats, fail2ban, crowdsec), Vault sys/health API belgesi, BIMI taslağı (draft-brand-indicators-for-message-identification)
- 18. tur: Zabbix MySQL (Galera wsrep), Redis, PostgreSQL (pgsql.db.age), Patroni, PowerDNS şablonları, Netdata collectors (traefik, prometheus), Grafana contact points (ilert)
- 27. tur: Prometheus Pushgateway README (push_time_seconds), Garage admin API belgesi (GetClusterHealth), APISIX control API (/v1/healthcheck), Woodpecker API (/api/queue/info)
- 31. tur: Datadog entegrasyon listesi (YugabyteDB, YARN, Fluentd, HBase, Ignite, Kudu), YugabyteDB yb-master /api/v1/health-check, Hadoop YARN RM REST API, NiFi REST API, Fluentd monitor_agent belgesi
- 50. tur: TrueNAS REST API v2.0 belgesi (pool, alert/list), OPNsense API belgesi (routes/gateway/status, core/firmware/status), UniFi Network Integration API (X-API-KEY, sites/devices), Zabbix şablon listesi
- 51. tur: PRTG API belgesi (table.json content=sensors, status kodları, apitoken), Nagios XI REST API (objects/hoststatus, servicestatus), OpenWrt ubus JSON-RPC (rpcd session login, system board/info, network.interface dump)
- 52. tur: Zabbix API belgesi (problem.get, apiinfo.version, API tokens), Icinga 2 REST API belgesi (/v1/objects, /v1/status), Checkmk REST API belgesi (domain-types/host, service collections)
- 53. tur: Home Assistant REST API belgesi (developers.home-assistant.io/docs/api/rest: /api/, /api/config, /api/states), Unraid API belgesi (docs.unraid.net/API: GraphQL, API anahtarı), OpenMediaVault RPC (rpc.php, Session.login)
- 55. tur: Grafana HTTP API (/api/health, alerting Prometheus uyumlu /api/prometheus/grafana/api/v1/rules), Immich API (/api/server/ping, /api/jobs), Jellyfin API (/health, /System/Info, /ScheduledTasks)
- 56. tur: authentik API belgesi (docs.goauthentik.io: /-/health/live, /-/health/ready, outposts instances health, admin/system), Synology DSM Web API (SYNO.API.Auth, SYNO.Storage.CGI.Storage load_info), JFrog REST API (api/system/ping, api/storageinfo, api/system/version)
- 54. tur: Headscale API (/api/v1/node, API anahtarı), Wazuh server API belgesi (security/user/authenticate, agents status, manager/status), Nginx Proxy Manager API şeması (backend/schema: tokens, nginx/proxy-hosts, certificates)
- 57. tur: FortiOS REST API (monitor/system/status, resource/usage, ha-peer; REST API yönetici belirteci), Grafana Loki HTTP API (/ready, /ring, /loki/api/v1/status/buildinfo), EMQX 5 REST API (/api/v5/nodes, API anahtarı)
- 60. tur: Tailscale API belgesi (tailscale.com/api: tailnet devices, connectedToControl, lastSeen, keyExpiry), Kapacitor HTTP API (/kapacitor/v1/ping, /kapacitor/v1/tasks executing/error), Emby REST API (System/Info/Public, ScheduledTasks)
- 61. tur: Kopia server API (internal/server: /api/v1/control/sources, serverapi.SourcesResponse lastSnapshot), UrBackup web arayüzü JSON (x?a=status), Plex Media Server API (/identity, /status/sessions, /updater/status)
- 62. tur: Duplicati REST API (docs.duplicati.com: /api/v1/auth/login, /api/v1/backups Metadata), Speedtest Tracker API (/api/v1/results/latest, API belirteçleri), Traccar API (api/server, api/devices status)
- 67. tur: cPanel WHM API 1 servicestatus belgesi (api.docs.cpanel.net), Plesk XML API server get services_state (docs.plesk.com), HestiaCP API v-list-sys-services (hestiacp.com/docs/server-administration/rest-api)
- 74. tur: Travis CI API v3 belgesi (developer.travis-ci.com: builds, Travis-API-Version, token), AppVeyor REST API (api/projects/{account}/{slug}/history), Semaphore API v1alpha (pipelines)
