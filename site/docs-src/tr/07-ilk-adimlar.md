---
id: first-steps
title: İlk adımlar
nav: İlk adımlar
description: Kurulumdan sonra ilk on dakika - yönetici hesabı, ilk monitör, bildirim kanalı, durum sayfası, dil ayarları ve telefona ekleme.
section: Kullanım
order: 7
slug: ilk-adimlar
---

Bekci çalışıyor ve paneli tarayıcıda açabiliyorsunuz. Bu sayfa, ilk on dakikada yapmanız gerekenleri sırayla anlatır. Masaüstünde menü solda, telefonda ekranın altındadır; telefonda **Ayarlar** gibi bazı bölümler **Daha fazla** menüsünün içindedir.

## 1. Yönetici hesabı {#yonetici}

Paneli ilk açtığınızda **Hoş geldiniz** ekranı yönetici hesabını oluşturmanızı ister:

- **Kullanıcı adı:** 3–32 karakter; harf, rakam, nokta, tire ve alt çizgi.
- **Şifre:** en az 8 karakter. **Şifre (tekrar)** alanına aynısını yazın.

**Hesabı oluştur** düğmesine basınca doğrudan panele girersiniz. Bu ekran yalnızca bir kez, hiç kullanıcı yokken görünür.

> [!TIP] İki adımlı doğrulamayı açın
> **Ayarlar → Hesabım → İki adımlı doğrulama → Etkinleştir** ile girişte telefonunuzdaki doğrulama uygulamasının (Google Authenticator, Authy, 1Password…) ürettiği kodu da isteyebilirsiniz. Kurtarma kodlarını güvenli bir yere kaydedin. Şifrenizi unutursanız: [şifre sıfırlama](/docs/sorun-giderme/#sifre-sifirlama).

## 2. İlk monitörünüzü ekleyin {#ilk-monitor}

1. **Monitörler** sayfasında **Monitör ekle** (ya da sağ üstteki **Yeni**) düğmesine basın.
2. **Monitör tipi** olarak **HTTP(S)** seçin (bir web sitesini ya da API'yi izlemek için).
3. **Ad** alanına anlaşılır bir ad yazın (ör. “Şirket web sitesi”), **Adres (URL)** alanına sitenin adresini yazın (ör. `https://ornek.com`).
4. **Kontrol aralığı** ne sıklıkla kontrol edileceğidir: en az 5 saniye, en fazla 24 saat. Başlangıç için 60 saniye iyi bir seçimdir; 5-15 saniye gibi kısa aralıklar her kontrolde kayıt yazdığından yalnız gerçekten hızlı fark edilmesi gereken hedeflerde kullanılmalıdır. Zaman aşımı kontrol aralığından uzun olamaz.
5. **Monitörü ekle** düğmesine basın.

![Yeni monitör formu: web, ağ, veritabanı ve sistem kategorilerinde monitör tipi seçici](/img/yeni-monitor-1600.webp)

> [!CHECK]
> Monitör listede görünür ve birkaç saniye içinde ilk kontrol yapılır. Site çalışıyorsa durumu yeşile döner; yanıt süresi ve durum çubukları her kontrolde sayfayı yenilemeden güncellenir.

> [!TIP] Son kontroller
> Monitörün ayrıntı sayfasındaki **Son kontroller** bölümü en son 50 kontrolü tek tek listeler: zaman, sonuç, yanıt süresi, mesaj (ör. `200 OK`, `zaman aşımı`) ve çok konumlu monitörde sonucu üreten konumlar. “Neden kesinti sayıldı?” sorusuna grafikten daha hızlı yanıt verir; yeni sonuçlar geldikçe kendiliğinden güncellenir.

> [!TIP] Alan adı bitiş uyarısı
> HTTP(S), DNS ve TLS sertifikası monitörlerinde Bekci alan adı kaydının bitişini de izler: hedefin kayıt adını (ör. `www.ornek.com.tr` → `ornek.com.tr`) günde bir kez RDAP ile sorgular ve sonucu ayrıntı sayfasındaki **Alan adı** kartında gösterir (kalan gün, bitiş, kayıt operatörü). **Ayarlar → Genel → Alan adı uyarı günleri** eşiklerine (varsayılan 30, 14, 7, 1) girince bağlı kanallara bildirim gider: 7 gün ve altı kritik, üstü uyarı; her eşik için bir kez. Sorgu yalnızca ana sunucudan yapılır, aynı alan adını paylaşan monitörler tek sorguyla güncellenir. RDAP sunmayan uzantılarda (bazı ülke kodları) kart “RDAP sorgusu yapılamıyor” der ve bildirim gitmez; ağ hatasında eski bilgi korunur, yanlış uyarı üretilmez. Uyarıyı monitör formundaki **Alan adı bitiş uyarısı** kutusuyla monitör başına kapatabilirsiniz.

> DNS monitöründe dört seçenek daha var. **DNSSEC doğrulaması**: sorgu DNSSEC istenerek gider; sunucu yanıtı doğrulanmış (AD) olarak işaretlemezse monitör çalışmıyor olur. Doğrulamayı DNS sunucusu yapar, bu yüzden doğrulayan bir çözümleyici seçin (1.1.1.1, 8.8.8.8). **Tüm yetkili sunuculara sor**: alanın yetkili ad sunucularının (en çok 8) hepsine doğrudan sorulur; biri yanıt vermezse ya da yanıtlar farklıysa (ör. eşitlenmemiş ikincil sunucu) monitör çalışmıyor olur ve ileti hangi sunucunun ne döndüğünü yazar. Ad sunucularına 53. porttan ulaşılabilmelidir. **Yayılım denetimi çözümleyicileri**: alan adı ya da kayıt taşırken değişikliğin genel çözümleyicilere ulaşıp ulaşmadığını izler. Listeye yazılan çözümleyicilerin (en çok 10; ör. `1.1.1.1, 8.8.8.8, 9.9.9.9`, gerekirse `adres:port`) hepsine aynı sorgu gider; biri yanıt vermezse ya da yanıt kümesi yukarıdaki DNS sunucusununkinden farklıysa monitör çalışmıyor olur ve ileti kaç çözümleyicinin farklı olduğunu ve ne döndürdüğünü yazar. Beklenen değer doluysa küme karşılaştırılmaz, her yanıtta o değer aranır; CDN gibi konuma göre değişen yanıtlarda bunu kullanın. **Kayıt değişince bildir**: yanıttaki kayıt kümesi (sıra önemsiz) önceki kontrolden farklıysa eski ve yeni değerle bir kez bildirim gider, monitör durumu değişmez. MX, NS, SPF ya da alan adının A kaydı gibi değişmemesi gereken kayıtlarda yetkisiz değişikliği yakalar; ad ya da kayıt tipi değiştirilince yeni değer sessizce taban olur. Bildirim, kanalın "Sayfa içeriği, DNS kaydı ya da sertifika değişti" olayı açıksa gider.

> [!TIP] İzleyici şablonları
> Benzer izleyicileri tekrar tekrar kuruyorsanız formun üstündeki **Şablon olarak kaydet** ile ayarları adlandırıp saklayın; yeni izleyicide **Şablondan başla** listesinden seçince form doldurulur. Şablon tür, kontrol aralığı, zaman aşımı, tekrar sayısı, bildirim kanalları, etiketler ve konumları taşır; adres ve türe özel ayarlar (başlıklar, gövde, beklenen değer gibi) taşınmaz, her izleyicide ayrıca girilir. Şablonları editör ve yöneticiler ekler, siler; şablondan oluşturulmuş izleyiciler şablon değişince ya da silinince etkilenmez. Şablonlar yedeğe girmez ve iOS uygulamasının formunda şablon seçimi yoktur.

> [!TIP] Yavaş yanıt uyarısı
> Site açık ama yavaşsa haberiniz olsun diye **Gelişmiş ayarlar → Yanıt süresi eşiği (ms)** alanını doldurun (ör. 2000). Son N başarılı kontrolün (**Ortalama penceresi**, varsayılan 3) ortalama yanıt süresi eşiği aşınca monitöre **Yavaş** rozeti gelir, bağlı kanallara “yavaş yanıt veriyor” bildirimi gider ve **Olaylar** sayfasında “Yavaş yanıt” türünde bir olay açılır; ortalama eşiğin %90 altına inince ile kapanır. Durum “Çalışıyor” kalır, uptime etkilenmez; monitör çalışmaz olursa yavaş yanıt olayı sessizce kapanıp normal kesinti olayı açılır.
>
> Sabit bir sayı seçmek zorsa **Olağandan yavaşlama (kat)** alanını kullanın (ör. 3): yanıt süresi, son 7 günün aynı saatindeki olağan değerinin (p95) bu katını aşınca aynı yavaş yanıt olayı açılır. **En az (ms)** çok hızlı hizmetlerde küçük dalgalanmaların alarm üretmesini önler. Taban saatlik özetten hesaplanır, ilk birkaç gün veri birikene kadar bu eşik devreye girmez; sabit eşikle birlikte kullanılırsa küçük olan geçerlidir. Olay nedeninde olağan değer ve katsayı yazar.

> [!TIP] Düzelme onayı
> Gidip gelen bir hizmette tek başarılı kontrolden sonra gelen “düzeldi” bildirimi erken olabilir. **Gelişmiş ayarlar → Düzelme onayı** alanına ek başarılı kontrol sayısını yazın (0-10, ör. 2): çalışmıyor durumdaki monitör bu kadar ek ardışık başarılı kontrol gelene kadar “Düzelme onaylanıyor (1/3)” iletisiyle tekrar deneniyor durumunda kalır, olay açık kalır ve bildirim gitmez; kontroller tekrar deneme aralığıyla yapılır. Arada bir kontrol başarısız olursa sayaç sıfırlanır. 0 (varsayılan) ilk başarılı kontrolde düzeldi sayar.

> [!TIP] Kararsızlık algılama
> Sık kesilip düzelen bir hizmet her değişimde bildirim yağdırmasın diye **Gelişmiş ayarlar → Kararsızlık eşiği** alanına bir değişim sayısı (3-20) ve **Kararsızlık penceresi** alanına dakika (5-1440, varsayılan 30) yazın. Pencere içinde bu kadar çalışmıyor/çalışıyor değişimi olursa monitör kararsız sayılır: olaylar yine açılıp kapanır ve olay geçmişine “Kararsız” kaydı düşer, ama kesinti, düzelme ve hatırlatma bildirimleri gitmez. Pencere boyunca hiç değişim olmazsa kararsızlık biter; son durum size en son bildirilenden farklıysa “Kararsızlık sona erdi (N durum değişimi)” iletisiyle tek bildirim gelir, aynıysa bildirim gitmez. 0 (varsayılan) kapalıdır. Durum bellekte tutulur; panel yeniden başlarsa sayım sıfırdan başlar.

### Monitör tipleri {#monitor-tipleri}

**Monitör tipi** seçicisinde 34 tip dört grupta toplanır:

| Grup | Tipler | Ne için |
|---|---|---|
| Web | HTTP(S), HTTP (çok adımlı), Sertifika şeffaflığı, Dış durum sayfası, Uptime Kuma durum sayfası, WordPress | Web siteleri ve API'ler, bağlı olunan hizmetlerin durum sayfaları; başlık, gövde, kimlik doğrulama, kelime ve JSON sorgusu kontrolü, SSL ve alan adı bitiş uyarısı |
| Ağ ve protokoller | TCP Port, UDP Port, Ping, DNS, TLS sertifikası, SMTP, IMAP, POP3, E-posta gidiş-dönüş, RBL kara liste, E-posta alan adı (SPF/DMARC/DKIM), Microsoft SNDS, NTP saat sunucusu, SFTP, SSH sunucu anahtarı, FTP / FTPS, WebSocket, gRPC, MQTT, Mosquitto, EMQX, RabbitMQ, Beanstalkd, Gearman, ClamAV, Rspamd, OpenVPN, Kafka, Kafka Connect, Redpanda, Centrifugo, SIP (OPTIONS), RADIUS, Oyun sunucusu, SNMP, dnsdist, Technitium DNS, mailcow, NetBird, MikroTik RouterOS, OpenWrt, FortiGate | Sunucular, portlar, alan adları, posta sunucuları, saat sunucuları, santraller, dosya aktarımı, mesaj kuyrukları, olay akışları ve ağ cihazları |
| Veritabanı | MySQL / MariaDB, PostgreSQL, Microsoft SQL Server, Redis, Memcached, MongoDB, Elasticsearch / OpenSearch, ZooKeeper, HashiCorp Vault / OpenBao, Consul, Nomad, CouchDB, Couchbase, PgBouncer, Pgpool-II, ProxySQL, MariaDB MaxScale, ArangoDB, YugabyteDB, etcd, NATS, ClickHouse, InfluxDB, Kapacitor, Patroni, CockroachDB, Apache Solr, Trino / Presto, ScyllaDB, Dgraph, Qdrant, Weaviate, Milvus, Apache Doris, Apache Pinot, ksqlDB, Quickwit, Vespa, Manticore Search | Veritabanına bağlanıp basit bir sorgu çalıştırır |
| Sistem ve sinyaller | Docker konteyner, Prometheus hedefleri, Prometheus Pushgateway, Alertmanager, Traefik, Caddy, Envoy, Kong Gateway, Tyk Gateway, Apache APISIX, Woodpecker CI, Woodpecker boru hattı sonucu, Drone derleme sonucu, Travis CI derleme sonucu, AppVeyor derleme sonucu, Semaphore CI boru hattı sonucu, Bitbucket Pipelines sonucu, GoCD boru hattı sonucu, Concourse iş sonucu, Argo Workflows son çalışma, CircleCI boru hattı sonucu, TeamCity, TeamCity derleme sonucu, Portainer, Rundeck, Camunda 8 / Zeebe, Mattermost, Zammad, Ollama, vLLM, NVIDIA Triton, Hugging Face TGI, LiteLLM, Langfuse, Unleash, OpenFGA, MLflow, Hasura, PocketBase, Directus, Paperless-ngx, Ory Kratos, BookStack, Chatwoot, Frigate NVR, Gatus, Coder, Healthchecks.io, Sonarr / Radarr (*arr), Plausible CE, Gotify, Gotenberg, VMware vCenter, Gitea / Forgejo, Graylog, Netdata, Glances, Scrutiny, changedetection.io, SABnzbd, Proxmox Backup Server, Beszel, Coolify, LibreNMS, Octopus Deploy, oVirt / OLVM, AWX / Ansible Automation Platform, Rancher, Veeam Backup & Replication, TrueNAS, OPNsense, UniFi Network, PRTG, Nagios XI, Zabbix, Icinga 2, Checkmk, Home Assistant, Unraid, OpenMediaVault, Synology DSM, Xen Orchestra, TP-Link Omada, JFrog Artifactory, Headscale, Tailscale, Wazuh, Nginx Proxy Manager, Grafana, Grafana Loki, Immich, Jellyfin, Emby, Plex, Kopia, UrBackup, Duplicati, Speedtest Tracker, Traccar, qBittorrent, Transmission, NZBGet, Bazarr, Matrix Synapse, Deluge, aria2, FlareSolverr, cPanel / WHM, Plesk, HestiaCP, DirectAdmin, GitHub Actions çalıştırıcıları, GitHub Actions iş akışı, GitHub Actions kuyruğu, Gitea / Forgejo Actions, GitLab çalıştırıcıları, Azure DevOps ajan havuzu, Azure Pipelines, Buildkite ajanları, Buildkite derleme sonucu, Bitrise derleme sonucu, Codemagic derleme sonucu, Bamboo derleme sonucu, Buddy.Works boru hattı sonucu, AWS CodePipeline sonucu, Google Cloud Build sonucu, Google Cloud Run hizmeti, GitLab boru hattı, Watchtower, authentik, Cloudflare Tunnel, Argo CD, Redash, OpenProject, Supabase, Listmonk, SonarQube, Prefect, n8n, Syncthing, AdGuard Home / Pi-hole, Nextcloud, Jenkins, Jenkins iş sonucu, Apache Airflow, Harbor, MinIO, SeaweedFS, Garage, Jitsi Videobridge, Keycloak, GitLab, Apache Tomcat, Sonatype Nexus, Logstash, Apache Flink, Apache Spark, Hadoop HDFS, Hadoop YARN, Apache NiFi, Fluentd, Apache Storm, Grafana Tempo, VictoriaMetrics vmalert, Celery, PowerDNS, BIND, Unbound, Sentry, Push, Gelen uyarı, Elle, Grup | Konteyner sağlığı; cron işlerinin düzenli sinyal göndermesi; Alertmanager/Grafana uyarılarının olaya dönüşmesi; birden çok monitörün tek durumda toplanması (grup "biri bile", "hepsi" ya da "%N'den fazlası çalışmıyorsa" kurallarıyla) |

#### Deneysel tipler {#deneysel}

Tip seçicide adının yanında **Deneysel** etiketi olan tipler gerçek servise karşı henüz denenmedi; yalnız servisin belgelenmiş yanıtlarını taklit eden test sunucularıyla doğrulandı. Çalışırlar, ama gerçek kurulumda beklenmedik bir yanıt biçimi yanlış sonuç verebilir; böyle bir durum görürseniz lütfen bildirin. Gerçek serviste denenen tip etiketini kaybeder. Güncel liste API'de de var: `GET /api/monitor-types` (`experimental` alanı).

Gerçek serviste denenmiş yeni tipler: `apisix`, `ct`, `dnsfilter`, `garage`, `nextcloud`, `pgbouncer`, `pgpool`, `proxysql`, `pushgateway`, `syncthing`, `trino`, `unbound`.

Deneysel tipler (85): <!-- deneysel-liste -->`amplify_job`, `aws_acm`, `aws_apprunner`, `aws_autoscaling`, `aws_backup`, `aws_batch`, `aws_beanstalk`, `aws_cloudformation`, `aws_cloudwatch`, `aws_codebuild`, `aws_codedeploy`, `aws_codepipeline`, `aws_config`, `aws_datasync`, `aws_dms`, `aws_dynamodb`, `aws_ec2_status`, `aws_ecs`, `aws_efs`, `aws_eks`, `aws_elasticache`, `aws_elb_targets`, `aws_emr`, `aws_firehose`, `aws_fsx`, `aws_glue`, `aws_kms`, `aws_lambda`, `aws_mq`, `aws_msk`, `aws_mwaa`, `aws_network_firewall`, `aws_rds`, `aws_rds_cluster`, `aws_redshift`, `aws_route53_health`, `aws_sagemaker`, `aws_secrets`, `aws_ses`, `aws_sqs`, `aws_stepfunctions`, `aws_storage_gateway`, `aws_tgw`, `aws_transfer`, `aws_vpn`, `aws_workspaces`, `azure_agents`, `bamboo_build`, `bitrise_build`, `buddy_pipeline`, `buildkite_agents`, `buildkite_build`, `cfpages_deploy`, `codemagic_build`, `cpanel`, `directadmin`, `doapp_deploy`, `flyio_machines`, `fortigate`, `gcp_cloudbuild`, `gcp_cloudrun`, `harness_pipeline`, `heroku_release`, `koyeb_deploy`, `netlify_deploy`, `northflank_build`, `octopus`, `omada`, `ovirt`, `prtg`, `railway_deploy`, `render_deploy`, `scalingo_deploy`, `semaphore_pipeline`, `snds`, `synology`, `tailscale`, `triton`, `unifi`, `unraid`, `upsun_activity`, `vcenter`, `veeam`, `vercel_deployment`, `xenorchestra`<!-- /deneysel-liste -->

**Windows tümleşik kimlik (NTLM):** HTTP(S) monitörünün gelişmiş ayarlarında **Kimlik doğrulama** alanını **NTLM (Windows)** yapın; kullanıcı adını `ALAN\kullanıcı` ya da `kullanıcı@alan` biçiminde yazın. IIS, Exchange (OWA/EWS) ve SharePoint gibi basic kimliği kapalı adresler için NTLMv2 el sıkışması yapılır; bu kipte istek HTTP/1.1 ile ve tek bağlantı üzerinden gider. İzleme için yalnız okuma yetkili ayrı bir hesap kullanın. Kerberos (Negotiate) desteklenmez.

**Push** monitörü ters yönde çalışır: Bekci bir yeri kontrol etmez, sizin cron işinizin ya da betiğinizin belirli aralıklarla kendisine haber vermesini bekler. Monitörü kaydettikten sonra size özel bir adres verilir; işiniz her çalıştığında bu adresi çağırır, çağrı gelmezse monitör **çalışmıyor** olur:

```bash
curl -fsS "https://⟦bekci.ornek.com⟧/api/push/⟦TOKEN⟧?status=up&msg=tamam&ping=120"
```

Hata bildirmek için `status=down` gönderin. İşiniz bazen gecikiyorsa (ör. 30 dakikalık yedek bazen 40 dakika sürüyorsa) formdaki **Tolerans (sn)** alanıyla beklenen aralığın üstüne ek süre tanıyın; monitör ancak aralık + tolerans dolunca çalışmıyor sayılır. Adres sızdıysa monitör formundaki **Adresi yenile** düğmesi yeni bir adres üretir; eski adres hemen geçersiz olur.

**Başladı / bitti ve çıkış kodu.** İş başlarken `/api/push/⟦TOKEN⟧/start` çağrılırsa, bitti sinyalinde çalışma süresi yanıt süresi (ms) olarak yazılır ve olay geçmişinde görünür; monitör ayrıntısında ortalama ve son çalışma süresi gösterilir, örnek komutlar push kartında kopyalanabilir. Betiğin çıkış kodunu doğrudan gönderebilirsiniz: `?exit=N` ya da `/api/push/⟦TOKEN⟧/N` (0 = çalışıyor, 1-255 = çalışmıyor, iletiye "çıkış kodu N" eklenir); `/fail` hata bildirir. Yollar Healthchecks.io ile uyumludur. Monitör formundaki **En uzun çalışma süresi (sn)** alanı (`max_runtime_sec`) doluysa `/start`tan sonra bu sürede bitti sinyali gelmezse monitör "iş bitmedi" ile çalışmıyor olur. Başlangıç zamanı bellekte tutulur; panel yeniden başlarsa o çalıştırmanın süresi ölçülmez.

```bash
curl -fsS "https://⟦bekci.ornek.com⟧/api/push/⟦TOKEN⟧/start"
./yedek.sh; curl -fsS "https://⟦bekci.ornek.com⟧/api/push/⟦TOKEN⟧/$?"
```

**Adla sinyal ve otomatik oluşturma.** **Ayarlar > Genel > Push anahtarı** kartında yönetici panel için tek bir anahtar üretir (düz hali yalnız bir kez gösterilir; panelde yalnız özeti tutulur). Sonra her iş kendi belirtecini bilmeden monitörün adıyla sinyal gönderebilir: `/api/push/k/⟦ANAHTAR⟧/⟦ad⟧`. Ad adreste küçük harf ve tireyle yazılır ("Gece Yedeği" -> `gece-yedegi`). `?create=1` eklenirse o adda push monitörü yoksa oluşturulur (aralık 1 gün, tolerans 1 saat, varsayılan bildirim kanalları; en çok 1000 push monitörü); zamanlamayı sonra formdan değiştirebilirsiniz. `/start`, `/fail` ve `/N` çıkış kodu yolları burada da geçerlidir. Yanlış anahtar 404, aynı ada denk gelen birden çok monitör 409 döner. Anahtar silinince adla sinyal kapanır, belirteçli adresler çalışmaya devam eder.

```bash
./yedek.sh; curl -fsS -m 10 --retry 3 "https://⟦bekci.ornek.com⟧/api/push/k/⟦ANAHTAR⟧/gece-yedegi/$??create=1"
```

**İşin çıktısını gönderin.** Sinyali `POST` ile gönderirseniz gövdenin ilk 10 KB'ı monitörün **son çıktısı** olarak saklanır ve monitör ayrıntısında **Son çıktı** kartında görünür; daha uzun gövde kesilir, geçersiz UTF-8 ve denetim karakterleri (satır sonu ve sekme dışında) temizlenir. Çıktı bir "çalışmıyor" sinyaliyle (`/fail` ya da sıfırdan farklı çıkış kodu) gelirse olay kaydına da eklenir; olay ayrıntısında hata anındaki çıktıyı görürsünüz. Gövdesiz istek ya da `GET` önceki çıktıyı korur. Olay kayıtlarındaki çıktılar **Ayarlar → Genel** altındaki **İstek/yanıt kaydı (gün)** süresi kadar tutulur.

```bash
./yedek.sh > /tmp/yedek.log 2>&1; curl -fsS -m 10 --data-binary @/tmp/yedek.log "https://⟦bekci.ornek.com⟧/api/push/⟦TOKEN⟧/$?"
```

**Çıktıda anahtar sözcük.** Monitör formundaki **Gövdede hata sözcüğü** (`body_keyword_down`) doluysa ve başarılı sinyalin `POST` gövdesi bu sözcüğü içeriyorsa sinyal hata sayılır (ör. betik 0 ile çıksa da çıktıda `ERROR` varsa). **Gövdede beklenen sözcük** (`body_keyword_up`) doluysa gövde bu sözcüğü içermeli; içermiyorsa ya da sinyal gövdesiz (`GET`) geldiyse hata sayılır. Arama büyük/küçük harfe duyarsızdır ve gövdenin ilk 10 KB'ında yapılır; hata sinyali (`/fail`, sıfırdan farklı çıkış kodu) her durumda hatadır.

**Belirli saatlerde çalışan işler (cron).** Her gece 02:00'de çalışan bir yedek gibi işlerde **Zamanlama** alanından **Cron (belirli saatlerde)** seçin ve **Cron ifadesi** yazın (beş alan: dakika saat ayın-günü ay haftanın-günü; ör. `0 2 * * *`). **Saat dilimi** boşsa `Europe/Istanbul` kullanılır. Form sonraki beklenen zamanları gösterir. Her sinyalden sonra sıradaki cron zamanı + tolerans geçince monitör “sinyal gelmedi” der; bir çalıştırma kaçarsa bir sonraki zamana kadar çalışmıyor kalır.

#### E-postadan sinyal {#eposta-sinyal}

Yalnız e-posta gönderebilen cihaz ve yazılımlar (yedekleme yazılımı, NAS, yönlendirici, UPS) işi bitince bir adrese posta atar. Bekci gelen postayı kendisi okumaz; bir e-posta yönlendirme hizmeti postayı push adresine `POST` olarak iletir. Konu ya da gövdede hata sözcüğü varsa `?status=down` eklenir, gövde de **son çıktı** olarak saklanır (yukarıda).

**Cloudflare Email Routing + Worker.** Alan adınız Cloudflare'deyse: **Email > Email Routing** açılır, **Email Workers** altında aşağıdaki Worker oluşturulur, push adresi Worker'a gizli değişken olarak verilir (`wrangler secret put PUSH_URL`, değer `https://⟦bekci.ornek.com⟧/api/push/⟦TOKEN⟧`), sonra **Routing rules** altında tahmin edilmesi zor bir adres (ör. `yedek-7f3k9@⟦ornek.com⟧`) bu Worker'a yönlendirilir. Cihazın bildirim adresine bu adresi yazın.

```js
export default {
  async email(message, env) {
    // İsteğe bağlı: yalnız bilinen göndericiden kabul et
    // if (message.from !== "nas@ornek.com") return message.setReject("izin yok");
    const konu = message.headers.get("subject") || "";
    const govde = (await new Response(message.raw).text()).slice(0, 10000);
    const hata = /fail|error|hata|başarısız|basarisiz/i.test(konu + "\n" + govde);
    const url = new URL(env.PUSH_URL);
    url.searchParams.set("msg", konu.slice(0, 200));
    if (hata) url.searchParams.set("status", "down");
    await fetch(url, { method: "POST", body: konu + "\n\n" + govde });
  },
};
```

Sözcük listesini cihazınızın ilettiği metne göre değiştirin (ör. yalnız konuya bakmak için `govde`yi düzenli ifadeden çıkarın). Başarı postası hiç gelmezse monitör push aralığı + tolerans dolunca "sinyal gelmedi" der; zamanlamayı cihazın gönderim saatine göre **Cron** ile kurmak en doğrusudur.

**Mailgun Inbound (alternatif).** Mailgun'da alan adı için gelen posta açıksa **Receiving > Routes** altında iki kural kurun: önce öncelik 0 ile `match_header("subject", "(?i).*(fail|error|hata).*")` ifadesine `forward("https://⟦bekci.ornek.com⟧/api/push/⟦TOKEN⟧?status=down")` ve `stop()`, sonra öncelik 1 ile `match_recipient("yedek-7f3k9@⟦ornek.com⟧")` ifadesine `forward("https://⟦bekci.ornek.com⟧/api/push/⟦TOKEN⟧")`. Mailgun postayı form verisi olarak gönderir; son çıktı kartında ham form alanları görünür. SendGrid Inbound Parse da aynı yolla kullanılabilir, ancak orada tek adres tanımlanır; hata ayrımı gerekiyorsa Cloudflare Worker yolunu seçin.

**Güvenlik.** E-postada gönderen adresi kolayca taklit edilir. Yönlendirme adresini belirteç gibi gizli tutun ve tahmin edilemez seçin; sahte bir "başarılı" posta gerçek bir hatayı gizleyebilir. Push belirteci sızarsa monitör formunda yenileyip Worker değişkenini güncelleyin.

#### HTTP yanıt başlıkları ve süre sınırı {#http-baslik}

HTTP(S) monitöründe **Gelişmiş ayarlar → Yanıt başlıkları ve süre** bölümünde en çok 10 başlık koşulu tanımlayabilirsiniz: başlık adı, koşul (**Var**, **Eşittir**, **İçerir**, **Düzenli ifade**) ve beklenen değer. Her koşul sağlanmalıdır; başlık yoksa ya da uymazsa monitör çalışmıyor sayılır. Örnek: `Strict-Transport-Security` için **Düzenli ifade** `max-age=\d{7,}` ile HSTS süresinin kısalmadığını izlersiniz.

**Yanıt süresi sınırı (ms)** doluysa yanıt bu süreden geç geldiğinde monitör **çalışmıyor** olur (0 = sınır yok). Bu, durumu “Çalışıyor” bırakıp yalnız uyarı veren **Yanıt süresi eşiği**nden (yavaş yanıt) ayrıdır.

> [!NOTE]
> Bu iki alan kontrol noktası ajanlarının da güncel sürümde olmasını ister; eski sürümdeki ajan yeni alanları yok sayar.

#### Sayfa içeriği değişti {#icerik-degisti}

HTTP(S) monitöründe **İçerik kontrolü** altındaki **Sayfa içeriği değişince bildir** açılırsa Bekci her başarılı yanıtın gövdesinin özetini (SHA-256) saklar; özet önceki kontrolden farklıysa monitörün kanallarına bir kez **Sayfa içeriği değişti** bildirimi gider. Bildirimde önceki ve yeni içeriğin kısa bir parçası yer alır. Monitör durumu ve çalışma oranı etkilenmez; kanal süzgecinde tür **Sayfa içeriği değişti** olarak seçilebilir. Monitör ayrıntısındaki **Sayfa içeriği** kartı son değişikliğin zamanını ve önceki ile şimdiki parçayı gösterir.

**İzlenecek kısım** alanına düzenli ifade yazarsanız tüm gövde yerine ilk eşleşme (ifadede grup varsa ilk grup) karşılaştırılır; ör. `<h1>(.*?)</h1>` yalnız başlığı izler. Eşleşme yoksa o kontrolde karşılaştırma yapılmaz. İlk kontrol ve ifade değişikliği yeni taban alır, bildirim göndermez; bakım sırasında taban güncellenir ama bildirim gitmez.

> [!WARNING]
> Saat, oturum belirteci, reklam ya da rastgele kimlik içeren dinamik sayfalarda tüm gövde her kontrolde değişir ve her seferinde bildirim gider. Bu sayfalarda yalnız izlemek istediğiniz kısmı ifadeyle seçin.

#### SSL sertifikası değişti {#sertifika-degisti}

HTTP(S) monitöründe **Sertifika değişince** seçimiyle sunucunun sunduğu sertifikanın SHA-256 parmak izi izlenir. **Yalnız beklenmeyen değişiklikte** seçilirse yeni sertifikayı veren kuruluş öncekinden farklıysa ya da eski sertifikanın bitmesine 30 günden çok varken değiştiyse bildirim gider; olağan yenileme (aynı veren, bitişe 30 günden az) sessiz kalır. **Her yeni sertifikada** yenilemeler de bildirilir. Bildirimde önceki ve yeni sertifikanın vereni, bitiş tarihi ve parmak izinin başı yer alır; kanal süzgecinde tür **Sayfa içeriği değişti** ile birlikte seçilir.

İlk görülen sertifika taban olur. Son 5 sertifika saklanır: CDN'in farklı kenarları farklı sertifika sunarsa bunlardan biri yeniden geldiğinde bildirim gitmez. Değişiklik yalnız ana sunucunun kendi kontrolünde denetlenir (kontrol noktaları parmak izi göndermez); bakım sırasında denetlenmez.

#### Prometheus metrik eşiği {#prometheus}

HTTP(S) monitöründe **İçerik kontrolü** olarak **Prometheus** seçilirse adres bir `/metrics` ucu olmalıdır (Prometheus ya da OpenMetrics metin biçimi; node_exporter, uygulamanızın kendi ucu vb.). **Metrik seçici** bir metrik adı ve isteğe bağlı etiketlerdir, ör. `up{job="api"}`, `queue_depth`, `http_requests_total{code="500",path!="/health"}`; etiketlerde yalnız `=` ve `!=` kullanılır. Seçiciye uyan her seri koşulu (`==`, `!=`, `>`, `>=`, `<`, `<=` ve sayı) sağlamalıdır; uyan seri yoksa ya da biri sağlamazsa monitör çalışmıyor sayılır ve iletide kaç serinin tutmadığı yazar (okunan değer iletiye yazılmaz). Sayaçlar (`_total`) sürekli arttığı için eşik denetimine göstergeler (gauge) daha uygundur. İç ağ adresine giden Prometheus denetimini yalnız yönetici ekleyebilir.

#### Önbelleği atla {#onbellek}

CDN ya da önbellek arkasındaki bir site çöktüğünde önbellek bir süre eski sayfayı vermeye devam edebilir ve monitör yanlışlıkla çalışıyor görünür. HTTP(S) monitöründe **Önbelleği atla** açılırsa her istekte adrese rastgele bir `_bekci` sorgu parametresi eklenir (ör. `?_bekci=3f9a...`) ve `Cache-Control: no-cache` ile `Pragma: no-cache` başlıkları gönderilir (bu başlıkları kendiniz verdiyseniz sizinki kalır). Bilinmeyen sorgu parametresini reddeden uçlarda kapalı bırakın.

#### GraphQL {#graphql}

HTTP(S) monitöründe **HTTP isteği** altında gövde yerine **GraphQL** seçilirse sorgu ve isteğe bağlı değişkenler (JSON nesnesi, ör. `{"id": "api"}`) `POST` ve `{"query", "variables"}` JSON gövdesiyle gönderilir; metot POST'a sabitlenir. GraphQL sunucuları hatayı çoğu zaman HTTP 200 ile döndürdüğü için yanıt kabul edilen kodda olsa da `errors[]` doluysa (iletide ilk hata) ya da `data` yoksa monitör çalışmıyor sayılır. Sonucu ayrıca **JSON** içerik kontrolüyle denetleyebilirsiniz, ör. `data.health.status` `==` `ok`. İç ağ adresine giden GraphQL monitörünü, anahtar kelime ve JSON denetimi gibi, yalnız yönetici ekleyebilir.

#### HTTP (çok adımlı) {#http-adimli}

Giriş yapıp belirteç alan, sonra bu belirteçle korumalı bir uca giden API akışlarını tek monitörde denetler. **Monitör tipi** olarak **HTTP (çok adımlı)** seçin ve en çok 10 adım ekleyin. Adımlar sırayla, aynı bağlantı ve çerezlerle çalışır; ilk başarısız adımda durulur. Her adımın kendi yöntemi, adresi, başlıkları, gövdesi ve **Doğrulama** bölümü (kabul edilen kodlar, aranacak metin, JSON sorgusu, yanıt başlığı koşulları, süre sınırı) vardır.

**Değişken çek** bölümüyle bir adımın yanıtından değer alırsınız: **JSON yolu** (`data.token`), **Başlık** (`Location`) ya da **Düzenli ifade** (ilk yakalama grubu). Değer bulunamazsa adım başarısız sayılır. Sonraki adımlarda adres, başlık ve gövde içinde `{{token}}` diye kullanılır; adreslerde değer kaçışlanır, ham değer için `{{raw:token}}` yazın. Parola ve API anahtarlarını **Gizli değerler** bölümüne ekleyip `{{secret.ad}}` ile kullanın. Örnek:

| Adım | İstek | Değişken |
|---|---|---|
| giriş | `POST https://api.ornek.com/login`, gövde `{"user":"izleme","pass":"{{secret.parola}}"}` | `token` = JSON yolu `data.token` |
| profil | `GET https://api.ornek.com/me`, başlık `Authorization: Bearer {{token}}` | |

İleti başarılıda adım sayısı ve toplam süreyi, başarısızda düşen adımı gösterir (ör. `Adım 2/2 'profil': 401 Unauthorized`). Olay ayrıntısındaki **Adımlar** kartında her adımın kodu ve süresi görünür. Kaydetmeden önce **Şimdi dene** düğmesi akışı bir kez çalıştırır; sonuç saklanmaz, bildirim gitmez.

Gizli değerler, çekilen değişkenler ve adım başlık/gövdeleri kayıtta, iletilerde ve olay ayrıntısında gizlenir. Kayıtlı bir monitörde bir adımın adresindeki ana makineyi, adım adlarını ya da sırasını değiştirirseniz gizli değerleri yeniden girmeniz istenir (sırlar başka sunucuya taşınmaz). En küçük kontrol aralığı 60 sn'dir; zaman aşımı tüm akış için geçerlidir. Bu tip kontrol noktası ajanlarının da güncel sürümde olmasını ister; eski ajana iş gönderilmez. Mobil uygulamada adımlar düzenlenmez, yalnız web panelinde.

#### IP sürümü {#ip-surumu}

**Ping** monitörü varsayılan olarak yalnız hiç yanıt gelmezse çalışmıyor sayılır. **Kayıp sınırı (%)** girilirse paket kaybı bu yüzdeyi aştığında, **Gidiş-dönüş sınırı (ms)** girilirse ortalama süre bunu aştığında da çalışmıyor sayılır (ör. 5 paket, %40 sınır: 3 paket kaybolunca). 0 sınırı kapatır.

HTTP(S), TCP Port, Ping ve TLS sertifikası monitörlerinde **IP sürümü** alanı **Otomatik**, **IPv4** ya da **IPv6** olabilir. IPv4 ya da IPv6 seçilirse ad yalnız o sürüme çözülür ve bağlantı onunla kurulur. Çift yığınlı bir sunucuda iki yolu ayrı izlemek için aynı hedefe biri IPv4, biri IPv6 iki monitör ekleyin; böylece yalnız IPv6 yolu bozulduğunda da haberiniz olur.

#### TLS sağlığı {#tls-sagligi}

TLS sertifikası monitöründe **Gelişmiş** altındaki **En düşük TLS sürümü** TLS 1.2 ya da TLS 1.3 seçilirse Bekci her kontrolde ayrıca daha eski bir sürümle el sıkışmayı dener; sunucu kabul ederse monitör çalışmıyor sayılır ve ileti kabul edilen sürümü söyler (ör. "Sunucu TLS 1.1 kabul ediyor"). Sertifika doğrulanamadığında sunucu yayımcı (ara) sertifikasını göndermiyorsa ileti genel SSL hatası yerine **Ara sertifika eksik** der ve varsa sertifikadaki AIA adresini gösterir: tarayıcıların bir kısmı bu eksiği kendisi tamamlar, posta istemcileri ve çoğu uygulama tamamlamaz; sunucu yapılandırmasına tam zinciri (fullchain) ekleyin.

**İptal durumunu denetle (OCSP)** açılırsa Bekci sertifikanın yayımcısı tarafından iptal edilip edilmediğine bakar: sunucu el sıkışmada OCSP yanıtını zımbalıyorsa (OCSP stapling) onu kullanır, yoksa sertifikadaki OCSP yanıtçısına sorar. Sertifika iptal edilmişse monitör çalışmıyor sayılır ("Sertifika iptal edilmiş (OCSP, tarih)"). Yanıtçıya ulaşılamazsa ya da sertifikada OCSP adresi yoksa durum değişmez, iletiye "OCSP denetlenemedi" notu düşülür. Yanıtçı iç ağ adresindeyse yerel ağ kısıtı ona da uygulanır. Bazı sertifika yayımcıları (ör. Let's Encrypt) OCSP hizmetini kapattığı için bu sertifikalarda not görülmesi olağandır.

#### RBL kara liste {#rbl}

Posta sunucunuzun IP adresinin DNS kara listelerine (DNSBL) girip girmediğini izler. **IP adresi ya da alan adı** alanına IP yazarsanız o adres, alan adı yazarsanız alan adının A kaydı ve MX sunucularının IPv4 adresleri denetlenir. **Kara listeler** boşsa 14 yaygın liste kullanılır (Spamhaus, SpamCop, Barracuda, UCEPROTECT 1 vb.); kendi listenizi her satıra bir tane yazarak verebilirsiniz. Herhangi bir listede görünürse monitör çalışmıyor olur ve ileti hangi listede olduğunu söyler.

Bulgu vermeyen her listeye ayrıca `127.0.0.2` test adresi sorulur (RFC 5782: çalışan her kara liste bu adresi listeler). Test adresini listelemeyen liste iletide “sorgulanamayan” olarak görünür ve temiz sayılmaz; hiçbir liste doğrulanamazsa monitör çalışmıyor olur. Kendi listenizi yazıyorsanız test kaydı olduğundan emin olun.

> [!WARNING]
> Spamhaus, 1.1.1.1 ya da 8.8.8.8 gibi açık çözücülerden gelen sorguları yanıtlamaz; bu durumda sonuç “sorgulanamadı” olur, yanlışlıkla temiz sayılmaz. **DNS çözücü** alanını boş bırakın (sunucunun kendi çözücüsü) ya da kendi çözücünüzü yazın. Liste işletmecileri sık sorguyu engellediği için kontrol aralığı en az 1 saattir.

#### PostgreSQL replikasyonu {#pg-replikasyon}

PostgreSQL izleyicisinin gelişmiş ayarlarında iki replikasyon denetimi vardır (ikisi birlikte seçilemez, 0 = kapalı):

- **Replika gecikme sınırı (sn)**: izlenen sunucu replika olmalıdır. Gecikme `now() - pg_last_xact_replay_timestamp()` ile ölçülür; alınan ve oynatılan WAL aynıysa (birincilde yazma yoksa) gecikme 0 sayılır. Sınır aşılırsa, sunucu birincile yükseltilmişse ya da replika henüz hiç işlem oynatmadıysa izleyici çalışmıyor olur. İleti gecikmeyi gösterir (`Sorgu başarılı (1 satır); replika gecikmesi 2 sn`).
- **En az akıştaki replika**: izlenen sunucu birincil olmalı ve `pg_stat_replication` içinde en az bu kadar `streaming` durumunda replika bulunmalıdır. Bu görünüm durumu yalnız yetkili kullanıcıya gösterir; izleme kullanıcısına `GRANT pg_monitor TO <kullanıcı>;` verin (verilmezse ileti bunu söyler).

#### PostgreSQL bağlantı ve uzun işlem {#pg-baglanti}

Gelişmiş ayarlardaki eşikler replikasyon denetimiyle birlikte de kullanılabilir (0 = kapalı):

- **Bağlantı yüzdesi sınırı (%)**: `pg_stat_activity` içindeki istemci bağlantılarının `max_connections` değerine oranı bu yüzdeyi aşarsa izleyici çalışmıyor olur. İleti sayıyı gösterir (`bağlantı 42/100 (%42)`).
- **En uzun açık işlem sınırı (sn)**: izleyicinin kendi bağlantısı dışındaki en eski açık işlem (`idle in transaction` dahil) bu süreyi aşarsa izleyici çalışmıyor olur. Uzun açık işlem VACUUM'u durdurur ve kilit tutar. Başka kullanıcıların işlemlerini görmek için izleme kullanıcısına `GRANT pg_monitor TO <kullanıcı>;` verin; görünmeyen bağlantı varsa ileti bunu söyler.
- **XID yaşı sınırı (%)**: en yaşlı veritabanının `age(datfrozenxid)` değeri işlem kimliği sarma sınırının (2^31, yaklaşık 2,1 milyar) bu yüzdesini aşarsa izleyici çalışmıyor olur. Sınıra yaklaşan PostgreSQL yazmayı durdurur; autovacuum geride kaldığında erken uyarı verir. İleti yüzdeyi ve veritabanı adını gösterir (`XID yaşı %12.4 (app)`); ek yetki gerekmez. Başlangıç için 50 önerilir.

#### Redis rolü ve bellek {#redis-rol}

Redis izleyicisinin gelişmiş ayarlarındaki **Replikasyon ve bellek** bölümünde:

- **Beklenen rol**: Master ya da Replika. Sunucunun `INFO replication` rolü farklıysa (ör. failover sonrası replika master oldu) izleyici çalışmıyor olur. Replika seçilirse `master_link_status` `up` olmalıdır; bağlantı koptuysa ileti kaç saniyedir koptuğunu gösterir.
- **Bellek eşiği (%)**: `used_memory` değeri `maxmemory` sınırının (sınır yoksa sistem belleğinin) bu yüzdesini aşarsa izleyici çalışmıyor olur. İleti doluluğu gösterir (`PONG; master, 2 replika; bellek %41`).

ACL kullanıcısı kullanıyorsanız `INFO` için `+info` izni verin.

**Kuyruk uzunluğu**: **Anahtar kontrolü** bölümünde bir anahtar ve **Uzunluk sınırı** girilirse izleyici anahtarın türüne bakar (`TYPE`) ve öğe sayısını okur: liste `LLEN`, stream `XLEN`, sıralı küme `ZCARD`, küme `SCARD`, hash `HLEN`. Sayı sınırı aşarsa izleyici çalışmıyor olur (ör. Sidekiq, Celery, BullMQ kuyruğu birikiyor). Anahtar yoksa uzunluk 0 sayılır; düz metin anahtar ölçülemez ve izleyici çalışmıyor olur. Bu durumda beklenen değer denetlenmez. ACL kullanıcısına `+type +llen +xlen +zcard +scard +hlen` ve anahtar deseni (`~queue:*`) izni yeterlidir.

**Küme ve Sentinel**: aynı gelişmiş bölümde **Küme durumunu denetle** açılırsa izleyici `CLUSTER INFO` okur; `cluster_state` `ok` değilse ya da başarısız slot (`cluster_slots_fail`) varsa çalışmıyor olur (`PONG; küme ok, 6 düğüm, 16384 slot`). Küme kipinde veritabanı indeksi 0 olmalıdır; sunucu küme kipinde değilse ileti bunu söyler. **Sentinel asıl adı** girilirse adres bir Sentinel olmalıdır (genelde port 26379): izleyici `SENTINEL MASTER <ad>` sorar; asıl sunucu `s_down` ya da `o_down` işaretliyse, Sentinel ona bağlanamıyorsa ya da görünen Sentinel sayısı (`num-other-sentinels` + 1) `quorum` değerinin altındaysa (failover yapılamaz) çalışmıyor olur. Sentinel kipinde anahtar, rol ve bellek denetimleri yapılmaz. ACL kullanıcısına küme için `+cluster|info`, Sentinel için `+sentinel|master` izni yeterlidir.

#### MongoDB replika seti {#mongo-replika}

MongoDB izleyicisinin gelişmiş ayarlarındaki **Replika seti** bölümünde:

- **Beklenen rol**: Birincil ya da İkincil. `hello` ile bağlanılan sunucunun rolü farklıysa (ör. seçim sonrası birincil değişti) ya da sunucu bir replika setinde değilse izleyici çalışmıyor olur. Tek bir üyeyi izlemek için URI'ye `directConnection=true` ekleyin (`mongodb://izleme:parola@db2:27017/?directConnection=true`).
- **Üye sağlığı denetimi**: `replSetGetStatus` ile birincil olmalı; erişilemeyen ya da PRIMARY/SECONDARY/ARBITER dışındaki (RECOVERING, STARTUP2 gibi) üye sayısı **Sağlıksız üye sınırı**nı aşarsa izleyici çalışmıyor olur. İleti sorunlu üyeleri adlarıyla gösterir.
- **Replika gecikme sınırı (sn)**: birincil ile en geri ikincil arasındaki `optimeDate` farkı bu sınırı aşarsa izleyici çalışmıyor olur; üye sağlığı denetimini de açar. İleti özeti gösterir (`Ping başarılı; primary; 3 üye, 0 sağlıksız, gecikme 0 sn`).

İzleme kullanıcısına durum okuma yetkisi verin: `db.getSiblingDB("admin").grantRolesToUser("izleme", ["clusterMonitor"])`.

#### MySQL/MariaDB replikasyonu {#mysql-replikasyon}

MySQL / MariaDB izleyicisinin gelişmiş ayarlarında:

- **Replika denetimi**: izlenen sunucu replika olmalıdır. `SHOW REPLICA STATUS` (eski sürümlerde `SHOW SLAVE STATUS`) boşsa, ya da herhangi bir kanalda IO veya SQL iş parçacığı `Yes` değilse izleyici çalışmıyor olur; `Last_IO_Error` / `Last_SQL_Error` iletiye eklenir. İzleme kullanıcısına `GRANT REPLICATION CLIENT ON *.* TO '<kullanıcı>'@'%';` verin (MariaDB 10.5+: `REPLICA MONITOR`).
- **Replika gecikme sınırı (sn)**: doluysa replika denetimi de açılır; `Seconds_Behind_Source` bu sınırı aşarsa ya da `NULL` ise (bağlantı kopuk) izleyici çalışmıyor olur. İleti gecikmeyi gösterir (`Sorgu başarılı (1 satır); replika gecikmesi 0 sn`).
- **Galera küme denetimi** (MariaDB Galera, Percona XtraDB Cluster): `SHOW GLOBAL STATUS LIKE 'wsrep\_%'` ile düğüm birincil bileşende (`wsrep_cluster_status = Primary`), hazır (`wsrep_ready = ON`) ve eşitlenmiş (`wsrep_local_state_comment = Synced`) olmalıdır; SST veren (`Donor/Desynced`) ya da kümeden ayrılmış düğüm çalışmıyor sayılır. Galera'sız sunucuda izleyici "Galera kümesinde değil" iletisiyle çalışmıyor olur. Ek yetki gerekmez.
- **Galera küme boyutu alt sınırı**: doluysa Galera denetimi de açılır; `wsrep_cluster_size` bu sayıdan küçükse (düğüm düştü) izleyici çalışmıyor olur. İleti boyutu gösterir (`Galera eşitlenmiş, küme boyutu 3`).

#### E-posta alan adı (SPF/DMARC/DKIM/MTA-STS/BIMI) {#mailauth}

Posta gönderen alan adınızın kimlik doğrulama kayıtlarını izler; posta göndermez, yalnız DNS okur. **Alan adı** alanına `ornek.com` yazın. Denetlenenler:

- **SPF**: tek bir `v=spf1` kaydı olmalı; `include` ve `redirect` zinciri izlenir ve DNS arama sayısı (include, a, mx, ptr, exists, redirect) 10'u geçerse sorun sayılır (alıcılar o zaman SPF'yi hata kabul eder). `+all` herkese izin verdiği için sorundur; döngü ve SPF kaydı olmayan include da yakalanır.
- **DMARC**: `_dmarc.ornek.com` altında tek bir `v=DMARC1` kaydı ve geçerli `p=` politikası. **DMARC p=none ise çalışmıyor say** açıksa izleme kipi de sorun sayılır; kapalıyken yalnız iletide görünür. Alt alan adında kayıt yoksa kuruluş alan adının kaydı geçerlidir (`posta.ornek.com` için `ornek.com`; varsa `sp=` politikası) ve iletide `DMARC p=reject (ornek.com)` diye görünür.
- **DKIM**: **DKIM seçicileri** alanına yazılan her seçici için `<seçici>._domainkey.ornek.com` kaydında dolu bir `p=` anahtarı (boş `p=` iptal edilmiş anahtardır). Seçici adı gelen bir postanın `DKIM-Signature` başlığındaki `s=` değeridir (Google Workspace `google`, Microsoft 365 `selector1`/`selector2`).
- **MX**: en az bir MX kaydı; posta almayan gönderim alt alan adlarında **Yalnız gönderim** ile kapatılır.
- **MTA-STS** (isteğe bağlı, **MTA-STS denetle**): `_mta-sts.ornek.com` altında tek bir `v=STSv1; id=...` kaydı ve `https://mta-sts.ornek.com/.well-known/mta-sts.txt` politika dosyası (geçerli sertifika, yönlendirme yok, `text/plain`). Politikada `version: STSv1`, `mode` (enforce, testing, none), `max_age` ve en az bir `mx` satırı olmalı; her MX kaydı bir `mx` desenine uymalı (`*.ornek.com` yalnız tek etiketi karşılar). **Yalnız mode=enforce kabul et** açıksa testing ve none da sorun sayılır.
- **TLS-RPT** (isteğe bağlı, **TLS-RPT denetle**): `_smtp._tls.ornek.com` altında tek bir `v=TLSRPTv1` kaydı ve `mailto:` ya da `https:` ile başlayan `rua=` adresleri.
- **BIMI** (isteğe bağlı, **BIMI denetle**): `default._bimi.ornek.com` (ya da **BIMI seçicisi** ile verilen ad) altında tek bir `v=BIMI1` kaydı. `l=` logosu https üzerinden `image/svg+xml` olarak, en çok 32 KB ve SVG Tiny PS (`baseProfile="tiny-ps"`) biçiminde gelmeli; `a=` doluysa VMC/CMC sertifikası https üzerinden PEM olarak okunur. **VMC zorunlu** açıkken `a=` olmayan kayıt çalışmıyor sayılır. BIMI için DMARC `p=quarantine` ya da `p=reject` olmalı. Sertifikanın imza zinciri ve logoyla eşleşmesi denetlenmez.

Bir sorun bulunursa monitör çalışmıyor olur ve ileti tüm bulguları sayar (`SPF 10 DNS arama sınırını aşıyor (12); DMARC kaydı yok`). Kayıtlar seyrek değiştiği için kontrol aralığı en az 1 saattir.

#### Sertifika şeffaflığı {#ct}

Alan adınıza yeni bir TLS sertifikası verildiğinde haber verir. Her sertifika yayınlanmadan önce herkese açık sertifika şeffaflığı (CT) günlüklerine yazılır; Bekci bu günlükleri crt.sh dizini üzerinden okur. Böylece sizin dışınızda (eski bir sağlayıcı, ele geçirilmiş bir DNS hesabı ya da başka bir ekip) alınan sertifikaları fark edersiniz. **Alan adı** alanına `ornek.com` yazın; **Alt alan adlarını da izle** açıkken `www.ornek.com`, `api.ornek.com` gibi adlar da sayılır. Süresi dolmuş sertifikalar dikkate alınmaz.

- **Yeni sertifika çıkınca bildir**: ilk kontrol yalnız tabanı kaydeder; sonra en yeni sertifika değişince bir kez bildirim gider (eski ve yeni sertifikanın adı, sağlayıcısı ve tarihi), monitör durumu değişmez. Otomatik yenilenen sertifikalarda her yenilemede bir bildirim beklenir. Bildirim, kanalın "Sayfa içeriği, DNS kaydı ya da sertifika değişti" olayı açıksa gider.
- **İzin verilen sağlayıcılar**: satır başına bir ad (`Let's Encrypt`, `DigiCert`); sağlayıcı adında geçmesi yeter. Doluysa listede olmayan bir sağlayıcının geçerli sertifikası bulunduğu sürece monitör çalışmıyor olur ve ileti o sertifikaları sayar.

crt.sh ücretsiz ve anahtarsızdır ama sık sık yavaşlar; ulaşılamadığında monitör çalışıyor kalır, iletide "denetim atlandı" notu görünür ve karşılaştırma yapılmaz. Bekci dışarıya yalnız alan adını gönderir. Kontrol aralığı en az 1 saattir; CT günlüklerine yazılan sertifika crt.sh'de genelde birkaç dakika ile birkaç saat içinde görünür.

#### Dış durum sayfası {#dis-durum-sayfasi}

Bağlı olduğunuz bir hizmetin (GitHub, Cloudflare, ödeme sağlayıcınız) kendi durum sayfasını izler; kesinti sizin tarafınızda mı onlarda mı, ilk bakışta görünür. Atlassian Statuspage biçimindeki `/api/v2/summary.json` okunur; Bekci durum sayfaları da bu biçimi verir. **Durum sayfası adresi** alanına sayfanın kökünü (`https://www.githubstatus.com`) ya da tam `summary.json` adresini yazın. **Bileşen** boşsa sayfanın genel göstergesine (none, minor, major, critical) bakılır; doluysa yalnız o bileşenin durumuna (adı sayfadaki gibi, büyük/küçük harf fark etmez). Aynı ad birden çok grupta geçiyorsa en kötü durum alınır; tek birini izlemek için `Grup / Bileşen` yazın. Bileşende performans düşüşü küçük, kısmi kesinti büyük, tam kesinti kritik sayılır; bakım çalışıyor sayılır. **Çalışmıyor sayılacağı düzey** (varsayılan büyük sorun) ve üstü kesinti açar; altındaki sorunlar ve sayfadaki açık olayların adları iletide görünür. Bileşen bulunamazsa ya da yanıt Statuspage biçiminde değilse monitör çalışmıyor olur. Yanıt en çok 1 MiB okunur, kontrol aralığı en az 5 dakikadır.

#### Uptime Kuma durum sayfası {#kuma-status}

Bir Uptime Kuma kurulumunun genel durum sayfasındaki izleyicilere bakar (ör. başka bir ekibin ya da müşterinin Kuma'sı). Her denetimde kimliksiz `GET /api/status-page/heartbeat/<kısa ad>` okunur ve her izleyicinin en yeni kalp atışı alınır; adlar `GET /api/status-page/<kısa ad>` ucundan gelir. **Uptime Kuma adresi** alanına kökü (`https://kuma.ornek.com`) ve **Durum sayfası kısa adı**nı yazın ya da sayfanın tam adresini (`https://kuma.ornek.com/status/ana-sayfa`) yapıştırın; kısa ad oradan alınır. Son durumu çalışmıyor olan izleyici sayısı **İzin verilen çalışmayan** değerini (varsayılan 0) aşarsa monitör çalışmıyor olur ve ilk 5 izleyici Kuma iletisiyle birlikte iletiye yazılır. Bekleyen (pending) izleyiciler iletiye yazılır, **Bekleyeni çalışmıyor say** açıksa çalışmıyor sayılır; bakımdakiler sayılmaz. **İzleyici adı süzgeci** (virgülle, sonda `*` önek) yalnız uyan izleyicileri sayar; uyan izleyici yoksa monitör çalışmıyor olur. Bulunamayan kısa ad (404), sonucu olan izleyicisi bulunmayan sayfa ve Kuma olmayan yanıt da çalışmıyor sayılır. Kuma bu uçta duraklatmayı bildirmez: duraklatılmış izleyici son durumuyla sayılır. Yönlendirme izlenmez.

#### Microsoft SNDS {#snds}

Outlook.com/Hotmail'in posta sunucularınızı engelleyip engellemediğini ve gönderen IP itibarını Microsoft SNDS (Smart Network Data Services) üzerinden izler. Önce IP aralıklarınızı SNDS hesabınıza bağlayın, sonra SNDS'de **Automated Data Access** sayfasından erişim anahtarını alıp **Erişim anahtarı** alanına yazın (anahtar gizli saklanır). Bekci her turda iki şeye bakar: Microsoft'un engellediği IP aralıkları ve son günün süzgeç sonucu (yeşil, sarı, kırmızı). Engellenen bir aralık ya da kırmızı sonuç varsa monitör çalışmıyor olur; sarı sonuç iletide görünür, **Sarı sonuçta çalışmıyor say** açıksa o da çalışmıyor sayılır. **Yalnız bu IP'ler** alanına adres ya da aralık (203.0.113.0/24) yazarsanız yalnız onlar değerlendirilir. İletide IP'nin yanında `[şikayet oranı / tuzak isabeti]` yazar. SNDS verileri günde bir yenilendiği için kontrol aralığı en az 1 saattir.

#### NTP saat sunucusu {#ntp}

NTP sunucusuna (UDP 123) SNTP isteği gönderir, yanıttaki saatin farkını ve stratum değerini ölçer. **Saat farkı sınırı (ms)** varsayılan 500'dür; aşılırsa monitör çalışmıyor olur. **Stratum sınırı** doluysa (1-15) stratum bundan büyükken de çalışmıyor sayılır; 0 denetlemez. Sunucu isteği reddederse (KoD) ya da kendi saati eşitlenmemişse (alarm durumu, ya da boş, `INIT` veya `STEP` kodlu stratum 0) da çalışmıyor sayılır.

> [!NOTE]
> Fark, monitörü çalıştıran makinenin saatine göre ölçülür. Bekci'nin ya da kontrol noktasının kendi saati kaymışsa iyi bir NTP sunucusu da sınırı aşmış görünür; önce o makinede `timedatectl` ile eşitlemeyi denetleyin.

#### IMAP ve POP3 {#imap-pop3}

**IMAP** ve **POP3** posta kutusu sunucusuna bağlanır, karşılamayı ve yetenek listesini (IMAP `CAPABILITY`, POP3 `CAPA`) okur. **Güvenlik** alanı **TLS (doğrudan)** (IMAP 993, POP3 995), **STARTTLS** (IMAP 143; POP3'te STLS, 110) ya da **Yok (düz bağlantı)** olabilir; TLS kullanıldığında sertifikanın bitiş tarihi de izlenir. **Kullanıcı adı** doluysa giriş denenir (IMAP `LOGIN`, POP3 `USER`/`PASS`); posta okunmaz, kutu seçilmez. Boşsa yalnız sunucunun yanıt verdiğine bakılır. Parola kayıtta gizlenir ve ekranda gösterilmez. Giriş için ayrı, salt okunur bir posta hesabı kullanmanızı öneririz.

#### SFTP ve FTP / FTPS {#sftp-ftp}

**SFTP** sunucuya SSH ile bağlanır, parola ya da **Özel anahtar** (OpenSSH ya da PKCS#8, gerekirse **Anahtar parolası**) ile giriş yapıp SFTP alt sistemini açar. **Denetlenecek yol** doluysa o dosya ya da klasör var olmalıdır; gecelik yedek dosyasının oluştuğunu izlemek için kullanışlıdır. **Sunucu anahtarı (SHA256)** doluysa sunucunun anahtarı bu parmak izine eşit olmalıdır; boş bırakırsanız ilk kontrolün iletisinde parmak izi görünür, oradan kopyalayıp yapıştırın. Sunucunun birden çok anahtarı varsa (ed25519, ecdsa, rsa) herhangi birinin parmak izi olur. Parola, yalnız klavye etkileşimli (PAM) giriş kabul eden sunucularda da çalışır; tek kullanımlık kod isteyen hesap kullanılamaz. Anahtar değişirse monitör çalışmıyor olur.

**FTP / FTPS** FTP sunucusuna bağlanıp giriş yapar. **Güvenlik** alanı **Yok (düz FTP)**, **Açık TLS (AUTH TLS)** ya da **Örtük TLS (FTPS)** olabilir; örtük TLS genelde 990 portundadır. Kullanıcı adı boşsa anonim giriş denenir. **Denetlenecek yol** doluysa varlığına yalnız denetim kanalında (MLST, yoksa SIZE, yoksa CWD) bakılır; veri bağlantısı açılmaz, bu yüzden pasif kipe ve güvenlik duvarında ek porta gerek yoktur.

Parola ve özel anahtar kaydedildikten sonra formda gizli tutulur.

#### SSH sunucu anahtarı {#ssh}

**SSH sunucu anahtarı** giriş yapmadan çalışır: sunucuyla SSH el sıkışmasını yapar, sunucu anahtarını alır ve kimlik doğrulamaya geçmeden bağlantıyı kapatır. Kullanıcı adı ya da parola gerekmez, sunucu günlüğüne başarısız giriş düşmez. **Beklenen sunucu anahtarı (SHA256)** doluysa sunucunun sunduğu anahtar bu parmak izlerinden biri olmalıdır (anahtar yenilemesi sırasında eskisini ve yenisini virgülle birlikte yazabilirsiniz); başka bir anahtar gelirse monitör çalışmıyor olur ve iletide yeni parmak izi görünür. Boş bırakırsanız kontrol iletisinde parmak izi ve anahtar türü görünür; oradan kopyalayıp sabitleyin. Sunucuda parmak izini görmek için: `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`. Sunucunun birden çok anahtarı varsa (ed25519, ecdsa, rsa) herhangi birinin parmak izi olur; listedekilerden biri sunucuda bulunduğu sürece monitör çalışır. Bekci önce ed25519'u ister, tutmazsa öbür türleri ayrı bağlantılarla sorar. Yeni OpenSSH sürümleri giriş yapmadan kapanan bağlantıları aynı adresten çok sık görürse adresi geçici olarak reddeder; bu durum iletide yazar, gerekirse Bekci'nin adresini `PerSourcePenaltyExemptList` ayarına ekleyin.

**Gelişmiş ayarlar → Sürüm satırında aranan** doluysa sunucunun sürüm satırı (ör. `SSH-2.0-OpenSSH_9.6p1 Ubuntu-3ubuntu13`) bu ifadeyi içermelidir; büyük-küçük harf duyarlıdır. Bir güncellemeden sonra sürümün beklenen olduğunu ya da bağlantı noktasının arkasında hâlâ SSH sunucusu çalıştığını izlemek için kullanılır.

#### UDP port {#udp}

Hedefe tek bir UDP paketi gönderir. UDP bağlantısız olduğundan port ancak bir yanıtla doğrulanır. **Gönderilecek veri** boşsa boş bir paket gider; birçok hizmet yalnız kendi protokolündeki isteğe yanıt verdiği için gerekirse o isteği yazın, ikili veri için **Veri onaltılık** seçeneğini açın (ör. `0d 0a`). **Beklenen metin** doluysa yanıtta bu metin geçmelidir.

**Yanıt bekle** açıkken (varsayılan) süre içinde yanıt gelmezse monitör çalışmıyor olur. Syslog gibi hiç yanıt vermeyen hizmetlerde bu seçeneği kapatın: o zaman sessizlik çalışıyor sayılır ve yalnız "port erişilemez" ya da (Linux'ta çalışan kontrol noktasında) "makineye ulaşılamıyor" bildirimi gelirse monitör çalışmıyor olur. Güvenlik duvarı ICMP'yi süzüyorsa kapalı port da çalışıyor görünür; bu kipte sonuç "açık ya da süzülmüş" olarak okunmalıdır.

#### SIP (OPTIONS) {#sip}

Santral ya da SIP sağlayıcısına SIP `OPTIONS` isteği gönderir. **Taşıma** UDP, TCP ya da TLS olabilir; port boşsa UDP/TCP için 5060, TLS için 5061 kullanılır. Kendinden imzalı sertifikada **Sertifika doğrulamasını atla** seçeneğini açın.

Her SIP yanıtı sunucunun ayakta olduğunu gösterir; 5xx ve 6xx yanıtlar çalışmıyor sayılır. Çoğu santral kimliksiz `OPTIONS` isteğine 401 ya da 403 döner; bu da sunucunun yanıt verdiğini gösterdiği için varsayılan olarak çalışıyor sayılır. **Yalnız 2xx yanıt kabul et** açıksa bu yanıtlar da çalışmıyor sayılır. UDP'de yanıt gelmezse istek zaman aşımına kadar yinelenir (0,5 sn, 1 sn, 2 sn, sonra 4 sn arayla), tek kayıp paket kesinti sayılmaz. Yanıt kodu ve süresi iletiye yazılır.

#### RADIUS {#radius}

RADIUS sunucusuna (FreeRADIUS, Windows NPS, ISP AAA) UDP üzerinden `Access-Request` gönderir; port boşsa 1812 kullanılır. **Paylaşılan sır** zorunludur ve sunucuda bu kontrol noktasının IP adresi için açılmış istemci (NAS) kaydındaki sırla aynı olmalıdır. İstek `Message-Authenticator` taşır (RFC 3579), yanıt sırla doğrulanır; sır yanlışsa çoğu sunucu yanıt vermez ve monitör "yanıt gelmedi" ile çalışmıyor olur.

**Çalışıyor sayılan yanıt** varsayılan olarak her doğrulanmış yanıttır: Access-Reject de sunucunun ayakta olduğunu gösterir, bu yüzden kullanıcı adı boşsa `bekci-probe` ile denenir. Kimlik doğrulamanın tamamını (ör. arkadaki LDAP/AD bağlantısını) izlemek için gerçek bir deneme hesabı girip **Yalnız Access-Accept** seçin; parola PAP ile gizlenerek gönderilir ve kayıtta maskelenir. UDP paketi kaybolursa istek 2 sn arayla yeniden gönderilir.

#### LDAP / Active Directory {#ldap}

LDAP sunucusuna (Active Directory etki alanı denetleyicisi, OpenLDAP, FreeIPA) TCP ile bağlanıp LDAPv3 **simple bind** yapar. Port boşsa 389, LDAPS seçiliyse 636 kullanılır; AD genel kataloğu için 3268/3269 girilebilir. **Güvenlik**: düz, StartTLS (389 üzerinde şifrelemeye geçiş) ya da LDAPS (baştan TLS). Sertifika doğrulanır; iç CA kullanıyorsanız "Sertifika doğrulamasını atla" seçilebilir. TLS kullanıldığında sertifikanın bitiş tarihi de izlenir.

**Bağlanma DN'si** boşsa anonim bind yapılır (çoğu AD anonim bind'e izin verir ama arama yaptırmaz). Doluysa parola zorunludur (parolasız DN bind'ini bazı sunucular kimliği sınamadan kabul eder); DN ve parolayla bağlanılır; AD'de `kullanici@ornek.com` biçimi de olur. Bind reddedilirse sunucunun sonuç kodu iletiye yazılır, ör. `invalidCredentials (49)` ya da AD'de süresi dolmuş parola için `80090308: ... data 532`. Parola kayıtta maskelenir; açık ağda gitmemesi için StartTLS ya da LDAPS kullanın ve izleme için yetkisiz ayrı bir hesap açın.

**Aranacak temel DN** verilirse bind sonrası o kayıt aranır (yalnız kaydın kendisi, öznitelik okunmaz). Kayıt dönmezse ya da arama hata verirse (ör. `noSuchObject (32)`) monitör çalışmıyor olur; bu, dizin veritabanının gerçekten yanıt verdiğini de sınar.

#### E-posta gidiş-dönüş {#eposta-gidis-donus}

Her denetimde **Gönderim (SMTP)** bölümündeki sunucu üzerinden **Gönderen adres**ten **Alıcı adres**e küçük bir deneme iletisi gönderilir (konu `Bekci gidis-donus ...`, `Auto-Submitted: auto-generated` başlıklı). Ardından **Alıcı posta kutusu (IMAP)** bölümündeki kutuya giriş yapılır, ileti konusundan aranır (ilk aramalar sık, sonra 3 sn arayla) ve bulununca silinir. İleti monitörün zaman aşımı içinde kutuya ulaşmazsa monitör çalışmıyor olur; yanıt süresi iletinin ulaşma süresidir (ör. `İleti 4.2 sn'de ulaştı`). Böylece gönderim, kuyruk, istenmeyen posta süzgeci ve teslim tek denetimde sınanır.

- SMTP için STARTTLS (587), TLS (465) ya da kimliksiz düz bağlantı (alıcının MX sunucusuna 25) seçilebilir; SMTP parolası şifresiz bağlantıda gönderilmez. Giriş PLAIN ile, sunucu yalnız LOGIN sunuyorsa (Exchange, Microsoft 365) LOGIN ile yapılır.
- IMAP kullanıcı adı ve parolası zorunludur; IMAP girişi ileti gönderilmeden önce denenir, yanlış parolada kutuya ileti birikmez. **Klasör** boşsa `INBOX`.
- Her tur bir ileti gönderdiği için en kısa aralık 5 dakikadır; zaman aşımını 60 sn ya da üstü yapın. Bu iş için ayrı bir izleme posta kutusu kullanın. Geç gelip kalan eski deneme iletileri bir gün sonra kendiliğinden silinir.
- Parolalar maskeli saklanır; sunucu adresi, port, güvenlik ya da kullanıcı adı değişirse parolalar yeniden girilmelidir.

#### Oyun sunucusu {#oyun-sunucusu}

**Protokol** olarak **Minecraft (Java)** seçilirse sunucuya Minecraft'ın kendi durum sorgusu (Server List Ping, TCP, port boşsa 25565) gider; **Steam / Source (A2S)** seçilirse Valve'ın `A2S_INFO` sorgusu (UDP, port boşsa 27015) gider. Counter-Strike 2, Rust, ARK, Valheim, Garry's Mod gibi Steam altyapılı sunucular A2S'yi yanıtlar; Steam için oyun portu değil **sorgu portu** girilir (çoğu oyunda aynıdır, Rust ve ARK gibi oyunlarda ayrıdır). A2S meydan okuması (challenge) desteklenir, UDP paketi kaybolursa istek 2 sn arayla yeniden gönderilir.

Sunucu adresine `oyun.ornek.com:25570` biçiminde port da yazılabilir; adresteki port geçerli olur. Minecraft'ta port 25565 ise önce alan adının `_minecraft._tcp` SRV kaydına bakılır ve oyun istemcisi gibi kayıttaki sunucuya bağlanılır.

Sunucu yanıt verirse monitör çalışıyor olur; ileti sunucu adını, haritayı (Minecraft'ta sürümü) ve oyuncu sayısını yazar (ör. `Sunucum (de_dust2): 7/24 oyuncu`). Gelişmiş ayarlardaki **En az oyuncu** doluysa oyuncu sayısı bu sınırın altına düşünce de monitör çalışmıyor olur; sunucu açık ama kimse bağlanamıyorsa (ör. oturum sunucusu sorunu) bunu yakalamak içindir. Minecraft Bedrock sürümü ve parçalı gelen A2S yanıtları desteklenmez.

#### RabbitMQ {#rabbitmq}

RabbitMQ'nun yönetim eklentisinin HTTP API'sini kullanır; AMQP bağlantısı açılmaz. **Yönetim adresi** eklentinin adresidir (ör. `http://mq.ornek.com:15672`, HTTPS de olur). Her kontrolde önce kümenin bellek ve disk alarmlarına bakılır; alarm varsa monitör çalışmıyor olur. Ardından sürüm ve toplam mesaj sayısı iletiye yazılır.

**Kuyruk** doluysa o kuyruk da denetlenir (**Sanal sunucu (vhost)** boşsa `/`): kuyruk yoksa ya da çalışır durumda değilse, **En çok mesaj** aşılırsa ya da tüketici sayısı **En az tüketici** değerinin altına düşerse monitör çalışmıyor olur. İki sınırdaki 0 denetlemez.

Yönetici hesabı kullanmayın; yalnızca okuma yetkili bir kullanıcı yeterlidir:

```bash
rabbitmqctl add_user bekci 'guclu-bir-parola'
rabbitmqctl set_user_tags bekci monitoring
rabbitmqctl set_permissions -p / bekci '' '' ''
```

`monitoring` etiketi alarm ve genel bakış uçlarını açar; boş izinler kuyruğa mesaj yazmayı ve okumayı engeller. Kullanıcı adı ya da parola yanlışsa ileti bunu ayrıca belirtir.

#### Elasticsearch / OpenSearch {#elasticsearch}

Kümenin `/_cluster/health` ucunu okur; Elasticsearch 7/8/9 ve OpenSearch ile uyumludur. **Küme adresi** herhangi bir düğümün HTTP adresidir (ör. `https://es.ornek.com:9200`; Elasticsearch 8 varsayılan olarak kendi imzalı sertifikayla HTTPS kullanır, gerekirse Gelişmiş ayarlardan sertifika doğrulamasını kapatın). İletide küme adı, durum, düğüm sayısı ve atanmamış parça sayısı görünür.

Durum **kırmızı** ise (birincil parça eksik, veri okunamıyor) monitör çalışmıyor olur. **Sarı** (kopya parçalar yerleşmemiş) de varsayılan olarak sorundur; tek düğümlü kümelerde kopyalar hiç yerleşmeyeceği için **Sarı durumu kabul et** seçilebilir. Gelişmiş ayarlardaki **En çok atanmamış parça** ve **En az düğüm** doluysa bunlar da denetlenir (0 denetlemez).

Kimlik için kullanıcı adı + parola ya da kodlanmış **API anahtarı** kullanılır (ikisi birlikte olmaz). Yalnız küme sağlığını okuyabilen bir rol yeterlidir:

```bash
curl -u elastic -X POST "https://es.ornek.com:9200/_security/api_key" \
  -H 'Content-Type: application/json' \
  -d '{"name":"bekci","role_descriptors":{"bekci":{"cluster":["monitor"]}}}'
```

Yanıttaki `encoded` değerini **API anahtarı** alanına yazın. OpenSearch'te güvenlik eklentisiyle `cluster_monitor` yetkili bir kullanıcı yeterlidir. Kimlik yanlışsa ya da yetki eksikse ileti bunu ayrıca belirtir.

#### Memcached {#memcached}

Sunucuya TCP ile bağlanır (varsayılan port 11211) ve düz metin `stats` komutunu gönderir; yanıt gelmezse ya da memcached protokolüne uymazsa monitör çalışmıyor olur. İletide sürüm, açık bağlantı sayısı ve isabet oranı görünür. Gelişmiş ayarlarda üç isteğe bağlı eşik vardır (0 denetlemez):

- **En az isabet oranı (%)**: iki denetim arasındaki `get_hits / (get_hits + get_misses)`; en az 100 istek yoksa açılıştan beri olan değer kullanılır, o da 100'ün altındaysa denetlenmez.
- **Dakikada en çok çıkarma**: bellek dolduğu için çıkarılan nesne (`evictions`) artışı; ilk denetimde ve memcached yeniden başladıktan sonraki ilk denetimde değerlendirilmez.
- **En çok bağlantı doluluğu (%)**: `curr_connections / max_connections`.

Kimlik doğrulama (SASL, ikili protokol) desteklenmez; memcached'i yalnız iç ağda dinletin ve Bekci'yi ya da ajanı o ağdan bağlayın.

#### ZooKeeper {#zookeeper}

Sunucuya TCP ile bağlanır (varsayılan port 2181) ve dört harfli `mntr` komutunu gönderir; izinli değilse `srvr` komutuna geçer (ZooKeeper 3.5 ve sonrasında `4lw.commands.whitelist` varsayılan olarak yalnız `srvr` içerir). Yanıt gelmezse, protokole uymazsa ya da sunucu "not currently serving requests" derse (kümede çoğunluk yok) monitör çalışmıyor olur. İletide sürüm, rol ve bekleyen istek sayısı, lider ise takipçi sayısı görünür. Gelişmiş ayarlarda (0 ya da boş denetlemez):

- **Beklenen rol**: `leader`, `follower` ya da `standalone`; rol farklıysa çalışmıyor (follower observer rolünü de kabul eder). Lider seçiminin bir düğümde kalmasını beklemeyin; küme için her düğüme ayrı monitör açıp rolü boş bırakmak daha sağlamdır.
- **En çok bekleyen istek**: `zk_outstanding_requests` (srvr'de `Outstanding`).
- **En az takipçi (liderde)**: sunucu lider ise `zk_synced_followers`; `mntr` izinli değilse bu eşik çalışmıyor iletisi verir. İzin için `zoo.cfg` içine `4lw.commands.whitelist=srvr,mntr,ruok` ekleyin.

#### ClamAV {#clamav}

clamd hizmetinin TCP soketine bağlanır (varsayılan port 3310, `clamd.conf` içinde `TCPSocket`) ve `VERSION` komutunu gönderir; yanıt gelmezse ya da protokole uymazsa monitör çalışmıyor olur. İletide motor sürümü ve imza veritabanı sürümü görünür. clamd kimlik doğrulaması desteklemez; portu yalnız iç ağa açın (`TCPAddr`):

- **İmza yaşı sınırı (saat)**: imza veritabanının tarihi bu kadar saatten eskiyse çalışmıyor sayılır; freshclam güncellemiyor demektir (varsayılan 48). Tarih clamd sunucusunun yerel saatiyle yazılır ve saat dilimi bilinmez; birkaç saatlik sapma olabilir. 0 denetlemez. clamd 1.5 ve sonrasında `EnableVersionCommand no` ise yaş okunamaz: sınır verilmişse çalışmıyor sayılır ve ileti bunu söyler, sınır 0 ise hizmet `PING` ile denetlenir.
- **EICAR deneme taraması**: her denetimde zararsız EICAR deneme dizisi `INSTREAM` ile taranır; `FOUND` dönmezse çalışmıyor sayılır. Hizmetin yanıt vermesinin yanında imzaların gerçekten yüklendiğini ve taramanın çalıştığını doğrular. Diske dosya yazılmaz.

#### OpenVPN {#openvpn}

OpenVPN yönetim arayüzüne TCP ile bağlanır (varsayılan port 7505; sunucu ayarında `management 127.0.0.1 7505 /etc/openvpn/yonetim.pass` gibi bir satır gerekir) ve `state` ile `status 3` komutlarını gönderir. Tünel `CONNECTED` değilse (istemcide `RECONNECTING`, `WAIT`, `AUTH`) monitör çalışmıyor olur. Yönetim arayüzü aynı anda tek bağlantı kabul eder; Bekci komutlardan sonra `quit` ile hemen çıkar. Arayüzü başka bir araç açık tutuyorsa yanıt gelmez ve ileti bunu söyler. Unix soketi desteklenmez. Parola şifresiz gönderilir; arayüzü yalnız iç ağa açın:

- **Parola**: `management` satırındaki parola dosyasının ilk satırı; dosya yoksa boş bırakın. Arayüz parola isterken boşsa ya da parola yanlışsa ileti bunu söyler.
- **En az / en çok bağlı istemci**: sunucu kipinde `CLIENT_LIST` satırları sayılır; sayı sınırların dışındaysa çalışmıyor sayılır (0 kapalı).
- **Bağlı olması gereken istemciler**: virgülle ayrılmış Common Name listesi (ör. şube yönlendiricileri); biri bağlı değilse ileti adını söyler.
- İstemci kipindeki bir OpenVPN'de (`status 3` içinde `CLIENT_LIST` yok) yalnız tünel durumu denetlenir ve iletide uzak sunucu adresi görünür; istemci sınırları verilmişse çalışmıyor sayılır.

#### Healthchecks.io {#healthchecks}

Her denetimde Healthchecks.io sunucusundan `GET /api/v3/checks/` okunur ve **API anahtarı** `X-Api-Key` başlığıyla gönderilir (Proje Ayarları > API Access; salt okunur anahtar yeter). Adres bulutta `https://healthchecks.io`, kendi barındırılan kurulumda sunucunun adresidir. Durumu `down` olan denetimlerin sayısı **En çok çalışmayan denetim** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır; ilk beş denetimin adı iletiye yazılır.

- **Denetimler**: isteğe bağlı, virgülle ad ya da slug (büyük/küçük harf duyarsız); sonda `*` önek demektir, ör. `yedek-*`.
- **Etiketler**: isteğe bağlı, boşlukla; yalnız bu etiketlerin hepsini taşıyan denetimler sayılır. Süzgece hiç denetim uymazsa da çalışmıyor sayılır.
- Duraklatılmış (`paused`) denetimler sayılmaz. Ek süredeki (`grace`) denetimler iletiye yazılır; **Süre aşımında çalışmıyor say** açıksa çalışmayan sayılır.
- Anahtar yanlışsa (HTTP 401) ileti bunu söyler; yönlendirmeler izlenmez.

#### Coder {#coder}

Her denetimde Coder sunucusundan `GET /api/v2/debug/health` okunur (`force=true` ile, çünkü Coder raporu 10 dakika önbellekte tutar) ve **Oturum belirteci** `Coder-Session-Token` başlığıyla gönderilir; sağlık raporu yalnız Owner rolüne açıktır (belirteç: `coder tokens create`). `access_url`, `database`, `pubsub`, `derp`, `websocket`, `workspace_proxy` ve `provisioner_daemons` bölümlerinden biri `error` düzeyindeyse ya da sağlıksızsa çalışmıyor sayılır; ileti bölüm adını ve ilk hatayı içerir. `warning` düzeyindeki bölümler iletiye yazılır, **Uyarıda çalışmıyor say** açıksa çalışmıyor sayılır.

- **Yok sayılan bölümler**: isteğe bağlı, virgülle bölüm adları (ör. çalışma alanı vekili kullanmıyorsanız `workspace_proxy`). Panelde susturulan (dismissed) bölümler sayılmaz.
- Belirteç yanlışsa HTTP 401, Owner değilse HTTP 403 iletiye yazılır; yönlendirmeler izlenmez.

#### NetBird {#netbird}

Her denetimde NetBird yönetim API'sinden `GET /api/peers` okunur ve **Erişim belirteci** (kişisel erişim belirteci, PAT) `Authorization: Token` başlığıyla gönderilir; adres bulutta `https://api.netbird.io`, kendi barındırılan kurulumda yönetim sunucusunun adresidir (panodan kopyalanan sayfa adresi de olur). `connected` değeri false olan eşlerin sayısı **En çok çevrim dışı eş** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır; ilk beş çevrim dışı eşin adı iletiye yazılır.

- **Eşler**: isteğe bağlı, virgülle eş adları (büyük/küçük harf duyarsız); sonda `*` önek demektir, ör. `sunucu-*`. Ad ya da makine adı eşleşir.
- **Grup**: isteğe bağlı; yalnız bu NetBird grubundaki eşler sayılır. Süzgece hiç eş uymazsa da çalışmıyor sayılır.
- Belirteç için bir **hizmet kullanıcısı** açın; `User` rolü bütün eşleri görmeye yeter. Olağan bir kullanıcının kişisel belirteci yalnız o kullanıcının eşlerini, pano kısıtlıysa hiçbirini görür ve NetBird bunu hata olarak bildirmez: ilkinde görünmeyen eşler sayılmaz, ikincisinde izleyici çalışmıyor sayılır ve ileti nedeni yazar.
- Kapanan ya da bağlantısını kesen eş NetBird'de birkaç saniyede çevrim dışı görünür. Donan ya da ağı aniden kopan makineyi NetBird dakikalarca bağlı gösterebilir; böyle bir sunucuyu ayrıca ping ya da sunucu ajanıyla izleyin.
- Belirteç yanlışsa (HTTP 401) ileti bunu söyler; yönlendirmeler izlenmez.

#### dnsdist {#dnsdist}

Her denetimde dnsdist web sunucusundan (`setWebserverConfig`, ör. 8083) `GET /api/v1/servers/localhost` okunur ve `X-API-Key` başlığıyla **API anahtarı** gönderilir. Arka uç sunuculardan durumu `down` olanların (sağlık denetimi `DOWN` ya da elle `down`) sayısı **En çok çalışmayan sunucu** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır; ileti ilk sunucuların adını içerir.

- **Havuz**: girilirse yalnız o havuzdaki sunucular sayılır; havuzda (havuz boşsa dnsdist'in tamamında) hiç sunucu yoksa da çalışmıyor sayılır.
- Anahtar yanlışsa (HTTP 401) ileti bunu söyler. Yönlendirmeler izlenmez; web sunucusunu yalnız iç ağa açın (`acl`).

#### Rspamd {#rspamd}

Rspamd denetleyicisinden (`worker-controller`, varsayılan port 11334) `/stat` okunur; yanıt alınamazsa ya da Rspamd gibi görünmezse monitör çalışmıyor olur. İletide sürüm, taranan ileti sayısı ve reddedilen yüzdesi görünür. **Parola** `local.d/worker-controller.inc` içindeki `password` değeridir (salt okunur parola yeterli, `enable_password` gerekmez) ve `Password` başlığıyla gönderilir; panelin adresi `secure_ip` listesindeyse boş bırakılabilir. Parolasız erişim reddedilirse (HTTP 401/403) ileti bunu söyler.

- **Reddedilen oranı sınırı** (formda %50, 0 kapalı): iki denetim arasında taranan iletilerin `reject` eylemi yüzdesi bunu aşarsa çalışmıyor sayılır; yanlış pozitif dalgasını ya da bozuk bir kuralı yakalar. Rspamd toplamları yeniden başlayınca da koruduğu için ilk denetimde (panel yeniden başladığında da) oran yalnız gösterilir, sınırla karşılaştırılmaz. Sayaçlar sıfırlanmışsa sıfırlamadan sonraki iletiler değerlendirilir.
- **En az taranan ileti** (formda 20): bundan az ileti taranmışsa oran değerlendirilmez; az trafikli sunucuda tek reddedilen ileti olay açmaz.

#### Gearman {#gearman}

gearmand yönetim protokolüyle TCP üzerinden bağlanır (varsayılan port 4730), `version` ve `status` komutlarını gönderir; yanıt gelmezse ya da protokole uymazsa monitör çalışmıyor olur. İletide sürüm, işlev sayısı, bekleyen ve çalışan iş ile işçi sayıları görünür. Bekleyen iş `status` çıktısındaki toplam iş eksi çalışan iştir. Yönetim protokolü kimlik doğrulaması desteklemez; portu yalnız iç ağa açın (0 denetlemez):

- **İşlevler**: virgülle ayrılmış işlev adları; sınırlar işlev başına uygulanır. Sunucunun bilmediği işlev çalışmıyor sayılır (işlev ilk işçi kaydolana ya da ilk iş gelene kadar yoktur). Boşsa tüm işlevler kullanılır.
- **En az işçi** (formda 1): işlevin bağlı işçi sayısı bunun altındaysa çalışmıyor sayılır. İşlev verilmemişse yalnız işçisi kalmamış ve iş bekleyen işlev yakalanır.
- **Bekleyen iş sınırı**: sırada bekleyen iş bu sayıya ulaşırsa çalışmıyor sayılır; işlev verilmemişse tüm işlevlerin toplamına uygulanır.

#### Beanstalkd {#beanstalkd}

Sunucuya TCP ile bağlanır (varsayılan port 11300) ve `stats` komutunu gönderir; yanıt gelmezse ya da protokole uymazsa monitör çalışmıyor olur. Sunucu boşaltma (draining, `SIGUSR1`) kipindeyse yeni iş kabul etmediği için çalışmıyor sayılır. İletide sürüm ile hazır, işlemde ve gömülü iş sayıları görünür. Beanstalkd kimlik doğrulaması desteklemez; portu yalnız iç ağa açın (0 denetlemez):

- **Tüpler**: virgülle ayrılmış tüp adları; her tüp için `stats-tube` okunur ve sınırlar tüp başına uygulanır. Sunucuda olmayan tüp çalışmıyor sayılır (tüp ilk iş eklenene ya da bir işçi izleyene kadar yoktur). Boşsa sunucunun toplamı kullanılır.
- **Hazır iş sınırı**: `current-jobs-ready` bu sayıya ulaşırsa çalışmıyor sayılır; işçiler kuyruğa yetişemiyor demektir.
- **Gömülü iş sınırı**: `current-jobs-buried` bu sayıya ulaşırsa çalışmıyor sayılır; işçinin `bury` ile kenara ayırdığı başarısız işleri yakalar. 1 yazarsanız tek gömülü iş bile bildirim üretir.

#### HashiCorp Vault / OpenBao {#vault}

Düğümün kimliksiz sağlık ucunu (`/v1/sys/health`) okur; belirteç gerekmez. **Vault adresi** yalnız şema, ad ve bağlantı noktasıdır (ör. `https://vault.example.com:8200`). Vault durumu HTTP koduyla da bildirir (429 yedek, 503 mühürlü, 501 başlatılmamış); Bekci kararı yanıt gövdesinden verir:

- Başlatılmamış ya da mühürlü (sealed) sunucu her zaman çalışmıyor sayılır. İleti sürüm ve rolü gösterir.
- Yedek (standby), başarım yedeği ve DR ikincil düğümler varsayılan olarak çalışıyor sayılır.
- **Etkin düğüm olmalı** açıksa yanıt veren düğüm etkin değilse çalışmıyor sayılır. Yük dengeleyici adresini izlerken açın; tek tek düğümleri izlerken kapalı bırakın.

#### etcd {#etcd}

`/health` ucunu okur: `health` değeri `true` değilse (lider yok, NOSPACE gibi bir alarm var) monitör çalışmıyor sayılır ve ileti etcd'nin bildirdiği sebebi gösterir. **etcd adresi** yalnız şema, ad ve bağlantı noktasıdır (ör. `https://etcd1.example.com:2379`); her üye için ayrı monitör açın.

- **Metrikleri de denetle**: `/metrics` ucu da okunur; `etcd_server_has_leader` 0 ise çalışmıyor sayılır.
- **Lider değişimi sınırı**: iki denetim arasında `etcd_server_leader_changes_seen_total` bu sınırdan çok artarsa çalışmıyor sayılır (0: denetlenmez). Sayaç üye yeniden başlayınca sıfırlanır; bu düşüş kesinti sayılmaz.
- **Veritabanı doluluk sınırı (%)**: `etcd_mvcc_db_total_size_in_bytes` boyutu `etcd_server_quota_backend_bytes` kotasının bu yüzdesini aşarsa çalışmıyor sayılır (0: denetlenmez). Kota dolunca etcd yazmayı durdurur; bu sınır sıkıştırma ve birleştirme (defrag) için önceden uyarır.
- **İstemci sertifikası**: `--client-cert-auth` açık kümede gelişmiş ayarlarda istemci sertifikası, özel anahtar ve gerekirse kök sertifika (CA) girilir. Özel anahtar gizli alan olarak saklanır.

#### NATS {#nats}

Sunucunun izleme portundaki `/healthz` ucunu okur: yanıt `ok` değilse (JetStream meta lideriyle bağ kurmamış, sunucu kapanıyor) monitör çalışmıyor sayılır ve ileti NATS'in bildirdiği sebebi gösterir. `/healthz` olmayan eski sürümlerde (2.7 öncesi) yalnız `/varz` okunur. **İzleme adresi** yalnız şema, ad ve bağlantı noktasıdır (ör. `http://nats.example.com:8222`); istemci portu 4222 değil, `nats-server -m 8222` ya da yapılandırmadaki `http_port` ile açılan izleme portu girilir. Kümede her sunucu için ayrı monitör açın.

- **Bağlantı doluluğu sınırı (%)**: `/varz` içindeki `connections` değeri `max_connections` değerinin bu yüzdesine ulaşırsa çalışmıyor sayılır (0: denetlenmez).
- **Yeni yavaş tüketici olursa uyar**: `slow_consumers` sayacı iki denetim arasında artarsa çalışmıyor sayılır; yavaş tüketici, sunucunun ona gönderemediği iletileri düşürdüğü anlamına gelir. İlk denetim yalnız sayacı kaydeder; sunucu yeniden başlayınca sayaç sıfırlanır ve bu düşüş kesinti sayılmaz.

#### InfluxDB {#influxdb}

Her denetimde InfluxDB HTTP adresinden `GET /health` okunur (v1.8+, v2, v3). JSON yanıtta `status` değeri `pass` değilse çalışmıyor sayılır ve InfluxDB'nin iletisi yazılır; v3'ün düz `OK` yanıtı da kabul edilir. `/health` bulunmazsa (eski v1) `GET /ping` denenir: 204 yanıtı ve `X-Influxdb-Version` başlığı beklenir. Sürüm iletiye eklenir.

- **Belirteç**: isteğe bağlı, `Authorization: Token <belirteç>` başlığıyla gönderilir. v3'te `/health` kimlik istediğinden gerekir. v2'de belirteç verilirse `GET /api/v2/tasks` okunur: etkin görevlerden son çalışması (`lastRunStatus`) `failed` olanların sayısı **En çok başarısız görev** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır, ilk 5 ad iletiye yazılır. Görev ucu olmayan sürümlerde (v1, v3) bu adım atlanır. Okuma izinli bir belirteç yeterlidir.
- **Kuruluş**: isteğe bağlı v2 kuruluş adı; görevler yalnız bu kuruluştan okunur.
- **Görevler**: isteğe bağlı, virgülle görev adları; sonda `*` önek demektir. Süzgece uyan etkin görev yoksa çalışmıyor sayılır.
- Yalnız okunur. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### Kapacitor {#kapacitor}

Her denetimde Kapacitor HTTP adresinden (genelde 9092) `GET /kapacitor/v1/ping` okunur: 204 yanıtı ve `X-Kapacitor-Version` başlığı beklenir, sürüm iletiye eklenir. Ardından `GET /kapacitor/v1/tasks` okunur: etkin (`status` `enabled`) görevlerden çalışmayan (`executing` `false`) ya da `error` alanı dolu olanların sayısı **En çok çalışmayan görev** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır, ilk 5 görev kimliği iletiye yazılır. Bilerek kapatılan görevler sayılmaz; ama `error` alanı dolu devre dışı görev çalışmıyor sayılır, çünkü Kapacitor başlatamadığı görevi devre dışı bırakır. Artık kullanmadığınız böyle bir görevi silin ya da **Görevler** süzgecinin dışında bırakın. Kapacitor çalışan bir görevin InfluxDB sorgusu başarısız olunca bunu görev durumuna yazmaz; InfluxDB için ayrı monitör ekleyin.

- **Kullanıcı adı / Parola**: isteğe bağlı; Kapacitor'da `[http] auth-enabled` açıksa girin, Basic kimlik olarak gönderilir. Açık kaynak sürüm yalnız kimlik verilip verilmediğine bakar, yanlış parolayı reddetmez.
- **Görevler**: isteğe bağlı, virgülle görev kimlikleri; sonda `*` önek demektir. Süzgece uyan etkin görev yoksa çalışmıyor sayılır.
- Yalnız okunur. Yönlendirmeler izlenmez; parola iletiye yazılmaz.

#### ClickHouse {#clickhouse}

HTTP arayüzündeki `/ping` ucunu okur; `Ok.` dönmezse monitör çalışmıyor sayılır. Bu adım kimlik istemez. **HTTP adresi** yalnız şema, ad ve bağlantı noktasıdır (ör. `http://ch.example.com:8123`, TLS ile genelde 8443); yerel istemci portu 9000 değildir. Kümede her sunucu için ayrı monitör açın.

- **Replikaları denetle**: `system.replicas` tablosu tek sorguyla okunur (kullanıcı adı ve parola `X-ClickHouse-User` / `X-ClickHouse-Key` başlıklarıyla gider, parola gizli saklanır). Salt okunur ya da ClickHouse Keeper / ZooKeeper oturumu düşmüş replika varsa çalışmıyor sayılır ve ileti ilk sorunlu tabloyu gösterir. Sunucuda replikalı tablo yoksa da çalışmıyor sayılır. Kullanıcının `GRANT SELECT ON system.replicas TO <kullanıcı>` izni olmalı; izin yoksa ileti bunu söyler.
- **Replika gecikme sınırı (sn)**: en geri replikanın `absolute_delay` değeri bunu aşarsa çalışmıyor sayılır (0: denetlenmez; girilince replika denetimi kendiliğinden açılır).

#### PowerDNS {#powerdns}

PowerDNS API ucundan `/api/v1/servers/<sunucu>/statistics` okunur (`X-API-Key` başlığı); Authoritative (`udp-queries`, `servfail-packets`, `latency`) ve Recursor (`questions`, `servfail-answers`, `qa-latency`) kendiliğinden ayırt edilir. **PowerDNS API adresi** `webserver` ile yayınlanan adrestir (ör. `http://ns1.example.com:8081`); ayarda `api=yes`, `api-key` ve panelin adresine izin veren `webserver-allow-from` gerekir.

- **SERVFAIL oranı sınırı (%)**: iki denetim arasındaki sorguların SERVFAIL yüzdesi bunu aşarsa çalışmıyor sayılır; ilk denetimde ve sunucu yeniden başlayınca açılıştan beri toplam kullanılır (0: kapalı).
- **Ortalama yanıt sınırı (ms)**: PowerDNS'in kendi ortalama yanıt süresi bunu aşarsa çalışmıyor sayılır (0: kapalı).
- **Sunucu kimliği**: boşsa `localhost`; API anahtarı gizli saklanır. Recursor'da web sunucusu parolası (`webservice.password`) ayarlı değilse istatistik ucu anahtarsız da yanıt verir: yanlış anahtar bu durumda fark edilmez.

#### BIND {#bind}

BIND istatistik kanalından `/json/v1/server` okunur. Sorgu sayısı `Requestv4` + `Requestv6`, SERVFAIL `QrySERVFAIL` sayacıdır. **SERVFAIL oranı sınırı** (formda %5, 0 kapalı): iki denetim arasındaki sorguların SERVFAIL yüzdesi bunu aşarsa çalışmıyor sayılır; ilk denetimde ve sunucu yeniden başladığında açılıştan beri toplam kullanılır. İstatistik kanalını `named.conf` içinde açın ve panelin adresine izin verin:

```
statistics-channels { inet 0.0.0.0 port 8053 allow { 10.0.0.5; }; };
```

JSON çıktısı json-c desteğiyle derlenmiş BIND ister (dağıtım paketleri genelde öyledir); yoksa uç HTTP 404 döner. Kanal kimlik istemez, yalnız `allow` listesiyle korunur: dış ağa açmayın.

#### Unbound {#unbound}

Unbound remote-control portuna (varsayılan 8953) TLS olmadan bağlanır ve `UBCT1 stats_noreset` komutuyla sayaçları sıfırlamadan okur (`unbound-control stats_noreset` ile aynı; Munin gibi başka araçları bozmaz). Sertifikalı remote-control (`control-use-cert: yes`) desteklenmez; yanıt gelmezse ileti bunu söyler. `unbound.conf` örneği (yalnız iç ağa açın):

```
server:
    extended-statistics: yes
remote-control:
    control-enable: yes
    control-interface: 10.0.0.53
    control-use-cert: no
```

- **SERVFAIL oranı sınırı** (formda %5, 0 kapalı): `num.answer.rcode.SERVFAIL` / `total.num.queries`; iki denetim arasındaki fark kullanılır, ilk denetimde ve yeniden başlamada (`time.up` geriler) açılıştan beri toplam. Sayaç `extended-statistics: yes` ister; yoksa ileti bunu söyler.
- **Düşürülen sorgu olayı** (formda açık): `total.requestlist.exceeded` iki denetim arasında artarsa (istek listesi doldu, `num-queries-per-thread` yetmiyor) çalışmıyor sayılır.
- **Ortalama özyineleme süresi sınırı** (gelişmiş, 0 kapalı): `total.recursion.time.avg` açılıştan beri ortalamadır.

#### Apache Solr {#solr}

Solr yönetim ucundan `/solr/admin/cores?action=STATUS` okunur. `initFailures` içinde çekirdek varsa (bozuk dizin, eksik yapılandırma gibi nedenlerle açılamayan çekirdek) çalışmıyor sayılır; iletide ilk beş çekirdek adı gösterilir. **Solr adresi** bir düğümün adresidir (ör. `http://solr.example.com:8983`); yol yoksa `/solr` eklenir, tarayıcıdan kopyalanan pano adresi (`/solr/#/`) de olur, vekil arkasında farklı bir kökte yayınlanıyorsa kökü yazın. SolrCloud'da her düğüm kendi çekirdeklerini gösterir: her düğüm için ayrı izleyici açın.

- **Çekirdekler**: virgülle ayrılmış çekirdek adları; verilirse yalnız bunlar sayılır ve yüklü olmayan çekirdek çalışmıyor sayılır. Boş: tüm çekirdekler; hiç çekirdek yoksa çalışmıyor sayılır.
- **Çekirdeklere ping gönder**: her çekirdeğe `/admin/ping` gönderilir; yanıt `status: OK` değilse çalışmıyor sayılır.
- **Kullanıcı adı / parola**: kimlik doğrulama eklentisi (Basic) açıksa gerekir; parola gizli saklanır.

#### Apache Airflow {#airflow}

Kimlik istemeyen sağlık ucu okunur: önce Airflow 3 `/api/v2/monitor/health`, 404 dönerse Airflow 2 `/health`. **Airflow adresi** web sunucusunun (Airflow 3'te api-server) kök adresidir; alt yolda çalışıyorsa yol da yazılır. Tarayıcıdan kopyalanan portal adresi (`/harbor/projects/...`, `/account/sign-in`) kök adrese indirilir.

- Bileşenler `metadatabase`, `scheduler`, `triggerer`, `dag_processor`; durumu `healthy` olmayan bileşen varsa çalışmıyor sayılır. Durumu boş (kurulu değil) bileşen atlanır.
- **Bileşenler**: virgülle ayrılmış adlar; yalnız bunlara bakılır, adı geçen ama kurulu olmayan bileşen çalışmıyor sayılır.
- **Kalp atışı sınırı (sn)**: son kalp atışı bundan eskiyse çalışmıyor sayılır; 0 iken Airflow'un kendi kararı geçerlidir (`scheduler_health_check_threshold`, varsayılan 30 sn).

Tarayıcıdan kopyalanan pano adresi (`/dags/<ad>/runs`, `/home` gibi) köke iner.

#### Apache Tomcat {#tomcat}

Manager uygulamasının `/manager/status?XML=true` ucu okunur; `tomcat-users.xml` içinde yalnız `manager-status` rolü olan bir kullanıcı açın (`manager-gui` gerekmez). Manager varsayılan olarak yalnız yerel adreslere açıktır: uzaktan denetimde `webapps/manager/META-INF/context.xml` içindeki `RemoteAddrValve` izin listesine denetleyen sunucunun ya da kontrol noktasının IP'sini ekleyin, yoksa HTTP 403 döner.

- **Meşgul iş parçacığı sınırı**: bağlayıcı başına `currentThreadsBusy / maxThreads` oranı bu yüzdeyi aşarsa (varsayılan %90) çalışmıyor sayılır; bağlayıcı adı ve sayılar iletide görünür. Paylaşılan Executor kullanan bağlayıcıda `maxThreads` -1 döner ve oran hesaplanmaz.
- **JVM yığın sınırı**: kullanılan / en büyük yığın oranı; 0 kapalı.
- **Bağlayıcılar**: virgülle ayrılmış adlar (ör. `http-nio-8080`); boşsa hepsine bakılır, yazılan ama bulunamayan bağlayıcı çalışmıyor sayılır.

#### Sonatype Nexus {#nexus}

**Kullanıcı adı** boşsa kimlik istemeyen `/service/rest/v1/status` ucu okunur: 200 hazır, 503 kullanılamıyor. Kullanıcı adı yazılırsa `/service/rest/v1/status/check` okunur; bunun için `nx-metrics-all` yetkisi olan bir rol ve kullanıcı açın (yönetici gerekmez), yoksa HTTP 403 döner.

- Sistem denetimlerinden (Blob Stores Ready, Read-Only Detector, File Descriptors, Available CPUs, Default Admin Credentials ...) `healthy` olmayan varsa çalışmıyor sayılır; denetim adı ve Nexus'un iletisi gösterilir.
- **Yok sayılan denetimler**: virgülle ayrılmış adlar; küçük kurulumlarda sık uyarı veren `Available CPUs` gibi denetimler buraya yazılır. Yeni kurulumda `Baseline Telemetry` (telemetri onayı) ve `Default Secret Encryption Key` (varsayılan şifreleme anahtarı) da sağlıksız görünür; düzeltin ya da yok sayın.
- **Yazılabilirlik**: `/service/rest/v1/status/writable` 503 dönerse (salt okunur kip; yedek alınırken ya da disk dolunca) çalışmıyor sayılır.

#### GitLab {#gitlab}

Kimlik istemeyen `/-/readiness?all=1` ucu okunur. GitLab bu uçları yalnız izleme izin listesindeki IP'lere açar (`gitlab_rails['monitoring_whitelist']`, varsayılan yalnız 127.0.0.0/8); denetleyen sunucunun ya da kontrol noktasının IP'si listede olmalıdır, yoksa HTTP 404 döner. Alt yolda kuruluysa (ör. `/gitlab`) yol adrese eklenir; tarayıcıdan kopyalanan sayfa adresi (`/users/sign_in`, `/admin`) de olur.

- **Denetim**: *Hazır* tüm alt denetimleri (veritabanı, Redis, Gitaly, kuyruklar) sorar; `ok` dışında kalan alt denetim varsa çalışmıyor sayılır, adı ve Gitaly shard'ı iletide gösterilir. Durmuş Sidekiq bu uçta görünmez: arka plan işlerini ayrıca izleyin. *Ayakta* `/-/liveness` ile yalnız Puma'nın yanıt verdiğine bakar.
- **Yok sayılan denetimler**: virgülle ayrılmış alt denetim adları (ör. `queues`, `gitaly`); bunların durumu dikkate alınmaz.

#### Keycloak {#keycloak}

Kimlik istemeyen sağlık uçları okunur; Keycloakta `KC_HEALTH_ENABLED=true` olmalıdır; veritabanı bağlantısı denetimi hazır olma ucuna yalnız `KC_METRICS_ENABLED=true` iken eklenir (yoksa veritabanı düşse de Keycloak sağlıklı görünür, ileti bunu belirtir). **Yönetim adresi** Keycloak 25 ve sonrasında yönetim portudur (varsayılan 9000), öncesinde ana adres; yol öneki (ör. `/auth`) varsa adrese eklenir.

- **Denetim**: *Hazır* `/health/ready` sorar (veritabanı bağlantı havuzu dahil); durum `DOWN` ya da HTTP 503 ise çalışmıyor sayılır ve `DOWN` olan alt denetimlerin adları iletide gösterilir. *Ayakta* `/health/live`, *Başladı* `/health/started` sorar. HTTP 404 sağlık uçlarının kapalı ya da yanlış porta bakıldığını gösterir.

#### MinIO {#minio}

Kimlik istemeyen sağlık uçları okunur. **MinIO adresi** S3 API adresidir (varsayılan port 9000); kümede herhangi bir düğüm ya da yük dengeleyici adresi kümenin durumunu bildirir.

- **Denetim**: *Yazma çoğunluğu* `/minio/health/cluster` sorar, yazma çoğunluğu yoksa (HTTP 503) çalışmıyor sayılır; *Okuma çoğunluğu* `/minio/health/cluster/read`; *Yalnız süreç ayakta mı* `/minio/health/live`. Yanıttaki `X-Minio-Write-Quorum` değeri iletide gösterilir.
- **Bakım denetimi**: açıkken `?maintenance=true` sorulur; bu düğüm bakıma alınırsa yazma çoğunluğu kaybolacaksa (HTTP 412) çalışmıyor sayılır. Adres tek bir düğümü göstermelidir.

#### Jitsi Videobridge {#jitsi}

Köprünün özel HTTP adresindeki `/about/health` ve `/colibri/stats` uçları okunur. **Jitsi Videobridge adresi** JVB özel HTTP adresidir (varsayılan 8080; Docker kurulumunda `jvb` kapsayıcısının 8080 portu); Jitsi Meet web adresi değildir ve dışarıya açılmamalıdır. Sağlık denetimi 200 dönmezse çalışmıyor sayılır. İstatistik ucu için colibri REST açık olmalıdır (`COLIBRI_REST_ENABLED=true` ya da `videobridge.apis.rest.enabled`); kapalıysa yalnız sağlık sonucu verilir ve iletide belirtilir. Köprünün XMPP (Prosody) bağlantısı koparsa (`muc_clients_connected` < `muc_clients_configured`) ya da köprü XMPP odasına giremezse (`mucs_joined` < `mucs_configured`, ör. `XMPP_INTERNAL_MUC_DOMAIN` ya da `JVB_BREWERY_MUC` yanlış) Jicofo köprüyü göremez, yeni konferans gelmez: bu durumda her zaman çalışmıyor sayılır. Uçların kimlik doğrulaması yoktur; önünde Basic kimlik isteyen bir vekil varsa kullanıcı adı ve parola girilir.

- **En çok yük düzeyi**: `stress_level` bunu aşarsa çalışmıyor sayılır (formda 0.8; 1 köprünün dolu olduğu düzeydir). Güncel JVB sürümlerinde bu değer konferans yükü değil, makinenin toplam CPU kullanımının 0.9'a oranıdır: köprü boşken de başka işler yüzünden yükselir, sınırı makineye göre seçin. 0: kapalı.
- **Boşaltma kipinde çalışmıyor say**: köprü drain ya da kapanma kipindeyse çalışmıyor sayılır; kapalıyken yalnız iletide görünür.

#### SeaweedFS {#seaweedfs}

Master'ın `/cluster/status` ve `/dir/status` uçları okunur. **SeaweedFS master adresi** master HTTP adresidir (`-port`, varsayılan 9333); birim sunucusu (8080) ya da filer (8888) değildir. HA kümede herhangi bir master yazılabilir: izleyici (follower) master lideri bildirir. Lider seçilmemişse ya da master'a bağlı hiç birim sunucusu yoksa çalışmıyor sayılır. Okuma uçlarının kimlik doğrulaması yoktur; önünde Basic kimlik isteyen bir vekil varsa kullanıcı adı ve parola girilir.

- **En az boş birim yuvası**: kümedeki boş birim yuvası (`Free`, birim sunucularının `-max` toplamından kullanılanlar düşülerek) bunun altına inerse çalışmıyor sayılır (formda 1). Yuva bitince yeni birim açılamaz ve yeni koleksiyona yazma `No writable volumes and no free volumes left` hatasıyla durur. 0: kapalı.
- **En az birim sunucusu**: bağlı birim sunucusu sayısı bunun altına düşerse çalışmıyor sayılır. 0: yalnız hiç olmaması denetlenir.

#### Apache APISIX {#apisix}

Control API'nin `GET /v1/healthcheck` ucu okunur. **APISIX control API adresi** `config.yaml` içinde `apisix.enable_control` ile açılan adrestir (varsayılan `127.0.0.1:9090`, kimlik istemez); yönetim API'si (9180) değildir. Yalnız etkin sağlık denetimi (`checks.active`) tanımlı upstream'ler listede görünür.

- **En çok sağlıksız düğüm**: `unhealthy` ya da `mostly_unhealthy` düğüm toplamı bunu aşarsa çalışmıyor sayılır (varsayılan 0: tek sağlıksız düğüm bile yeter). İletide ilk beş sağlıksız düğüm görünür.
- **Upstream süzgeci**: virgülle ayrılmış upstream kimliği (`1`) ya da tam ad (`/apisix/upstreams/1`, `/apisix/routes/7`). Listede kaydı olmayan ad çalışmıyor sayılır. Boş: hepsi.
- Hiç sağlık denetimi kaydı yoksa ve süzgeç boşsa çalışıyor sayılır (iletide belirtilir).

#### TeamCity {#teamcity}

Her denetimde `GET /app/rest/server` okunur: belirteç girilirse (Profil > Access Tokens) `Authorization: Bearer` ile, boşsa misafir erişimiyle (`/guestAuth`); sunucu başlatılıyor ya da bakımdaysa (HTTP 503) çalışmıyor sayılır. **TeamCity sunucu adresi** sunucunun kök adresidir (varsayılan port 8111); yapıştırılan sayfa adresi köke indirilir. Misafir erişimi kapalıysa ileti belirteç ister.

- **Ajanları denetle**: yetkili ve etkin olup bağlı olmayan ajanlar (`/app/rest/agents`, `authorized:true,enabled:true,connected:false`) sayılır; devre dışı ajanlar sayılmaz. İlk 5 ajan adı iletide.
- **En çok bağlı olmayan ajan**: bu sayıdan fazla ajan bağlı değilse çalışmıyor sayılır. 0: hepsi bağlı olmalı.
- **En az bağlı ajan**: bağlı ajan sayısı bunun altına düşerse çalışmıyor sayılır. 0: kapalı.
- **En çok bekleyen derleme**: kuyruktaki derleme sayısı (`/app/rest/buildQueue`) bunu aşarsa çalışmıyor sayılır. 0: kapalı.
- Belirtecin sahibi (ya da misafir kullanıcı) ajanları ve kuyruğu görebilmeli; aksi halde HTTP 403 ile çalışmıyor sayılır.

#### Bitbucket Pipelines sonucu {#bitbucket-pipeline}

Deponun son 50 pipeline çalışması Bitbucket Cloud API'sinden okunur (`GET /2.0/repositories/<çalışma alanı>/<depo>/pipelines`, yeni önce). Biten son çalışma `FAILED` ya da `ERROR` ise çalışmıyor sayılır; ileti depoyu, çalışma numarasını ve ne kadar önce bittiğini verir. Süren, bekleyen ve süresi dolan (`EXPIRED`) çalışmalar beklenmez; çekme isteği çalışmaları sayılmaz.

- **Depo**: `calisma-alani/depo` (ör. `ekip/web`); Bitbucket'taki depo ya da pipeline adresi yapıştırılırsa ad ayıklanır.
- **Dal**: boşsa tüm dallar; doluysa yalnız o dalın çalışmaları.
- **Atlassian e-postası + API belirteci**: kişisel API belirteci (Atlassian hesabı > Güvenlik > API belirteçleri, `read:pipeline:bitbucket` kapsamı) e-postayla Basic kimlikle gönderilir. Depo ya da çalışma alanı erişim belirteci kullanılıyorsa e-postayı boş bırakın (Bearer). Herkese açık depoda ikisi de boş bırakılabilir.
- **En fazla yaş (saat)**: biten son çalışma bundan eskiyse çalışmıyor sayılır (gecelik zamanlama için 26). 0 kapalı.
- **Durdurulan çalışma hata sayılsın**: kapalıyken durdurulan (`STOPPED`) çalışmalar geçilir, ondan önceki sonuca bakılır.
- Pipelines yalnız Bitbucket Cloud'da vardır (Bitbucket Data Center için Jenkins iş sonucu izleyicisi). Yalnız okunur; belirteç iletiye yazılmaz.

#### Argo Workflows son çalışma {#argo-workflows}

Ad alanındaki iş akışları Argo Server API'sinden okunur (`GET /api/v1/workflows/<ad alanı>`, yalnız gereken alanlar). Biten (`Succeeded`, `Failed`, `Error`) iş akışları bitiş zamanına göre sıralanır; en yenisi `Failed` ya da `Error` ise çalışmıyor sayılır ve ileti iş akışının adını, Argo'nun hata iletisini ve ne kadar önce bittiğini verir. Süren (`Pending`, `Running`) iş akışları beklenmez.

- **Argo Workflows adresi**: Argo Server'ın kök adresi (ör. `https://argo.example.com`; ters vekil arkasında `--base-href` ile alt yoldaysa o yol dahil; vekil öneki kırparak iletmeli, Argo API'yi hep kökte sunar). Tarayıcıdan yapıştırılan `/workflows/...` gibi sayfa yolları atılır.
- **Ad alanı**: iş akışlarının çalıştığı Kubernetes ad alanı.
- **WorkflowTemplate** / **CronWorkflow**: yalnız bu şablondan ya da zamanlanmış iş akışından doğan çalışmalara bakılır (`workflows.argoproj.io/workflow-template` ve `workflows.argoproj.io/cron-workflow` etiketleri). İkisi de boşsa ad alanındaki tüm iş akışları.
- **Etiket seçici**: ek Kubernetes etiket seçici (ör. `ekip=veri,ortam!=test`); diğer süzgeçlerle birlikte hepsi uyar.
- **Erişim belirteci**: `argo auth token` çıktısı ya da `workflows` için `list` izni olan hizmet hesabı belirteci; baştaki `Bearer ` atılır. Sunucu `--auth-mode=server` ile çalışıyorsa boş bırakılabilir.
- **En fazla yaş (saat)**: biten son iş akışı bundan eskiyse çalışmıyor sayılır (gecelik CronWorkflow için 26). 0 kapalı.
- Argo, biten iş akışlarını TTL ayarına (`ttlStrategy`) göre kümeden siler. İş akışı arşivi açıksa silinenler arşivden okunur ve sayılmaya devam eder. Arşiv kapalıysa silinen iş akışı görünmez: hepsi silinince "biten iş akışı yok" ile çalışmıyor sayılır; bu durumda TTL'yi iki çalışma arasından uzun tutun.
- Elle durdurulan ya da sonlandırılan (`argo stop`, `argo terminate`) iş akışını Argo `Failed` yazar; çalışmıyor sayılır.
- Yalnız okunur; belirteç iletiye yazılmaz.

#### Concourse iş sonucu {#concourse-job}

İşin son derlemeleri Concourse API'sinden okunur (`GET /api/v1/teams/<takım>/pipelines/<boru hattı>/jobs/<iş>/builds`, yeni önce). Biten ilk derleme `failed` ya da `errored` ise çalışmıyor sayılır; ileti işi, derleme numarasını ve ne kadar önce bittiğini verir. Süren derlemeler beklenmez. İş adı boş bırakılırsa boru hattındaki tüm işlerin biten son derlemesine bakılır; başarısız işler (ilk 5) iletide.

- **Concourse adresi**: sunucunun kök adresi (ör. `https://ci.example.com`); tarayıcıdan yapıştırılan `/teams/...` yolu atılır.
- **Takım** (boşsa `main`), **Boru hattı**, isteğe bağlı **İş**.
- **Kullanıcı adı + parola** (yerel kullanıcı; `/sky/issuer/token` parola akışıyla belirteç alınır) ya da yalnız **belirteç** (Bearer; `fly login` sonrası `~/.flyrc`, süresi dolar). Takım üyeliği yeter; boru hattı herkese açıksa ikisi de boş bırakılabilir.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik zamanlama için 26). 0 kapalı.
- **Durdurulan derleme hata sayılsın**: kapalıyken `aborted` derlemeler geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; parola ve belirteç iletiye yazılmaz.

#### Spinnaker boru hattı yürütmesi {#spinnaker-pipeline}

Uygulamanın biten yürütmeleri Spinnaker Gate API'sinden okunur (`GET /applications/<uygulama>/pipelines?limit=20&statuses=...`; süren yürütmeler istenmez). Boru hattı adı verilirse yalnız onun en yeni yürütmesine, verilmezse uygulamadaki her boru hattının en yeni yürütmesine bakılır. `TERMINAL` (ya da `FAILED_CONTINUE`) çalışmıyor sayılır; ileti boru hattını, başarısız aşamayı, varsa hata iletisinin ilk satırını ve ne kadar önce bittiğini verir. Birden çok boru hattı başarısızsa ilk beşinin adı yazılır.

- **Gate adresi**: Spinnaker API ağ geçidinin adresi (ör. `https://spinnaker.example.com/gate` ya da `http://gate:8084`). Deck arayüzünden `#/applications/<uygulama>` ile yapıştırılan adresten uygulama adı alınır; Gate ayrı adresteyse onu girin.
- **Uygulama**: Spinnaker uygulama adı. **Boru hattı**: isteğe bağlı, adı olduğu gibi.
- **Kullanıcı adı + parola** (Gate temel kimlik doğrulaması) ya da yalnız **erişim belirteci** (Bearer). Uygulamada READ izni yeter; Gate kimliksizse ikisi de boş. Oturum açma sayfasına yönlendirme kimlik eksikliği olarak bildirilir.
- **En fazla yaş (saat)**: en yeni biten yürütme bundan eskiyse çalışmıyor sayılır. 0 kapalı.
- **İptal edilen yürütme hata sayılsın**: kapalıyken `CANCELED` ve `STOPPED` yürütmeler geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; parola ve belirteç iletiye yazılmaz.

#### Harness boru hattı yürütmesi {#harness-pipeline}

Projenin son 20 yürütmesi Harness API'sinden okunur (`POST /pipeline/api/pipelines/execution/summary`, hesap, kuruluş, proje ve isteğe bağlı boru hattı kimliğiyle). Boru hattı kimliği verilirse yalnız onun en yeni biten yürütmesine, verilmezse projedeki her boru hattının en yeni biten yürütmesine bakılır. `Failed`, `Errored`, `Expired` ve `ApprovalRejected` çalışmıyor sayılır; ileti boru hattını, yürütme numarasını, durumu, hata iletisinin ilk satırını ve ne kadar önce bittiğini verir. `Success` ve `IgnoreFailed` başarılıdır; süren ve onay bekleyen yürütmeler geçilir. Birden çok boru hattı başarısızsa ilk beş ad yazılır.

- **Harness adresi**: boş bırakılırsa `https://app.harness.io`. Kurulu sürümde (Self-Managed) API ağ geçidinin adresi, ör. `https://harness.example.com/gateway`. Tarayıcıdan yapıştırılan `.../ng/account/<hesap>/.../orgs/<kuruluş>/projects/<proje>/pipelines/<boru hattı>/...` adresinden kimlikler alınır; kurulu sürümde `/gateway` kendiliğinden eklenir.
- **Hesap, kuruluş, proje kimliği**: görünen adlar değil kimlikler (Identifier). **Boru hattı kimliği**: isteğe bağlı.
- **Dal**: isteğe bağlı; yalnız bu dalda çalışan CI yürütmeleri sayılır.
- **API anahtarı**: kişisel erişim belirteci (`pat.`) ya da hizmet hesabı belirteci (`sat.`), `x-api-key` başlığıyla gönderilir. Projede boru hatlarını görme (View) izni yeter.
- **En fazla yaş (saat)**: en yeni biten yürütme bundan eskiyse çalışmıyor sayılır. 0 kapalı.
- **İptal edilen yürütme hata sayılsın**: kapalıyken `Aborted` ve `AbortedByFreeze` yürütmeler geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; API anahtarı iletiye yazılmaz.

#### Vercel dağıtım sonucu {#vercel-deployment}

Projenin son 20 dağıtımı Vercel API'sinden okunur (`GET /v6/deployments`). Varsayılan yalnız üretim (`production`) dağıtımları sayılır; en yeni biten dağıtım `ERROR` ise çalışmıyor sayılır ve ileti dağıtımın commit iletisinin ilk satırını gösterir. Kuyruktaki ve derlenen dağıtımlar beklenmez, ondan önceki sonuca bakılır.

- **Proje**: proje adı ya da kimliği (`prj_...`). Panelden yapıştırılan `https://vercel.com/<ekip>/<proje>` adresinden ekip ve proje alınır.
- **Ekip**: proje bir ekipteyse ekibin adresteki adı ya da kimliği (`team_...`); kişisel hesapta boş.
- **Dal**: isteğe bağlı; yalnız bu dalın commit'inden çıkan dağıtımlar sayılır (GitHub, GitLab, Bitbucket bağlantısı).
- **Erişim belirteci**: Hesap ayarları > Tokens altında, kapsamı projenin ekibi olan belirteç.
- **Önizleme dağıtımları da sayılsın**: açıkken önizleme (preview) dağıtımları da değerlendirilir.
- **En fazla yaş (saat)**: en yeni biten dağıtım bundan eskiyse çalışmıyor sayılır. 0 kapalı.
- **İptal edilen dağıtım hata sayılsın**: kapalıyken `CANCELED` dağıtımlar geçilir.
- Yalnız okunur; belirteç iletiye yazılmaz. Vercel API istek sınırı (HTTP 429) için aralığı birkaç dakikadan kısa tutmayın.

#### Netlify dağıtım sonucu {#netlify-deploy}

Sitenin son 20 dağıtımı Netlify API'sinden okunur (`GET /api/v1/sites/{site}/deploys`). Varsayılan yalnız üretim (`production`) dağıtımları sayılır; en yeni biten dağıtımın durumu `error` ise çalışmıyor sayılır ve ileti Netlify hata iletisini ve commit başlığının ilk satırını gösterir. Kuyruktaki ve derlenen dağıtımlar beklenmez, ondan önceki sonuca bakılır.

- **Site**: site kimliği (Site configuration > Site ID), alan adı (`ad.netlify.app` ya da özel alan adı), yalın site adı (`ad.netlify.app` yapılır) ya da panelden yapıştırılan `https://app.netlify.com/sites/<ad>` adresi.
- **Dal**: isteğe bağlı; yalnız bu dalın dağıtımları sayılır.
- **Erişim belirteci**: User settings > Applications > Personal access tokens altında oluşturulan belirteç.
- **Önizleme ve dal dağıtımları da sayılsın**: açıkken `deploy-preview` ve `branch-deploy` dağıtımları da değerlendirilir.
- **En fazla yaş (saat)**: en yeni biten dağıtım bundan eskiyse çalışmıyor sayılır. 0 kapalı.
- **İptal edilen dağıtım hata sayılsın**: kapalıyken iptal edilen dağıtımlar (Netlify'da `error` + `Canceled build`) geçilir.
- Yalnız okunur; belirteç iletiye yazılmaz. Netlify API istek sınırı (HTTP 429) için aralığı birkaç dakikadan kısa tutmayın.

#### Cloudflare Pages dağıtım sonucu {#cfpages-deploy}

Projenin son 20 dağıtımı Cloudflare API'sinden okunur (`GET /client/v4/accounts/{hesap}/pages/projects/{proje}/deployments`). Varsayılan yalnız üretim (`production`) dağıtımları sayılır; en yeni biten dağıtımın son aşaması `failure` ise çalışmıyor sayılır ve ileti başarısız aşamayı (ör. `build`) ve commit iletisinin ilk satırını gösterir. Süren dağıtımlar beklenmez, ondan önceki sonuca bakılır.

- **Hesap kimliği**: Cloudflare panelindeki Account ID (32 karakter). Proje alanına panel adresi yapıştırılırsa adresten alınır.
- **Proje**: Pages proje adı ya da panelden yapıştırılan `https://dash.cloudflare.com/<hesap>/pages/view/<proje>` adresi.
- **Dal**: isteğe bağlı; yalnız bu dalın dağıtımları sayılır.
- **API belirteci**: My Profile > API Tokens altında `Account > Cloudflare Pages > Read` izniyle oluşturulan belirteç.
- **Önizleme dağıtımları da sayılsın**: açıkken `preview` dağıtımları da değerlendirilir.
- **En fazla yaş (saat)**: en yeni biten dağıtım bundan eskiyse çalışmıyor sayılır. 0 kapalı.
- **İptal edilen dağıtım hata sayılsın**: kapalıyken iptal edilen dağıtımlar geçilir.
- Yalnız okunur; belirteç iletiye yazılmaz. Cloudflare API istek sınırı (HTTP 429) için aralığı birkaç dakikadan kısa tutmayın.

#### Render dağıtım sonucu {#render-deploy}

Servisin son 20 dağıtımı Render API'sinden okunur (`GET /v1/services/{servis}/deploys`). En yeni biten dağıtımın durumu `build_failed`, `update_failed` ya da `pre_deploy_failed` ise çalışmıyor sayılır; ileti başarısız aşamayı ve commit iletisinin ilk satırını gösterir. `live` ve yerine yenisi geçmiş `deactivated` dağıtımlar başarılıdır. Kuyruktaki ve derlenen dağıtımlar beklenmez, ondan önceki sonuca bakılır. Render servisi tek dala bağlı olduğundan dal süzgeci yoktur.

- **Servis**: servis kimliği (`srv-...`, cron işi için `crn-...`) ya da panelden yapıştırılan `https://dashboard.render.com/web/srv-...` adresi.
- **API anahtarı**: Account settings > API Keys altında oluşturulan anahtar. Render'da salt okunur anahtar yoktur, anahtar hesabın tamamına yetkilidir; Bekci yalnız okuma isteği yapar ve anahtarı gizli alan olarak saklar.
- **En fazla yaş (saat)**: en yeni biten dağıtım bundan eskiyse çalışmıyor sayılır. 0 kapalı.
- **İptal edilen dağıtım hata sayılsın**: kapalıyken iptal edilen dağıtımlar geçilir.
- Anahtar iletiye yazılmaz. Render API istek sınırı (HTTP 429) için aralığı birkaç dakikadan kısa tutmayın.

#### DigitalOcean App Platform dağıtım sonucu {#doapp-deploy}

Uygulamanın son 20 dağıtımı DigitalOcean API'sinden okunur (`GET /v2/apps/{uygulama}/deployments`). En yeni biten dağıtımın aşaması `ERROR` ise çalışmıyor sayılır; ileti hata veren adımı (ör. bileşen adı) ve nedenini, neden yoksa dağıtımı tetikleyen olayı gösterir. `ACTIVE` ve yerine yenisi geçmiş `SUPERSEDED` dağıtımlar başarılıdır. Kuyruktaki, derlenen ve dağıtılan dağıtımlar beklenmez, ondan önceki sonuca bakılır.

- **Uygulama**: uygulama kimliği (UUID) ya da panelden yapıştırılan `https://cloud.digitalocean.com/apps/<uuid>` adresi.
- **Erişim belirteci**: API > Tokens altında oluşturulan kişisel erişim belirteci. Özel kapsam seçip yalnız `app:read` vermeniz yeterlidir; belirteç gizli alan olarak saklanır.
- **En fazla yaş (saat)**: en yeni biten dağıtım bundan eskiyse çalışmıyor sayılır. 0 kapalı.
- **İptal edilen dağıtım hata sayılsın**: kapalıyken iptal edilen dağıtımlar geçilir.
- Belirteç iletiye yazılmaz. DigitalOcean API istek sınırı (HTTP 429) için aralığı birkaç dakikadan kısa tutmayın.

#### Fly.io makineleri {#flyio-machines}

Uygulamanın makineleri Fly.io Machines API'sinden okunur (`GET https://api.machines.dev/v1/apps/{uygulama}/machines`). Silinmiş makineler sayılmaz; geçiş durumundakiler (`starting`, `stopping`, `replacing` gibi) sorun sayılmaz. `failed` makine, `critical` sağlık denetimi olan çalışan makine ve (seçilmediyse) `stopped`/`suspended` makine çalışmıyor sayılır; iletide sorunlu ilk 5 makine yazılır.

- **Uygulama**: uygulama adı ya da `https://fly.io/apps/<ad>` adresi.
- **API belirteci**: salt okunur belirteç önerilir: `fly tokens create readonly`. Çıktı `FlyV1 fm2_...` biçimindeyse olduğu gibi yapıştırın.
- **Durmuş makine sorun değil**: `auto_stop_machines` kullanan uygulamada açın.
- **En az çalışan makine**: `started` makine bundan azsa çalışmıyor sayılır. 0 kapalı.
- **Süreç grubu**, **Bölge** (gelişmiş): yalnız o gruptaki (`app`, `worker`) ya da bölgedeki (`ams`) makineler.
- Belirteç iletiye yazılmaz.

#### Railway dağıtım sonucu {#railway-deploy}

Servisin seçilen ortamdaki son 20 dağıtımı Railway GraphQL API'sinden okunur (`deployments(first: 20, input: {serviceId, environmentId})`). En yeni biten dağıtımın durumu `FAILED` (derleme ya da dağıtım başarısız) ya da `CRASHED` (çalışan süreç çöktü) ise çalışmıyor sayılır; ileti commit iletisinin ilk satırını gösterir. `SUCCESS` ve `SLEEPING` (serverless uyku) başarılıdır; süren dağıtım (`QUEUED`, `BUILDING`, `DEPLOYING` vb.) beklenmez, `REMOVED` ve `SKIPPED` geçilir.

- **Servis**: panelde servis açıkken tarayıcı adresi (`https://railway.com/project/<p>/service/<s>?environmentId=<e>`) ya da servis kimliği.
- **Ortam kimliği**: adreste `environmentId` varsa boş bırakılabilir.
- **API belirteci**: proje ayarlarındaki *Tokens* bölümünden ortama bağlı proje belirteci önerilir (`Project-Access-Token` başlığıyla gönderilir). Hesap ya da çalışma alanı belirteci için **Belirteç türü** seçilir (`Authorization: Bearer`). Bekci yalnız okuma sorgusu yapar ve belirteci gizli alan olarak saklar.
- **En fazla yaş (saat)**: en yeni biten dağıtım bundan eskiyse çalışmıyor sayılır. 0 kapalı.

#### Koyeb dağıtım sonucu {#koyeb-deploy}

Servisin son 20 dağıtımı Koyeb API'sinden okunur (`GET https://app.koyeb.com/v1/deployments?service_id=<kimlik>&limit=20`). En yeni biten dağıtımın durumu `ERROR` (derleme ya da dağıtım başarısız), `UNHEALTHY` (sağlık denetimi geçmiyor), `DEGRADED` (bazı örnekler sağlıksız) ya da `STOPPED` (servis duraklatıldı) ise çalışmıyor sayılır; ileti Koyeb'in son iletisini, yoksa commit iletisinin ilk satırını gösterir. `HEALTHY` ve `SLEEPING` (ölçeği sıfıra inmiş) başarılıdır; süren dağıtım (`PENDING`, `PROVISIONING`, `STARTING` vb.) beklenmez, `STASHED` (yerine yenisi geçti) geçilir.

- **Servis**: panelde servis açıkken tarayıcı adresi (`https://app.koyeb.com/services/<kimlik>`) ya da servis kimliği.
- **API belirteci**: kuruluş ayarlarındaki *API* bölümünden oluşturulur (`Authorization: Bearer`). Koyeb salt okunur belirteç sunmuyor; Bekci yalnız okuma isteği yapar ve belirteci gizli alan olarak saklar.
- **İptal edilen dağıtım hata sayılsın**: kapalıyken `CANCELED` dağıtımlar geçilir.
- **En fazla yaş (saat)**: en yeni biten dağıtım bundan eskiyse çalışmıyor sayılır. 0 kapalı.

#### Dokploy dağıtım sonucu {#dokploy-deploy}

Kendi Dokploy kurulumunun API'sinden uygulamanın (`GET <panel>/api/deployment.all?applicationId=<kimlik>`) ya da compose servisinin (`GET <panel>/api/deployment.allByCompose?composeId=<kimlik>`) dağıtımları okunur. En yeni biten dağıtımın durumu `error` ise çalışmıyor sayılır; ileti varsa Dokploy'un hata iletisini, yoksa dağıtım başlığının (commit iletisi) ilk satırını gösterir. `done` başarılıdır; süren dağıtım (`running`) beklenmez, önizleme dağıtımları sayılmaz. Dokploy `done` durumunu servis oluşturulunca yazar: sonradan çöken konteyner burada görünmez, uygulamanın kendisi için ayrıca bir HTTP izleyicisi ekleyin.

- **Servis**: panelde uygulama ya da compose servisi açıkken tarayıcı adresi (`.../project/<proje>?environmentId=<ortam>&service=<kimlik>`, eski sürümlerde `.../services/application/<kimlik>`); panel adresi buradan alınır. Yalnız kimlik girilirse Dokploy adresi ayrıca yazılır.
- **Servis türü**: uygulama ya da compose. Seçilen türde dağıtım yoksa öbür türe de bakılır.
- **API anahtarı**: profil ayarlarındaki *API/CLI* bölümünden oluşturulur (`x-api-key` başlığı). Anahtara istek sınırı koyduysanız denetim aralığına yetmelidir. HTTP 401 yanıtı yanlış anahtar, servise erişimi olmayan kullanıcı ya da Dokploy'un veritabanı kesintisi demektir. Dokploy salt okunur anahtar sunmuyor; Bekci yalnız okuma isteği yapar ve anahtarı gizli alan olarak saklar.
- **İptal edilen dağıtım hata sayılsın**: kapalıyken iptal edilen dağıtımlar geçilir.
- **En fazla yaş (saat)**: en yeni biten dağıtım bundan eskiyse çalışmıyor sayılır. 0 kapalı.

#### Upsun (Platform.sh) ortam etkinliği {#upsun-activity}

Ortamın son etkinlikleri Upsun API'sinden okunur (`GET https://api.upsun.com/projects/<proje>/environments/<ortam>/activities`). API belirteci önce `POST https://auth.upsun.com/oauth2/token` (`grant_type=api_token`) ile kısa ömürlü erişim belirtecine çevrilir; bu belirteç bellekte tutulur, süresi dolunca yenilenir. Yedek (`environment.backup`) ve varsayılan olarak cron (`environment.cron`) etkinlikleri sayılmaz. Kalan en yeni biten etkinlik (`push`, `redeploy`, `merge`, değişken değişikliği vb.) `failure` ile bittiyse çalışmıyor sayılır; ileti etkinlik türünü, ne kadar önce bittiğini ve açıklamasını verir. Süren etkinlik (`pending`, `in_progress`, `staged`) beklenmez.

- **Proje**: konsolda ortam açıkken tarayıcı adresi (`console.upsun.com/<kuruluş>/<proje>/<ortam>`); ortam bu adresten alınır. Yalnız proje kimliği girilirse ortam ayrıca yazılır (varsayılan `main`).
- **Sağlayıcı**: eski Platform.sh hesaplarında `Platform.sh` (`auth.api.platform.sh`, `api.platform.sh`); adres `platform.sh` ise kendiliğinden seçilir.
- **API belirteci**: *Hesap > API tokens* bölümünden oluşturulur. Upsun salt okunur belirteç sunmuyor; Bekci yalnız okuma isteği yapar ve belirteci gizli alan olarak saklar.
- **Başarısız cron hata sayılsın**: açıkken cron etkinlikleri de sayılır.
- **İptal edilen etkinlik hata sayılsın**: kapalıyken `cancelled` etkinlikler geçilir.
- **En fazla yaş (saat)**: en yeni biten etkinlik bundan eskiyse çalışmıyor sayılır. 0 kapalı.

#### Scalingo dağıtım sonucu {#scalingo-deploy}

Uygulamanın son 20 dağıtımı Scalingo API'sinden okunur (`GET https://api.<bölge>.scalingo.com/v1/apps/<uygulama>/deployments`). API belirteci önce `POST https://auth.scalingo.com/v1/tokens/exchange` ile kısa ömürlü (1 saat) belirtece çevrilir; bu belirteç bellekte tutulur, süresi dolunca yenilenir. En yeni biten dağıtım `build-error`, `crashed-error`, `timeout-error` ya da `hook-error` ise çalışmıyor sayılır; ileti hata türünü, ne kadar önce bittiğini ve commit'in ilk 7 karakterini verir. `success` başarılıdır; süren dağıtım (`queued`, `building`, `pushing`, `starting`) beklenmez.

- **Uygulama**: panelde uygulama açıkken tarayıcı adresi (`dashboard.scalingo.com/apps/<bölge>/<uygulama>`); bölge bu adresten alınır. Yalnız ad girilirse bölge ayrıca seçilir (varsayılan `osc-fr1`).
- **API belirteci**: *Profil > API tokens* bölümünden oluşturulur. Scalingo salt okunur belirteç sunmuyor; Bekci yalnız okuma isteği yapar ve belirteci gizli alan olarak saklar.
- **İptal edilen dağıtım hata sayılsın**: kapalıyken `aborted` dağıtımlar geçilir.
- **En fazla yaş (saat)**: en yeni biten dağıtım bundan eskiyse çalışmıyor sayılır. 0 kapalı.

#### Northflank derleme sonucu {#northflank-build}

Servisin son 20 derlemesi Northflank API'sinden okunur (`GET https://api.northflank.com/v1/projects/<proje>/services/<servis>/build?per_page=20`, `Authorization: Bearer`). En yeni biten derlemenin durumu `FAILURE` ise çalışmıyor sayılır; ileti commit iletisinin ilk satırını, yoksa kısa commit'i gösterir. `SUCCESS` başarılıdır; süren derleme (`PENDING`, `BUILDING` ...) beklenmez.

- **Servis**: panelde servis açıkken tarayıcı adresi (`app.northflank.com/t/<ekip>/project/<proje>/services/<servis>`); proje bu adresten alınır. Yalnız servis kimliği girilirse proje kimliği ayrıca yazılır.
- **API belirteci**: *Team > API > Tokens* bölümünden, yalnız derleme okuma izni olan bir API rolüyle oluşturulur. Belirteç gizli alan olarak saklanır.
- **Dal**: verilirse yalnız o dalın derlemeleri sayılır.
- **İptal edilen derleme hata sayılsın**: kapalıyken `ABORTED` derlemeler geçilir.
- **En fazla yaş (saat)**: en yeni biten derleme bundan eskiyse çalışmıyor sayılır. 0 kapalı.

#### Coolify dağıtım sonucu {#coolify-deploy}

Kendi Coolify v4 kurulumunun API'sinden uygulamanın dağıtım kuyruğu okunur (`GET <panel>/api/v1/deployments/applications/<uuid>?skip=0&take=20`, `Authorization: Bearer`). En yeni biten dağıtımın durumu `failed` ise çalışmıyor sayılır; ileti commit iletisinin ilk satırını, yoksa kısa commit'i gösterir. `finished` başarılıdır; kuyruktaki ve süren dağıtım (`queued`, `in_progress`) beklenmez, çekme isteği (önizleme) dağıtımları sayılmaz. Son 20 kayıtta biten dağıtım yoksa en çok 200 kayda kadar geriye bakılır. Uygulamanın çalışıp çalışmadığı ayrı türdür: [Coolify](#coolify).

- **Uygulama**: panelde uygulama açıkken tarayıcı adresi (`.../application/<uuid>`); panel adresi bu adresten alınır. Yalnız UUID girilirse Coolify adresi ayrıca yazılır.
- **API belirteci**: *Keys & Tokens > API tokens* bölümünden yalnız `read` yetkisiyle oluşturulur; *Settings > Advanced > API Access* açık olmalı. Belirteç gizli alan olarak saklanır.
- **İptal edilen dağıtım hata sayılsın**: kapalıyken iptal edilen dağıtımlar geçilir.
- **En fazla yaş (saat)**: en yeni biten dağıtım bundan eskiyse çalışmıyor sayılır. 0 kapalı.

#### AWS Amplify iş sonucu {#amplify-job}

Dalın son 20 işi AWS Amplify API'den okunur (`GET https://amplify.<bölge>.amazonaws.com/apps/<appId>/branches/<dal>/jobs`, istek AWS imza sürümü 4 ile imzalanır). Biten son iş başarısızsa (`FAILED`) çalışmıyor sayılır; ileti uygulama/dal adını, iş numarasını, ne kadar önce bittiğini ve commit iletisinin ilk satırını verir. Süren işler (`CREATED`, `PENDING`, `PROVISIONING`, `RUNNING`, `CANCELLING`) beklenmez.

- **Uygulama**: konsolda dal açıkken tarayıcı adresi (`https://eu-central-1.console.aws.amazon.com/amplify/apps/<appId>/branches/<dal>/...`) ya da uygulama kimliği (`d1a2b3c4d5e6f7`). Adresten dal ve bölge de alınır; **Dal** ve **Bölge** alanları doluysa onlar geçerlidir.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `amplify:ListJobs` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **İptal edilen iş hata sayılsın**: kapalıyken `CANCELLED` işler geçilir.
- **En fazla yaş (saat)**: biten son iş bundan eskiyse çalışmıyor sayılır. 0 kapalı.
- **Uç nokta**: boşsa `https://amplify.<bölge>.amazonaws.com`; VPC ya da FIPS uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### Heroku sürüm sonucu {#heroku-release}

Uygulamanın son 20 sürümü Heroku Platform API'sinden okunur (`GET /apps/{uygulama}/releases`, en yeni önce). En yeni biten sürümün durumu `failed` ise (release phase komutu başarısız; sürüm yayına alınmaz, önceki sürüm çalışmaya devam eder) çalışmıyor sayılır; ileti sürüm numarasını ve açıklamasını (`Deploy 1a2b3c4` gibi) gösterir. `succeeded` başarılıdır; süren (`pending`) sürüm beklenmez, ondan önceki sonuca bakılır. Yapılandırma değişikliği de yeni sürüm açar ve başarılı sayılır.

- **Uygulama**: uygulama adı ya da panelden yapıştırılan `https://dashboard.heroku.com/apps/<ad>` adresi.
- **API belirteci**: salt okunur belirteç önerilir: `heroku authorizations:create --scope read --description bekci`. Bekci yalnız okuma isteği yapar ve belirteci gizli alan olarak saklar.
- **En fazla yaş (saat)**: en yeni biten sürüm bundan eskiyse çalışmıyor sayılır. 0 kapalı.
- Belirteç iletiye yazılmaz. Heroku API istek sınırı (HTTP 429) için aralığı birkaç dakikadan kısa tutmayın.

#### GoCD boru hattı sonucu {#gocd-pipeline}

Boru hattının son çalışmaları GoCD API'sinden okunur (`GET /go/api/pipelines/<ad>/history`, yeni önce). Bir çalışmanın sonucu çalışan aşamalarından çıkar: biri `Failed` ise çalışmıyor sayılır; ileti boru hattını, çalışma numarasını, başarısız aşamayı ve ne kadar önce çalıştığını verir. Süren çalışmalar beklenmez; hiç çalışmamış aşamalar (ör. elle onay bekleyen) sayılmaz.

- **GoCD adresi**: sunucunun kök adresi (ör. `https://gocd.example.com`); sondaki `/go` ve tarayıcıdan yapıştırılan sayfa yolu atılır.
- **Boru hattı**: GoCD'deki boru hattı adı, olduğu gibi.
- **Kullanıcı adı + parola** ya da yalnız **kişisel erişim belirteci** (Bearer, kullanıcı menüsü > Personal Access Tokens). Boru hattını görme izni yeter; misafir erişimi açıksa ikisi de boş bırakılabilir.
- **En fazla yaş (saat)**: biten son çalışma bundan eskiyse çalışmıyor sayılır (gecelik zamanlama için 26). 0 kapalı.
- **İptal edilen çalışma hata sayılsın**: kapalıyken iptal edilen çalışmalar geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; parola ve belirteç iletiye yazılmaz.

#### Drone derleme sonucu {#drone-build}

Deponun son derlemeleri Drone API'sinden okunur (`GET /api/repos/<sahip>/<ad>/builds`, 50'şer, biten bir derleme bulunana dek en çok 200). Biten son derleme `failure` ya da `error` ise çalışmıyor sayılır; ileti depoyu, derleme numarasını, ne kadar önce bittiğini ve commit iletisinin ilk satırını verir. Süren, bekleyen, onay bekleyen, reddedilen ve atlanan derlemeler beklenmez; çekme isteği derlemeleri sayılmaz.

- **Drone sunucu adresi**: sunucunun web adresi (DRONE_SERVER_HOST); alt yolda çalışıyorsa yol dahil. Depo sayfasının adresi yapıştırılırsa kök adrese indirilir. Yönlendirme izlenmez.
- **Depo**: `sahip/ad` (ör. `ekip/web`); Drone'daki depo ya da derleme adresi yapıştırılırsa ad ayıklanır. Depo Drone'da etkin olmalı.
- **Dal**: boşsa tüm dallar; doluysa yalnız hedefi o dal olan derlemeler.
- **Erişim belirteci**: Drone hesap sayfasındaki kişisel belirteç; depoyu görebilen kullanıcı yeterli. Herkese açık depoda boş bırakılabilir. Belirteçsiz istekte Drone özel depoya da olmayan depoya da aynı yanıtı (401) verir; açık depoda yanlış belirteç fark edilmez.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik cron için 26). 0 kapalı.
- **Durdurulan boru hattı hata sayılsın**: kapalıyken durdurulan (`killed`) derlemeler geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; belirteç iletiye yazılmaz.

#### Travis CI derleme sonucu {#travis-build}

Deponun son derlemeleri (50'şer kayıt, en çok 4 sayfa) Travis CI API v3'ten okunur (`GET /repo/<sahip%2Fad>/builds`, `Travis-API-Version: 3`). Biten son derleme `failed` ya da `errored` ise çalışmıyor sayılır; ileti depoyu, derleme numarasını, ne kadar önce bittiğini ve commit iletisinin ilk satırını verir. Süren derlemeler beklenmez; çekme isteği derlemeleri sayılmaz (yalnız push, API ve cron).

- **Travis CI API adresi**: boşsa travis-ci.com (`https://api.travis-ci.com`); arayüz adresi (app.travis-ci.com) girilirse API adresine çevrilir. Travis CI Enterprise için `https://travis.example.com/api`. Yönlendirme izlenmez.
- **Depo**: `sahip/ad` (ör. `ekip/web`); Travis CI'daki depo ya da derleme adresi yapıştırılırsa ad ayıklanır.
- **Dal**: boşsa tüm dallar; doluysa yalnız o dalın derlemeleri.
- **API belirteci**: Travis CI hesap ayarlarındaki API belirteci (`travis token`), `Authorization: token` başlığıyla gönderilir; depoyu görebilen kullanıcı yeterli. Herkese açık depoda boş bırakılabilir. Travis özel depoyu belirteçsiz isteğe 404 ile gizler.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik cron için 26). 0 kapalı.
- **İptal edilen derleme hata sayılsın**: kapalıyken iptal edilen (`canceled`) derlemeler geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; belirteç iletiye yazılmaz.

#### AppVeyor derleme sonucu {#appveyor-build}

Projenin son 100 derlemesi AppVeyor API'sinden okunur (`GET /api/projects/<hesap>/<proje>/history`). Biten son derleme `failed` ise çalışmıyor sayılır; ileti projeyi, derleme sürümünü, ne kadar önce bittiğini ve commit iletisinin ilk satırını verir. Süren ve kuyruktaki derlemeler beklenmez; çekme isteği derlemeleri sayılmaz.

- **AppVeyor adresi**: boşsa ci.appveyor.com; AppVeyor Server için kendi adresiniz. Yönlendirme izlenmez.
- **Proje**: `hesap/proje` (ör. `ekip/web`); AppVeyor'daki proje ya da derleme adresi yapıştırılırsa ad ayıklanır.
- **Dal**: boşsa tüm dallar; doluysa yalnız o dalın derlemeleri.
- **API belirteci**: AppVeyor hesabındaki API belirteci (My Profile > API Keys), `Authorization: Bearer` başlığıyla gönderilir; projeyi görebilen kullanıcı yeterli. Herkese açık projede boş bırakılabilir.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik zamanlanmış derleme için 26). 0 kapalı.
- **İptal edilen derleme hata sayılsın**: kapalıyken iptal edilen (`cancelled`) derlemeler geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; belirteç iletiye yazılmaz.

#### Semaphore CI boru hattı sonucu {#semaphore-pipeline}

Projenin son boru hatları Semaphore API'sinden okunur (`GET /api/v1alpha/pipelines?project_id=`; proje adı verilirse kimlik önce `GET /api/v1alpha/projects/<ad>` ile bulunur). Biten son boru hattının sonucu `failed` ise çalışmıyor sayılır; ileti projeyi, boru hattı adını, sonuç nedenini (ör. `test`, `malformed`) ve ne kadar önce bittiğini verir. Süren ve kuyruktaki boru hatları beklenmez; otomatik iptal edilen (`canceled`) ve çekme isteği boru hatları sayılmaz.

- **Semaphore adresi**: `https://<kuruluş>.semaphoreci.com`; yalnız kuruluş adı da yazılabilir. Yönlendirme izlenmez.
- **Proje**: Semaphore'daki proje adı ya da proje kimliği; proje adresi yapıştırılırsa ad ayıklanır.
- **Dal**: boşsa tüm dallar; doluysa yalnız o dalın boru hatları.
- **API belirteci**: Semaphore hesabındaki API belirteci (Profile settings > API token), `Authorization: Token` başlığıyla gönderilir; projeyi görebilen kullanıcı yeterli.
- **En fazla yaş (saat)**: biten son boru hattı bundan eskiyse çalışmıyor sayılır (gecelik zamanlanmış çalışma için 26). 0 kapalı.
- **Elle durdurulan boru hattı hata sayılsın**: kapalıyken durdurulan (`stopped`) boru hatları geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; belirteç iletiye yazılmaz.

#### Woodpecker boru hattı sonucu {#woodpecker-pipeline}

Depo adı Woodpecker API'sinde (`GET /api/repos/lookup/<sahip>/<ad>`) kimliğe çevrilir, sonra deponun son boru hatları okunur (`GET /api/repos/<kimlik>/pipelines`, 50'şer, biten bir sonuç bulunana dek en çok 200). Biten son boru hattı `failure` ya da `error` ise çalışmıyor sayılır; ileti depoyu, boru hattı numarasını, ne kadar önce bittiğini ve commit iletisinin ilk satırını verir. Süren, bekleyen, onay bekleyen ve atlanan boru hatları beklenmez; çekme isteği boru hatları dalın sonucu olmadığından sayılmaz.

- **Woodpecker sunucu adresi**: sunucunun web adresi (WOODPECKER_HOST); alt yolda çalışıyorsa yol dahil. Woodpecker'daki bir sayfanın adresi yapıştırılırsa kök adrese indirilir. Yönlendirme izlenmez.
- **Depo**: `sahip/ad` (ör. `ekip/web`); deponun Gitea, GitHub ya da GitLab adresi yapıştırılırsa ad ayıklanır. Woodpecker'ın `.../repos/<kimlik>` adresinde depo adı olmadığı için kabul edilmez. Depo Woodpecker'da etkin olmalı.
- **Dal**: boşsa tüm dallar; doluysa yalnız o dalın boru hatları.
- **Erişim belirteci**: kullanıcı ayarlarındaki kişisel erişim belirteci; depoyu görebilen kullanıcı yeterli. Herkese açık depoda boş bırakılabilir.
- **En fazla yaş (saat)**: biten son boru hattı bundan eskiyse çalışmıyor sayılır (gecelik cron için 26). 0 kapalı.
- **Durdurulan boru hattı hata sayılsın**: kapalıyken durdurulan (`killed`) boru hatları geçilir, ondan önceki sonuca bakılır. Yeni gönderim gelince Woodpecker'ın kendisinin durdurduğu boru hattı açıkken de sayılmaz.
- Yalnız okunur; belirteç iletiye yazılmaz. Kuyruk ve işçi sayısı için ayrı **Woodpecker CI** türü var.

#### CircleCI boru hattı sonucu {#circleci-pipeline}

Projenin son boru hatları CircleCI API v2'den (`GET /api/v2/project/<kısa ad>/pipeline`), her birinin iş akışları da `GET /api/v2/pipeline/<kimlik>/workflow` ile okunur. Biten son boru hattı değerlendirilir: iş akışlarından biri `failed`, `error`, `failing` ya da `unauthorized` ise ya da boru hattı yapılandırma hatası verdiyse (`errored`) çalışmıyor sayılır; ileti projeyi, boru hattı numarasını, hatalı iş akışlarını ve ne kadar önce olduğunu verir. Süren ve onay bekleyen boru hatları beklenmez. Yeniden çalıştırılan iş akışında yalnız son çalıştırma sayılır. Dal boşken çekme isteği boru hatları (`pull/12`) atlanır; en çok son 20 boru hattına bakılır.

- **CircleCI adresi**: bulut için `https://circleci.com` (`app.circleci.com` girilirse kendiliğinden düzeltilir); CircleCI Server için kurulumunuzun adresi. Yönlendirme izlenmez.
- **Proje kısa adı**: `vcs/kuruluş/depo`, ör. `gh/ekip/web` ya da `bb/ekip/web`; GitLab ve GitHub App projelerinde `circleci/<kuruluş kimliği>/<proje kimliği>` (Project Settings > Overview). Yapıştırılan `app.circleci.com/pipelines/...` adresi kabul edilir.
- **Dal**: boşsa çekme istekleri dışında tüm dallar; doluysa yalnız o dalın boru hatları.
- **İş akışı**: boşsa boru hattının tüm iş akışları; doluysa yalnız bu addaki iş akışı.
- **Kişisel API belirteci**: User Settings > Personal API Tokens altında oluşturulur, `Circle-Token` başlığıyla gönderilir; proje API belirteçleri API v2 ile çalışmaz. Herkese açık projede boş bırakılabilir; istek sınırı aşılırsa (HTTP 429) ileti bunu söyler.
- **En fazla yaş (saat)**: biten son boru hattı bundan eskiyse çalışmıyor sayılır (gecelik zamanlama için 26). 0 kapalı.
- **İptal edilen iş akışı hata sayılsın**: kapalıyken iptal edilen boru hatları geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; belirteç iletiye yazılmaz.

#### TeamCity derleme sonucu {#teamcity-build}

TeamCity REST API'sinden (`GET /app/rest/builds?locator=buildType:(id:<kimlik>),state:finished,failedToStart:any,count:20`) derleme yapılandırmasının biten son 20 derlemesi okunur. Başlayamayan derlemeler (ör. depo okunamadı) de sayılır. Son derlemenin sonucu `FAILURE` ya da `ERROR` ise çalışmıyor sayılır; ileti yapılandırmayı, derleme numarasını, ne kadar önce bittiğini ve TeamCity'nin durum metnini (ör. kırılan test sayısı) verir. Süren derlemeler beklenmez.

- **TeamCity sunucu adresi**: kök adres; alt yolda çalışıyorsa yol dahil. Yapıştırılan sayfa adresi köke indirilir. Yönlendirme izlenmez.
- **Derleme yapılandırması kimliği**: ör. `Web_Derle` (yapılandırma ayarlarında "Build configuration ID"). Tarayıcı adresi (`.../buildConfiguration/Web_Derle`) yapıştırılırsa kimlik ayıklanır.
- **Dal**: boşsa varsayılan dal; doluysa o dalın derlemeleri (TeamCity'de görünen ad, ör. `main`; `refs/heads/main` genellikle eşleşmez).
- **Erişim belirteci**: Profil > Access Tokens; projeyi görebilen kullanıcı yeterli. Boşsa misafir erişimi (`/guestAuth`) denenir, kapalıysa ileti belirteç ister.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik derleme için 26). 0 kapalı.
- **İptal edilen derleme hata sayılsın**: kapalıyken iptal edilen derlemeler listeye alınmaz, ondan önceki sonuca bakılır.
- Yalnız okunur; belirteç iletiye yazılmaz.

#### Woodpecker CI {#woodpecker}

Sunucunun `/healthz` ucu her denetimde okunur (kimlik istemez; 200 ya da 204 sağlıklıdır). **Woodpecker sunucu adresi** sunucunun web adresidir (`WOODPECKER_HOST`, varsayılan port 8000); ajanların bağlandığı gRPC adresi (9000) değildir.

- **Yönetici belirteci**: kullanıcı ayarlarındaki kişisel erişim belirteci. Verilirse `GET /api/queue/info` okunur; bu uç yönetici hesabı ister (aksi halde 401/403 ve çalışmıyor). Boş: yalnız `/healthz`.
- **En çok bekleyen iş**: kuyrukta bekleyen iş (`pending_count`) bunu aşarsa çalışmıyor sayılır. 0: kapalı.
- **En az bağlı işçi**: bağlı işçi (`worker_count`, ajan başına yuva sayısı kadar) bunun altına düşerse çalışmıyor sayılır. 0: kapalı.
- **Duraklatılmış kuyruk sorun değil**: kapalıyken yönetici kuyruğu duraklattığında çalışmıyor sayılır.

#### SonarQube {#sonarqube}

Kimliksiz `GET /api/system/status` her denetimde okunur: durum `UP` değilse (`STARTING`, `DB_MIGRATION_NEEDED`, `DOWN` vb.) çalışmıyor sayılır. **SonarQube adresi** web adresidir (varsayılan port 9000); alt yolda çalışıyorsa `sonar.web.context` dahil yazılır.

- **Sistem parolası**: `sonar.web.systemPasscode` (`SONAR_WEB_SYSTEMPASSCODE`) değeri, `X-Sonar-Passcode` başlığıyla gönderilir. Verilirse `GET /api/system/health` okunur: `RED` her zaman çalışmıyor, nedenler (ve kümede sağlıksız düğümler) iletide.
- **Yönetici belirteci**: parola yoksa sistem yöneticisi (Administer System) hesabının kullanıcı belirteci kullanılır. Yetkisiz belirteç 401/403 ile çalışmıyor sayılır. İkisi de boşsa yalnız durum ucu okunur.
- **YELLOW durumda çalışmıyor say**: kapalıyken `YELLOW` çalışıyor sayılır, neden iletide görünür.

#### Prefect {#prefect}

Her denetimde `GET /health` okunur (`true` dışında çalışmıyor sayılır). **Prefect API adresi** API köküdür, `/api` ile biter (ör. `http://host:4200/api`); Prefect Cloud için çalışma alanı adresi (`https://api.prefect.cloud/api/accounts/<hesap>/workspaces/<çalışma alanı>`) yazılır.

- **API anahtarı**: Prefect Cloud anahtarı, `Authorization: Bearer` ile gönderilir.
- **Kimlik dizesi**: kendi sunucusunda `PREFECT_SERVER_API_AUTH_STRING` (`kullanıcı:parola`) açıksa aynı değer; Basic kimlik olarak gönderilir.
- **İş havuzlarını denetle**: `POST /work_pools/filter` ile duraklatılmamış havuzlardan `NOT_READY` (çalışan işçisi yok) olanların sayısı **Hazır olmayan havuz sınırı**nı (varsayılan 0) aşarsa çalışmıyor sayılır. **Havuzlar** boşsa hepsi; yazılan ad bulunamazsa çalışmıyor sayılır.
- **Geciken akışları denetle**: `POST /flow_runs/count` ile `Late` durumundaki akış sayısı **Geciken akış sınırı**nı (varsayılan 0) aşarsa çalışmıyor sayılır.

#### n8n {#n8n}

Sunucunun `/healthz/readiness` ucu her denetimde okunur (kimlik istemez; veritabanı bağlantısı ve migration'lar hazır değilse 503 ve çalışmıyor). Bu ucu olmayan eski sürümlerde `/healthz` okunur. **n8n adresi** n8n'in web adresidir (`N8N_HOST`, varsayılan port 5678).

- **API anahtarı**: Ayarlar > n8n API ile oluşturulan anahtar (`X-N8N-API-KEY`). Verilirse `GET /api/v1/executions?status=error` okunur; genel API kapalıysa (`N8N_PUBLIC_API_DISABLED`) çalışmıyor sayılır. Boş: yalnız hazır olma denetimi.
- **İş akışı süzgeci**: virgülle iş akışı kimlikleri (iş akışı adresindeki `/workflow/<kimlik>`, en çok 20). Olmayan kimlik çalışmıyor sayılır. Boş: tüm iş akışları.
- **En çok başarısız yürütme**: pencerede hatayla biten yürütme sayısı bunu aşarsa çalışmıyor sayılır (varsayılan 0: tek hata yeter). İş akışı başına en çok 1000 kayıt sayılır.
- **Pencere (dakika)**: başarısız yürütmelerin sayıldığı süre (varsayılan 60, 5-1440). Hata penceresinden çıkınca izleyici kendiliğinden düzelir.

#### Garage {#garage}

Garage yönetim API'si okunur. **Garage yönetim adresi** `[admin] api_bind_addr` adresidir (varsayılan 3903); S3 adresi (3900) değildir.

- **Yönetim belirteci** (`admin_token`) girilirse `GET /v2/GetClusterHealth` (eski sürümlerde `/v1/health`) okunur: durum `unavailable` (bazı bölümlerde çoğunluk yok, okuma ve yazma başarısız) ise çalışmıyor sayılır. İletide bağlı düğüm, depolama düğümü ve çoğunluklu bölüm sayıları görünür.
- **Bozulmuş (degraded) kümeyi çalışıyor say**: kapalıyken (varsayılan) bazı düğümleri kopuk ama çoğunluğu sağlanmış küme de çalışmıyor sayılır.
- **En az bağlı düğüm**: bağlı düğüm sayısı bunun altına düşerse çalışmıyor sayılır. 0: kapalı.
- Belirteç boşsa kimlik istemeyen `/health` ucu okunur: 200 dışı yanıt çalışmıyor sayılır; düğüm sayıları görünmez.

#### Harbor {#harbor}

Kimlik istemeyen `/api/v2.0/health` ucu okunur. **Harbor adresi** portalın kök adresidir; alt yolda çalışıyorsa yol da yazılır.

- Yanıttaki bileşenlerden (core, database, redis, registry, jobservice, trivy ...) durumu `healthy` olmayan varsa çalışmıyor sayılır; bileşenin hata metni iletide gösterilir.
- **Bileşenler**: virgülle ayrılmış adlar; yalnız bunlara bakılır, adı geçen ama yanıtta olmayan bileşen çalışmıyor sayılır.
- **Yok sayılan bileşenler**: durumu dikkate alınmayacak bileşenler (ör. tarama kapalıyken `trivy`).
- Çekirdek veritabanına ya da Redis'e ulaşamazken sağlık ucu yanıtı 30 saniyeye kadar bekletir; zaman aşımını 30 saniyenin üstünde tutun, yoksa ileti yalnız zaman aşımı der.

#### Logstash {#logstash}

İzleme API'sinin `/_node/stats/pipelines` ucu okunur. **Logstash adresi** API adresidir (`api.http.host` ve `api.http.port`, varsayılan 9600); `api.auth.type: basic` açıksa kullanıcı adı ve parola girilir.

- Genel durum `red` ise çalışmıyor sayılır; **Sarı durumda da çalışmıyor say** açıksa `yellow` da.
- **Pipeline'lar**: virgülle ayrılmış adlar; yalnız bunlara bakılır, adı geçen ama çalışmayan pipeline çalışmıyor sayılır. Boşsa noktayla başlayan iç pipeline'lar dışında tümüne bakılır.
- **Kuyruk doluluk sınırı (%)**: kalıcı kuyruk (`queue.type: persisted`) bu yüzdeyi aşarsa çalışmıyor sayılır; çıkış (ör. Elasticsearch) yavaşladığında kuyruk dolar. Bellek kuyruğu ölçülmez.
- **Başarısız yeniden yüklemeyi denetle**: son yapılandırma yeniden yüklemesi başarısızsa çalışmıyor sayılır, hata iletide gösterilir.

#### Apache Spark {#spark}

Spark standalone master web arayüzünün `/json/` ucu okunur. **Spark adresi** master web arayüzünün adresidir (`spark.master.ui.port`, varsayılan 8080; 7077 küme portu değil). Master durumu `ALIVE` değilse çalışmıyor sayılır; HA kurulumunda yedek master `STANDBY` döner, onu izliyorsanız **Yedek master kabul** seçeneğini açın. Spark'ın kendi Basic kimliği yoktur; önünde Basic kimlik isteyen bir vekil varsa kullanıcı adı ve parola girilir.

- **En az çalışan işçi**: `ALIVE` işçi sayısı bunun altına düşerse çalışmıyor sayılır.
- **Ölü işçileri say**: açıkken `DEAD` işçi sayısı **Ölü işçi sınırı**nı aşarsa çalışmıyor sayılır. Yeniden başlayan işçi yeni kimlikle kaydolur, eski kaydı bir süre (`spark.dead.worker.persistence`) `DEAD` kalır; bu yüzden varsayılan kapalıdır.
- **Uygulamalar**: virgülle ayrılmış uygulama adı ya da kimliği; etkin uygulamalarda bulunmayan ya da `RUNNING` olmayan (ör. kaynak bekleyen `WAITING`) uygulama çalışmıyor sayılır.

#### Dgraph {#dgraph}

Her denetimde alpha HTTP adresinde (varsayılan 8080) `GET /health?all` okunur; kümedeki tüm alpha ve zero örnekleri listelenir. Çalışmıyor sayılır:

- `healthy` olmayan örnek sayısı **En çok sağlıksız örnek** değerini (varsayılan 0) aşarsa (ilk 5 adres iletide),
- Sağlıklı alpha sayısı **En az sağlıklı alpha** değerinin (formda 1) altına düşerse,
- Alpha 503 dönerse (başlıyor ya da boşaltma kipinde),
- **Zero adresi** verilmişse (varsayılan 6080) `GET /state` okunur: lideri olmayan grup, ölü (`amDead`) üye ya da lider Zero yoksa.

Yönlendirmeler izlenmez. Dgraph `--security token=...` ile başlatıldıysa belirteç `X-Dgraph-AuthToken` başlığıyla gönderilir; sağlık ucu belirteci denetlemediği için yanlış belirteç burada görünmez.

#### Qdrant {#qdrant}

Her denetimde REST adresinde (varsayılan 6333) `GET /readyz` okunur; 503 çalışmıyor sayılır. Ardından `GET /cluster` okunur. Dağıtık kip açıksa raft lideri yoksa, uzlaşma iş parçacığı `working` değilse (hata iletide) ya da ulaşılabilen eş sayısı **En az eş** değerinin altındaysa çalışmıyor sayılır. Dağıtık kip kapalıysa (tek düğüm) **En az eş** 2 ve üstüyse çalışmıyor sayılır.

Qdrant ölen eşi listeden çıkarmaz; ona ulaşılamadığını yalnız lider düğüm bildirir. **En az eş** 0 ise ulaşılamayan eş sayısı yalnız iletide görünür. Lider olmayan düğümü izleyen izleyici ölen başka bir eşi göremez, bu yüzden her düğüm için ayrı izleyici açın.

**Koleksiyonlar** virgülle girilirse her biri için `GET /collections/{ad}` okunur: durumu `red` olan, iyileştirici hatası veren ya da bulunamayan koleksiyon çalışmıyor sayılır; `yellow` ve `grey` (iyileştirme sürüyor) sayılmaz. API anahtarı verilirse `api-key` başlığıyla gönderilir (salt okunur anahtar yeterli). Yönlendirmeler izlenmez.

#### Weaviate {#weaviate}

Her denetimde REST adresinde (varsayılan 8080) `GET /v1/.well-known/ready` okunur; 503 çalışmıyor sayılır. Ardından `GET /v1/nodes` okunur: durumu `HEALTHY` olmayan düğüm sayısı (`UNHEALTHY`, `UNAVAILABLE`, `TIMEOUT`; `INDEXING` sayılmaz) **En çok sağlıksız düğüm** (varsayılan 0) değerini aşarsa ya da düğüm sayısı **En az düğüm** değerinin altındaysa çalışmıyor sayılır. Kapanan düğüm bu listeden tamamen düşer, sağlıksız görünmez: çok düğümlü kümede kaybı yakalamak için **En az düğüm** alanına düğüm sayısını yazın.

**Salt okunur parçaları denetle** açıksa `/v1/nodes?output=verbose` okunur ve `READONLY` durumundaki parça (disk kullanımı eşiği aşılınca Weaviate yazmayı kapatır) çalışmıyor sayılır. API anahtarı verilirse `Authorization: Bearer` ile gönderilir. Yönlendirmeler izlenmez.

#### Manticore Search {#manticore}

Her denetimde HTTP adresinde (varsayılan 9308) `POST /sql?mode=raw` ile `SHOW STATUS` çalıştırılır; yanıt okunamazsa ya da hata dönerse çalışmıyor sayılır, açık kalma süresi iletide görünür. Replikasyon kümesi varsa (`cluster_<ad>_node_state`) düğüm durumu `synced` ya da `donor` değilse, küme durumu `primary` değilse ya da küme boyutu **En az küme boyutu** değerinin (0 = kapalı) altındaysa çalışmıyor sayılır. **Küme adı** verilirse yalnız o küme denetlenir ve yoksa çalışmıyor sayılır. Yönlendirmeler izlenmez.

#### ksqlDB {#ksqldb}

Her denetimde ksqlDB sunucusunda (varsayılan 8088) `GET /healthcheck` okunur. `isHealthy` değeri `false` ise ya da yanıt HTTP 503 ise çalışmıyor sayılır; sağlıksız bileşenler (`metastore`, `kafka`, `commandRunner`) iletide adlarıyla görünür.

- **Sorguları denetle**: `POST /ksql` ile `SHOW QUERIES;` çalıştırılır; `ERROR` ya da `UNRESPONSIVE` durumdaki kalıcı sorgu sayısı **En çok hatalı sorgu** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır, ileti ilk sorguların kimliğini içerir.
- **Kullanıcı adı / Parola**: ksqlDB'de Basic kimlik açıksa. Kullanıcının sorgu listeleme yetkisi yoksa ileti bunu söyler.

#### Vespa {#vespa}

Her denetimde container düğümünde (varsayılan 8080) `GET /state/v1/health` okunur; `status.code` `up` değilse (`initializing`, `down`) çalışmıyor sayılır ve Vespa'nın verdiği ileti gösterilir. Ardından belge okumayan boş bir arama yapılır (`/search/?yql=select * from sources * where false&hits=0`): sağlık ucu içerik düğümleri (searchnode, distributor) düşse de `up` dediği için, aramada arka uç iletişim hatası ya da zaman aşımı çalışmıyor sayılır ve hangi içerik kümesinin yanıt vermediği gösterilir. Uygulamada arama ucu yoksa (yalnız belge API'si) bu adım atlanır. Adres config sunucusuysa (19071) ileti container adresini girmenizi söyler. Kopyalanan adres (`/search/?...`, `/document/v1/...`, `/state/v1/health`) köke iner.

- **Config sunucusu adresi**: girilirse config sunucusunda (varsayılan 19071) da aynı uç okunur; orası sağlıksızsa da çalışmıyor sayılır.
- **Erişim belirteci**: bu uçlarda Vespa kimlik istemez; adres kimlik isteyen bir ters vekil arkasındaysa Bearer belirteci gönderilir. Yönlendirmeler izlenmez.

#### Quickwit {#quickwit}

Her denetimde REST adresinde (varsayılan 7280) `GET /health/readyz` okunur; 200 değilse (hazır değilken 503) çalışmıyor sayılır.

- **Kümeyi denetle**: `GET /api/v1/cluster` okunur. Hazır düğüm sayısı **En az hazır düğüm** değerinin (0 = kapalı) altındaysa ya da ölü düğüm sayısı **En çok ölü düğüm** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır; ölü düğümlerin kimliği iletide görünür. Yeniden başlayıp hazır olan düğümün eski kaydı ölü sayılmaz.
- **Erişim belirteci**: Quickwit'in kendi kimlik doğrulaması yoktur; adres kimlik isteyen bir ters vekil arkasındaysa Bearer belirteci gönderilir. Yönlendirmeler izlenmez.

#### Apache Pinot {#pinot}

Her denetimde controller adresinde (varsayılan 9000) `GET /health` ve `GET /cluster/info` okunur; 200 değilse çalışmıyor sayılır. Broker ya da server adresi girilirse ileti controller adresini ister. Kopyalanan arayüz adresi (`/#/tables`) köke iner. **Tablolar** alanına virgülle ayrılmış tablo adları girilirse (en çok 30) her biri için olması gereken parçalar (`GET /tables/<ad>/idealstate`) çevrim içi olanlarla (`GET /tables/<ad>/externalview`) karşılaştırılır: kopyalarından biri `ERROR` olan ya da hiç `ONLINE`/`CONSUMING` kopyası olmayan parça (segment) sorunlu sayılır ve toplam **En çok sorunlu parça** değerini (varsayılan 0) aşarsa çalışmıyor sayılır; sorunlu tablolar iletide görünür. Bir server düşünce Pinot parçalarını yaklaşık 20-30 saniye sonra listeden çıkarır. Çevrim içi kopyası kalan ama eksik kopyası olan parçalar yalnız iletide yazılır. Tablo yoksa ya da tablonun çalışan broker sunucusu yoksa (sorgu yapılamaz) çalışmıyor sayılır. Kullanıcı adı girilirse Basic kimlik gönderilir; yalnız izlenen tablolarda `READ` yetkisi yeterlidir, tablo girilmezse küme bilgisini okuyabilen bir kullanıcı gerekir. Yönlendirmeler izlenmez.

#### Apache Doris {#doris}

Her denetimde FE HTTP adresinde (varsayılan 8030) `GET /api/health` okunur. Kapalı BE sayısı (`total_backend_num - online_backend_num`) **En çok kapalı BE** değerini (varsayılan 0) aşarsa ya da çevrim içi BE sayısı **En az çevrim içi BE** değerinin (formda 1) altındaysa çalışmıyor sayılır; yanıttaki `code` 0 değilse de çalışmıyor sayılır.

Kullanıcı adı girilip **FE düğümlerini denetle** açılırsa `GET /rest/v2/manager/node/frontends` Basic kimlikle okunur ve `Alive` olmayan FE sayısı **En çok kapalı FE** değerini (varsayılan 0) aşarsa çalışmıyor sayılır; kapalı FE adresleri iletide görünür. Yönlendirmeler izlenmez. MySQL protokol portu (9030) ya da BE portu (8040) değil, FE HTTP portu girilmelidir; kopyalanan arayüz adresi (`/System`, `/Playground`) köke iner. FE listesini okumak için yetki gerekmez: `CREATE USER bekci IDENTIFIED BY '...'` ile açılan, hiç yetki verilmemiş kullanıcı yeterlidir. `/api/health` parolayı denetlemez; yanlış parola yalnız FE denetimi açıkken görülür. Doris kapanan BE'yi yaklaşık 20-30 saniye sonra kapalı sayar. Birden çok FE varsa FE denetimini açın: ana FE durduğunda diğer FE `/api/health` isteğine yanıt vermeyi sürdürür. Doris 4.0.5 ile (iki FE, bir BE) denendi.

#### Milvus {#milvus}

Her denetimde metrik adresinde (varsayılan 9091) `GET /healthz` istenir (`Content-Type: application/json` başlığıyla; Milvus bileşen ayrıntısını yalnız bu başlıkla verir). Durumu `Healthy` ya da `StandBy` olmayan bileşen (`Initializing`, `Abnormal`, `Stopping`) çalışmıyor sayılır; bileşen ayrıntısı gelmezse yanıt `OK` değilse çalışmıyor sayılır. `/healthz` 404 dönerse proxy adresindeki `/api/v1/health` denenir (2.6'da yok; 19530 portu girilirse ileti 9091'i önerir). Milvus 2.6'da koordinatörler tek `mixcoord` bileşenine birleşti: bileşen süzgecindeki `rootcoord`, `datacoord`, `querycoord`, `indexcoord` adları yanıtta yoksa `mixcoord` olarak denetlenir. Tarayıcıdan kopyalanan WebUI adresi (`:9091/webui/...`) köke iner. Milvus 2.6.8 tek başına kurulumla denendi.

**Bileşenler** virgülle girilirse (ör. `rootcoord, querynode`) yalnız bu bileşenlere bakılır; yanıtta olmayan bileşen çalışmıyor sayılır. Dağıtık kurulumda her bileşenin kendi metrik portu vardır; her biri için ayrı izleyici ya da tek düğümlü kurulumda (standalone) tek izleyici yeterlidir. Yönlendirmeler izlenmez.

#### ScyllaDB {#scylla}

Düğümün REST API'sinden `/storage_service/operation_mode`, `/gossiper/endpoint/down/` ve `/gossiper/endpoint/live/` okunur. **ScyllaDB REST API adresi** `scylla.yaml` içindeki `api_address:api_port` adresidir (varsayılan `127.0.0.1:10000`; uzaktan izlemek için `api_address` değiştirilmeli ya da ajan düğümün kendisinde çalışmalı); CQL portu 9042 değildir. Düğüm kipi `NORMAL` değilse (`STARTING`, `JOINING`, `LEAVING`, `DRAINING`, `DRAINED`, `DECOMMISSIONED`) çalışmıyor sayılır. REST API'nin kimlik doğrulaması yoktur; önünde Basic kimlik isteyen bir vekil varsa kullanıcı adı ve parola girilir.

- **Kapalı düğüm sınırı**: düğümün gossip ile kapalı gördüğü düğüm sayısı bunu aşarsa çalışmıyor sayılır (varsayılan 0); ilk beş adres iletide yazılır.
- **En az canlı düğüm**: canlı düğüm sayısı (düğümün kendisi dahil) bunun altına düşerse çalışmıyor sayılır. 0: kapalı.

#### Trino / Presto {#trino}

Koordinatörün kimliksiz `/v1/info` ucu okunur. **Trino koordinatör adresi** koordinatörün HTTP adresidir (`http-server.http.port`, varsayılan 8080). Koordinatör başlatılıyorsa (`starting`) ya da durumu `ACTIVE` değilse (`SHUTTING_DOWN`, `DRAINING`) çalışmıyor sayılır; adres bir işçiyse koordinatör adresi istenir. Presto (prestodb) da aynı uçları sunar.

- **En az etkin işçi**: verilirse istemci protokolüyle (`/v1/statement`) `system.runtime.nodes` sorgulanır; koordinatör dışındaki `active` düğüm sayısı bunun altına düşerse çalışmıyor sayılır, etkin olmayan düğümler iletide listelenir. Tek düğümlü kurulumda (koordinatör iş de yürütür) 0 bırakın.
- **Kullanıcı adı / parola**: sorgu kullanıcısı `X-Trino-User` başlığıyla gönderilir (boşsa `bekci`); parola verilirse Basic kimlik de eklenir. Trino parola girişini yalnız HTTPS ile kabul eder. Erişim denetimi açıksa kullanıcının `system.runtime.nodes` okuma izni olmalıdır.

#### Hadoop HDFS {#hdfs}

NameNode web arayüzünün `/jmx` ucundan `NameNodeStatus`, `FSNamesystemState` ve `FSNamesystem` MBean'leri okunur. **HDFS NameNode adresi** web arayüzünün adresidir (Hadoop 3'te `dfs.namenode.http-address`, varsayılan 9870; Hadoop 2'de 50070). NameNode güvenli kipteyse (`safeMode`, yazma kapalı) çalışmıyor sayılır. HA kurulumunda yedek NameNode `standby` döner; onu izliyorsanız **Yedek NameNode kabul** seçeneğini açın. Kerberos (SPNEGO) korumalı arayüz desteklenmez; önünde Basic kimlik isteyen bir vekil varsa kullanıcı adı ve parola girilir.

- **Ölü DataNode sınırı**: ölü DataNode sayısı bunu aşarsa çalışmıyor sayılır (varsayılan 0); devreden çıkarılmış (decommissioned) ölü düğümler sayılmaz.
- **Kayıp blok sınırı**: `MissingBlocks` bunu aşarsa çalışmıyor sayılır (varsayılan 0); kayıp blok, hiçbir kopyası okunamayan veridir.
- **En az canlı DataNode**: canlı DataNode sayısı bunun altına düşerse çalışmıyor sayılır. Hiç canlı DataNode yoksa sınırlardan bağımsız olarak çalışmıyor sayılır.
- **DFS doluluk sınırı (%)**: DataNode disklerinin doluluğu (`CapacityTotal` içinden kalan alan; aynı diskteki HDFS dışı veri de sayılır) bu yüzdeyi aşarsa çalışmıyor sayılır. İletide yalnız HDFS verisinin payı da `DFS %` olarak yazılır. 0: kapalı.

Tarayıcıdan kopyalanan arayüz adresi (`/dfshealth.html#tab-overview` gibi) köke indirilir.

#### Hadoop YARN {#yarn}

Her denetimde ResourceManager web adresinde (varsayılan 8088) `GET /ws/v1/cluster/info` okunur; `state` değeri `STARTED` değilse çalışmıyor sayılır. HA kurulumda `haState` değeri `STANDBY` olan RM yalnız **Yedek (STANDBY) ResourceManager da çalışıyor sayılsın** açıksa çalışıyor sayılır (yedek RM için düğüm sayıları okunmaz). Etkin RM'de `GET /ws/v1/cluster/metrics` okunur:

- Sağlıksız (UNHEALTHY) NodeManager sayısı **En çok sağlıksız düğüm** sınırını (varsayılan 0) aşarsa,
- Kayıp (LOST, kalp atışı kesilen) NodeManager sayısı **En çok kayıp düğüm** sınırını (varsayılan 0) aşarsa,
- Etkin NodeManager sayısı **En az etkin düğüm** değerinin (formda 1) altına düşerse çalışmıyor sayılır. Hiç etkin NodeManager yoksa sınırlardan bağımsız olarak çalışmıyor sayılır.

Tarayıcıdan kopyalanan arayüz adresi (`/cluster/apps`, `/ui2/#/...` gibi) köke indirilir. Yönlendirmeler izlenmez: etkin olmayan RM'ye verilen adres ileti olarak bildirilir. Ters vekil arkasındaysa isteğe bağlı Basic kimlik girilebilir; Kerberos (SPNEGO) desteklenmez.

#### Apache NiFi {#nifi}

Her denetimde NiFi REST API'de (2.x varsayılanı `https://sunucu:8443`) `GET /nifi-api/flow/cluster/summary` ve `GET /nifi-api/flow/status` okunur. Çalışmıyor sayılır:

- Kümelenmiş düğüm kümeye bağlı değilse ya da bağlı olmayan düğüm sayısı **En çok bağlı olmayan düğüm** sınırını (varsayılan 0) aşarsa (tek düğümlü kurulumda bakılmaz),
- Geçersiz (invalid) bileşen sayısı **En çok geçersiz bileşen** sınırını (varsayılan 0) aşarsa,
- **En çok durmuş bileşen** ya da **En çok kuyruktaki FlowFile** girilmişse (0 = kapalı) bu sınırlar aşılırsa.

Kimlik: **Kullanıcı adı** ve parola girilirse her denetimde `POST /nifi-api/access/token` ile belirteç alınır (tek kullanıcı ya da LDAP girişi). Gelişmiş ayarlardaki sabit belirtecin süresi dolar (varsayılan 12 saat). İzleme kullanıcısına NiFi politikalarında "view the user interface" ve "access the controller" (okuma) izni yeterlidir. Kendinden imzalı sertifika için TLS doğrulamasını kapatın.

Tarayıcıdan kopyalanan pano adresi (`/nifi/#/process-groups/...`) köke iner. Taze NiFi 2.x kurulumunda tek kullanıcı adı ve parolası kapsayıcı günlüğünde (`Generated Username`) yazar.

#### Fluentd {#fluentd}

Her denetimde Fluentd `monitor_agent` girdisinin HTTP ucundan (varsayılan 24220; yapılandırmada `<source> @type monitor_agent`) `GET /api/plugins.json` okunur. Yalnız çıkış eklentileri değerlendirilir:

- Eklenti şu an yeniden deniyorsa ve art arda başarısız gönderim sayısı **En çok başarısız gönderim** sınırını (formda 5; 0 = her yeniden deneme) aşarsa,
- `buffer_queue_length` **En çok kuyruktaki parça** değerini aşarsa (0 = denetleme),
- Boş arabellek oranı (`buffer_available_buffer_space_ratios`) **En az boş arabellek (%)** değerinin (formda 10) altına düşerse çalışmıyor sayılır,
- `forward` çıkışının sağlıklı hedefi kalmadıysa (`healthy_nodes_count` 0) çalışmıyor sayılır.

Fluentd süren yeniden denemeyi yalnız `monitor_agent` girdisinde `include_retry true` varsa bildirir (varsayılan kapalı); bu satırı ekleyin. Yoksa ileti bunu söyler ve yalnız hiç başarılı gönderim yapamamış çıkış yakalanır: tüm gönderimler geri alınmış, kuyruk dolu ve sayı sınırın üstünde.

**Eklentiler** alanına virgülle `@id` ya da `@type` yazılırsa yalnız bunlara bakılır; bulunamayan eklenti çalışmıyor sayılır. Ters vekil arkasındaysa isteğe bağlı Basic kimlik girilebilir.

#### Apache Storm {#storm}

Her denetimde Storm UI adresinde (varsayılan 8080) `GET /api/v1/cluster/summary` ve `GET /api/v1/nimbus/summary` okunur; çalışmıyor sayılır:

- Lider (Leader) durumda Nimbus yoksa,
- Bağlı supervisor sayısı **En az supervisor** değerinin (formda 1) altına düşerse,
- **En az boş yuva** verilmişse (0 = kapalı) boş işçi yuvası sayısı bunun altına düşerse,
- **Topolojiler** doluysa `GET /api/v1/topology/summary` okunur; adı ya da kimliği verilen topoloji yoksa ya da durumu `ACTIVE` (geçici `REBALANCING` dahil) değilse.

Yönlendirmeler izlenmez. UI ya da ters vekil Basic kimlik istiyorsa kullanıcı adı ve parola girilebilir; Kerberos desteklenmez.

#### Celery {#celery}

Flower'ın HTTP API'sinden `/api/workers?status=true` okunur; işçinin çevrimiçi olup olmadığı Flower'ın olay akışındaki kalp atışından gelir (işçiler olay göndermeli: `celery worker -E` ya da `worker_send_task_events`). **Flower adresi** Flower'ın kök adresidir (varsayılan 5555; `--url_prefix` kullanılıyorsa önek dahil). Flower 2 API'yi kimlik doğrulaması olmadan kapalı tutar: `--basic-auth` ile açıldıysa kullanıcı adı ve parola girilir, yoksa Flower'da `FLOWER_UNAUTHENTICATED_API=true` ayarlanmalıdır. OAuth girişi API'yi yönlendirir; o durumda ek olarak `--basic-auth` tanımlayın.

- **İşçiler**: virgülle ayrılmış işçi adları (`celery@web1`) ya da `@` sonrasındaki makine adları; verilirse yalnız bunlara bakılır, Flower'ın görmediği ad çalışmıyor sayılır. Boşsa Flower'ın gördüğü tüm işçiler sayılır; hiç işçi yoksa çalışmıyor sayılır.
- **Çevrimdışı işçi sınırı**: çevrimdışı işçi sayısı bunu aşarsa çalışmıyor sayılır (varsayılan 0). Flower kapanan işçiyi kendisi yeniden başlatılana dek çevrimdışı gösterir; kalıcı olarak kaldırılan işçiler için İşçiler süzgecini ya da bu sınırı kullanın.
- **En az çevrimiçi işçi**: çevrimiçi işçi sayısı bunun altına düşerse çalışmıyor sayılır. 0: kapalı.
- **Kuyruk sınırı**: verilirse `/api/queues/length` okunur; bir kuyrukta bekleyen ileti bunu aşarsa çalışmıyor sayılır. RabbitMQ aracısında Flower'ın `--broker_api` ayarı gerekir. **Kuyruklar** ile yalnız adı verilen kuyruklara bakılır; yalnız işçilerin dinlediği kuyruklar görünür.

#### Apache Flink {#flink}

JobManager REST API'sinden `/overview` (görev yöneticisi ve yuva sayısı) ile `/jobs/overview` (işler) okunur. **Flink adresi** web arayüzünün adresidir (`rest.port`, varsayılan 8081). Flink'in kendi kimlik doğrulaması yoktur; önünde Basic kimlik isteyen bir vekil varsa kullanıcı adı ve parola girilir.

- **Başarısız iş sınırı**: durumu `FAILED`, `FAILING` ya da `RESTARTING` olan iş sayısı bunu aşarsa çalışmıyor sayılır (varsayılan 0). Aynı adla yeniden gönderilen işlerde yalnız en son başlatılan sayılır; düzelip yeniden gönderilen iş eski başarısız kaydıyla alarm vermez.
- **İşler**: virgülle ayrılmış iş adları ya da iş kimlikleri; yalnız bunlara bakılır ve `RUNNING` olmayan (bulunamayan dahil) iş çalışmıyor sayılır.
- **En az görev yöneticisi**: kayıtlı TaskManager sayısı bunun altına düşerse çalışmıyor sayılır.

#### Jenkins {#jenkins}

Jenkins API'sinden `/computer/api/json` ile tüm düğümler (yerleşik düğüm dahil) okunur. **Jenkins adresi** kök adres olmalı; Jenkins alt yolda çalışıyorsa yol da yazılır (ör. `https://ci.example.com/jenkins`).

- **Düğümler**: virgülle ayrılmış düğüm adları; yalnız bunlar sayılır, bulunamayan düğüm çalışmıyor sayılır. Boşsa tüm düğümler.
- **Çevrimdışı düğüm sınırı**: çevrimdışı düğüm sayısı bunu aşarsa çalışmıyor sayılır (0 = tek düğüm bile); iletide kopma nedeninin ilk satırı gösterilir. Elle geçici çevrimdışı alınan düğümler **Geçici çevrimdışını say** açık değilse sayılmaz.
- **Kuyruk sınırı / Bekleme sınırı (dk)**: verilirse `/queue/api/json` da okunur; bekleyen iş sayısı ya da en eski işin bekleme süresi sınırı aşarsa çalışmıyor sayılır (0 = kapalı).
- **Kullanıcı adı / API belirteci**: anonim okuma kapalıysa gerekir (Basic kimlik); belirteç kullanıcının Security > API Token sayfasında oluşturulur ve gizli saklanır. Okuma (Overall/Read) yetkisi yeterlidir.

#### Jenkins iş sonucu {#jenkins-job}

Jenkins API'sinden (`GET /job/<klasör>/job/<iş>/api/json?tree=builds[...]`) işin son 20 derlemesi okunur. Biten son derlemenin sonucu `FAILURE` ise çalışmıyor sayılır; ileti iş yolunu, derleme numarasını, sonucu ve ne kadar önce bittiğini verir. Süren derlemeler beklenmez.

- **Jenkins adresi**: kök adres; alt yolda çalışıyorsa yolu da yazın (ör. `https://ci.example.com/jenkins`). Yönlendirme izlenmez (oturum açma sayfasına yönlendirme iletide görünür).
- **İş**: iş adı; klasör ya da çok dallı işte yol (`ekip/web`, `proje/main`). Tarayıcı adresindeki `job/ekip/job/web` biçimi de kabul edilir.
- **Kullanıcı adı + API belirteci**: anonim okuma kapalıysa gerekir; iş üzerinde Job/Read yetkili kullanıcı yeterli.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik iş için 26). 0 kapalı.
- **UNSTABLE hata sayılsın**: kapalıyken testleri başarısız derleme (`UNSTABLE`) çalışıyor sayılır, sonuç iletide görünür.
- **İptal edilen derleme hata sayılsın**: kapalıyken `ABORTED` ve `NOT_BUILT` derlemeler geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; belirteç iletiye yazılmaz.

#### Portainer {#portainer}

Her denetimde kimliksiz `GET /api/system/status` (2.18 öncesi sürümlerde `/api/status`) okunur; yanıt gelmezse çalışmıyor sayılır. **Portainer adresi** kök adrestir (varsayılan https 9443, http 9000), Edge ajanı portu (8000) değildir.

- **API anahtarı**: verilirse `/api/endpoints` ile ortamlar da okunur. Kullanıcı ayarlarındaki Access tokens bölümünden oluşturulur, gizli saklanır (`X-API-Key`). Anahtarın sahibi yalnız erişebildiği ortamları görür.
- **En çok kapalı ortam**: kapalı (Status 2) ya da Edge ortamında sinyal (heartbeat) göndermeyen ortam sayısı bunu aşarsa çalışmıyor sayılır (0: hepsi bağlı olmalı). İlk 5 ortam adı iletide.
- **Ortamlar**: virgülle ayrılmış ad ya da kimlik; verilirse yalnız bunlar değerlendirilir, bulunamayan ortam çalışmıyor sayılır.

#### Rundeck {#rundeck}

Her denetimde API belirteciyle (`X-Rundeck-Auth-Token`) `GET /api/41/system/info` okunur; yanıt gelmezse ya da yürütme kipi `passive` ise çalışmıyor sayılır. **Rundeck adresi** kök adrestir (varsayılan 4440). Belirteç kullanıcı profilindeki User API Tokens bölümünden oluşturulur, gizli saklanır; sistem bilgisini okuyabilmesi için `system` kaynağında `read` yetkisi (ACL) gerekir.

- Belirtecin rolünde sistem okuma yetkisi yoksa Rundeck kipi vermez; bu da çalışmıyor sayılır ve ileti nedeni söyler.
- **Pasif kip kabul**: bakım ya da yedek (HA) sunucusu için işaretlenirse `passive` kip çalışmıyor sayılmaz.
- **Pencere (dk)**: verilirse projelerin son N dakikada `failed` biten yürütmeleri sayılır (0: kapalı); toplam **En çok başarısız yürütme** sınırını aşarsa çalışmıyor sayılır. İletide proje başına sayı ve ilk iş adları yer alır.
- **Projeler**: virgülle ayrılmış proje adları; boşsa belirtecin görebildiği tüm projeler (en çok 50). Pencere verilmişken belirteç hiçbir projeyi göremiyorsa çalışmıyor sayılır. Bulunamayan proje çalışmıyor sayılır.
- **API sürümü**: varsayılan 41 (Rundeck 4.0+); eski sürümler için düşürülebilir.

#### Ollama {#ollama}

Her denetimde `GET /api/version` okunur (varsayılan 11434); yanıt yoksa çalışmıyor sayılır ve ileti Ollama sürümünü içerir. Kimlik isteğe bağlıdır: Ollama kimlik isteyen bir ters vekil arkasındaysa Bearer belirteci. Kopyalanan API adresi (OpenAI uyumlu `/v1`, `/api/tags`) kök adrese indirilir.

- **Modeller**: virgülle ayrılmış model adları (ör. `llama3.2, qwen2.5-coder:7b`; etiketsiz ad `:latest` sayılır). `GET /api/tags` ile her birinin indirilmiş olduğuna bakılır; eksik model çalışmıyor sayılır. Etiketsiz ad yalnız `:latest` ile eşleşir: `smollm2:135m` indirilmişse `smollm2` eksik sayılır, ileti indirilen etiketi söyler.
- **Bellekte olsun**: `GET /api/ps` ile modellerin bellekte (yüklü) olduğuna bakılır. Model girilmemişse en az bir model bellekte olmalıdır. Ollama boşta kalan modeli `keep_alive` süresinden sonra bellekten çıkardığı için bu seçeneği yalnız model sürekli yüklü tutuluyorsa (`OLLAMA_KEEP_ALIVE=-1`) açın.

#### NVIDIA Triton {#triton}

Her denetimde Triton HTTP ucunda (varsayılan 8000) `GET /v2/health/ready` okunur; 200 değilse (hazır değilse Triton 400 verir) çalışmıyor sayılır. Yönlendirmeler izlenmez. Çalışırken ileti `GET /v2` ile okunan sunucu sürümünü verir. Aynı KServe V2 protokolünü konuşan sunucular (Seldon MLServer, KServe) da izlenebilir; ileti o zaman sunucunun adını da yazar. Kopyalanan `/v2/...` adresi köke indirilir.

- **Model**: girilirse `GET /v2/models/<ad>/ready` denetlenir; model yüklü ya da hazır değilse çalışmıyor sayılır.
- **Model sürümü**: girilirse `GET /v2/models/<ad>/versions/<sürüm>/ready` denetlenir; boşsa Triton kendi sürüm politikasına göre karar verir.
- **Erişim belirteci**: Triton kimlik doğrulayan bir vekilin arkasındaysa Bearer belirteci olarak gönderilir.

#### LiteLLM {#litellm}

Her denetimde LiteLLM vekilinde (varsayılan 4000) kimliksiz `GET /health/readiness` okunur; 200 değilse ya da `status` connected değilse çalışmıyor sayılır (veritabanı koptuğunda LiteLLM 503 verir). Yönlendirmeler izlenmez. Çalışırken ileti LiteLLM sürümünü verir.

- **Veritabanı bağlı olmalı**: açıksa yanıttaki `db` alanı connected değilse çalışmıyor sayılır.
- **Model sağlığını denetle**: açıksa `GET /health` okunur; sağlıksız model sayısı **Sağlıksız model sınırı**nı aşarsa çalışmıyor sayılır. Bu uç her modele gerçek bir istek gönderir; sağlayıcı ücreti doğabileceği için aralığı uzun tutun.
- **Yönetici anahtarı**: Bearer olarak gönderilen master key ya da sanal anahtar; model sağlığı için gerekir. Model sağlığı kapalıyken `GET /v1/models` ile anahtar denenir, reddedilirse (HTTP 401/403) çalışmıyor sayılır.

#### Tyk Gateway {#tyk}

Her denetimde Tyk Gateway'de (varsayılan 8080) kimliksiz `GET /hello` okunur. Yanıttaki `status` fail ise ya da `details` içinde bir bileşen (redis, dashboard, rpc) fail ise çalışmıyor sayılır ve ileti bileşeni ile hatasını verir. warn varsayılan olarak çalışıyor sayılır, uyarılı bileşen iletide görünür. Yönlendirmeler izlenmez. Çalışırken ileti Tyk sürümünü verir.

- **Sağlık yolu**: gateway ayarında `health_check_endpoint_name` değiştirildiyse yeni yol; boşsa `/hello`.
- **Uyarıyı kesinti say**: açıksa warn durumu da çalışmıyor sayılır.

#### OpenFGA {#openfga}

Her denetimde OpenFGA HTTP portunda (varsayılan 8080; gRPC portu 8081 değil) kimliksiz `GET /healthz` okunur; 200 değilse ya da durum `SERVING` değilse çalışmıyor sayılır. Yönlendirmeler izlenmez.

- **Mağaza kimliği**: isteğe bağlı. Verilirse `GET /stores/{id}` okunur; mağaza yoksa, silinmişse ya da anahtar reddedilirse çalışmıyor sayılır. Çalışırken ileti mağaza adını verir. Boş bırakılıp anahtar verilirse anahtar `GET /stores` ile sınanır; reddedilirse çalışmıyor sayılır.
- **Ön paylaşımlı anahtar**: OpenFGA `--authn-method=preshared` ile çalışıyorsa mağaza denetimi için gerekir; Bearer anahtarı olarak gönderilir. OIDC kimliği desteklenmez.

#### Hasura {#hasura}

Her denetimde Hasura GraphQL Engine sunucusunda (varsayılan 8080) kimliksiz `GET /healthz` okunur; 200 değilse ya da yanıt `OK` değilse çalışmıyor sayılır (veritabanına ulaşılamazsa Hasura 500 `ERROR` verir). Meta veri tutarsızsa Hasura 200 `WARN` döner: denetim çalışıyor sayılır ve ileti bunu belirtir. Ardından `GET /v1/version` okunur ve sürüm iletiye yazılır. Yönlendirmeler izlenmez.

- **Katı denetim**: açıksa `?strict=true` gönderilir; meta veri tutarsızsa (eksik tablo, kopuk uzak şema) çalışmıyor sayılır.

#### Directus {#directus}

Her denetimde Directus sunucusunda (varsayılan 8055) `GET /server/health` okunur; durum `error` ise (HTTP 503) ya da yanıt 200 değilse çalışmıyor sayılır. `warn` (ör. yavaş veritabanı) çalışıyor sayılır ve iletide belirtilir. Yönlendirmeler izlenmez.

- Directus 12 ve sonrası sağlık ucunu kimliksiz isteğe kapatır (403). Belirteç yoksa `GET /server/info` okunur: sunucu ya da veritabanı durunca çalışmıyor sayılır, `warn` ve `error` ayrıntısı görülmez.
- **Yönetici belirteci**: isteğe bağlı, Directus 12 için önerilir; yönetici rolündeki bir kullanıcının statik belirteci Bearer olarak gönderilir. Yönetici olmayan kullanıcının belirteciyle yalnız genel durum okunur. Yönetici belirteciyle sürüm ve sorunlu denetimlerin adları (ör. `database:responseTime`) iletiye yazılır; belirteç reddedilirse çalışmıyor sayılır.
- **Uyarıyı çalışmıyor say**: açıksa `warn` durumu da çalışmıyor sayılır; Directus 12 için belirteç gerekir.

#### Paperless-ngx {#paperless}

Her denetimde Paperless-ngx sunucusunda (varsayılan 8000) `GET /api/status/` okunur; yönetici (superuser) kullanıcının API belirteci `Authorization: Token` olarak gönderilir. Veritabanı, Redis, Celery, arama dizini, sınıflandırıcı, tutarlılık denetimi ya da (3.x'te açıksa) yapay zeka dizininden biri `ERROR` ise çalışmıyor sayılır ve bileşenin adı iletiye yazılır. `WARNING` (ör. sınıflandırıcı henüz eğitilmedi) ve uygulanmamış migration çalışıyor sayılır, iletide belirtilir. Belirteç reddedilirse (401) ya da yönetici yetkisi yoksa (403) çalışmıyor sayılır. Yönlendirmeler izlenmez.

- **Uyarıyı çalışmıyor say**: açıksa `WARNING` durumu ve uygulanmamış migration da çalışmıyor sayılır.

#### Listmonk {#listmonk}

Her denetimde Listmonk sunucusunda (varsayılan 9000) kimliksiz `GET /health` okunur (yoksa `/api/health`); 200 ve `data` alanı `true` değilse çalışmıyor sayılır. Bu uç veritabanı kapalıyken de 200 döndüğü için ardından `GET /api/public/lists` okunur; 400 ya da 5xx yanıtı veritabanının okunamadığı anlamına gelir ve çalışmıyor sayılır. API kullanıcısı ve belirteç verilirse (Ayarlar > Kullanıcılar altında açılan API kullanıcısı) `GET /api/config` `Authorization: token <kullanıcı>:<belirteç>` başlığıyla okunur: sürüm iletiye eklenir, ayar değişikliği yeniden başlatma bekliyorsa (`needs_restart`) iletide belirtilir; 401/403 kimlik reddi olarak çalışmıyor sayılır. Yönlendirmeler izlenmez.

#### Supabase {#supabase}

Her denetimde kendi barındırılan Supabase'in ağ geçidinden (Envoy ya da Kong, varsayılan 8000) üç bileşen anahtarla (`apikey` ve `Authorization: Bearer` başlıkları) okunur:

- **Auth:** `GET /auth/v1/health`; sürümü iletiye eklenir.
- **REST (PostgREST):** olmayan bir tablo istenir; PostgREST'in kendi "tablo yok" yanıtı (HTTP 404, `PGRST205`) ayakta olduğunu gösterir. Kök adres `/rest/v1/` güncel sürümlerde anon anahtara kapalı olduğu için (HTTP 403) kullanılmaz.
- **Storage:** `GET /storage/v1/bucket`; bu istek veritabanına gider.

Yanıt vermeyen bileşenler HTTP koduyla iletiye yazılır. Anahtar olarak `.env` dosyasındaki `ANON_KEY` ya da `SUPABASE_PUBLISHABLE_KEY` yeterlidir; reddedilirse iletide söylenir. Tarayıcıdan kopyalanan Studio adresi kök adrese indirilir.

Veritabanı durduğunda Auth sağlık ucu ve REST önbellekten yanıt vermeyi sürdürür; kesinti yalnız `storage (HTTP 500)` olarak görünür. Bileşenlerden Storage'ı çıkarırsanız veritabanı için ayrı bir PostgreSQL izleyicisi ekleyin. Realtime, Edge Functions ve Studio denetlenmez.

- **Bileşenler**: isteğe bağlı, virgülle `auth`, `rest`, `storage`; boşsa üçü de denetlenir (ör. Storage kullanmıyorsanız `auth,rest`).

#### OpenProject {#openproject}

Her denetimde OpenProject'in `GET /health_checks/all.json` ucu okunur (okcomputer: `default`, `database`, `worker`, `mail`, `puma` ve benzeri denetimler `success` ile döner; biri düşerse OpenProject 500 verir). `success` değeri false olan denetim çalışmıyor sayılır, adı ve iletisi iletiye yazılır. Arka plan işçisi çalışmıyorsa `worker` düşer ve monitör çalışmıyor sayılır; PostgreSQL yeniden başladıktan sonra `worker` düşük kalıyorsa işçi iş almayı bırakmıştır, OpenProject işçisini de yeniden başlatın. `worker_backed_up` (iş kuyruğu birikmesi) ve `puma` (istek birikmesi) uyarıdır: monitör çalışıyor kalır, uyarı iletiye yazılır; **Kuyruk birikmesini kesinti say** açıksa çalışmıyor sayılır. `OPENPROJECT_HEALTH__CHECKS__AUTHENTICATION__PASSWORD` ayarlıysa o parolayı girin; kullanıcı adı OpenProject'te sabittir (`health_checks`), boş bırakılabilir. Kopyalanan sayfa adresi (`/projects/demo/work_packages`, `/login`) köke iner. Alt yol varsa adrese yazın; yönlendirmeler izlenmez.

#### Plausible CE {#plausible}

Her denetimde kendi barındırılan Plausible Community Edition sunucusunda kimliksiz `GET /api/health` okunur; yanıt `postgres`, `clickhouse`, `sites_cache` ve (3.x ile) `sessions` bileşenlerini `"ok"` ya da hata değeriyle verir (biri başarısızsa Plausible 500 döner). Bileşenlerden biri `ok` değilse, yanıt 200 değilse ya da gövde Plausible sağlık JSON'u değilse çalışmıyor sayılır; düşen bileşenler değerleriyle iletiye yazılır (PostgreSQL düşünce denetlenemeyen `sites_cache` ayrıca yazılmaz). Plausible bir alt yolda yayınlanıyorsa adrese o yolu da yazın. Tarayıcıdan kopyalanan pano adresi (`/sites`, `/<site>?period=day`, `/share/<site>?auth=...`) köke iner. Yönlendirmeler izlenmez. Plausible CE 3.1.0 ile denendi.

#### Redash {#redash}

Her denetimde Redash sunucusunda `GET /status.json` okunur; istek yönetici kullanıcının API anahtarıyla `Authorization: Key` başlığında gönderilir (yönetici olmayan anahtar 403, anahtarsız istek giriş sayfasına yönlendirme alır). Redash veritabanına ya da Redis'e ulaşamazsa uç 500 döner; yanıt 200 değilse ya da `version` ve `redis_used_memory` alanları yoksa çalışmıyor sayılır. **Çalışanları denetle** açıksa `GET /api/admin/queries/rq_status` (Redash 10 ve sonrası) ile askıda olmayan çalışan sayısı **En az çalışan** değerinin altındaysa çalışmıyor sayılır. **Kuyruk sınırı** 0'dan büyükse kuyruklarda bekleyen iş toplamı bu sınırı aşınca çalışmıyor sayılır; eski (Celery) sürümlerde kuyruk boyları `status.json` içindeki `manager.queues` alanından okunur. Redis bellek kullanımı ve güncel olmayan sorgu sayısı iletiye yazılır. Yönlendirmeler izlenmez.

#### Argo CD {#argocd}

Her denetimde Argo CD sunucusunda `GET /api/v1/applications` okunur; istek API belirteciyle `Authorization: Bearer` başlığında gönderilir (belirteç `apiKey` yetkili yerel hesaptan `argocd account generate-token` ile alınır, `applications, get` okuma izni yeter; RBAC'ın göstermediği uygulamalar sayılmaz). Sağlığı `Degraded` ya da `Missing` olan uygulama sayısı **En çok sağlıksız uygulama** sınırını aşarsa çalışmıyor sayılır; ilk beş uygulama adı iletiye yazılır. `OutOfSync` uygulamalar iletiye yazılır, "Eşitlenmemişi sağlıksız say" açıksa onlar da sağlıksız sayılır; `Progressing` yalnız iletiye eklenir. **Projeler** (tam ad) ve **Uygulamalar** (sonda `*` önek) süzgeçleri yalnız seçilenleri sayar; süzgece uyan uygulama yoksa çalışmıyor sayılır. `--rootpath` ile alt yolda yayınlanıyorsa adrese o yolu da yazın. Yönlendirmeler izlenmez.

#### Gitea / Forgejo {#gitea}

Her denetimde sunucuda kimliksiz `GET /api/healthz` okunur; Gitea ve Forgejo burada genel `status` ile `database:ping` ve `cache:ping` denetimlerini `pass`, `warn` ya da `fail` olarak verir (veritabanı düşerse 500 ve `fail` döner). Genel durum ya da bir denetim `fail` ise, yanıt 200 değilse ya da gövde sağlık JSON'u değilse çalışmıyor sayılır; düşen denetimler çıktılarıyla iletiye yazılır. `warn` iletiye yazılır, "Uyarıyı çalışmıyor say" açıksa çalışmıyor sayılır. Sağlıklıyken `GET /api/v1/version` ile sürüm iletiye eklenir (girişsiz görüntüleme kapalıysa atlanır). Alt yolda yayınlanıyorsa adrese o yolu da yazın. Yönlendirmeler izlenmez.

#### Graylog {#graylog}

Her denetimde önce kimliksiz `GET /api/system/lbstatus` okunur: düğüm `DEAD` (yük dengeleyiciden çıkarılmış, HTTP 503) ise çalışmıyor sayılır, `THROTTLED` iletiye yazılır. Sonra `GET /api/system/indexer/cluster/health` ile dizin kümesinin (OpenSearch/Elasticsearch) sağlığı okunur; istek API belirteciyle (Basic `<belirteç>:token`) ya da kullanıcı adı ve parolayla gönderilir, kullanıcıya `indexercluster:read` izni yeterlidir. `red` çalışmıyor sayılır; `yellow` atanmamış parça sayısıyla iletiye yazılır, "Yellow durumunu çalışmıyor say" açıksa çalışmıyor sayılır. Sağlıklıyken `GET /api/system` ile sürüm eklenir, mesaj işleme duraklatılmışsa bu da iletiye yazılır. Adresi `/api` olmadan yazın; alt yolda yayınlanıyorsa o yolu da ekleyin. Yönlendirmeler izlenmez.

#### Netdata {#netdata}

Her denetimde Netdata ajanında `GET /api/v1/alarms` okunur; yanıt yalnız tetiklenmiş uyarıları (`WARNING`, `CRITICAL`) verir. `CRITICAL` uyarı varsa çalışmıyor sayılır, uyarılar grafik, ad ve değerle iletiye yazılır (ilk 5). `WARNING` iletiye yazılır, "Uyarıyı (WARNING) çalışmıyor say" açıksa çalışmıyor sayılır. Susturulmuş (silenced) uyarılar sayılmaz. Uyarı süzgecine virgülle uyarı adı, grafik ya da `grafik.ad` yazılabilir; sonda `*` önek eşler (ör. `disk_*`). Ajanda Bearer koruması açıksa belirteç `Authorization: Bearer` ile gönderilir. Sağlıklıyken `GET /api/v1/info` ile sürüm eklenir. Adresi `/api/v1` olmadan yazın. Yönlendirmeler izlenmez.

#### Scrutiny {#scrutiny}

Her denetimde Scrutiny web arayüzünde kimliksiz `GET /api/summary` okunur. `device_status` sıfır değilse disk başarısızdır (1 S.M.A.R.T., 2 Scrutiny eşiği, 3 ikisi); başarısız disk sayısı "İzin verilen başarısız disk" değerini (varsayılan 0) aşınca çalışmıyor sayılır ve diskler aygıt adı ve modelle iletiye yazılır (ilk 5). "Sıcaklık sınırı" (0 kapalı) verilirse son ölçülen sıcaklığı bunu aşan disk de çalışmıyor sayılır. Arşivlenmiş diskler sayılmaz. Disk süzgecine virgülle aygıt adı (`sda`), seri no ya da WWN yazılır, sonda `*` önek eşler; süzgece uyan disk yoksa çalışmıyor sayılır. Scrutiny `basepath` ile alt yolda çalışıyorsa adrese alt yolu da yazın; tarayıcıdan kopyalanan `/web/...` adresi de kabul edilir. Diskleri Scrutiny toplayıcısı günceller: toplayıcı durursa son bilinen durum görünmeye devam eder, onu ayrı bir Push izleyicisiyle izleyin. 404 ve yönlendirme ayrı iletiyle çalışmıyor sayılır; yönlendirme izlenmez.

#### Coolify {#coolify}

Her denetimde Coolify panelinde `GET /api/v1/applications` okunur; istek API belirteciyle `Authorization: Bearer` başlığında gönderilir. Belirteci Keys & Tokens > API tokens bölümünde `read` yetkisiyle açın; Ayarlar > Advanced > API Access açık olmalıdır. Uygulama durumu `durum:sağlık` biçimindedir (`running:healthy`, `running:unknown`, `exited:unhealthy`, `degraded:unhealthy`); durdurulmuş (`exited`), bozulmuş (`degraded`) ya da `unhealthy` uygulama sayısı **En çok sağlıksız uygulama** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır ve ilk beş uygulamanın adı durumuyla iletiye yazılır. `running:unknown` (sağlık denetimi tanımsız) çalışıyor sayılır; `starting`/`restarting` yalnız iletiye eklenir.

Uygulama durumu iki sorunu tek başına göstermez; izleyici ikisini de sağlıksız sayar ve nedenini yazar:

- **Sunucuya ulaşılamıyor**: Coolify uygulamanın sunucusuna bağlanamayınca `server_status` `false` olur (4.7.13 ölçümünde 50-75 saniye sonra). Durum önce `running` kalır, birkaç dakika sonra konteynerler çalışıyor olsa bile bütün uygulamalar `exited` yapılır; bu yüzden "Durdurulmuşları sayma" açıkken de sağlıksız sayılır.
- **Çökme döngüsü**: durum `running` ile `restarting` arasında gidip gelir. Uygulama en az 3 kez çöküp yeniden başladıysa ve son çökme 5 dakikadan yeniyse sağlıksızdır. Coolify yeniden başlatma sınırına ulaşıp uygulamayı durdurduysa "Durdurulmuşları sayma" açıkken de sağlıksız sayılır.

- **Uygulamalar**: isteğe bağlı, virgülle uygulama adları; sonda `*` önek demektir. Süzgece uyan uygulama yoksa çalışmıyor sayılır.
- **Durdurulmuşları sayma**: bilerek durdurulan uygulamalar sağlıksız sayılmaz, sayıları iletiye yazılır.
- Sağlıklıyken `GET /api/v1/version` ile sürüm iletiye eklenir. Hizmetler (services) ve veritabanları bu türde sayılmaz. Yönlendirmeler izlenmez.
- API kapalıysa, belirtecin `read` yetkisi yoksa ya da panelin adresi izinli IP listesinde değilse ileti nedeni ayrı ayrı yazar. Belirteç yalnız ait olduğu ekibin uygulamalarını görür.

#### AWX / Ansible Automation Platform {#awx}

Her denetimde önce `GET /api/v2/ping/` okunur (Ansible Automation Platform 2.5 ağ geçidinde `/api/controller/v2/ping/`, 404 gelirse kendiliğinden denenir). Kimlik **Belirteç** (OAuth2 ya da kişisel erişim belirteci, Bearer; okuma kapsamı yeter) ya da kullanıcı adı ve parola (Basic) ile verilir.

- Kapasitesi 0 olan örnek (instance) varsa izleyici çalışmıyor sayılır, adlar iletiye yazılır; `hop` düğümleri sayılmaz. Yöneticinin devre dışı bıraktığı örnek sorun sayılmaz, iletide sayısı yazılır (kullanıcı örnekleri görebiliyorsa); hepsi devre dışıysa ya da hiç örnek kayıtlı değilse çalışmıyor sayılır.
- 5 dakikadan uzun süredir kalp atışı göndermeyen örnek de çalışmıyor sayılır: görev hizmeti aniden durunca web arayüzü açılmaya devam eder, kapasite de eski değerinde kalabilir.
- AWX, kullanıcının göremediği işler için hata değil boş liste verir. Bu yüzden sistem denetçisi ya da yönetici olmayan ve hiçbir iş göremeyen kullanıcıda izleyici çalışmıyor sayılır. En kolayı kullanıcıyı **System Auditor** yapmaktır; yalnız bazı şablonları gören kullanıcı yalnız onların işlerini saydırır.
- Son **İş penceresi** dakikada (varsayılan 60) `failed` ya da `error` durumuyla biten işler `GET /jobs/?status__in=failed,error&finished__gt=...` ile sayılır. Sayı **En çok başarısız iş** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 işin adı numarasıyla iletiye yazılır.
- Yalnız playbook işleri sayılır; proje (SCM) ve envanter güncellemeleri, iş akışları ve iptal edilen işler sayılmaz.
- **İzlenecek işler** süzgeci (virgülle, sonda `*` önek, büyük/küçük harf ayrımı yok) yalnız uyan iş adlarını sayar. Tarayıcıdan kopyalanan adres (`/#/jobs/...`) kendiliğinden köke iner. AWX ayarlarında Basic kimlik kapalıysa belirteç kullanın. Sağlıklıyken sürüm iletiye eklenir. Yönlendirmeler izlenmez.

#### Rancher {#rancher}

Her denetimde Rancher sunucusunda alt kümeler `GET /v3/clusters` ile okunur; API anahtarı `Authorization: Bearer token-xxxxx:gizli` başlığında gönderilir. Anahtarı Account & API Keys bölümünde **No scope** (kapsamsız) olarak açın; tek kümeye kapsamlı anahtar 401 alır. Anahtarın sahibi izlenecek kümelerin üyesi olmalıdır, salt okunur rol yeterlidir. Tarayıcıdan kopyalanan pano adresi (`/dashboard/c/local/explorer`) kendiliğinden köke iner.

- Rancher anahtar süresini varsayılan 90 günle sınırlar (`auth-token-max-ttl-minutes` ayarı); süresiz istenen anahtar da 90 günde dolar. Dolan anahtar yanlış anahtarla aynı 401 yanıtını verir, dolmadan yenileyin.
- Küme görme yetkisi olmayan anahtara Rancher hata değil boş liste verir; bu yüzden hiç küme dönmezse izleyici çalışmıyor sayılır.
- `state` değeri `active` olmayan (ör. `unavailable`, `pending`, `waiting`, `provisioning`, `error`) ya da `Ready` koşulu `False` olan küme sorunlu sayılır; Ready kalarak `updating` durumundaki küme yalnız iletide sayılır. Sorunlu sayısı **En çok sorunlu küme** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 kümenin adı durumuyla iletiye yazılır.
- **İzlenecek kümeler** süzgeci (virgülle, sonda `*` önek) yalnız uyan kümeleri sayar; hiçbiri uymazsa çalışmıyor sayılır.
- Sağlıklıyken `GET /v3/settings/server-version` ile sürüm iletiye eklenir. Yönlendirmeler izlenmez.

#### Veeam Backup & Replication {#veeam}

Her denetimde backup sunucusunun REST API'sinde (Veeam 12 ve sonrası, varsayılan port 9419) `POST /api/oauth2/token` ile kullanıcı adı ve parolayla belirteç alınır, sonra `GET /api/v1/jobs/states` okunur; her istekte `x-api-version` başlığı (varsayılan `1.1-rev0`) gönderilir ve sonda oturum `POST /api/oauth2/logout` ile kapatılır. Veeam konsolunda en az **Backup Viewer** rolü olan bir kullanıcı yeterlidir.

- Son sonucu (`lastResult`) `Failed` olan iş sayısı **En çok başarısız iş** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 iş adı iletiye yazılır. `Warning` ile bitenler iletide sayılır; **Uyarıyla biten iş de çalışmıyor sayılsın** açıksa onlar da çalışmıyor sayar. Devre dışı işler sayılmaz.
- **İzlenecek işler** süzgeci (virgülle, sonda `*` önek) yalnız uyan işleri sayar; hiçbiri uymazsa çalışmıyor sayılır.
- Sağlıklıyken `GET /api/v1/serverInfo` ile sürüm iletiye eklenir. Yönlendirmeler izlenmez. Kendi imzalı sertifika için TLS doğrulamasını kapatabilirsiniz.

#### OPNsense {#opnsense}

Her denetimde OPNsense'te `GET /api/routes/gateway/status` okunur; API anahtarı ve gizli değeri Basic kimlik olarak gönderilir. Anahtarı System > Access > Users bölümünde, yalnız **System: Gateways** (güncelleme denetimi için ayrıca **System: Firmware**) yetkisi olan bir kullanıcı için açın.

- Durumu Online olmayan (Offline, Packetloss, Latency, Offline (forced)) ağ geçidi sorunlu sayılır. Sorunlu sayısı **En çok sorunlu ağ geçidi** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 ağ geçidinin adı durumuyla iletiye yazılır.
- **İzlenecek ağ geçitleri** süzgeci (virgülle, sonda `*` önek) yalnız uyan ağ geçitlerini sayar; hiçbiri uymazsa çalışmıyor sayılır.
- **Ağ geçidi izlemesini OPNsense'te açın.** Yeni kurulumda WAN ağ geçitlerinin izlemesi kapalıdır; OPNsense izlemediği ağ geçidini hat kopsa bile Online gösterir ve Bekci arızayı göremez. System > Gateways > Configuration bölümünde ağ geçidini düzenleyip **Disable Gateway Monitoring** kutusunu kaldırın, gerekirse **Monitor IP** girin. İzlenmeyen ağ geçitlerinin sayısı iletiye yazılır.
- Ağ geçidi listesi boş gelirse çalışmıyor sayılır: OPNsense arka plan hizmeti (configd) durunca önce yanıtı geciktirir (zaman aşımı), sonra boş liste verir.
- Adres olarak tarayıcıdaki sayfa adresi de girilebilir (`https://fw.ornek.com/ui/core/dashboard`), köke indirilir.
- `GET /api/core/firmware/status` ile bekleyen güncelleme iletiye ve sürüm iletiye eklenir; **Bekleyen güncellemede çalışmıyor say** açıksa güncelleme beklerken izleyici çalışmıyor sayılır. Bekci denetimi kendisi başlatmaz: OPNsense yeniden başladıktan sonra güncellemeleri hiç denetlememişse ya da sunucuya ulaşamamışsa iletide yazar; System > Settings > Cron bölümünde **Firmware update check** komutunu zamanlayın. Yönlendirmeler izlenmez. Kendi imzalı sertifika için TLS doğrulamasını kapatabilirsiniz.

#### UniFi Network {#unifi}

Her denetimde UniFi Network uygulamasının yerel Integration API'si okunur (Network 9.0 ve sonrası); anahtar `X-API-KEY` başlığıyla gönderilir. Anahtarı Network uygulamasında Settings > Control Plane > Integrations bölümünde açın. Adres UniFi OS konsolu (ör. `https://192.168.1.1`, istek `/proxy/network/integration/v1`) ya da kendi barındırılan Network uygulaması olabilir (`/proxy/network` yoksa `/integration/v1` denenir).

- Her sitenin cihaz listesinde durumu ONLINE (ya da UPDATING) olmayan benimsenmiş cihaz çevrimdışı sayılır; benimsenmeyi bekleyen (PENDING_ADOPTION) cihazlar sayılmaz. Çevrimdışı sayısı **En çok çevrimdışı cihaz** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 cihazın adı durumuyla iletiye yazılır (birden çok sitede `site/cihaz` biçiminde).
- **İzlenecek siteler** (site adı ya da iç adı, ör. `default`) ve **İzlenecek cihazlar** süzgeçleri virgülle yazılır, sonda `*` önek demektir; hiçbiri uymazsa çalışmıyor sayılır.
- Network uygulamasının sürümü iletiye eklenir. Yönlendirmeler izlenmez. Kendi imzalı sertifika için TLS doğrulamasını kapatabilirsiniz.

#### PRTG {#prtg}

Her denetimde PRTG Network Monitor'da `GET /api/table.json?content=sensors` okunur; API belirteci `apitoken` sorgu parametresiyle gönderilir. Belirteci Kurulum > Hesap Ayarları > API Anahtarları bölümünde (PRTG 22.2 ve sonrası) **salt okunur** olarak açın; belirteç adreste gittiği için adresi `https://` ile yazın.

- `status_raw` değeri 5 (Down), 13 (Down, onaylı) ya da 14 (Down, kısmi) olan sensör sorunlu sayılır; **Warning sensörler de sorunlu sayılsın** açıksa 4 (Warning) da. Sayı **En çok çalışmayan sensör** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 sensör `cihaz / sensör (durum)` biçiminde iletiye yazılır.
- Warning (4) ve Unusual (10) sensörler iletide sayılır; duraklatılmış sensörler (7-12) sayılmaz.
- **İzlenecek cihazlar** ve **İzlenecek gruplar** süzgeçleri (virgülle, sonda `*` önek) yalnız uyan sensörleri sayar; hiçbiri uymazsa çalışmıyor sayılır.
- Sağlıklıyken `GET /api/status.json` ile sürüm iletiye eklenir. Yönlendirmeler izlenmez; hata iletilerine adres (ve belirteç) yazılmaz.

#### Nagios XI {#nagiosxi}

Her denetimde Nagios XI REST API'sinden `GET /nagiosxi/api/v1/objects/hoststatus` ve `servicestatus` okunur; API anahtarı `apikey` sorgu parametresiyle gönderilir. Anahtar kullanıcının Hesabım > API anahtarı bölümünde görünür; kullanıcıya API erişimi verilmiş olmalı, salt okunur kullanıcı yeterli. Anahtar adreste gittiği için adresi `https://` ile yazın; yalnız sunucu adı yazılırsa `/nagiosxi` eklenir.

- `current_state` 1 (DOWN) ya da 2 (UNREACHABLE) olan ana makine ve 2 (CRITICAL) olan servis sorunlu sayılır; **WARNING servisler de sorun sayılsın** açıksa 1 (WARNING) servis de. Sayı **En çok sorun** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 ad `ana makine (DOWN)` ya da `ana makine / servis (CRITICAL)` biçiminde iletiye yazılır.
- Onaylanmış (acknowledged) ya da planlı bakımdaki sorunlar **Onaylı ve bakımdaki sorunlar da sayılsın** kapalıyken sayılmaz, iletide ayrıca sayılır; WARNING ve UNKNOWN servisler de iletide sayılır.
- **İzlenecek ana makineler** süzgeci (virgülle, sonda `*` önek) ana makineleri ve onların servislerini süzer; hiçbiri uymazsa çalışmıyor sayılır.
- `GET /nagiosxi/api/v1/system/status` Nagios çekirdeğinin çalışmadığını bildirirse (durumlar bayattır) izleyici çalışmıyor sayılır; çalışıyorsa Nagios Core sürümü iletiye eklenir. Yönlendirmeler izlenmez; hata iletilerine adres (ve anahtar) yazılmaz.

#### Zabbix {#zabbix}

Her denetimde Zabbix JSON-RPC API'sine (`<adres>/api_jsonrpc.php`) önce kimliksiz `apiinfo.version`, sonra `problem.get` gönderilir. API belirteci Kullanıcılar > API belirteçleri bölümünde oluşturulur (Zabbix 5.4 ve üstü); 6.4 ve üstünde `Authorization: Bearer` başlığıyla, daha eskisinde isteğin `auth` alanıyla gönderilir. Belirtecin kullanıcısı izlenecek ana makine gruplarını okuyabilmeli; salt okunur kullanıcı yeterli. Kullanıcının rolünde API erişimi açık olmalı (Kullanıcılar > Kullanıcı rolleri; Zabbix 8.0'ın varsayılan rollerinde yalnız Super admin'de açık).

- **En düşük önem** (0 Not classified - 5 Disaster, varsayılan 3 Average) ve üstündeki açık sorunlar sayılır. Sayı **En çok sorun** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 sorun adı `ad (High)` biçiminde iletiye yazılır.
- Onaylanmış (acknowledged) ya da bakım nedeniyle bastırılmış (suppressed) sorunlar **Onaylı ve bakımdaki sorunlar da sayılsın** kapalıyken sayılmaz, iletide ayrıca sayılır.
- **İzlenecek ana makine grupları** (virgülle, sonda `*` önek) `hostgroup.get` ile kimliklere çevrilir; hiçbiri uymazsa çalışmıyor sayılır.
- Belirtecin kullanıcısı hiç ana makine göremiyorsa (izinsiz kullanıcı grubu) 0 sorun yeşil sayılmaz, izleyici çalışmıyor sayılır.
- Zabbix 6.0 ve üstünde, belirteç Super admin kullanıcısınınsa `hanode.get` ile sunucu süreci de denetlenir: etkin düğüm yoksa ya da son erişimi 5 dakikadan eskiyse izleyici çalışmıyor sayılır (sunucu süreci durunca web arayüzü eski sorunları vermeyi sürdürür). Diğer kullanıcılarda bu adım atlanır.
- Çalışırken Zabbix sürümü iletiye eklenir. Yönlendirmeler izlenmez; hata iletilerine belirteç yazılmaz.

#### Icinga 2 {#icinga2}

Her denetimde Icinga 2 REST API'sinden (varsayılan port 5665) önce `GET /v1/status/IcingaApplication`, sonra `GET /v1/objects/hosts` ve yalnız sorunlu servisler için `GET /v1/objects/services?filter=service.state!=0` okunur; kimlik Basic ile gönderilir. `api-users.conf` içinde ayrı bir `ApiUser` açın; `permissions = [ "status/query", "objects/query/Host", "objects/query/Service" ]` yeterli. Yalnız sunucu adı yazılırsa `:5665` eklenir. Sertifika çoğu kurulumda Icinga'nın kendi CA'sıyla imzalıdır; bu CA güvenilmiyorsa TLS doğrulamasını kapatın.

- `state` 1 olan ana makine DOWN (`last_reachable` false ise UNREACHABLE), 2 olan servis CRITICAL sorunlu sayılır; **WARNING servisler de sorun sayılsın** açıksa 1 (WARNING) servis de. Sayı **En çok sorun** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 ad `ana makine (DOWN)` ya da `ana makine / servis (CRITICAL)` biçiminde iletiye yazılır.
- Onaylanmış (`acknowledgement`) ya da planlı bakımdaki (`downtime_depth`) sorunlar **Onaylı ve bakımdaki sorunlar da sayılsın** kapalıyken sayılmaz, iletide ayrıca sayılır; WARNING ve UNKNOWN servisler de iletide sayılır.
- **İzlenecek ana makineler** süzgeci (virgülle, sonda `*` önek) ana makineleri ve onların servislerini süzer; hiçbiri uymazsa çalışmıyor sayılır.
- Çalışırken Icinga sürümü iletiye eklenir. Yönlendirmeler izlenmez; hata iletilerine parola yazılmaz.

#### Checkmk {#checkmk}

Her denetimde Checkmk REST API'sinden (`<site adresi>/check_mk/api/1.0`) önce `GET /version`, sonra `GET /domain-types/host/collections/all` ve yalnız sorunlu servisler için `query` süzgeçli (`state != 0`) `GET /domain-types/service/collections/all` okunur; kimlik `Authorization: Bearer <kullanıcı> <parola>` ile gönderilir. Adrese site adını yazın (ör. `https://checkmk.ornek.com/mysite`). İzleme için ayrı bir otomasyon kullanıcısı (automation secret) açın; ana makine ve servisleri görebilmesi yeterli, yazma izni gerekmez.

- `state` 1 olan ana makine DOWN, 2 olan UNREACHABLE; 2 olan servis CRIT sorunlu sayılır; **WARN servisler de sorun sayılsın** açıksa 1 (WARN) servis de. Sayı **En çok sorun** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 ad `ana makine (DOWN)` ya da `ana makine / servis (CRIT)` biçiminde iletiye yazılır.
- Onaylanmış (`acknowledged`) ya da planlı bakımdaki (`scheduled_downtime_depth`) sorunlar **Onaylı ve bakımdaki sorunlar da sayılsın** kapalıyken sayılmaz, iletide ayrıca sayılır; WARN ve UNKNOWN servisler de iletide sayılır.
- **İzlenecek ana makineler** süzgeci (virgülle, sonda `*` önek) ana makineleri ve onların servislerini süzer; hiçbiri uymazsa çalışmıyor sayılır.
- Çalışırken Checkmk sürümü ve sürüm türü (ör. `2.3.0p20 cre`) iletiye eklenir. Yönlendirmeler izlenmez; hata iletilerine parola yazılmaz.

#### Home Assistant {#homeassistant}

Her denetimde Home Assistant REST API'sinden önce `GET /api/` (yanıt `API running.` olmalı), sonra `GET /api/config` (sürüm) ve `GET /api/states` okunur; kimlik `Authorization: Bearer <belirteç>` ile gönderilir. Uzun ömürlü erişim belirtecini Home Assistant'ta profil sayfasının **Güvenlik** sekmesinden oluşturun; yalnız okuma yapıldığından ayrı, yönetici olmayan bir kullanıcı için oluşturmanız önerilir.

- Durumu `unavailable` olan varlıklar kullanılamaz sayılır; **Bilinmeyen durumdakiler de sayılsın** açıksa `unknown` olanlar da. Sayı **En çok kullanılamayan varlık** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 varlık kimliği iletiye yazılır.
- Kurulumların çoğunda kalıcı olarak kullanılamayan birkaç varlık bulunduğundan **İzlenecek varlıklar** süzgecini (virgülle, sonda `*` önek; ör. `sensor.*, light.salon`) ya da bir sınır kullanın; süzgece hiçbir varlık uymazsa izleyici çalışmıyor sayılır.
- Home Assistant kurtarma kipindeyse (`recovery_mode`: yapılandırma okunamadığında açılır, API yanıt verir ama tümleştirmeler yüklenmez) çalışmıyor sayılır.
- Hiçbir servis çağrılmaz. Çalışırken Home Assistant sürümü iletiye eklenir. Yönlendirmeler izlenmez; hata iletilerine belirteç yazılmaz.

#### Tailscale {#tailscale}

Her denetimde Tailscale yönetim API'sinde `GET /api/v2/tailnet/{tailnet}/devices` okunur; belirteç `Authorization: Bearer` başlığında gönderilir. Yönetim konsolunda **Settings > Keys** altında bir API erişim belirteci (`tskey-api-...`, en çok 90 gün geçerli) açın ya da `devices:core:read` kapsamlı bir OAuth istemcisinin erişim belirtecini kullanın. Tailnet boşsa `-` (belirtecin kendi tailnet'i) kullanılır.

- Denetim sunucusuyla bağı olmayan (`connectedToControl` false) ve son görülmesi **Çevrimdışı sayma süresi** (varsayılan 10 dk) değerinden eski cihazlar çevrimdışıdır. Sayıları **En çok çevrimdışı cihaz** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır; ilk beş cihazın adı iletiye yazılır.
- Onaylanmamış cihazlar ve başka tailnet'ten paylaşılan cihazlar (`isExternal`) sayılmaz. **Cihazlar**: isteğe bağlı, virgülle adlar, sonda `*` önek demektir. **Etiketler**: isteğe bağlı ACL etiketleri (`tag:` öneki kendiliğinden eklenir). Süzgece uyan cihaz yoksa çalışmıyor sayılır.
- Anahtarının bitişine **Anahtar süresi uyarısı** (varsayılan 7 gün, 0 kapalı) değerinden az kalan cihazlar iletiye yazılır; **Anahtar süresi dolanları kesinti say** açıksa çalışmıyor sayılır. Anahtar süresi kapatılmış cihazlar atlanır.
- Yalnız okunur. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### Headscale {#headscale}

Her denetimde Headscale sunucusunda `GET /api/v1/node` okunur; API anahtarı `Authorization: Bearer` başlığında gönderilir. Anahtarı sunucuda `headscale apikeys create --expiration 365d` ile açın; süresi dolan anahtar reddedilir ve izleyici çalışmıyor olur. `online` değeri false olan düğüm sayısı **En çok çevrimdışı düğüm** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır; ilk beş düğümün adı iletiye yazılır.

- **Düğümler**: isteğe bağlı, virgülle düğüm adları (`givenName` ya da makine adı); sonda `*` önek demektir. **Kullanıcılar**: isteğe bağlı, virgülle Headscale kullanıcı adları. Süzgece uyan düğüm yoksa çalışmıyor sayılır.
- Anahtar süresi dolmuş (`expiry` geçmiş) düğümler çevrimdışı sayılmaz, sayıları iletiye yazılır; **Süresi dolmuşları kesinti say** açıksa onlar da sayılır.
- Yalnız okunur, düğüm değiştirilmez. Yönlendirmeler izlenmez; anahtar iletiye yazılmaz.

#### Wazuh {#wazuh}

Her denetimde Wazuh sunucu API'sinde (varsayılan port 55000) `POST /security/user/authenticate` ile kullanıcı adı ve parolayla kısa ömürlü belirteç alınır, ardından `GET /manager/status`, `GET /agents` ve `GET /` okunur. İzleme için `readonly` rolüne bağlı ayrı bir API kullanıcısı açın (`agent:read`, `manager:read`).

- Çekirdek yönetici süreçlerinden (`wazuh-analysisd`, `wazuh-remoted`, `wazuh-db`, `wazuh-modulesd`, `wazuh-execd`, `wazuh-monitord`, `wazuh-logcollector`, `wazuh-syscheckd`) biri `running` değilse çalışmıyor sayılır; yapılandırmaya bağlı süreçler (agentlessd, integratord, maild, clusterd) sayılmaz.
- Yönetici (000) dışındaki ajanlardan `disconnected` ve `never_connected` olanların sayısı **En çok bağlı olmayan ajan** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır; ilk beş ad iletiye yazılır. **Hiç bağlanmamışları sayma** açıksa `never_connected` ajanlar yalnız iletide sayılır.
- **Ajanlar**: isteğe bağlı, virgülle ajan adları; sonda `*` önek demektir. Süzgece uyan ajan yoksa çalışmıyor sayılır.
- Yalnız okunur. Çalışırken API sürümü iletiye eklenir. `agent:read` izni olmayan kullanıcıya Wazuh hata yerine boş ajan listesi döner; bu durum çalışmıyor sayılır. Adres sunucu API'sinindir, web panosunun (443) değil. Yönlendirmeler izlenmez; parola ve belirteç iletiye yazılmaz.

#### Nginx Proxy Manager {#npm}

Her denetimde Nginx Proxy Manager API'sinde (yönetim portu, varsayılan 81) `POST /api/tokens` ile e-posta adresi ve parolayla kısa ömürlü belirteç alınır, ardından `GET /api/nginx/proxy-hosts` ve `GET /api/nginx/certificates` okunur. İzleme için vekil ana makineleri ve sertifikaları yalnız görebilen, iki adımlı doğrulaması kapalı ayrı bir kullanıcı açın. Kullanıcının izinlerinde görünürlük "tüm kayıtlar" olmalıdır: yalnız kendi kayıtlarını gören ve hiç vekili olmayan kullanıcıyla izleyici çalışmıyor sayılır.

- Etkin vekillerden `meta.nginx_online` değeri false olanların (nginx yapılandırması yüklenemeyen) sayısı **En çok çevrimdışı vekil** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır; ilk beş alan adı ve nginx hatası iletiye yazılır. Devre dışı vekiller sayılmaz.
- Sayılan vekillerin kullandığı sertifikalardan bitişine **Sertifika için en az kalan gün** (varsayılan 7, 0 kapatır) günden az kalan ya da süresi dolmuş olan varsa çalışmıyor sayılır; en yakın bitiş iletiye yazılır.
- **Alan adları**: isteğe bağlı, virgülle alan adları; sonda `*` önek demektir. Süzgece uyan vekil yoksa çalışmıyor sayılır.
- Yalnız okunur. Çalışırken sürüm (`GET /api/`) iletiye eklenir. Yönlendirmeler izlenmez; parola ve belirteç iletiye yazılmaz.

#### authentik {#authentik}

Her denetimde authentik'in kimliksiz `GET /-/health/live/` ve `GET /-/health/ready/` uçları okunur; 200 ya da 204 değilse çalışmıyor sayılır (ready, veritabanı ya da önbellek erişilemiyorsa 503 döner).

- **API belirteci**: isteğe bağlı. Directory > Tokens altında amacı API olan bir belirteç açın; outpost'ları ve sistem bilgisini görme izni olan bir kullanıcıya ait olsun. Verilirse `GET /api/v3/outposts/instances/` ile outpost'lar, her biri için `.../{id}/health/` ile son görülme zamanı okunur; hiç görülmeyen ya da **Son görülme sınırı** (varsayılan 5 dk) aşan outpost bağlı değil sayılır. Bağlı olmayan sayısı **En çok bağlı olmayan outpost** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır, ilk 5 ad iletiye yazılır. `GET /api/v3/admin/workers/` çalışan işçi yoksa çalışmıyor sayılır; sürüm ve güncelleme `GET /api/v3/admin/version/` ile iletiye yazılır.
- **Outpost'lar**: isteğe bağlı, virgülle outpost adları; sonda `*` önek demektir (ör. `ldap*`). Süzgece uyan outpost yoksa çalışmıyor sayılır.
- Yalnız okunur. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### Jellyfin {#jellyfin}

Her denetimde Jellyfin'in kimliksiz `GET /health` ucu okunur; yanıt 200 ve `Healthy` değilse çalışmıyor sayılır. Anahtarsız sürüm `GET /System/Info/Public` ile iletiye yazılır. Tarayıcıdan kopyalanan pano adresi de (`/web/#/home`) kullanılabilir.

- **API anahtarı**: isteğe bağlı. Jellyfin'de Pano > API anahtarları altında bir anahtar açın. Verilirse `GET /System/Info` ile sürüm ve bekleyen yeniden başlatma, `GET /ScheduledTasks` ile zamanlanmış görevler (kütüphane taraması, meta veri yenileme...) okunur; son çalışması `Failed` ya da `Aborted` olan görev sayısı **En çok başarısız görev** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır, ilk beş görev adı iletiye yazılır.
- **Görevler**: isteğe bağlı, virgülle görev adları ya da anahtarları (ör. `RefreshLibrary`); sonda `*` önek demektir. Süzgece uyan görev yoksa çalışmıyor sayılır.
- **Yeniden başlatma bekliyorsa kesinti say**: açıkken güncelleme ya da eklenti sonrası yeniden başlatma bekleyen sunucu çalışmıyor sayılır; kapalıyken yalnız iletiye yazılır.
- Yalnız okunur. Yönlendirmeler izlenmez; anahtar iletiye yazılmaz.

#### Emby {#emby}

Her denetimde Emby'nin kimliksiz `GET /emby/System/Info/Public` ucu okunur; yanıt 200 ve sürüm içeren JSON değilse çalışmıyor sayılır, sürüm iletiye yazılır. Adres `/emby` ya da `/web` ile verilirse kırpılır.

- **API anahtarı**: isteğe bağlı. Emby'de Ayarlar > Gelişmiş > API anahtarları altında bir anahtar açın (`X-Emby-Token` başlığıyla gönderilir). Verilirse `GET /emby/System/Info` ile bekleyen yeniden başlatma, `GET /emby/ScheduledTasks` ile zamanlanmış görevler okunur; son çalışması `Failed` ya da `Aborted` olan görev sayısı **En çok başarısız görev** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır, ilk beş görev adı iletiye yazılır.
- **Görevler**: isteğe bağlı, virgülle görev adları ya da anahtarları (ör. `RefreshLibrary`); sonda `*` önek demektir. Boşsa gizli görevler sayılmaz; gizli bir görev (ör. sunucu yedeği) adıyla yazılınca sayılır. Süzgece uyan görev yoksa çalışmıyor sayılır.
- **Yeniden başlatma bekliyorsa kesinti say**: açıkken yeniden başlatma bekleyen sunucu çalışmıyor sayılır; kapalıyken yalnız iletiye yazılır.
- Yalnız okunur. Yönlendirmeler izlenmez; anahtar iletiye yazılmaz.

#### Plex {#plex}

Her denetimde Plex Media Server'ın kimliksiz `GET /identity` ucu (JSON) okunur; yanıt 200 ve sürüm içeren `MediaContainer` değilse çalışmıyor sayılır, sürüm iletiye yazılır. Tarayıcıdan kopyalanan sayfa adresi (`/web/index.html#!/...`) köke indirilir; varsayılan bağlantı noktası 32400'dür.

- **Belirteç (X-Plex-Token)**: isteğe bağlı, sunucu sahibinin belirteci (`X-Plex-Token` başlığıyla gönderilir). Verilirse `GET /status/sessions` ile etkin akış ve dönüştürme (transcode) sayısı, `GET /updater/status` ile bekleyen güncelleme iletiye yazılır; güncelleme ucu okunamazsa yok sayılır.
- Plex güncellemeden sonra açılırken veritabanını güncelliyorsa (HTTP 503) çalışmıyor sayılır; ileti ilerleme yüzdesini yazar.
- **En çok akış**: 0 kapalı. Etkin akış sayısı bunu aşarsa çalışmıyor sayılır; belirteç gerekir.
- Yalnız okunur. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### Kopia {#kopia}

Her denetimde `kopia server` denetim API'sinden `GET /api/v1/control/sources` okunur (404 dönerse arayüz ucu `/api/v1/sources` denenir). Her kaynağın son anlık görüntüsüne bakılır: hiç yoksa ya da başlangıcı **En çok yaş** (varsayılan 26 saat) değerinden eskiyse bayat, anlık görüntüde dosya hatası (`errorCount` ya da `numFailed`) varsa hatalı sayılır. Bayat ve hatalı kaynak sayısı **En çok sorunlu kaynak** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır, ilk 5 kaynak `kullanıcı@makine:yol` olarak iletiye yazılır. Hiç kaynak yoksa ya da sunucu depoya bağlı değilse de çalışmıyor sayılır. Başka makinelerin aynı depodaki kaynakları da listelenir.

- **Denetim kullanıcısı / parolası**: sunucuyu başlatırken verilen `--server-control-username` (boşsa `server-control`) ve `--server-control-password` değerleri; Basic kimlik olarak gönderilir.
- **Kaynaklar**: isteğe bağlı, virgülle yol ya da `kullanıcı@makine:yol`; sonda `*` önek demektir. Süzgece uyan kaynak yoksa çalışmıyor sayılır.
- Kopia sunucusu kendinden imzalı sertifika kullanıyorsa **Sertifika doğrulamasını atla** seçeneğini açın.
- Yalnız okunur. Yönlendirmeler izlenmez; parola iletiye yazılmaz.

#### UrBackup {#urbackup}

Her denetimde UrBackup web arayüzünün JSON ucu (`<adres>/x?a=...`) kullanılır: önce kimliksiz giriş denenir, anonim erişim kapalıysa kullanıcı adı ve parolayla web arayüzünün yaptığı gibi tuzlu özetle oturum açılır, sonra istemci durum listesi (`a=status`) okunur. Son dosya yedeği hiç yoksa ya da **En çok yaş** (varsayılan 26 saat) değerinden eskiyse istemci bayat, son yedek hatalı bittiyse (`file_ok` false) hatalı sayılır. Bayat ve hatalı istemci sayısı **En çok sorunlu istemci** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır, ilk 5 istemci iletiye yazılır. Silinmeyi bekleyen istemciler sayılmaz; hiç istemci yoksa çalışmıyor sayılır.

- **Kullanıcı adı / parola**: UrBackup arayüzündeki (Ayarlar > Kullanıcılar) durum görme yetkisi olan bir kullanıcı; anonim erişim açıksa boş bırakılabilir.
- **İstemciler**: isteğe bağlı, virgülle istemci adları; sonda `*` önek demektir. Süzgece uyan istemci yoksa çalışmıyor sayılır.
- **Görüntü yedeklerine de bak**: açıkken görüntü yedeğinin yaşı ve sonucu (`image_ok`) da sayılır; görüntü yedeği almayan istemciler varsa kapalı bırakın.
- Yalnız okunur. Yönlendirmeler izlenmez; parola iletiye yazılmaz.

#### Duplicati {#duplicati}

Duplicati 2.1 ve sonrasının REST API'si kullanılır: parola verilirse `POST /api/v1/auth/login` ile erişim belirteci alınır, `GET /api/v1/backups` okunur. Her yedek işinin son yedeği (`LastBackupFinished`, yoksa `LastBackupDate`) hiç yoksa ya da **En çok yaş** (varsayılan 26 saat) değerinden eskiyse iş bayat, son hata zamanı (`LastErrorDate`) son yedekten yeniyse hatalı sayılır. Bayat ve hatalı iş sayısı **En çok sorunlu iş** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır, ilk 5 iş adı iletiye yazılır. Hiç iş yoksa da çalışmıyor sayılır.

- **Arayüz parolası**: Duplicati web arayüzü parolası. Parolasız kurulumda boş bırakılabilir.
- **Yedek işleri**: isteğe bağlı, virgülle iş adı ya da kimliği; sonda `*` önek demektir. Süzgece uyan iş yoksa çalışmıyor sayılır.
- Duplicati 2.0.x eski API'si desteklenmez (HTTP 404 iletisi).
- Yalnız okunur. Yönlendirmeler izlenmez; parola ve belirteç iletiye yazılmaz.

#### Speedtest Tracker {#speedtest}

Speedtest Tracker 1.x API'sinden `GET /api/v1/results/latest` ile son ölçüm okunur (Bearer API belirteci). Son ölçüm başarısızsa (`status` failed) ya da **En çok yaş** (varsayılan 24 saat) değerinden eskiyse çalışmıyor sayılır; zamanlanmış ölçümlerin durduğu da böyle anlaşılır. İndirme ve yükleme Mbps olarak (`download_bits`, yoksa `download` x 8), ping ms olarak sınırlarla karşılaştırılır; sınır 0 ise o denetim kapalıdır. Son kayıt henüz bitmemişse (sırada ya da sürüyor) son bitmiş ölçüm değerlendirilir; kuyruk işçisi durduğunda ölçümün eskidiği böyle görülür. Hiç bitmiş ölçüm yoksa çalışıyor sayılır.

- **API belirteci**: Speedtest Tracker > API Tokens altında `results:read` yetkili belirteç (zorunlu).
- **En az indirme / yükleme (Mbps)**, **En çok ping (ms)**: isteğe bağlı sınırlar.
- 1.0 öncesi sürümlerin eski API'si desteklenmez (HTTP 404 iletisi).
- Yalnız okunur. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### Traccar {#traccar}

Traccar GPS izleme sunucusunun REST API'sinden `GET /api/devices` ile cihazlar okunur (API belirteci varsa Bearer, yoksa e-posta ve parola ile Basic). Devre dışı olmayan ve durumu `online` olmayan (`offline`, `unknown`) cihaz sayısı **En çok çevrimdışı cihaz** (varsayılan 0) değerini aşarsa çalışmıyor sayılır; ilk 5 cihaz adı iletiye yazılır. Sürüm kimliksiz `GET /api/server` ucundan iletiye eklenir.

- **API belirteci** ya da **Kullanıcı (e-posta)** + **Parola**: cihazları görebilen bir Traccar kullanıcısı. Yönetici kullanıcıda yalnız kendisine bağlı cihazlar listelenir.
- **Cihazlar**: virgülle ad ya da benzersiz kimlik (IMEI); sonda `*` önek eşler. Boşsa tüm etkin cihazlar.
- **Grup**: yalnız bu ada sahip gruptaki cihazlar (`/api/groups`); grup yoksa çalışmıyor sayılır.
- Yalnız okunur. Yönlendirmeler izlenmez; parola ve belirteç iletiye yazılmaz.

#### qBittorrent {#qbittorrent}

qBittorrent WebUI API v2'den `GET /api/v2/torrents/info` ile torrent durumları okunur. Durumu `error` ya da `missingFiles` olan torrent sayısı **En çok hatalı torrent** (varsayılan 0) değerini aşarsa çalışmıyor sayılır; ilk 5 ad iletiye yazılır. **En çok takılı indirme** 0'dan büyükse `stalledDL` durumundaki torrent sayısı onu aşınca da çalışmıyor sayılır. Sürüm `GET /api/v2/app/version` ucundan iletiye eklenir.

- **Kullanıcı adı** + **Parola**: WebUI kullanıcısı; `POST /api/v2/auth/login` ile oturum açılır. qBittorrent'te panelin adresi için kimlik doğrulaması atlanıyorsa (Options > Web UI > Bypass authentication) boş bırakılabilir.
- **Kategori**: yalnız bu kategorideki torrentler. Kategori qBittorrent'te tanımlı değilse çalışmıyor sayılır.
- Yalnız okunur. Yönlendirmeler izlenmez; parola iletiye yazılmaz. Çok sayıda başarısız giriş qBittorrent'te IP yasağına yol açar: parolayı değiştirdiyseniz izleyiciyi de güncelleyin.

#### Transmission {#transmission}

Transmission RPC'sinden (`POST /transmission/rpc`) `torrent-get` ile (alanlar `id,name,error,errorString`) torrent hata durumları okunur. `error` değeri 0 olmayan (izleyici uyarısı, izleyici hatası ya da yerel hata) torrent sayısı **En çok hatalı torrent** (varsayılan 0) değerini aşarsa çalışmıyor sayılır; ilk 5 ad iletiye yazılır. Sürüm `session-get` ucundan iletiye eklenir. CSRF el sıkışması kendiliğinden yapılır: ilk istek HTTP 409 ile `X-Transmission-Session-Id` alır ve bu başlıkla yinelenir.

- **Adres**: ör. `http://10.0.0.5:9091`; yalnız sunucu adresi (ya da `/transmission/web` sayfası) verilirse `/transmission/rpc` eklenir. Özel `rpc-url` yolu girildiği gibi kalır.
- **Kullanıcı adı** + **Parola**: `rpc-authentication-required` açıksa Basic kimlik doğrulaması. `rpc-whitelist-enabled` açıksa panelin adresi beyaz listede olmalı (yoksa HTTP 403).
- Yalnız okunur. Yönlendirmeler izlenmez; parola iletiye yazılmaz.

#### NZBGet {#nzbget}

NZBGet JSON-RPC'sinden (`POST /jsonrpc`) `version`, `status` ve `history` okunur. **Zaman penceresi** (varsayılan 24 saat) içinde `FAILURE/*` durumuyla biten indirme sayısı **En çok başarısız indirme** (varsayılan 0) değerini aşarsa çalışmıyor sayılır; ilk 5 ad iletide görünür. **En az boş disk** (MB, 0 = kapalı) verilirse indirme klasöründeki boş alan bunun altına indiğinde, **Duraklatılmış indirme çalışmıyor sayılsın** açıksa NZBGet indirmeyi duraklattığında da çalışmıyor sayılır. Kuyruk boyutu ve boş disk iletide görünür.

- **Adres**: ör. `http://10.0.0.5:6789`; `/jsonrpc` kendiliğinden eklenir.
- **Kullanıcı adı** + **Parola**: `ControlUsername`/`ControlPassword` ya da salt okunur `RestrictedUsername`/`RestrictedPassword` (Basic kimlik).
- Yalnız okunur. Yönlendirmeler izlenmez; parola iletiye yazılmaz.

#### Bazarr {#bazarr}

Bazarr API'sinden `GET /api/system/health` (sağlık sorunları) ve `GET /api/system/status` (sürüm) okunur; kimlik `X-API-KEY` başlığıyla gönderilir. **Yok sayılan nesneler** dışındaki sorun sayısı **En çok sağlık sorunu** (varsayılan 0) değerini aşarsa çalışmıyor sayılır; ilk 5 sorun iletide görünür.

- **Adres**: ör. `http://10.0.0.5:6767`; URL Base kullanılıyorsa ekleyin (ör. `http://sunucu/bazarr`).
- **API anahtarı**: Settings > General > Security altındaki anahtar.
- **Yok sayılan nesneler**: virgülle ayrılmış nesne adı parçaları, ör. `OpenSubtitles` (büyük/küçük harf duyarsız).
- Yalnız okunur. Yönlendirmeler izlenmez; anahtar iletiye yazılmaz.

#### Matrix Synapse {#synapse}

Kimliksiz `GET /health` yanıtı `OK` değilse çalışmıyor sayılır; sürüm `GET /_matrix/federation/v1/version` ucundan okunur (federasyon kapalıysa atlanır). **Yönetici belirteci** verilirse `GET /_synapse/admin/v1/federation/destinations` sayfalı okunur; son gönderimi başarısız (`failure_ts` dolu) federasyon sunucuları sayılır, ilk 5'i iletide görünür. **En çok hatalı sunucu** 0 ise (varsayılan) yalnız bilgi verilir; 0'dan büyükse sayı bunu aşınca çalışmıyor sayılır.

- **Adres**: istemci dinleyicisi, ör. `https://matrix.ornek.com` ya da `http://10.0.0.5:8008`.
- **Yönetici belirteci**: sunucu yöneticisi bir hesabın erişim belirteci (Element > Ayarlar > Yardım ve Hakkında). Ters vekil `/_synapse/admin` yolunu engelliyorsa iç adresi kullanın.
- Yalnız okunur. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### Deluge {#deluge}

Deluge web arayüzünün JSON-RPC'sinden (`POST /json`) parola ile oturum açılır; `web.connected`, `core.get_torrents_status` ve `core.get_free_space` okunur. Web arayüzü daemon'a bağlı değilse ya da `Error` durumundaki torrent sayısı **En çok hatalı torrent** (varsayılan 0) değerini aşarsa çalışmıyor sayılır; ilk 5 ad iletide görünür. **En az boş disk** (MB, 0 = kapalı) verilirse indirme klasöründeki boş alan bunun altına indiğinde de çalışmıyor sayılır. Sürüm (`daemon.info`), torrent sayısı ve boş disk iletide görünür.

- **Adres**: ör. `http://10.0.0.5:8112`; `/json` kendiliğinden eklenir.
- **Web arayüzü parolası**: Deluge web arayüzüne girişte kullanılan parola.
- Yalnız okunur. Yönlendirmeler izlenmez; parola iletiye yazılmaz.

#### aria2 {#aria2}

aria2 JSON-RPC ucundan (`POST /jsonrpc`, gizli anahtar varsa ilk parametre `token:<anahtar>`) `aria2.getVersion`, `aria2.getGlobalStat` ve `aria2.tellStopped` okunur. En son durmuş **İncelenecek indirme** (varsayılan 100) indirme arasında hatayla bitenlerin (`status: error`) sayısı **En çok hatalı indirme** (varsayılan 0) değerini aşarsa çalışmıyor sayılır; ilk 5 ad ve aria2 hata kodu iletide görünür. Bitmiş indirmeler aria2 oturumundan kaldırıldığında (`aria2.removeDownloadResult`, `--max-download-result`) sayım da düşer.

- **Adres**: ör. `http://10.0.0.5:6800`; `/jsonrpc` kendiliğinden eklenir.
- **Gizli anahtar**: `--rpc-secret` değeri; ayarlı değilse boş bırakın.
- Yalnız okunur. Yönlendirmeler izlenmez; anahtar iletiye yazılmaz.

#### WordPress {#wordpress}

Sitenin REST kökünden (`GET /wp-json/`, kalıcı bağlantılar kapalıysa `?rest_route=/`) site adı okunur; yanıt yoksa ya da WordPress değilse çalışmıyor sayılır. **Kullanıcı adı** ve **Uygulama parolası** verilirse Site Health testleri (`/wp-json/wp-site-health/v1/tests/...`: arka plan güncellemeleri, loopback isteği, HTTPS durumu, WordPress.org bağlantısı, yetki başlığı, sayfa önbelleği) okunur. Sonucu **kritik** olan test varsa çalışmıyor sayılır; **öneri** sonuçları iletide görünür. Sürümde olmayan test atlanır (WordPress 5.6 ve üstü).

- **Site adresi**: ör. `https://ornek.com`; `/wp-json` kendiliğinden eklenir. Yönlendirme izlenmez, sitenin son adresini girin.
- **Uygulama parolası**: Kullanıcılar > Profil > Uygulama parolaları; yönetici hesabı gerekir. Hesap parolası kullanılmaz.
- Yalnız okunur; parola iletiye yazılmaz.

#### cPanel / WHM {#cpanel}

WHM API'nin servis durumu ucu (`GET /json-api/servicestatus?api.version=1`, başlık `Authorization: whm <kullanıcı>:<belirteç>`) okunur. Kurulu, etkin ve WHM'nin izlediği (chkservd) servislerden biri çalışmıyorsa çalışmıyor sayılır; duran servislerin ilk beşi iletide görünür.

- **WHM adresi**: genelde `https://<sunucu>:2087`; sonundaki `/json-api` atılır. Yönlendirme izlenmez. Öz imzalı sertifikada **Sertifika doğrulamasını atla** seçilebilir.
- **API belirteci**: WHM > Development > Manage API Tokens. **WHM kullanıcısı** boşsa `root`; belirteç bu kullanıcıya ait olmalı.
- **Servisler**: virgülle ayrılmış adlar (ör. `httpd, exim, mysql`). Verilirse yalnız bunlara bakılır; kurulu değilse ya da bulunamazsa da çalışmıyor sayılır.
- Yalnız okunur; belirteç iletiye yazılmaz.

#### Plesk {#plesk}

Plesk XML API'ye (`POST /enterprise/control/agent.php`, başlık `KEY: <API anahtarı>`) `<server><get><services_state/></get></server>` isteği gönderilir. Durumu `stopped` olan bir servis varsa çalışmıyor sayılır; duran servislerin ilk beşi iletide görünür. Kurulu olmayan (`none`) ve durumu bilinmeyen (`unknown`) servisler süzgeç yoksa sayılmaz.

Plesk, hiçbir sitenin kullanmadığı PHP sürümünün PHP-FPM servisini kapalı tutar. Bu yüzden durmuş bir PHP-FPM servisi (ör. `plesk-php83-fpm`) süzgeç yoksa arıza sayılmaz, yalnız iletide yazılır; izlemek isterseniz süzgece ekleyin.

- **Plesk adresi**: genelde `https://<sunucu>:8443`; tarayıcıdan kopyalanan panel adresi (ör. `/login_up.php`, `/smb/...`, `/admin/...`) köke iner. API `http://` (8880) üzerinden çalışmaz. Yönlendirme izlenmez. Öz imzalı sertifikada **Sertifika doğrulamasını atla** seçilebilir.
- **API anahtarı**: sunucuda `plesk bin secret_key -c -ip-address <Bekci IP>` ile oluşturulur. Anahtar yönetici yetkisi taşır ve yalnız o IP'den geçerlidir.
- **Servisler**: virgülle ayrılmış servis kimlikleri ya da adları (ör. `web, smtp, dns`). Verilirse yalnız bunlara bakılır; `running` dışında her durum ve bulunamayan servis çalışmıyor sayılır.
- Bilerek kapattığınız bir servis varsa (ör. nginx ters vekili) izlenecek servisleri süzgece yazın; yoksa izleyici çalışmıyor görünür.
- Plesk servis listesini hazırlarken birkaç saniye harcar (denemede 3-7 sn); zaman aşımını en az 20 saniye verin.
- Plesk açılırken ya da güncellenirken bakım kipindedir; izleyici bu sürede çalışmıyor olur ve nedenini iletide yazar.
- Yalnız okunur; anahtar iletiye yazılmaz.

#### HestiaCP {#hestia}

HestiaCP API'ye (`POST /api/`, form alanları `hash=<erişim>:<gizli>`, `cmd=v-list-sys-services`, `arg1=json`) servis listesi sorulur. Durumu (`STATE`) `running` olmayan bir servis varsa çalışmıyor sayılır; duran servislerin ilk beşi iletide görünür.

- **HestiaCP adresi**: genelde `https://<sunucu>:8083`; kopyalanan panel adresi (`/list/server/`, `/login/`) ve `/api` köke indirilir. Yönlendirme izlenmez. Öz imzalı sertifikada **Sertifika doğrulamasını atla** seçilebilir.
- **Erişim / gizli anahtar**: anahtar yönetici kullanıcıya ait olmalıdır. HestiaCP'nin hazır izin kümelerinde servis listesi komutu yoktur; sunucuda root olarak önce yalnız bu komutu içeren bir küme, sonra anahtar oluşturulur ve Bekci'nin IP'si izin listesine eklenir (`<yönetici>`: kurulumdaki yönetici kullanıcı adı). Yönetici parolasıyla giriş desteklenmez.

  ```bash
  printf "ROLE='admin'\nCOMMANDS='v-list-sys-services'\n" > /usr/local/hestia/data/api/bekci
  /usr/local/hestia/bin/v-add-access-key <yönetici> bekci bekci json
  /usr/local/hestia/bin/v-add-sys-api-ip <Bekci IP>
  ```

- **Servisler**: virgülle ayrılmış servis adları (ör. `nginx, exim4, mariadb`). Verilirse yalnız bunlara bakılır; bulunamayan servis de çalışmıyor sayılır. HestiaCP güvenlik duvarı kapalıysa `iptables` durmuş görünür; bilerek kapattıysanız süzgeçle dışarıda bırakın.
- Yalnız okunur; gizli anahtar iletiye yazılmaz.

#### DirectAdmin {#directadmin}

DirectAdmin API'ye (`GET /CMD_API_SHOW_SERVICES?json=yes`, Basic kimlik) servis listesi sorulur. Yanıt JSON ya da `ad=DURUM&...` biçiminde olabilir; ikisi de okunur. Durumu `ON`/`running` olmayan bir servis varsa çalışmıyor sayılır; duran servislerin ilk beşi iletide görünür.

- **DirectAdmin adresi**: genelde `https://<sunucu>:2222`; sonundaki `/CMD_...` atılır. Yönlendirme izlenmez. Öz imzalı sertifikada **Sertifika doğrulamasını atla** seçilebilir.
- **Yönetici kullanıcı adı / giriş anahtarı**: yönetici düzeyinde kullanıcı gerekir. **Login Keys** sayfasında yalnız `CMD_API_SHOW_SERVICES` komutuna izinli bir anahtar oluşturmak önerilir; parola da çalışır.
- **Servisler**: virgülle ayrılmış servis adları (ör. `httpd, exim, named`). Verilirse yalnız bunlara bakılır; bulunamayan servis de çalışmıyor sayılır. DirectAdmin'de bilerek kapatılmış bir servis varsa süzgeçle dışarıda bırakın.
- Yalnız okunur; giriş anahtarı iletiye yazılmaz.

#### Azure DevOps ajan havuzu {#azure-agents}

Azure DevOps API'den (`GET <kuruluş>/_apis/distributedtask/pools/<kimlik>/agents`; havuz adı verilirse kimlik önce `pools?poolName=` ile bulunur) havuzdaki ajanlar okunur. Etkin bir ajan çevrimdışıysa çalışmıyor sayılır; ilk beşinin adı iletide görünür. Devre dışı bırakılmış ajanlar sayılmaz. Çalışıyorken ileti çevrimiçi ve meşgul (iş çalıştıran) ajan sayısını verir.

- **Kuruluş adresi**: Azure DevOps Services için `https://dev.azure.com/<kuruluş>`, Azure DevOps Server için `https://<sunucu>/tfs/<koleksiyon>`.
- **Ajan havuzu**: havuz adı (ör. `Default`) ya da sayısal kimliği.
- **Kişisel erişim belirteci (PAT)**: **Agent Pools (Read)** izni yeterli. Geçersiz belirteçte Azure oturum açma sayfasına yönlendirir; bu da iletide belirteç reddi olarak görünür.
- **Ajanlar**: virgülle ayrılmış adlar. Verilirse her biri bulunmalı, etkin ve çevrimiçi olmalı.
- **En az çevrimiçi**: 0 ise tüm etkin ajanlar çevrimiçi olmalı. Otomatik ölçeklenen havuzlarda (VMSS) en az kaç ajan gerektiğini yazın.
- Yalnız okunur; belirteç iletiye yazılmaz, yönlendirme izlenmez.

#### Azure Pipelines derleme sonucu {#azure-pipeline}

Azure DevOps API'den (`GET <kuruluş>/<proje>/_apis/build/builds?definitions=<kimlik>&statusFilter=completed`; boru hattı adı verilirse kimlik önce `build/definitions?name=` ile bulunur) biten son 20 derleme okunur. Biten son derlemenin sonucu `failed` ise çalışmıyor sayılır; ileti boru hattını, derleme numarasını, sonucu ve ne kadar önce bittiğini verir. Süren derlemeler beklenmez.

- **Kuruluş adresi**: Azure DevOps Services için `https://dev.azure.com/<kuruluş>`, Azure DevOps Server için `https://<sunucu>/tfs/<koleksiyon>`. Yapıştırılan proje ya da boru hattı sayfası adresi kuruluşa indirilir.
- **Proje**: Azure DevOps proje adı.
- **Boru hattı**: adı ya da sayısal kimliği (adresteki `definitionId`); klasördeki boru hattı için `klasör\ad`. Boru hattı sayfasının adresi de yapıştırılabilir.
- **Dal**: boşsa tüm dallar, çekme isteği derlemeleri sayılmaz; `main` ya da tam `refs/heads/main` yazılabilir.
- **Kişisel erişim belirteci (PAT)**: herkese açık projede isteğe bağlı; özel projede **Build (Read)** izni yeterli.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik iş için 26). 0 kapalı.
- **Kısmen başarılı hata sayılsın**: kapalıyken `partiallySucceeded` çalışıyor sayılır, sonuç iletide görünür.
- **İptal edilen çalışma hata sayılsın**: kapalıyken `canceled` derlemeler geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; belirteç iletiye yazılmaz, yönlendirme izlenmez.

#### Buildkite ajanları {#buildkite-agents}

Buildkite REST API'den (`GET /v2/organizations/<kuruluş>/agents`, sayfa sayfa) kuruluşun ajanları okunur. Buildkite bu listede yalnız bağlı ajanları döndürür; bağlantısı kopan ajan listeden düşer. Bu yüzden adı verilen bir ajan listede yoksa bağlantısı kopmuş sayılır. Durmakta olan (`stopping`) ajan da bağlı sayılmaz. Çalışıyorken ileti bağlı ve meşgul (iş çalıştıran) ajan sayısını verir.

- **Kuruluş kısa adı**: `buildkite.com/<kuruluş>` adresindeki ad.
- **API erişim belirteci**: Personal Settings > API Access Tokens; `read_agents` kapsamı yeterli.
- **Meta süzgeci**: virgülle ayrılmış `anahtar=değer` çiftleri (ör. `queue=deploy`). Verilirse yalnız hepsini taşıyan ajanlar değerlendirilir; eşleşen bağlı ajan yoksa çalışmıyor sayılır.
- **Ajanlar**: virgülle ayrılmış adlar. Verilirse her biri bağlı olmalı.
- **En az bağlı**: 0 ise en az bir ajan bağlı olmalı ve durmakta olan ajan olmamalı. Otomatik ölçeklenen kuyruklarda en az kaç ajan gerektiğini yazın.
- Yalnız okunur; belirteç iletiye yazılmaz, yönlendirme izlenmez.

#### Buildkite derleme sonucu {#buildkite-build}

Boru hattının son derlemeleri Buildkite REST API'den okunur (`GET /v2/organizations/<kuruluş>/pipelines/<boru hattı>/builds`). Biten son derleme `failed` ise çalışmıyor sayılır; ileti boru hattını, derleme numarasını, ne kadar önce bittiğini ve commit iletisinin ilk satırını verir. Süren (`running`, `failing`), onay bekleyen (`blocked`) ve atlanan derlemeler beklenmez; çekme isteği derlemeleri sayılmaz.

- **Kuruluş kısa adı**: `buildkite.com/<kuruluş>` adresindeki ad.
- **Boru hattı**: boru hattının kısa adı; boru hattı ya da derleme adresi yapıştırılırsa kısa ad ayıklanır.
- **Dal**: boşsa tüm dallar; doluysa yalnız o dalın derlemeleri.
- **API erişim belirteci**: Personal Settings > API Access Tokens; `read_builds` kapsamı yeterli.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik zamanlanmış derleme için 26). 0 kapalı.
- **İptal edilen derleme hata sayılsın**: kapalıyken iptal edilen (`canceled`) derlemeler geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; belirteç iletiye yazılmaz, yönlendirme izlenmez.

#### Bitrise derleme sonucu {#bitrise-build}

Uygulamanın son derlemeleri Bitrise API'den okunur (`GET /v0.1/apps/<uygulama>/builds`). Biten son derleme başarısızsa (`status` 2) çalışmıyor sayılır; ileti uygulamayı, derleme numarasını, ne kadar önce bittiğini ve commit iletisinin ilk satırını verir. Süren derlemeler beklenmez; çekme isteği derlemeleri sayılmaz.

- **Uygulama kısa adı**: `app.bitrise.io/app/<kısa ad>` adresindeki ad; uygulama adresi yapıştırılırsa kısa ad ayıklanır.
- **İş akışı**: boşsa tüm iş akışları; doluysa yalnız bu addaki iş akışının derlemeleri (ör. `primary`).
- **Dal**: boşsa tüm dallar; doluysa yalnız o dalın derlemeleri.
- **Kişisel erişim belirteci**: Profile settings > Personal access tokens; `Authorization` başlığında gönderilir.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik zamanlanmış derleme için 26). 0 kapalı.
- **Durdurulan derleme hata sayılsın**: kapalıyken durdurulan (`status` 3 ve 4) derlemeler geçilir, ondan önceki sonuca bakılır; açıkken durdurma nedeni iletide görünür.
- Yalnız okunur; belirteç iletiye yazılmaz, yönlendirme izlenmez.

#### Bamboo derleme sonucu {#bamboo-build}

Planın son sonuçları Bamboo Data Center / Server REST API'den okunur (`GET /rest/api/latest/result/<PROJE-PLAN>`, dal seçiliyse `.../branch/<dal>`). Biten son derleme başarısızsa (`Failed`) çalışmıyor sayılır; ileti planı, derleme numarasını, ne kadar önce bittiğini ve test özetini (ör. `2 of 30 failed`) verir. Süren derlemeler beklenmez; durdurulan ya da sonucu bilinmeyen (`Unknown`) derlemeler geçilir.

- **Bamboo adresi**: sunucunun kök adresi, bağlam yolu varsa dahil (ör. `https://ci.example.com/bamboo`).
- **Plan anahtarı**: `PROJE-PLAN` biçiminde; plan ya da derleme adresi (`/browse/PROJ-PLAN-12`) yapıştırılırsa anahtar ayıklanır.
- **Dal**: boşsa ana plan; doluysa yalnız o plan dalının derlemeleri.
- **Kullanıcı adı** ve **Erişim belirteci / parola**: kullanıcı adı boşsa belirteç kişisel erişim belirteci olarak `Authorization: Bearer` başlığında gider (Bamboo 6.10+; Profil > Personal access tokens, salt okunur yeterli). Kullanıcı adı doluysa kullanıcı adı ve parola ile Basic giriş yapılır. Kullanıcının plana görüntüleme izni olmalı.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik zamanlanmış derleme için 26). 0 kapalı.
- Yalnız okunur; belirteç iletiye yazılmaz, yönlendirme izlenmez.

#### Buddy.Works boru hattı sonucu {#buddy-pipeline}

Boru hattının son çalıştırmaları Buddy.Works REST API'den okunur (`GET /workspaces/<çalışma alanı>/projects/<proje>/pipelines/<kimlik>/executions`). Biten son çalıştırma başarısızsa (`FAILED`) çalışmıyor sayılır; ileti projeyi, boru hattını, çalıştırma kimliğini, ne kadar önce bittiğini ve commit iletisinin ilk satırını verir. Süren çalıştırmalar beklenmez, çalıştırılmayanlar (`NOT_EXECUTED`, `SKIPPED`) geçilir.

- **Çalışma alanı**, **Proje** ve **Boru hattı kimliği**: tarayıcıdaki boru hattı adresi (`https://app.buddy.works/<çalışma alanı>/<proje>/pipelines/pipeline/123`) kimlik alanına yapıştırılırsa üçü de ayıklanır.
- **Dal**: boşsa tüm dallar; doluysa yalnız o dalın çalıştırmaları (joker dallı boru hatları için).
- **Erişim belirteci**: Profil > API Tokens'tan kişisel erişim belirteci, `EXECUTION_INFO` kapsamı yeterli; `Authorization: Bearer` başlığında gider.
- **Durdurulan çalıştırma hata sayılsın**: kapalıyken durdurulan (`TERMINATED`) çalıştırmalar geçilir.
- **En fazla yaş (saat)**: biten son çalıştırma bundan eskiyse çalışmıyor sayılır (gecelik zamanlanmış boru hattı için 26). 0 kapalı.
- **API adresi**: boşsa `https://api.buddy.works`; AB bölgesi `https://api.eu.buddy.works`, kurulu sürüm `https://<sunucu>/api`.
- Yalnız okunur; belirteç iletiye yazılmaz, yönlendirme izlenmez.

#### AWS CodePipeline sonucu {#aws-codepipeline}

Boru hattının son yürütmeleri AWS CodePipeline API'den okunur (`ListPipelineExecutions`, istek AWS imza sürümü 4 ile imzalanır). Biten son yürütme başarısızsa (`Failed`) çalışmıyor sayılır; ileti boru hattını, yürütme kimliğinin ilk 8 karakterini, ne kadar önce bittiğini ve kaynak commit iletisinin ilk satırını verir. Süren (`InProgress`, `Stopping`), yerini yeniye bırakan (`Superseded`) ve iptal edilen (`Cancelled`) yürütmeler beklenmez.

- **Boru hattı adı** ve **Bölge**: konsoldaki boru hattı adresi (`.../codepipeline/pipelines/<ad>/view?region=eu-central-1`) ad alanına yapıştırılırsa ikisi de ayıklanır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `codepipeline:ListPipelineExecutions` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Durdurulan yürütme hata sayılsın**: kapalıyken durdurulan (`Stopped`) yürütmeler geçilir; açıkken ileti durdurma nedenini de verir.
- **En fazla yaş (saat)**: biten son yürütme bundan eskiyse çalışmıyor sayılır (gecelik zamanlanmış boru hattı için 26). 0 kapalı.
- **Uç nokta**: boşsa `https://codepipeline.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC ya da FIPS uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS CodeBuild sonucu {#aws-codebuild}

Projenin son derlemeleri AWS CodeBuild API'den okunur (`ListBuildsForProject` yeni önce, ardından ilk 20 derleme için `BatchGetBuilds`; istekler AWS imza sürümü 4 ile imzalanır). Biten son derleme başarısızsa (`FAILED`, `FAULT`) ya da zaman aşımına uğradıysa (`TIMED_OUT`) çalışmıyor sayılır; ileti projeyi, derleme numarasını, ne kadar önce bittiğini ve başarısız aşamayı nedeniyle verir (ör. `BUILD: COMMAND_EXECUTION_ERROR: ...`). Süren derlemeler (`IN_PROGRESS`) beklenmez.

- **Proje adı** ve **Bölge**: konsoldaki proje adresi (`.../codebuild/<hesap>/projects/<ad>/history?region=eu-central-1`) ad alanına yapıştırılırsa ikisi de ayıklanır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `codebuild:ListBuildsForProject` ve `codebuild:BatchGetBuilds` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Durdurulan derleme hata sayılsın**: kapalıyken durdurulan (`STOPPED`) derlemeler geçilir.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik zamanlanmış derleme için 26). 0 kapalı.
- **Uç nokta**: boşsa `https://codebuild.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC ya da FIPS uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS CodeDeploy sonucu {#aws-codedeploy}

Dağıtım grubunun son dağıtımları AWS CodeDeploy API'den okunur (`ListDeployments` yalnız biten durumlar, ardından ilk 25 dağıtım için `BatchGetDeployments`, oluşturma zamanına göre yeni önce; istekler AWS imza sürümü 4 ile imzalanır). Biten son dağıtım başarısızsa (`Failed`) çalışmıyor sayılır; ileti uygulamayı, grubu, dağıtım kimliğini, ne kadar önce bittiğini ve CodeDeploy hata kodunu iletisiyle verir (ör. `HEALTH_CONSTRAINTS: ...`). Durdurulan dağıtım (`Stopped`, ör. otomatik geri alma ya da elle durdurma) varsayılan olarak düşer. Süren dağıtımlar (`InProgress`, `Baking`, `Ready`) beklenmez.

- **Uygulama**, **Dağıtım grubu** ve **Bölge**: konsoldaki dağıtım grubu adresi (`.../codedeploy/applications/<uygulama>/deployment-groups/<grup>?region=eu-central-1`) uygulama alanına yapıştırılırsa üçü de ayıklanır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `codedeploy:ListDeployments` ve `codedeploy:BatchGetDeployments` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Durdurulan dağıtım hata sayılmasın**: açıkken durdurulan dağıtımlar geçilir, ondan önceki sonuca bakılır.
- **En fazla yaş (saat)**: biten son dağıtım bundan eskiyse çalışmıyor sayılır. 0 kapalı.
- **Uç nokta**: boşsa `https://codedeploy.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC ya da FIPS uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS Elastic Beanstalk ortam sağlığı {#aws-beanstalk}

Ortamın durumu ve sağlık rengi AWS Elastic Beanstalk API'den okunur (`DescribeEnvironments`; istek AWS imza sürümü 4 ile imzalanır). Sağlık kırmızıysa (`Red`) ya da ortam sonlandırıldıysa (`Terminated`, `Terminating`) çalışmıyor sayılır; ileti ayrıntılı sağlık durumunu (`Severe`, `Degraded`), ortam durumunu ve uygulama sürümünü verir. Gri (`Grey`, ör. güncelleme sürerken) beklenir.

- **Ortam**: ad (ör. `web-prod`) ya da `e-…` kimliği; konsoldaki ortam adresi (`...#/environment/dashboard?environmentId=e-...`) yapıştırılırsa kimlik ve bölge ayıklanır. **Uygulama adı** isteğe bağlıdır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `elasticbeanstalk:DescribeEnvironments` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Sarı sağlık hata sayılsın**: kapalıyken sarı (`Yellow`) başarılı sayılır, iletide uyarı olarak yazılır.
- **Uç nokta**: boşsa `https://elasticbeanstalk.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS Lambda işlev durumu {#aws-lambda}

İşlevin yapılandırması AWS Lambda API'den okunur (`GetFunctionConfiguration`; istek AWS imza sürümü 4 ile imzalanır). İşlev hatalı durumdaysa (`State` `Failed`, ör. alt ağ ya da rol silindiyse) ya da son kod veya yapılandırma güncellemesi başarısızsa (`LastUpdateStatus` `Failed`, ör. ECR imajına erişilemiyorsa) çalışmıyor sayılır; AWS neden kodu ve açıklaması iletide yazılır. Hazırlanan (`Pending`) ve güncellenen (`InProgress`) işlev beklenir.

- **İşlev** ve **Bölge**: işlev ARN'si (`arn:aws:lambda:<bölge>:<hesap>:function:<ad>[:<takma ad>]`) ya da konsoldaki işlev adresi (`.../lambda/home?region=eu-central-1#/functions/<ad>`) işlev alanına yapıştırılırsa ad, bölge ve varsa takma ad ayıklanır.
- **Sürüm ya da takma ad**: boşsa `$LATEST`; canlıda takma ad ya da yayınlanmış sürüm kullanılıyorsa onu yazın.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `lambda:GetFunctionConfiguration` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Etkin olmayan işlev sorun değil**: AWS uzun süre çağrılmayan işlevi `Inactive` yapar, ilk çağrıda yeniden etkinleştirir. Varsayılan olarak bu durum çalışmıyor sayılır; seçilirse yalnız iletide görünür.
- **Uç nokta**: boşsa `https://lambda.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC ya da FIPS uç noktası için doldurun.
- Yalnız okunur; işlev çağrılmaz, anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS ECS hizmet dağıtımı {#aws-ecs}

Hizmet AWS ECS API'den okunur (`DescribeServices`; istek AWS imza sürümü 4 ile imzalanır). Birincil dağıtım başarısızsa (`rolloutState` `FAILED`, ör. devre kesici devreye girdiyse) çalışmıyor sayılır ve AWS nedeni iletide yazılır. Dağıtım bittiği halde çalışan görev sayısı istenenden azsa çalışmıyor sayılır; ileti çalışan/istenen görev sayısını ve son hizmet olayını verir (ör. `unable to place a task ...`). Silinen (`INACTIVE`) ve kapatılan (`DRAINING`) hizmet de düşer. Süren dağıtım (`IN_PROGRESS`) beklenir.

- **Hizmet**, **Küme** ve **Bölge**: konsoldaki hizmet adresi (`.../ecs/v2/clusters/<küme>/services/<hizmet>/health?region=eu-central-1`) ya da hizmet ARN'si (`arn:aws:ecs:<bölge>:<hesap>:service/<küme>/<hizmet>`) hizmet alanına yapıştırılırsa üçü de ayıklanır. Küme boşsa `default`.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `ecs:DescribeServices` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **En uzun dağıtım süresi (dk)**: süren dağıtım bundan uzun sürerse çalışmıyor sayılır (devre kesici kapalıyken takılan dağıtım için). 0 kapalı.
- **Uç nokta**: boşsa `https://ecs.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC ya da FIPS uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS CloudFormation yığın durumu {#aws-cloudformation}

Yığının durumu AWS CloudFormation API'den okunur (`DescribeStacks`; istek AWS imza sürümü 4 ile imzalanır). Başarısız durumlar (`CREATE_FAILED`, `UPDATE_ROLLBACK_FAILED` gibi `*_FAILED`), oluşturma sonrası geri alma (`ROLLBACK_COMPLETE`) ve silinmiş yığın çalışmıyor sayılır; ileti AWS'nin verdiği nedeni yazar. Süren işlemler (`*_IN_PROGRESS`) beklenir.

- **Yığın**: ad (ör. `web-prod`) ya da ARN; konsoldaki yığın adresi (`...#/stacks/stackinfo?stackId=arn...`) yapıştırılırsa ARN ve bölge ayıklanır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `cloudformation:DescribeStacks` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Güncelleme geri alındıysa hata sayılsın**: kapalıyken `UPDATE_ROLLBACK_COMPLETE` (son güncelleme başarısız, yığın önceki haline döndü) başarılı sayılır, iletide uyarı olarak yazılır.
- **Şablondan sapma hata sayılsın**: sapma denetimi (drift detection) çalıştırılmış ve kaynaklar elle değiştirilmişse (`DRIFTED`) düşer; Bekci sapma denetimini kendisi başlatmaz.
- **Uç nokta**: boşsa `https://cloudformation.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS CloudWatch alarm durumu {#aws-cloudwatch}

Alarmların durumu AWS CloudWatch API'den okunur (`DescribeAlarms`; istek AWS imza sürümü 4 ile imzalanır). Ölçüm ve bileşik alarmlar birlikte okunur. `ALARM` durumundaki her alarm izleyiciyi düşürür; ileti ilk üç alarmın adını ve AWS'nin verdiği nedeni (`StateReason`) yazar. Adı yazılıp bulunamayan alarm da çalışmıyor sayılır.

- **Alarm adları**: satır başına bir ad (virgül de olur), en çok 100; konsoldaki alarm adresi (`...#alarmsV2:alarm/<ad>`) yapıştırılırsa ad ve bölge ayıklanır.
- **Alarm öneki**: alarm adları yerine; bu önekle başlayan tüm alarmlar izlenir (en çok 500). Önekle eşleşen alarm yoksa düşer.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `cloudwatch:DescribeAlarms` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Yeterli veri yoksa hata sayılsın**: kapalıyken `INSUFFICIENT_DATA` durumundaki alarmlar başarılı sayılır, iletide yazılır.
- **Uç nokta**: boşsa `https://monitoring.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS RDS DB örneği durumu {#aws-rds}

DB örneklerinin durumu AWS RDS API'den okunur (`DescribeDBInstances`; istek AWS imza sürümü 4 ile imzalanır). `available` başarılıdır. `failed`, `storage-full`, `incompatible-*`, `inaccessible-encryption-credentials`, `restore-error`, `insufficient-capacity` ve `deleting` izleyiciyi düşürür; ileti ilk üç örneği durumuyla yazar. Yedekleme, değişiklik, bakım, yeniden başlatma gibi geçici durumlar beklenir ve iletide yazılır. Adı yazılıp bulunamayan örnek de çalışmıyor sayılır.

- **DB örnekleri**: satır başına bir örnek kimliği (virgül de olur), en çok 100; ARN (`arn:aws:rds:<bölge>:<hesap>:db:<kimlik>`) ya da konsol adresi (`...#database:id=<kimlik>`) yapıştırılırsa kimlik ve bölge ayıklanır. Boşsa bölgedeki tüm örnekler izlenir (en çok 500).
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `rds:DescribeDBInstances` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Durdurulmuş örnek hata sayılmasın**: kapalıyken `stopped` ve `stopping` örnekler düşürür; açıkken başarılı sayılır, iletide yazılır.
- **Uç nokta**: boşsa `https://rds.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez. Aurora, DocumentDB ve Neptune küme durumu için [AWS RDS DB kümesi](#aws-rds-cluster) izleyicisi var.

#### AWS RDS DB kümesi durumu (Aurora, DocumentDB, Neptune) {#aws-rds-cluster}

Aurora, Multi-AZ DB kümesi, DocumentDB ve Neptune kümelerinin durumu AWS RDS API'den okunur (`DescribeDBClusters`; istek AWS imza sürümü 4 ile imzalanır). `available` ve yazıcı örneği olan küme başarılıdır. `failed`, `migration-failed`, `incompatible-*`, `inaccessible-encryption-credentials` ve `deleting` izleyiciyi düşürür; `available` olup yazıcı örneği olmayan küme de düşürür (iletide `no-writer`; Aurora Serverless v1 kümeleri hariç). İleti ilk üç kümeyi durumuyla yazar. Yedekleme, değişiklik, bakım, yükseltme gibi geçici durumlar beklenir ve iletide yazılır. Adı yazılıp bulunamayan küme de çalışmıyor sayılır.

- **DB kümeleri**: satır başına bir küme kimliği (virgül de olur), en çok 100; ARN (`arn:aws:rds:<bölge>:<hesap>:cluster:<kimlik>`) ya da konsol adresi (`...#database:id=<kimlik>;is-cluster=true`) yapıştırılırsa kimlik ve bölge ayıklanır. Boşsa bölgedeki tüm kümeler izlenir (en çok 500).
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `rds:DescribeDBClusters` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Durdurulmuş küme hata sayılmasın**: kapalıyken `stopped` ve `stopping` kümeler düşürür; açıkken başarılı sayılır, iletide yazılır.
- **Uç nokta**: boşsa `https://rds.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez. Kümenin tek tek örneklerini [AWS RDS DB örneği](#aws-rds) izleyicisiyle izleyebilirsiniz.

#### AWS Config kural uyumu {#aws-config}

AWS Config kurallarının uyum durumu AWS Config API'den okunur (`DescribeComplianceByConfigRule`; istek AWS imza sürümü 4 ile imzalanır). Uyumsuz (`NON_COMPLIANT`) kural sayısı izin verilen sınırı aşarsa izleyici düşer; iletide ilk beş uyumsuz kural ve uyumsuz kaynak sayıları yazar (`100+` = AWS sınırı aşıldı). `INSUFFICIENT_DATA` varsayılan olarak yalnız iletide not olur, `NOT_APPLICABLE` sayılmaz. Adı verilip bulunamayan kural ve hiç kural olmayan bölge de düşürür.

- **Kurallar**: satır başına bir kural adı (virgül de olur), en çok 100; sonu `*` ile biten satır önek süzgecidir (ör. `securityhub-*`). Konsol adresi (`...#/rules/details?configRuleName=<ad>`) yapıştırılırsa ad ve bölge ayıklanır. Boşsa bölgedeki tüm kurallar izlenir.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `config:DescribeComplianceByConfigRule` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **İzin verilen uyumsuz kural sayısı**: varsayılan 0, tek uyumsuz kural düşürür.
- **Veri yetersiz kural uyumsuz sayılsın**: açıkken `INSUFFICIENT_DATA` kurallar uyumsuz sayılır.
- **Uç nokta**: boşsa `https://config.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS Secrets Manager sır döndürme {#aws-secrets}

AWS Secrets Manager sırlarının döndürme ayarı ve tarihleri AWS Secrets Manager API'den okunur (`DescribeSecret`; istek AWS imza sürümü 4 ile imzalanır). Sırrın değeri hiç istenmez. Döndürme açıkken sonraki döndürme zamanı (`NextRotationDate`) bir saatten fazla geçmişse döndürme başarısız sayılır ve izleyici düşer (AWS başarısız döndürmede bu tarihi ilerletmez). Silinmek üzere işaretli ya da bulunamayan sır da düşürür; kalmış `AWSPENDING` sürümü iletide not olur.

- **Sırlar**: satır başına bir sır adı ya da ARN (virgül de olur), en çok 20. Konsol adresi (`.../secretsmanager/secret?name=<ad>&region=<bölge>`) yapıştırılırsa ad ve bölge ayıklanır; ARN'den bölge alınır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `secretsmanager:DescribeSecret` izni olan bir IAM kullanıcısı yeterli (`GetSecretValue` gerekmez). **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Döndürmesi kapalı sır hata sayılsın**: açıkken otomatik döndürmesi kapalı sırlar düşürür.
- **En uzun sır yaşı (gün)**: son döndürmeden (hiç döndürülmediyse oluşturmadan) bu yana geçen gün bunu aşarsa düşer; 0 kapalı.
- **Uç nokta**: boşsa `https://secretsmanager.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS KMS anahtar durumu {#aws-kms}

AWS KMS anahtarlarının durumu AWS KMS API'den okunur (`DescribeKey`; istek AWS imza sürümü 4 ile imzalanır). Anahtarla hiçbir şifreleme işlemi yapılmaz. `Enabled` başarılıdır; `Disabled`, silme tarihiyle `PendingDeletion`, `PendingReplicaDeletion`, `PendingImport` (anahtar malzemesi yok) ve `Unavailable` (özel anahtar deposu bağlantısı kopuk) düşürür; `Creating` ve `Updating` beklenir. Bulunamayan anahtar da düşürür.

- **Anahtarlar**: satır başına bir anahtar kimliği (UUID ya da çok bölgeli `mrk-…`), ARN, `alias/<ad>` ya da alias ARN'si (virgül de olur), en çok 20. Konsol adresi (`.../kms/home?region=<bölge>#/kms/keys/<kimlik>`) yapıştırılırsa kimlik ve bölge ayıklanır; ARN'den bölge alınır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `kms:DescribeKey` izni olan bir IAM kullanıcısı yeterli; anahtar ilkesi de bu kullanıcıya izin vermeli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Devre dışı anahtar olağan sayılsın**: açıkken bilerek kapatılmış anahtarlar düşürmez, iletide sayılır.
- **Malzeme bitiş uyarısı (gün)**: dışarıdan alınmış (BYOK) anahtar malzemesinin bitişine (`ValidTo`) bu kadar gün kala düşer; 0 kapalı.
- **Uç nokta**: boşsa `https://kms.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS Storage Gateway durumu {#aws-storage-gateway}

AWS Storage Gateway ağ geçitlerinin (dosya, birim, bant) durumu AWS Storage Gateway API'den okunur (`DescribeGatewayInformation`; istek AWS imza sürümü 4 ile imzalanır). `RUNNING` başarılıdır; `SHUTDOWN`, AWS'ye bağlanamayan (çevrimdışı, `GatewayNotConnected`) ve bulunamayan ağ geçidi düşürür. Tek ağ geçidinde bekleyen yazılım güncellemesi iletide yazılır.

- **Ağ geçitleri**: satır başına bir ağ geçidi ARN'si ya da `sgw-…` kimliği (virgül de olur), en çok 20. Konsol adresi (`.../storagegateway/home?region=<bölge>#/gateways/sgw-…`) yapıştırılırsa kimlik ve bölge ayıklanır; ARN'den bölge alınır. Kimlik yazılırsa ARN `ListGateways` ile bulunur.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: `storagegateway:DescribeGatewayInformation` izni olan bir IAM kullanıcısı yeterli; kimlik yazıldıysa `storagegateway:ListGateways` da gerekir. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Kapalı ağ geçidi olağan sayılsın**: açıkken bilerek kapatılmış ağ geçitleri düşürmez, iletide sayılır; çevrimdışı ağ geçidi yine düşürür.
- **Destek bitiş uyarısı (gün)**: yazılım güncellemelerinin bitişine (`SoftwareUpdatesEndDate`) ya da kullanımdan kalkma tarihine (`DeprecationDate`) bu kadar gün kala düşer; 0 kapalı.
- **Uç nokta**: boşsa `https://storagegateway.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS ElastiCache çoğaltma grubu durumu {#aws-elasticache}

Redis OSS ve Valkey çoğaltma gruplarının durumu AWS ElastiCache API'den okunur (`DescribeReplicationGroups`; istek AWS imza sürümü 4 ile imzalanır). `available` ve tüm parçaları (düğüm grupları) `available` olan grup başarılıdır. `create-failed` ve `deleting` izleyiciyi düşürür; ileti ilk üç grubu durumuyla yazar. Değişiklik (`modifying`), anlık yedek (`snapshotting`), oluşturma ve parça işlemleri beklenir ve iletide yazılır. Adı yazılıp bulunamayan grup da çalışmıyor sayılır.

- **Çoğaltma grupları**: satır başına bir grup kimliği (virgül de olur), en çok 20; ARN (`arn:aws:elasticache:<bölge>:<hesap>:replicationgroup:<kimlik>`) ya da konsol adresi (`...#/redis/<kimlik>`, `#/valkey/<kimlik>`) yapıştırılırsa kimlik ve bölge ayıklanır. Boşsa bölgedeki tüm gruplar izlenir (en çok 500).
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `elasticache:DescribeReplicationGroups` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Uç nokta**: boşsa `https://elasticache.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez. Memcached kümeleri ve sunucusuz (serverless) önbellekler bu türde izlenmez; önbelleğin uç noktasını [Redis](#redis-rol) ya da [Memcached](#memcached) izleyicisiyle de denetleyebilirsiniz.

#### AWS EC2 örnek durum denetimleri {#aws-ec2-status}

EC2 örneklerinin durumu ve durum denetimleri AWS EC2 API'den okunur (`DescribeInstanceStatus`, `IncludeAllInstances`; istek AWS imza sürümü 4 ile imzalanır). `running` örnekte sistem, örnek ve bağlı EBS denetimlerinin `ok` olması başarılıdır. `impaired` denetim, `stopped`, `stopping`, `shutting-down` ve `terminated` örnek izleyiciyi düşürür; ileti ilk üç örneği nedeniyle yazar. Başlatılan (`pending`) örnek ve `initializing`, `insufficient-data` denetimleri beklenir. Zamanlanmış olaylar (ör. `system-reboot`, `instance-retirement`) başlangıç zamanıyla iletiye eklenir; tamamlanan ve iptal edilen olaylar yazılmaz. Adı verilen ama bulunamayan örnek de düşürür.

- **EC2 örnekleri**: satır başına bir örnek kimliği (`i-...`, virgül de olur), en çok 100; ARN (`arn:aws:ec2:<bölge>:<hesap>:instance/i-...`) ya da konsol adresi (`...#InstanceDetails:instanceId=i-...`) yapıştırılırsa kimlik ve bölge ayıklanır. Boşsa bölgedeki tüm örnekler izlenir (en çok 500).
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `ec2:DescribeInstanceStatus` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Durdurulmuş örnek hata sayılmasın**: kapalıyken `stopped` ve `stopping` örnekler düşürür; açıkken başarılı sayılır, iletide yazılır.
- **Uç nokta**: boşsa `https://ec2.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS SQS kuyruk birikimi {#aws-sqs}

Kuyruktaki ileti sayıları AWS SQS API'den okunur (`GetQueueAttributes`; istek AWS imza sürümü 4 ile imzalanır): bekleyen (`ApproximateNumberOfMessages`), işlenen (`ApproximateNumberOfMessagesNotVisible`) ve gecikmeli (`ApproximateNumberOfMessagesDelayed`). Bekleyen ileti sınırı ya da işlenen ileti sınırı aşılınca izleyici düşer; ileti sayıları ve sınır iletide yazılır. Kuyruk bulunamazsa da düşer.

- **Kuyruk**: kuyruk adresi (`https://sqs.<bölge>.amazonaws.com/<hesap>/<ad>`), ARN (`arn:aws:sqs:<bölge>:<hesap>:<ad>`) ya da konsoldaki kuyruk sayfasının adresi; bölge buradan alınır. `hesap/ad` biçimi de olur (o zaman **Bölge** doldurulur). FIFO kuyrukları `.fifo` ile biter.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `sqs:GetQueueAttributes` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Bekleyen ileti sınırı** ve **İşlenen ileti sınırı**: boş ya da 0 kapalı.
- **Ölü mektup kuyruğu**: açıkken kuyrukta tek bir ileti beklediği anda düşer; başarısız işlenen iletileri hemen fark etmek için ölü mektup kuyruğunda açın.
- **Uç nokta**: boşsa `https://sqs.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; iletiler okunmaz, anahtarlar iletiye yazılmaz, yönlendirme izlenmez. En eski iletinin yaşı SQS API'sinde yoktur (yalnız CloudWatch ölçümü); onun için CloudWatch alarmını [AWS CloudWatch](#aws-cloudwatch) izleyicisiyle izleyin.

#### AWS ELB hedef grubu sağlığı {#aws-elb-targets}

ALB, NLB ya da GWLB hedef grubundaki hedeflerin sağlık durumu AWS Elastic Load Balancing API'den okunur (`DescribeTargetHealth`; istek AWS imza sürümü 4 ile imzalanır). Sağlıklı hedef sayısı **En az sağlıklı hedef** değerinin altına inerse ya da bir hedef `unhealthy` ise izleyici düşer; ileti ilk üç sorunlu hedefi (kimlik:port), AWS neden kodunu (`Target.ResponseCodeMismatch`, `Target.Timeout` ...) ve açıklamasını verir. Kaydolan (`initial`) ve boşaltılan (`draining`) hedefler sayılmaz; yalnız kaydolan hedef varken beklenir. Sağlık denetimi kapalı (`unavailable`, Lambda hedeflerinde olağan) hedefler sağlıklı sayılır; kullanılmayan (`unused`: etkin olmayan bölge, durdurulmuş örnek) hedefler iletide yazılır. Hedef grubunda hiç hedef yoksa ya da grup bulunamazsa düşer.

- **Hedef grubu**: ARN (`arn:aws:elasticloadbalancing:<bölge>:<hesap>:targetgroup/<ad>/<kimlik>`) ya da EC2 konsolundaki hedef grubu sayfasının adresi (`...#TargetGroup:targetGroupArn=...`); bölge buradan alınır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `elasticloadbalancing:DescribeTargetHealth` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **En az sağlıklı hedef**: boş ya da 0 ise 1.
- **Tek tek sağlıksız hedefler düşürmesin**: açıkken yalnız en az sağlıklı hedef sayısına bakılır; sağlıksız hedef sayısı iletide yazılır. Çok hedefli gruplarda tek hedefin düşmesine katlanılıyorsa açın.
- **Uç nokta**: boşsa `https://elasticloadbalancing.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez. Klasik yük dengeleyici (CLB) desteklenmez.

#### AWS Route 53 sağlık denetimi {#aws-route53-health}

Bir Route 53 sağlık denetimini yapan denetleyicilerin (dünyanın farklı bölgelerinden) son gözlemleri AWS Route 53 API'den okunur (`GetHealthCheckStatus`; istek AWS imza sürümü 4 ile `us-east-1` bölgesi için imzalanır). Her gözlem `Success: ...` ya da `Failure: ...` ile başlar; başarısız denetleyici oranı **Başarısız denetleyici sınırı** değerinin üstüne çıkarsa izleyici düşer. İleti başarısız denetleyici sayısını, ilk başarısız bölgeyi ve Route 53'ün nedenini (`Connection timed out`, `HTTP Status Code 503` ...) verir; sınırın altındaki başarısızlıklar da iletide yazılır. Henüz gözlem yoksa ya da denetim bulunamazsa düşer.

- **Sağlık denetimi**: kimlik (`abcdef12-3456-7890-abcd-ef1234567890`) ya da Route 53 konsolundaki denetim sayfasının adresi (`...#/details/<kimlik>`).
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `route53:GetHealthCheckStatus` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Başarısız denetleyici sınırı (%)**: boş ya da 0 ise %50. Route 53'ün kendisi denetimi, denetleyicilerin %18'inden fazlası başarılıysa sağlıklı sayar; daha erken uyarı için düşürün.
- **Görünen ad**: iletide kimlik yerine yazılır.
- **Uç nokta**: boşsa `https://route53.amazonaws.com`.
- Hesaplanan (calculated) ve CloudWatch alarmına bağlı denetimler bu API ile okunamaz; onlar için alt denetimleri ya da [AWS CloudWatch alarmı](#aws-cloudwatch) izleyicisini kullanın. Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS Certificate Manager sertifikası {#aws-acm}

Bir ACM sertifikasının durumu AWS Certificate Manager API'den okunur (`DescribeCertificate`; istek AWS imza sürümü 4 ile sertifikanın bölgesi için imzalanır). Sertifika verilmiş (`ISSUED`) değilse (`PENDING_VALIDATION`, `EXPIRED`, `REVOKED`, `FAILED`, `VALIDATION_TIMED_OUT`, `INACTIVE`) izleyici düşer; ileti ACM'nin nedenini verir. Yönetilen yenileme `FAILED` ya da `PENDING_VALIDATION` durumundaysa (çoğunlukla DNS doğrulama kaydı silinmiştir) düşer. Bitişine **Kalan gün sınırı** değerinden az kalmışsa düşer; içe aktarılan (`IMPORTED`) sertifikalar kendiliğinden yenilenmediği için asıl uyarı budur. Sertifika hiçbir kaynakta kullanılmıyorsa yalnız iletide yazılır.

- **Sertifika**: ARN (`arn:aws:acm:eu-central-1:123456789012:certificate/<kimlik>`) ya da ACM konsolundaki sertifika sayfasının adresi; konsol adresinde hesap kimliği bulunmadığından o durumda **Hesap kimliği** (12 hane) de girilir. Bölge ARN'den alınır; CloudFront sertifikaları `us-east-1` bölgesindedir.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `acm:DescribeCertificate` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Kalan gün sınırı**: boş ya da 0 ise 14 gün. ACM kendi verdiği sertifikaları bitişten 60 gün önce yenilemeye başlar.
- **Uç nokta**: boşsa `https://acm.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS SES gönderim durumu {#aws-ses}

Bir bölgedeki SES hesabının gönderim durumu AWS SES v2 API'den okunur (`GetAccount`; istek AWS imza sürümü 4 ile imzalanır). Gönderim duraklatılmışsa (`SendingEnabled` kapalı) ya da hesap kapatılmışsa (`SHUTDOWN`) izleyici düşer. Hesap gözetimdeyse (`PROBATION`; geri dönme ya da şikayet oranı yüksek) varsayılan olarak düşer. Son 24 saatte gönderilen ileti günlük kotanın **Kota sınırı** yüzdesine ulaşırsa düşer; ileti gönderilen ve izin verilen sayıyı verir. Hesap korumalı alandaysa (sandbox) yalnız iletide yazılır.

- **Bölge**: SES hesabının bölgesi (`eu-central-1` gibi); gönderim durumu ve kota bölge başınadır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `ses:GetAccount` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Kota sınırı (%)**: boş ya da 0 ise %90.
- **Gözetim (PROBATION) düşürmesin**: açıkken gözetimdeki hesap yalnız iletide yazılır.
- **Uç nokta**: boşsa `https://email.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS MSK küme durumu {#aws-msk}

Bir MSK (Apache Kafka için yönetilen akış) kümesinin durumu AWS MSK API'den okunur (`DescribeClusterV2`; istek AWS imza sürümü 4 ile imzalanır). Sağlanan ve sunucusuz kümelerde çalışır. `ACTIVE` başarılıdır; `FAILED` ya da `DELETING` durumunda ya da küme bulunamazsa izleyici düşer, ileti AWS'nin durum kodunu ve açıklamasını verir. Oluşturma, güncelleme, bakım, onarım (`HEALING`) ve aracı yeniden başlatma geçicidir, beklenir ve iletide yazılır.

- **Küme ARN**: `arn:aws:kafka:<bölge>:<hesap>:cluster/<ad>/<kimlik>` ya da konsoldaki küme sayfasının adresi; bölge ARN'den alınır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `kafka:DescribeClusterV2` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Geçici durum sınırı (dk)**: küme bundan uzun süre geçici durumda kalırsa düşer; boş ya da 0 ise yalnız iletide yazılır. Süre panelin belleğinde tutulur, panel yeniden başlayınca sıfırdan sayılır.
- **Uç nokta**: boşsa `https://kafka.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### Amazon SageMaker uç noktası durumu {#aws-sagemaker}

Bir Amazon SageMaker çıkarım uç noktasının durumu AWS SageMaker API'den okunur (`DescribeEndpoint`; istek AWS imza sürümü 4 ile imzalanır). `InService` başarılıdır. `Failed`, `OutOfService`, `UpdateRollbackFailed` ya da `Deleting` durumunda veya uç nokta bulunamazsa izleyici düşer; ileti AWS'nin verdiği hata nedenini (`FailureReason`) yazar. `Creating`, `Updating`, `SystemUpdating` ve `RollingBack` beklenir. Hizmetteyken istenen örnek sayısı sıfırdan büyük olup hiç örneği çalışmayan bir üretim varyantı da izleyiciyi düşürür; eksik örnekler yalnız iletide yazılır (sunucusuz varyantlar sayılmaz).

- **Uç nokta**: ad, ARN (`arn:aws:sagemaker:<bölge>:<hesap>:endpoint/<ad>`) ya da konsoldaki uç nokta sayfasının adresi.
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız ad yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `sagemaker:DescribeEndpoint` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Geçici durum sınırı (dk)**: uç nokta bundan uzun süre geçici durumda kalırsa düşer; boş ya da 0 ise yalnız iletide yazılır. Süre panelin belleğinde tutulur.
- **Uç nokta adresi**: boşsa `https://api.sagemaker.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### Amazon EMR küme durumu {#aws-emr}

Bir Amazon EMR kümesinin durumu AWS EMR API'den okunur (`DescribeCluster`; istek AWS imza sürümü 4 ile imzalanır). `RUNNING` ve `WAITING` başarılıdır. `TERMINATED_WITH_ERRORS` durumunda ya da küme bulunamazsa izleyici düşer; ileti AWS'nin verdiği durum değişikliği nedenini (`StateChangeReason` kodu ve iletisi, ör. `BOOTSTRAP_FAILURE`) yazar. `TERMINATING` ve `TERMINATED` varsayılan olarak düşürür. `STARTING` ve `BOOTSTRAPPING` beklenir.

- **Küme**: kimlik (`j-…`), ARN (`arn:aws:elasticmapreduce:<bölge>:<hesap>:cluster/j-…`) ya da konsoldaki küme sayfasının adresi.
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız kimlik yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `elasticmapreduce:DescribeCluster` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Olağan kapanış hata sayılmasın**: açıkken kullanıcı isteğiyle (`USER_REQUEST`) ya da adımlar bitince (`ALL_STEPS_COMPLETED`) kapanan küme başarılı sayılır; başka bir nedenle kapanış yine düşürür. İş bitince kapanan geçici kümeler için.
- **Başlangıç sınırı (dk)**: küme bundan uzun süre başlatılıyor ya da önyükleme yapıyorsa düşer; boş ya da 0 ise yalnız iletide yazılır. Süre panelin belleğinde tutulur.
- **Uç nokta**: boşsa `https://elasticmapreduce.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### Amazon FSx dosya sistemi durumu {#aws-fsx}

Bir Amazon FSx dosya sisteminin (Windows File Server, Lustre, NetApp ONTAP ya da OpenZFS) durumu AWS FSx API'den okunur (`DescribeFileSystems`; istek AWS imza sürümü 4 ile imzalanır). `AVAILABLE` başarılıdır. `FAILED`, `MISCONFIGURED`, `MISCONFIGURED_UNAVAILABLE` ya da `DELETING` durumunda veya dosya sistemi bulunamazsa izleyici düşer; ileti AWS'nin verdiği hata ayrıntısını (`FailureDetails`, ör. Windows dosya sisteminin Active Directory'ye ulaşamaması) yazar. `CREATING` ve `UPDATING` beklenir. İletide `Name` etiketi ve dosya sistemi türü de yazılır.

- **Dosya sistemi**: kimlik (`fs-…`), ARN (`arn:aws:fsx:<bölge>:<hesap>:file-system/fs-…`) ya da konsoldaki dosya sistemi sayfasının adresi.
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız kimlik yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `fsx:DescribeFileSystems` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Geçici durum sınırı (dk)**: dosya sistemi bundan uzun süre oluşturuluyor ya da güncelleniyorsa düşer; boş ya da 0 ise yalnız iletide yazılır. Süre panelin belleğinde tutulur.
- **Uç nokta**: boşsa `https://fsx.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### Amazon EFS dosya sistemi durumu {#aws-efs}

Bir Amazon EFS dosya sisteminin ve bağlama noktalarının (mount target) durumu AWS EFS API'den okunur (`DescribeFileSystems` ve `DescribeMountTargets`; istek AWS imza sürümü 4 ile imzalanır). `available` başarılıdır. `error`, `deleting` ya da `deleted` durumunda veya dosya sistemi bulunamazsa izleyici düşer. Dosya sistemi kullanılabilirken bağlama noktalarından biri `error` durumundaysa da düşer; ileti bağlama noktasını, kullanılabilirlik bölgesini ve alt ağı yazar. Silinmekte olan bağlama noktaları ve hiç bağlama noktası olmaması iletide not olarak geçer. `creating` ve `updating` beklenir. İletide `Name` etiketi de yazılır.

- **Dosya sistemi**: kimlik (`fs-…`), ARN (`arn:aws:elasticfilesystem:<bölge>:<hesap>:file-system/fs-…`) ya da konsoldaki dosya sistemi sayfasının adresi.
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız kimlik yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `elasticfilesystem:DescribeFileSystems` ve `elasticfilesystem:DescribeMountTargets` izinleri olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **En az bağlama noktası**: çalışan bağlama noktası bundan azsa düşer (ör. her kullanılabilirlik bölgesinde bir tane); boş ya da 0 ise yalnız hata durumundaki bağlama noktası düşürür.
- **Geçici durum sınırı (dk)**: dosya sistemi bundan uzun süre oluşturuluyor ya da güncelleniyorsa düşer; boş ya da 0 ise yalnız iletide yazılır. Süre panelin belleğinde tutulur.
- **Uç nokta**: boşsa `https://elasticfilesystem.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### Amazon Data Firehose teslim akışı durumu {#aws-firehose}

Bir Amazon Data Firehose (eski adıyla Kinesis Data Firehose) teslim akışının durumu AWS Firehose API'den okunur (`DescribeDeliveryStream`; istek AWS imza sürümü 4 ile imzalanır). `ACTIVE` başarılıdır. `CREATING_FAILED`, `DELETING_FAILED` ya da `DELETING` durumunda veya akış bulunamazsa izleyici düşer; ileti AWS'nin verdiği hatayı (`FailureDescription`) yazar. Akış etkinken sunucu taraflı şifreleme `ENABLING_FAILED` ya da `DISABLING_FAILED` durumundaysa da düşer; şifrelemenin açılıyor ya da kapatılıyor olması iletide not olarak geçer. `CREATING` beklenir. İletide kaynak türü (`DirectPut`, `KinesisStreamAsSource`, `MSKAsSource`) ve hedef sayısı da yazılır.

- **Teslim akışı**: ad, ARN (`arn:aws:firehose:<bölge>:<hesap>:deliverystream/<ad>`) ya da konsoldaki akış sayfasının adresi.
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız ad yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `firehose:DescribeDeliveryStream` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Geçici durum sınırı (dk)**: akış bundan uzun süre oluşturuluyorsa düşer; boş ya da 0 ise yalnız iletide yazılır. Süre panelin belleğinde tutulur.
- **Uç nokta**: boşsa `https://firehose.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez. Hedefe teslim hataları (ör. S3 erişimi) bu API'de görünmez; bunları `DeliveryToS3.Success` ölçüsüne bağlı bir CloudWatch alarmıyla (`aws_cloudwatch`) izleyin.

#### AWS Transit Gateway ve ek durumu {#aws-tgw}

AWS Transit Gateway ağ geçitlerinin ve eklerinin (VPC, VPN, eş bağlantı, Connect, Direct Connect ağ geçidi) durumu AWS EC2 API'den okunur (`DescribeTransitGateways`, `DescribeTransitGatewayAttachments`; istek AWS imza sürümü 4 ile imzalanır). Ağ geçidi `available` ve tüm ekleri `available` ise başarılıdır. Ağ geçidi `deleting`/`deleted` durumundaysa ya da adı verilen ağ geçidi bulunamazsa, bir ek `failed`, `failing`, `rejected` ya da `rejecting` ise izleyici düşer; ileti ekin kimliğini, türünü ve kaynağını (ör. `tgw-attach-… [vpc vpc-…] (failed)`) ve `Name` etiketini yazar. `pending`, `modifying` ve `initiating` beklenir; silinen ekler sayılmaz.

- **Transit Gateway ağ geçitleri**: satır başına bir kimlik (`tgw-…`), ARN (`arn:aws:ec2:<bölge>:<hesap>:transit-gateway/tgw-…`) ya da konsoldaki ağ geçidi sayfasının adresi; en çok 20. Boşsa bölgedeki tüm ağ geçitleri izlenir (silinmiş olanlar sayılmaz).
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız kimlik yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `ec2:DescribeTransitGateways` ve `ec2:DescribeTransitGatewayAttachments` izinleri olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Onay bekleyen ek düşürsün**: kapalıyken karşı hesabın onayını bekleyen (`pendingAcceptance`) eş bağlantı beklenir; açıkken düşürür.
- **Uç nokta**: boşsa `https://ec2.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez. Eklerin VPN tünel durumu için ayrıca [AWS Site-to-Site VPN](#aws-vpn) izleyicisini kullanın.

#### AWS Site-to-Site VPN tünel durumu {#aws-vpn}

AWS Site-to-Site VPN bağlantılarının durumu ve iki IPsec tünelinin açık olup olmadığı AWS EC2 API'den okunur (`DescribeVpnConnections`, tünel bilgisi `VgwTelemetry`; istek AWS imza sürümü 4 ile imzalanır). Bağlantı `available` ve açık (`UP`) tünel sayısı sınırın üstündeyse başarılıdır. Açık tünel sayısı sınırın altındaysa, bağlantı `deleting` ya da `deleted` durumundaysa veya adı verilen bağlantı bulunamazsa izleyici düşer; ileti ilk kapalı tünelin dış IP adresini ve AWS'nin verdiği iletiyi (ör. `IPSEC IS DOWN`) yazar. Tünellerden biri kapalı ama sınır karşılanıyorsa izleyici çalışır, iletide "yedeklilik yok" notu geçer. `pending` beklenir. İletide `Name` etiketi de yazılır. Hem sanal özel ağ geçidi (VGW) hem Transit Gateway bağlantıları desteklenir.

- **VPN bağlantıları**: satır başına bir kimlik (`vpn-…`), ARN (`arn:aws:ec2:<bölge>:<hesap>:vpn-connection/vpn-…`) ya da konsoldaki bağlantı sayfasının adresi; en çok 50. Boşsa bölgedeki tüm bağlantılar izlenir (silinmiş olanlar sayılmaz).
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız kimlik yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `ec2:DescribeVpnConnections` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **En az açık tünel**: boş ya da 1 ise iki tünelden biri yeterlidir; 2 ise tek tünelin kapanması da düşürür.
- **Uç nokta**: boşsa `https://ec2.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez. AWS tünel durumunu birkaç dakika gecikmeyle günceller; anlık kopmaları yakalamak için uzak uçtaki bir adrese ayrıca `ping` izleyicisi kurun.

#### Amazon MWAA (Airflow) ortam durumu {#aws-mwaa}

Bir Amazon MWAA (Apache Airflow için yönetilen iş akışları) ortamının durumu AWS MWAA API'den okunur (`GetEnvironment`; istek AWS imza sürümü 4 ile imzalanır). `AVAILABLE` başarılıdır; `CREATE_FAILED`, `UPDATE_FAILED`, `UNAVAILABLE`, `DELETING` ya da `DELETED` durumunda veya ortam bulunamazsa izleyici düşer. Ortam kullanılabilir olsa da son güncelleme (`LastUpdate`) başarısızsa (AWS ortamı önceki yapılandırmaya geri almıştır) izleyici hata kodu ve iletisiyle düşer. `CREATING`, `UPDATING`, `ROLLING_BACK`, `CREATING_SNAPSHOT`, `PENDING` ve `MAINTENANCE` geçicidir, beklenir ve iletide yazılır.

- **Ortam**: ad, ARN (`arn:aws:airflow:<bölge>:<hesap>:environment/<ad>`) ya da konsoldaki ortam sayfasının adresi.
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız ad yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `airflow:GetEnvironment` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Başarısız son güncelleme hata sayılmasın**: açıkken kullanılabilir ortamdaki başarısız son güncelleme yalnız iletide yazılır; kapalıyken bir sonraki başarılı güncellemeye kadar izleyici düşük kalır.
- **Geçici durum sınırı (dk)**: ortam bundan uzun süre geçici durumda kalırsa düşer; boş ya da 0 ise yalnız iletide yazılır. Süre panelin belleğinde tutulur, panel yeniden başlayınca sıfırdan sayılır.
- **Uç nokta**: boşsa `https://api.airflow.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS Network Firewall durumu {#aws-network-firewall}

Bir AWS Network Firewall güvenlik duvarının durumu AWS Network Firewall API'den okunur (`DescribeFirewall`; istek AWS imza sürümü 4 ile imzalanır). `READY` durumu ve yapılandırma eşitlemesi (`ConfigurationSyncStateSummary`) `IN_SYNC` ise başarılıdır. `DELETING` durumunda, eşitleme `CAPACITY_CONSTRAINED` ise, bir erişilebilirlik bölgesindeki uç nokta eşlemesi (`SyncStates` altındaki `Attachment`) `FAILED` ya da `ERROR` durumundaysa, hiç uç nokta yoksa veya güvenlik duvarı bulunamazsa izleyici düşer; ileti bölgeyi ve AWS'nin verdiği iletiyi (`StatusMessage`) yazar. `PROVISIONING` ve eşitlemenin `PENDING` olması beklenir; `CREATING`, `SCALING` ya da `DELETING` durumundaki uç noktalar iletide not olarak geçer. İletide VPC kimliği ve etkin uç nokta sayısı da yazılır.

- **Güvenlik duvarı**: ad, ARN (`arn:aws:network-firewall:<bölge>:<hesap>:firewall/<ad>`) ya da ARN içeren konsol sayfası adresi.
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız ad yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `network-firewall:DescribeFirewall` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Geçici durum sınırı (dk)**: güvenlik duvarı bundan uzun süre hazırlanıyor ya da yapılandırması eşitlenmiyorsa düşer; boş ya da 0 ise yalnız iletide yazılır. Süre panelin belleğinde tutulur.
- **Uç nokta**: boşsa `https://network-firewall.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez. Kural eşleşmeleri ve düşürülen paketler bu API'de görünmez; bunları `AWS/NetworkFirewall` ölçülerine bağlı bir CloudWatch alarmıyla (`aws_cloudwatch`) izleyin.

#### AWS DMS çoğaltma görevi durumu {#aws-dms}

Bir AWS Database Migration Service çoğaltma görevinin durumu AWS DMS API'den okunur (`DescribeReplicationTasks`; istek AWS imza sürümü 4 ile imzalanır). `running` başarılıdır. `failed`, `failed-move` ya da `deleting` durumunda, görev hata nedeniyle durduysa (`FATAL_ERROR`, `RECOVERABLE_ERROR`), hata durumunda tablo varsa (`TablesErrored`) veya görev bulunamazsa izleyici düşer; ileti AWS'nin verdiği son hatayı (`LastFailureMessage`) yazar. Tam yüklemesi biten görev (`FULL_LOAD_ONLY_FINISHED`) başarılıdır. Elle durdurulan ve hiç başlatılmamış (`ready`) görev varsayılan olarak düşer. `creating`, `starting`, `stopping`, `modifying`, `moving` ve `testing` beklenir.

- **Çoğaltma görevi**: tanımlayıcı (ör. `siparis-cdc`), ARN (`arn:aws:dms:<bölge>:<hesap>:task:…`) ya da konsoldaki görev sayfasının adresi.
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız tanımlayıcı yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `dms:DescribeReplicationTasks` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Durdurulan görev hata sayılmasın**: elle durdurulan ve başlatılmamış görevi başarılı sayar; hata nedeniyle duran görev yine düşürür.
- **Geçici durum sınırı (dk)**: görev bundan uzun süre başlatılıyor, durduruluyor ya da değiştiriliyorsa düşer; boş ya da 0 ise yalnız iletide yazılır. Süre panelin belleğinde tutulur.
- **Uç nokta**: boşsa `https://dms.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS Transfer Family sunucu durumu {#aws-transfer}

Bir AWS Transfer Family sunucusunun (SFTP, FTPS, FTP, AS2) durumu AWS Transfer API'den okunur (`DescribeServer`; istek AWS imza sürümü 4 ile imzalanır). `ONLINE` başarılıdır. `START_FAILED`, `STOP_FAILED` ya da `OFFLINE` durumunda ve sunucu bulunamazsa düşer; `STARTING` ve `STOPPING` beklenir. İletide sunucunun `Name` etiketi ve protokolleri yazılır.

- **Sunucu**: kimlik (ör. `s-0123456789abcdef0`), ARN (`arn:aws:transfer:<bölge>:<hesap>:server/s-…`) ya da konsoldaki sunucu sayfasının adresi.
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız kimlik yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `transfer:DescribeServer` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Durdurulan sunucu hata sayılmasın**: elle durdurulan (`OFFLINE`) sunucuyu başarılı sayar; başlatılamayan ya da durdurulamayan sunucu yine düşürür.
- **Geçici durum sınırı (dk)**: sunucu bundan uzun süre başlatılıyor ya da durduruluyorsa düşer; boş ya da 0 ise yalnız iletide yazılır. Süre panelin belleğinde tutulur.
- **Uç nokta**: boşsa `https://transfer.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### Amazon WorkSpaces masaüstü durumu {#aws-workspaces}

Bir Amazon WorkSpaces sanal masaüstünün ya da bir dizindeki tüm masaüstlerinin durumu AWS WorkSpaces API'den okunur (`DescribeWorkspaces`; istek AWS imza sürümü 4 ile imzalanır). `AVAILABLE` başarılıdır. `UNHEALTHY`, `ERROR`, `IMPAIRED`, `SUSPENDED`, `TERMINATING`, `TERMINATED` durumunda ve masaüstü bulunamazsa düşer; AWS'nin verdiği hata iletisi yazılır. AutoStop kipindeki durdurulmuş (`STOPPED`) masaüstü olağandır; `PENDING`, `STARTING`, `REBOOTING`, `REBUILDING`, `RESTORING`, bakım, `UPDATING` ve `STOPPING` beklenir. İletide masaüstünün kullanıcı adı yazılır.

- **Masaüstü ya da dizin**: masaüstü kimliği (ör. `ws-0123abcde`), dizin kimliği (ör. `d-0123456789`; dizindeki tüm masaüstleri, en çok 200, sorunluların ilk beşi iletide), ARN ya da konsoldaki masaüstü sayfasının adresi.
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız kimlik yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `workspaces:DescribeWorkspaces` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Durdurulan masaüstü hata sayılmasın**: AlwaysOn ya da elle durdurulan masaüstünü de başarılı sayar.
- **Geçici durum sınırı (dk)**: masaüstü bundan uzun süre geçici bir durumda kalırsa düşer; boş ya da 0 ise yalnız iletide yazılır. Süre panelin belleğinde tutulur.
- **Uç nokta**: boşsa `https://workspaces.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### Amazon MQ aracı durumu {#aws-mq}

Bir Amazon MQ aracısının (ActiveMQ ya da RabbitMQ) durumu AWS Amazon MQ API'den okunur (`DescribeBroker`; istek AWS imza sürümü 4 ile imzalanır). `RUNNING` başarılıdır; bölgeler arası yedek (`REPLICA`) aracı da başarılı sayılır. `CRITICAL_ACTION_REQUIRED`, `DELETION_IN_PROGRESS` ya da `CREATION_FAILED` durumunda veya aracı bulunamazsa izleyici düşer; ileti AWS'nin istediği eylemleri (`actionsRequired`, ör. `RABBITMQ_MEMORY_ALARM`) verir. Aracı çalışırken istenen bir eylem varsa iletide yazılır. Oluşturma ve yeniden başlatma geçicidir, beklenir.

- **Aracı**: kimlik (`b-…`), ARN (`arn:aws:mq:<bölge>:<hesap>:broker:<ad>:b-…`) ya da konsoldaki aracı sayfasının adresi.
- **Bölge**: ARN ya da konsol adresinden alınır; yalnız kimlik yazıldıysa gerekli.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `mq:DescribeBroker` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Geçici durum sınırı (dk)**: aracı bundan uzun süre geçici durumda kalırsa düşer; boş ya da 0 ise yalnız iletide yazılır. Süre panelin belleğinde tutulur.
- **Uç nokta**: boşsa `https://mq.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS DataSync görev yürütme sonucu {#aws-datasync}

Görevin durumu ve son yürütmeleri AWS DataSync API'den okunur (`DescribeTask`, `ListTaskExecutions`, `DescribeTaskExecution`; istekler AWS imza sürümü 4 ile imzalanır). Yürütme listesi zaman taşımadığı ve sırası belgelenmediği için listenin (en çok 1000) iki ucundaki üçer yürütme ayrıntılı okunur ve başlangıç zamanına göre sıralanır. Biten en yeni yürütme `ERROR` ise izleyici düşer; ileti yürütme kimliğini, ne kadar önce başladığını, DataSync'in hata kodunu ve hata ayrıntısının ilk satırını verir; son başarılı yürütmeden bu yana art arda kaç yürütmenin başarısız olduğu eklenir. Süren yürütmeler (`QUEUED`, `LAUNCHING`, `PREPARING`, `TRANSFERRING`, `VERIFYING`) beklenmez. Görevin kendisi `UNAVAILABLE` ise (çoğunlukla aracı çevrimdışı) izleyici yine düşer.

- **DataSync görevi**: görev ARN'si (`arn:aws:datasync:<bölge>:<hesap>:task/task-…`), konsoldaki görev sayfasının adresi ya da yalın görev kimliği; adres ya da kimlik verilirse **AWS hesap kimliği** (yalın kimlikte **Bölge** de) gerekir.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: `datasync:DescribeTask`, `datasync:ListTaskExecutions` ve `datasync:DescribeTaskExecution` izinleri yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Son başarılı yürütme en çok (saat)**: son `SUCCESS` yürütme bundan önce başladıysa ya da okunan yürütmelerde hiç yoksa düşer; zamanlanmış aktarımın çalışmayı bıraktığını fark etmek içindir. 0 kapalı.
- **İptal edilen yürütme hata sayılmasın**: açıkken hata kodu iptal olduğunu söyleyen yürütme düşürmez.
- **Uç nokta**: boşsa `https://datasync.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS EKS küme ve düğüm grubu sağlığı {#aws-eks}

Kümenin durumu ve sağlık sorunları, ardından yönetilen düğüm grupları AWS EKS API'den okunur (`DescribeCluster`, `ListNodegroups`, `DescribeNodegroup`; istekler AWS imza sürümü 4 ile imzalanır). Küme `ACTIVE` ve sorunsuzsa başarılıdır. Küme `FAILED` ya da siliniyorsa, bulunamazsa, kümede ya da bir düğüm grubunda sağlık sorunu (`health.issues`) varsa ya da grup `DEGRADED`, `CREATE_FAILED`, `DELETE_FAILED` durumundaysa izleyici düşer; ileti ilk sorunun kodunu (ör. `AsgInstanceLaunchFailures`, `NodeCreationFailure`) ve iletisini verir. Küme oluşturma ve güncelleme (`CREATING`, `UPDATING`, `PENDING`) beklenir. Kendi yönettiğiniz (yönetilmeyen) düğümler ve Fargate profilleri değerlendirilmez.

- **EKS kümesi**: küme adı, ARN'si (`arn:aws:eks:<bölge>:<hesap>:cluster/<ad>`) ya da konsoldaki küme sayfasının adresi; bölge ARN'den ve adresten alınır.
- **Bölge**: yalnız küme adı verildiyse gerekli.
- **Düğüm grupları**: virgülle ayrılmış adlar (en çok 20). Boşsa kümenin ilk 20 yönetilen düğüm grubuna bakılır ve silinmekte olan gruplar atlanır; adıyla verilen grup bulunamazsa ya da siliniyorsa düşer.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: `eks:DescribeCluster`, `eks:ListNodegroups` ve `eks:DescribeNodegroup` izinleri olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Uç nokta**: boşsa `https://eks.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`).
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS DynamoDB tablo durumu {#aws-dynamodb}

Tablonun durumu AWS DynamoDB API'den okunur (`DescribeTable`; istek AWS imza sürümü 4 ile imzalanır). `ACTIVE` başarılıdır; `CREATING` ve `UPDATING` beklenir, oluşturulan küresel ikincil dizin iletide yazılır. Tablo siliniyorsa (`DELETING`), arşivleniyor ya da arşivlenmişse (`ARCHIVING`, `ARCHIVED`; neden iletide) ya da şifreleme anahtarına erişilemiyorsa (`INACCESSIBLE_ENCRYPTION_CREDENTIALS`) düşer. Küresel tablonun bir bölgedeki kopyası `CREATION_FAILED`, `REGION_DISABLED` ya da `INACCESSIBLE_ENCRYPTION_CREDENTIALS` durumundaysa da düşer.

- **DynamoDB tablosu**: tablo adı, ARN'si (`arn:aws:dynamodb:<bölge>:<hesap>:table/<ad>`) ya da konsoldaki tablo sayfasının adresi; bölge ARN'den ve adresten alınır.
- **Bölge**: yalnız tablo adı verildiyse gerekli.
- **PITR açık olmalı**: açıkken `DescribeContinuousBackups` ile zamana göre geri yükleme okunur; kapalıysa düşer.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: `dynamodb:DescribeTable` (PITR için ayrıca `dynamodb:DescribeContinuousBackups`) izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Uç nokta**: boşsa `https://dynamodb.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; tablo verisine erişilmez, anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS Redshift küme durumu {#aws-redshift}

Sağlanan kümenin durumu AWS Redshift API'den okunur (`DescribeClusters`; istek AWS imza sürümü 4 ile imzalanır). Küme donanım hatası (`hardware-failure`), depolama dolu (`storage-full`), uyumsuz (`incompatible-*`) ya da silme (`deleting`, `final-snapshot`) durumundaysa veya erişilebilirlik durumu `Failed`, `Unavailable` ise çalışmıyor sayılır. Oluşturma, değiştirme, boyutlandırma, yeniden başlatma ve bakım (`Maintenance`, `Modifying`) beklenir; ileti bekleyen değişikliği ve ertelenen bakımı da yazar. Sunucusuz (Redshift Serverless) çalışma grupları kapsam dışıdır.

- **Redshift kümesi**: küme tanımlayıcısı (ör. `dwh-prod`), ARN (`arn:aws:redshift:<bölge>:<hesap>:cluster:<ad>`) ya da konsoldaki küme adresi; ARN'den ve adresten bölge alınır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `redshift:DescribeClusters` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Duraklatılmış küme başarılı sayılsın**: kapalıyken duraklatılmış (`paused`) küme düşer.
- **Geçici durum sınırı**: küme bu süreden (dakika) uzun geçici durumda kalırsa düşer; süre panel belleğinde tutulur, yeniden başlatınca sıfırlanır. 0 = sınır yok.
- **Uç nokta**: boşsa `https://redshift.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS EC2 Auto Scaling grubu sağlığı {#aws-autoscaling}

Grup ve son on ölçekleme etkinliği AWS Auto Scaling API'den okunur (`DescribeAutoScalingGroups`, `DescribeScalingActivities`; istek AWS imza sürümü 4 ile imzalanır). Sağlıklı örnek, yaşam döngüsü `InService` ve sağlık durumu `Healthy` olandır. Sağlıklı örnek sayısı istenen kapasitenin (ya da verilen alt sınırın) altındaysa çalışmıyor sayılır ve ilk sağlıksız örnek iletide yazılır; o sırada örnek başlatılıyor, sonlandırılıyor (`Pending*`, `Terminating*`) ya da bir etkinlik sürüyorsa beklenir. Biten en yeni etkinlik `Failed` ise (ör. bölgede kapasite yetersiz, başlatma şablonu hatası) AWS'nin iletisiyle düşer; sonra başarılı bir etkinlik geldiyse düzelmiş sayılır. Grup siliniyorsa (`Delete in progress`) ya da bulunamazsa düşer; bekleme kipindeki örnekler ve askıya alınan süreçler iletide yazılır.

- **Auto Scaling grubu**: grup adı (ör. `web-asg`), ARN (`arn:aws:autoscaling:<bölge>:<hesap>:autoScalingGroup:<kimlik>:autoScalingGroupName/<ad>`) ya da konsoldaki grup adresi; ARN'den ve adresten bölge alınır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `autoscaling:DescribeAutoScalingGroups` ve `autoscaling:DescribeScalingActivities` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **En az sağlıklı örnek**: 0 = istenen kapasite (`DesiredCapacity`); ör. 4 örnekli grupta 3 yazılırsa tek sağlıksız örnek düşürmez.
- **Başarısız ölçekleme etkinliği düşürmesin** ve **Başarısız etkinlik penceresi**: pencereden (varsayılan 24 saat) eski başarısız etkinlik sayılmaz.
- **Ölçekleme bekleme sınırı**: örnekler bu süreden (dakika) uzun başlatılıyor ve sağlıklı sayı eksik kalıyorsa düşer; süre panel belleğinde tutulur. 0 = sınır yok.
- **Uç nokta**: boşsa `https://autoscaling.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS App Runner hizmet durumu {#aws-apprunner}

Hizmetin durumu AWS App Runner API'den okunur (`DescribeService`; istek AWS imza sürümü 4 ile imzalanır). `RUNNING` iken en yeni işlem de okunur (`ListOperations`). Hizmet `CREATE_FAILED`, `DELETE_FAILED` ya da `DELETED` durumundaysa, son işlem `FAILED` ya da `ROLLBACK_FAILED` ise düşer. Dağıtım başarısız olup önceki sürüme geri dönüldüyse (`ROLLBACK_SUCCEEDED`) ve hizmet duraklatılmışsa (`PAUSED`) da düşer. Süren işlem (`OPERATION_IN_PROGRESS`) beklenir.

- **App Runner hizmeti**: hizmet ARN'si (`arn:aws:apprunner:<bölge>:<hesap>:service/<ad>/<kimlik>`) ya da konsoldaki hizmet sayfasının adresi (`service_arn` içerir); bölge ARN'den alınır.
- **Duraklatılmışken düşme** ve **Geri alınan dağıtımda düşme**: seçiliyse bu durumlar başarılı sayılır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: `apprunner:DescribeService` ve `apprunner:ListOperations` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Uç nokta**: boşsa `https://apprunner.<bölge>.amazonaws.com`.
- Yalnız okunur; anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS Backup iş sonucu {#aws-backup}

Son yedek işleri AWS Backup API'den okunur (`ListBackupJobs`; istek AWS imza sürümü 4 ile imzalanır; son 7 gün, son başarılı yedek süresi daha uzunsa o kadar, en çok 1000 iş). Her kaynağın biten en yeni işine bakılır: `FAILED`, `ABORTED` ya da `EXPIRED` ise izleyici düşer; ileti kaynağı, durumu, ne kadar önce bittiğini ve AWS iletisinin ilk satırını verir, başka kaynaklar da sorunluysa sayısı eklenir. Eski bir başarısızlık, aynı kaynağın sonraki başarılı yedeğiyle kapanır. Süren işler (`CREATED`, `PENDING`, `RUNNING`) beklenmez.

- **Yedek kasası**: kasa adı, ARN (`arn:aws:backup:<bölge>:<hesap>:backup-vault:<ad>`) ya da konsoldaki kasa sayfasının adresi; bölge buradan alınır. Boşsa bölgedeki tüm kasalar.
- **Kaynak türü** ve **Kaynak ARN**: yalnız bu türün (`EC2`, `EBS`, `RDS`, `Aurora`, `DynamoDB`, `EFS`, `S3`, `FSx` ...) ya da yalnız bu kaynağın işleri. Kaynak ARN verilirse bölge ondan alınır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: yalnız `backup:ListBackupJobs` izni olan bir IAM kullanıcısı yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Son başarılı yedek en çok (saat)**: son `COMPLETED` iş bundan eskiyse ya da pencerede hiç yoksa düşer; yedek planı çalışmayı bıraktığında fark etmek içindir. Günlük yedekte 26; 0 kapalı.
- **Kısmi yedek hata sayılsın**: açıkken kısmen tamamlanan iş (`PARTIAL`) düşürür; kapalıyken iletide yazılır.
- **Uç nokta**: boşsa `https://backup.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; yedek içeriğine erişilmez, anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS Step Functions yürütme sonucu {#aws-stepfunctions}

Durum makinesinin son 50 yürütmesi AWS Step Functions API'den okunur (`ListExecutions`; istek AWS imza sürümü 4 ile imzalanır). Biten en yeni yürütme `FAILED`, `TIMED_OUT` ya da `ABORTED` ise izleyici düşer; ileti yürütmenin adını, durumunu, ne kadar önce bittiğini ve kimlikte `states:DescribeExecution` izni varsa hata adını ve nedeninin ilk satırını (Lambda hatasında `errorMessage`) verir; son başarılı yürütmeden bu yana art arda kaç yürütmenin başarısız olduğu eklenir. Süren yürütmeler (`RUNNING`, `PENDING_REDRIVE`) beklenmez. Express durum makinelerinin yürütme geçmişi API ile listelenemez, bu tür desteklenmez.

- **Durum makinesi**: ARN (`arn:aws:states:<bölge>:<hesap>:stateMachine:<ad>`, sürüm ya da takma ad eki olabilir), bir yürütmenin ARN'si ya da konsoldaki durum makinesi/yürütme sayfasının adresi; bölge buradan alınır.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: `states:ListExecutions` izni yeterli; hata nedeni için `states:DescribeExecution` de verilebilir. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Son başarılı yürütme en çok (saat)**: son `SUCCEEDED` yürütme bundan eskiyse ya da son 50 yürütmede hiç yoksa düşer; zamanlanmış (EventBridge) iş akışının çalışmayı bıraktığını fark etmek içindir. 0 kapalı.
- **Durdurulan yürütme hata sayılmasın**: açıkken elle durdurulan (`ABORTED`) yürütme düşürmez.
- **Uç nokta**: boşsa `https://states.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; yürütme girdisi ve çıktısı okunmaz, anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS Glue iş çalıştırma sonucu {#aws-glue}

İşin son 50 çalıştırması AWS Glue API'den okunur (`GetJobRuns`; istek AWS imza sürümü 4 ile imzalanır). Biten en yeni çalıştırma `FAILED`, `TIMEOUT`, `ERROR` ya da `EXPIRED` ise izleyici düşer; ileti çalıştırma kimliğini, durumunu, ne kadar önce bittiğini ve Glue'nun hata iletisinin ilk satırını verir; son başarılı çalıştırmadan bu yana art arda kaç çalıştırmanın başarısız olduğu eklenir. Süren çalıştırmalar (`STARTING`, `RUNNING`, `STOPPING`, `WAITING`) beklenmez.

- **Glue işi**: iş adı, iş ARN'si (`arn:aws:glue:<bölge>:<hesap>:job/<ad>`) ya da Glue Studio'daki iş sayfasının adresi; ARN ve adresten bölge alınır, yalnız ad verilirse **Bölge** gerekir.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: `glue:GetJobRuns` izni yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Son başarılı çalıştırma en çok (saat)**: son `SUCCEEDED` çalıştırma bundan eskiyse ya da son 50 çalıştırmada hiç yoksa düşer; zamanlanmış (tetikleyici) işin çalışmayı bıraktığını fark etmek içindir. 0 kapalı.
- **Durdurulan çalıştırma hata sayılmasın**: açıkken elle durdurulan (`STOPPED`) çalıştırma düşürmez.
- **Uç nokta**: boşsa `https://glue.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; iş betiği ve parametreleri okunmaz, anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### AWS Batch iş kuyruğu {#aws-batch}

Kuyruğun durumu (`DescribeJobQueues`) ve başarısız işleri (`ListJobs`, `jobStatus=FAILED`, en çok 500 iş) AWS Batch API'den okunur; istek AWS imza sürümü 4 ile imzalanır. Kuyruk geçersizse (`INVALID`, AWS nedeni iletide), siliniyorsa ya da kapalıysa (`DISABLED`) izleyici düşer. Penceredeki süre içinde biten başarısız iş varsa da düşer; ileti başarısız iş sayısını, en yenisinin adını, ne kadar önce bittiğini, kapsayıcı nedenini (yoksa iş nedenini) ve sıfırdan farklı çıkış kodunu verir. Pencere geçince izleyici kendiliğinden düzelir. AWS biten işleri yaklaşık 7 gün listeler.

- **İş kuyruğu**: kuyruk adı, kuyruk ARN'si (`arn:aws:batch:<bölge>:<hesap>:job-queue/<ad>`) ya da konsoldaki kuyruk sayfasının adresi; ARN ve adresten bölge alınır, yalnız ad verilirse **Bölge** gerekir.
- **Erişim anahtarı kimliği** ve **Gizli erişim anahtarı**: `batch:DescribeJobQueues` ve `batch:ListJobs` izinleri yeterli. **Oturum belirteci** yalnız geçici kimlik bilgilerinde (STS) gerekir.
- **Başarısız iş penceresi (saat)**: varsayılan 24, 1-168.
- **İş adı süzgeci**: boşsa tüm işler; tam ad ya da sonda `*` ile önek (`rapor-*`).
- **Kapalı kuyruk hata sayılmasın**: açıkken bilerek kapatılan kuyruk düşürmez; başarısız işler yine denetlenir.
- **Uç nokta**: boşsa `https://batch.<bölge>.amazonaws.com` (Çin bölgelerinde `.amazonaws.com.cn`); VPC uç noktası için doldurun.
- Yalnız okunur; iş tanımı ve parametreleri okunmaz, anahtarlar iletiye yazılmaz, yönlendirme izlenmez.

#### Google Cloud Build sonucu {#gcp-cloudbuild}

Projenin ya da tetikleyicinin son derlemeleri Google Cloud Build API'den okunur (`builds.list`; erişim belirteci hizmet hesabı anahtarıyla imzalanan JWT ile alınır ve süresi boyunca bellekte tutulur). Biten son derleme başarısızsa (`FAILURE`), zaman aşımına uğradıysa (`TIMEOUT`) ya da iç hatayla bittiyse (`INTERNAL_ERROR`) çalışmıyor sayılır; ileti tetikleyici adını (yoksa projeyi), derleme kimliğinin ilk 8 karakterini, ne kadar önce bittiğini ve hata ayrıntısının ilk satırını verir. Süren, kuyruktaki ve süresi dolan (`EXPIRED`) derlemeler beklenmez.

- **Hizmet hesabı anahtarı (JSON)**: IAM > Hizmet hesapları > Anahtarlar bölümünden indirilen JSON dosyasının içeriği. Yalnız **Cloud Build Görüntüleyici** (`roles/cloudbuild.builds.viewer`) rolü yeterli.
- **Proje kimliği**: boşsa anahtardaki `project_id`. Konsoldaki tetikleyici adresi (`.../cloud-build/triggers;region=europe-west1/edit/<kimlik>?project=<proje>`) yapıştırılırsa proje, konum ve tetikleyici ayıklanır.
- **Konum**: boşsa `global`; bölgesel tetikleyiciler için bölge (ör. `europe-west1`).
- **Tetikleyici kimliği**: boşsa projedeki tüm derlemeler. **Dal**: doluysa yalnız `BRANCH_NAME` değeri bu olan derlemeler.
- **İptal edilen derleme hata sayılsın**: kapalıyken iptal edilen (`CANCELLED`) derlemeler geçilir.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik zamanlanmış derleme için 26). 0 kapalı.
- Yalnız okunur; anahtar iletiye yazılmaz, yönlendirme izlenmez. API projede etkin değilse ileti bunu söyler.

#### Google Cloud Run hizmeti {#gcp-cloudrun}

Hizmet Cloud Run Admin API'den okunur (`GET run.googleapis.com/v2/projects/<proje>/locations/<bölge>/services/<hizmet>`; erişim belirteci Cloud Build ile aynı yolla hizmet hesabı anahtarından alınır). Hazır koşulu (`terminalCondition`, Ready) `CONDITION_SUCCEEDED` ise çalışıyor; `CONDITION_FAILED` ise çalışmıyor sayılır ve ileti Google'ın koşul iletisinin ilk satırını verir. Hizmet güncellenirken (`reconciling`) beklenmez, trafiğin hangi sürümde olduğu yazılır.

- **Hizmet hesabı anahtarı (JSON)**: yalnız **Cloud Run Görüntüleyici** (`roles/run.viewer`) rolü yeterli.
- **Hizmet adı**: konsoldaki hizmet adresi (`.../run/detail/<bölge>/<hizmet>/metrics?project=<proje>`) yapıştırılırsa bölge ve proje de ayıklanır.
- **Bölge**: ör. `europe-west1`. **Proje kimliği**: boşsa anahtardaki `project_id`.
- **Hazır olmayan yeni sürüm hata sayılsın**: son oluşturulan sürüm (`latestCreatedRevision`) hazır değilse ve trafik eski sürümde kalıyorsa kapalıyken yalnız iletide yazılır, açıkken çalışmıyor sayılır.
- Yalnız okunur; anahtar iletiye yazılmaz, yönlendirme izlenmez. API projede etkin değilse ileti bunu söyler.

#### Codemagic derleme sonucu {#codemagic-build}

Uygulamanın son derlemeleri Codemagic API'den okunur (`GET /builds?appId=<kimlik>`). Biten son derleme başarısızsa (`failed` ya da `timeout`) çalışmıyor sayılır; ileti uygulamayı, derleme numarasını, ne kadar önce bittiğini ve hata iletisinin (yoksa commit iletisinin) ilk satırını verir. Süren ve atlanan (`skipped`) derlemeler beklenmez; çekme isteği derlemeleri sayılmaz.

- **Uygulama kimliği**: `codemagic.io/app/<kimlik>` adresindeki kimlik; uygulama adresi yapıştırılırsa kimlik ayıklanır.
- **İş akışı**: boşsa tüm iş akışları; doluysa yalnız bu iş akışının derlemeleri (`codemagic.yaml` içindeki ad, ör. `ios-release`).
- **Dal**: boşsa tüm dallar; doluysa yalnız o dalın derlemeleri.
- **API belirteci**: Teams > Personal Account > Integrations > Codemagic API; `x-auth-token` başlığında gönderilir.
- **En fazla yaş (saat)**: biten son derleme bundan eskiyse çalışmıyor sayılır (gecelik zamanlanmış derleme için 26). 0 kapalı.
- **İptal edilen derleme hata sayılsın**: kapalıyken iptal edilen (`canceled`) derlemeler geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; belirteç iletiye yazılmaz, yönlendirme izlenmez.

#### GitHub Actions çalıştırıcıları {#github-runners}

GitHub API'den (`GET /orgs/<kuruluş>/actions/runners`, depo verilirse `/repos/<kuruluş>/<depo>/actions/runners`) kendi barındırılan çalıştırıcıların listesi okunur. Çevrimdışı çalıştırıcı varsa çalışmıyor sayılır; ilk beşinin adı iletide görünür. Çalışıyorken ileti çevrimiçi ve meşgul sayısını verir.

- **Kuruluş ya da kullanıcı / Depo**: depo boşsa kuruluş düzeyindeki çalıştırıcılara bakılır. Kişisel hesapta kuruluş düzeyi yoktur, depo adı da gerekir. `kuruluş/depo` ya da GitHub sayfa adresi de yapıştırılabilir.
- **Erişim belirteci**: ince ayarlı belirteç yeterli; kuruluş için **Self-hosted runners: read**, depo için **Administration: read** izni.
- **Çalıştırıcılar**: virgülle ayrılmış adlar. Verilirse her biri bulunmalı ve çevrimiçi olmalı.
- **En az çevrimiçi**: 0 ise tüm çalıştırıcılar çevrimiçi olmalı. Otomatik ölçeklenen havuzlarda (çalıştırıcılar kapanıp açılıyorsa) en az kaç çalıştırıcı gerektiğini yazın; o zaman çevrimdışı olanlar tek başına sorun sayılmaz.
- **API adresi**: boşsa `https://api.github.com`; GitHub Enterprise Server için `https://<sunucu>/api/v3`. Yönlendirme izlenmez.
- Yalnız okunur; belirteç iletiye yazılmaz. GitHub saatlik istek sınırı (belirteç başına 5000) için aralık 60 sn ve üstü yeterlidir.

#### GitHub Actions iş akışı {#github-workflow}

GitHub API'den (`GET /repos/<kuruluş>/<depo>/actions/workflows/<iş akışı>/runs?status=completed`) iş akışının tamamlanmış son çalışması okunur. Sonuç `failure`, `timed_out` ya da `startup_failure` ise çalışmıyor sayılır; ileti çalışma numarasını, dalı ve ne kadar önce bittiğini verir.

- **İş akışı**: `.github/workflows` altındaki dosya adı (`ci.yml`) ya da sayısal kimlik; iş akışının GitHub sayfa adresi de yapıştırılabilir.
- **Dal**: boşsa tüm dalların son çalışmasına bakılır, çatallardan (fork) gelen istekler de sayılır. Dal yazılırsa çatalların aynı adlı dalından gelen çalışmalar geçilir; ana dalı izlemek için dalı yazın.
- **Erişim belirteci**: açık depoda isteğe bağlı (belirteçsiz IP başına saatte 60 istek); özel depo için ince ayarlı belirteç, **Actions: read** izni.
- **En fazla yaş (saat)**: son çalışma bundan eskiyse çalışmıyor sayılır (gecelik iş için 26). 0 kapalı.
- **İptal edilen çalışma hata sayılsın**: kapalıyken iptal edilen ve atlanan (`skipped`) çalışmalar geçilir, ondan önceki sonuca bakılır. Onay bekleyen (`action_required`) çalışmalar her zaman geçilir.
- **API adresi**: boşsa `https://api.github.com`; GitHub Enterprise Server için `https://<sunucu>/api/v3`. Yönlendirme izlenmez. Yalnız okunur.

#### GitHub Actions kuyruğu {#github-queue}

GitHub API'den (`GET /repos/<kuruluş>/<depo>/actions/runs?status=queued`, iş akışı verilirse `/actions/workflows/<iş akışı>/runs?status=queued`) kuyrukta bekleyen çalışmalar ve `status=pending` ile eşzamanlılık sırasında bekleyenler okunur. En eski bekleyen çalışma **en fazla bekleme** süresini aşarsa çalışmıyor sayılır: çevrimdışı ya da meşgul çalıştırıcı, eşleşmeyen `runs-on` etiketi, dolu eşzamanlılık sınırı. İleti çalışmayı, dalı ve bekleme süresini verir.

- **İş akışı**: boşsa deponun tüm iş akışları; `ci.yml` ya da sayısal kimlik.
- **Dal**: boşsa tüm dallar.
- **Erişim belirteci**: açık depoda isteğe bağlı, ama her denetim en az 2 istek atar ve belirteçsiz IP başına saatte 60 istek sınırı vardır: 2 dakikadan sık aralıkta belirteç girin. Özel depo için ince ayarlı belirteç, **Actions: read** izni.
- **En fazla bekleme (dakika)**: varsayılan 15. Bu süreyi aşan çalışmanın işleri de okunur (en çok 10 çalışma): işlerinin hiçbiri beklemiyorsa GitHub "queued" gösterse de sayılmaz.
- **Artık kayıtlar**: GitHub bazı çalışmaları aylarca kuyrukta gösterir. 24 saatten uzun süredir `queued`, 35 günden uzun süredir `pending` görünen çalışmalar sayılmaz.
- **En fazla kuyruk**: kuyrukta bundan fazla çalışma varsa çalışmıyor sayılır. 0 kapalı.
- **API adresi**: boşsa `https://api.github.com`; GitHub Enterprise Server için `https://<sunucu>/api/v3`. Onay bekleyen (`waiting`) çalışmalar sayılmaz. Yönlendirme izlenmez. Yalnız okunur.

#### Gitea / Forgejo Actions çalışma sonucu {#gitea-actions}

Gitea ya da Forgejo API'sinden (`GET /api/v1/repos/<sahip>/<depo>/actions/runs`) deponun son 50 Actions çalışması okunur; Gitea 1.24 ve Forgejo 10 ya da üstü gerekir (eski sürümde uç yoktur, HTTP 404 iletide açıklanır). Seçilen iş akışının ve dalın son biten çalışması `failure` ise çalışmıyor sayılır; ileti iş akışını, çalışma numarasını, dalı ve ne kadar önce bittiğini verir. Süren çalışmalar beklenmez.

- **Adres**: Gitea / Forgejo kök adresi (alt yol varsa onu da yazın).
- **Sahip / depo**: kuruluş ya da kullanıcı adı ve depo adı.
- **İş akışı**: `.gitea/workflows` (ya da `.forgejo/workflows`) altındaki dosya adı (`ci.yml`); boşsa tüm iş akışları.
- **Dal**: boşsa tüm dallar.
- **Erişim belirteci**: açık depoda isteğe bağlı; özel depo için **read:repository** kapsamlı belirteç.
- **En fazla yaş (saat)**: son biten çalışma bundan eskiyse çalışmıyor sayılır (gecelik iş için 26). 0 kapalı.
- **İptal edilen çalışma hata sayılsın**: kapalıyken iptal edilen ve atlanan çalışmalar geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; belirteç iletiye yazılmaz, yönlendirme izlenmez.

#### GitLab çalıştırıcıları {#gitlab-runners}

GitLab API'den (`GET /api/v4/groups/<grup>/runners`, `/projects/<proje>/runners` ya da tüm örnek için `/runners/all`) çalıştırıcı listesi okunur. Duraklatılmış çalıştırıcılar sayılmaz; çevrimdışı, eskimiş (stale) ya da hiç bağlanmamış çalıştırıcı varsa çalışmıyor sayılır, ilk beşinin adı iletide görünür. Çalışıyorken ileti çevrimiçi ve duraklatılmış sayısını verir.

- **GitLab adresi**: boşsa `https://gitlab.com`; kendi kurulumunuzda kök adres. Yönlendirme izlenmez.
- **Kapsam / Grup ya da proje**: grup, proje (sayısal kimlik, `grup/alt-grup/proje` yolu ya da yapıştırılan sayfa adresi) ya da tüm örnek (yönetici belirteci, paylaşılan çalıştırıcılar dahil).
- **Erişim belirteci**: `read_api` kapsamı yeterli; grup ve proje çalıştırıcılarını görmek için en az Maintainer rolü.
- **Çalıştırıcılar**: virgülle ayrılmış açıklamalar (adlar) ya da `#12` biçiminde kimlikler. Verilirse her biri bulunmalı ve çevrimiçi olmalı; aynı ad birden çok çalıştırıcıdaysa birinin çevrimiçi olması yeter. Grup ve proje kapsamında üstten devralınan ve paylaşılan çalıştırıcılar da listeye girer; süzgeçsiz izleyicide onlar da çevrimiçi olmalıdır. GitLab bir çalıştırıcıyı son bağlantısından yaklaşık 2 saat sonra çevrimdışı sayar.
- **Etiketler**: virgülle ayrılmış; verilirse yalnız bu etiketlerin hepsini taşıyan çalıştırıcılara bakılır.
- **En az çevrimiçi**: 0 ise duraklatılmamış tüm çalıştırıcılar çevrimiçi olmalı. Otomatik ölçeklenen havuzlarda en az kaç çalıştırıcı gerektiğini yazın.
- Yalnız okunur; belirteç iletiye yazılmaz.

#### GitLab boru hattı {#gitlab-pipeline}

GitLab API'den (`GET /api/v4/projects/<proje>/pipelines?scope=finished`) projenin biten son boru hattı okunur. Sonuç `failed` ise çalışmıyor sayılır; ileti boru hattı numarasını, dalı ve ne kadar önce bittiğini verir.

- **GitLab adresi**: boşsa `https://gitlab.com`; kendi kurulumunuzda kök adres. Yönlendirme izlenmez.
- **Proje**: sayısal kimlik ya da `grup/alt-grup/proje` yolu; proje sayfasının adresi de yapıştırılabilir. Taşınmış projede yeni yol gerekir.
- **Dal ya da etiket**: boşsa tüm dalların son boru hattına bakılır; çekme isteği (`refs/merge-requests/...`) boru hatları sayılmaz.
- **Erişim belirteci**: açık projede isteğe bağlı; özel proje için `read_api` kapsamlı belirteç, en az Reporter rolü.
- **En fazla yaş (saat)**: son boru hattı bundan eskiyse çalışmıyor sayılır (gecelik zamanlanmış boru hattı için 26). 0 kapalı.
- **İptal edilen boru hattı hata sayılsın**: kapalıyken iptal edilen (`canceled`) ve atlanan boru hatları geçilir, ondan önceki sonuca bakılır.
- Yalnız okunur; belirteç iletiye yazılmaz.

#### FlareSolverr {#flaresolverr}

FlareSolverr kök adresinden (`GET /`) durum iletisi ve sürüm okunur; ileti `ready` içermezse çalışmıyor sayılır. Ardından `POST /v1` ile `{"cmd":"sessions.list"}` gönderilip açık tarayıcı oturumları sayılır; **En çok açık oturum** (varsayılan 0 = kapalı) verilmişse ve sayı bunu aşarsa çalışmıyor sayılır (kapatılmayan oturumlar bellek tüketir).

- **Adres**: ör. `http://10.0.0.5:8191`; sonundaki `/v1` atılır.
- **Tarayıcıyı da dene**: her denetimde `bekci-test` adlı bir oturum açılıp kapatılır (`sessions.create`, `sessions.destroy`), açılamazsa çalışmıyor sayılır. FlareSolverr, Chrome açılamasa da `ready` dediği için bu arıza yalnız böyle görülür. Açılış birkaç saniye sürer ve bellek ister; aralığı ve zaman aşımını uzun tutun.
- Çözüm isteği (`request.get`) gönderilmez; deneme kapalıyken tarayıcı da açılmaz. Yönlendirmeler izlenmez.

#### Mosquitto {#mosquitto}

Broker'a bağlanılıp `$SYS/broker/version`, `$SYS/broker/clients/connected` (eski sürümlerde `clients/active`) ve `$SYS/broker/load/messages/received/1min` konularına abone olunur; Mosquitto bunları kalıcı (retained) yayınladığı için hemen gelir. Sürüm gelmezse çalışmıyor sayılır ($SYS kapalı: `sys_interval 0`, ya da kullanıcının `$SYS/#` okuma izni yok). **En az bağlı istemci** ve **En çok bağlı istemci** (varsayılan 0 = kapalı) verilirse bağlı istemci sayısı bu aralığın dışına çıktığında çalışmıyor sayılır. Mosquitto bu sayıyı `sys_interval` aralığıyla (varsayılan 10 sn) yayınlar, yani sayı birkaç saniye geriden gelebilir.

- **Broker adresi**: `tcp://`, `ssl://`, `ws://` ya da `wss://`, ör. `tcp://10.0.0.5:1883`.
- ACL kullanıyorsanız izleme kullanıcısına yalnız `topic read $SYS/#` verin. Yayın yapılmaz.

#### Watchtower {#watchtower}

Watchtower HTTP API'sinin metrik ucundan (`GET /v1/metrics`, `Authorization: Bearer <belirteç>`) Prometheus metni okunur: `watchtower_containers_scanned`, `_updated`, `_failed` (son tarama) ve `watchtower_scans_total`. Son taramada güncellenemeyen konteyner sayısı **En çok başarısız güncelleme** (varsayılan 0) değerini aşarsa çalışmıyor sayılır. **Tarama yaşı sınırı** (saat, varsayılan 0 = kapalı) verilirse tarama sayacı bu süre boyunca artmadığında da çalışmıyor sayılır (önceki değer panelin belleğinde tutulur; panel yeniden başlayınca süre sıfırdan sayılır).

Başarısız sayısı yalnız son taramayı gösterir, sonraki taramada sıfırlanabilir: kontrol aralığını Watchtower'ın tarama aralığından kısa tutun. Watchtower 1.7.1 kayıt defterine ulaşamadığı imajı hiçbir metrikte göstermez, yalnız günlüğüne yazar; `watchtower_containers_skipped` veren sürümlerde (ör. nickfedor/watchtower) atlanan konteyner sayısı iletide görünür ama kesinti açmaz.

- **Adres**: ör. `http://10.0.0.5:8080`; yalnız sunucu adresi verilirse `/v1/metrics` eklenir.
- **API belirteci**: `WATCHTOWER_HTTP_API_TOKEN` değeri. Watchtower `--http-api-metrics` (ya da `WATCHTOWER_HTTP_API_METRICS=true`) ile çalışmalı ve 8080 portu panelden erişilebilir olmalı.
- Yalnız okunur. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### Immich {#immich}

Her denetimde Immich'in kimliksiz `GET /api/server/ping` ucu okunur; yanıt 200 ve `{"res":"pong"}` değilse çalışmıyor sayılır. Bu uç veritabanına bakmadığı için `GET /api/server/config` de okunur; PostgreSQL durduğunda Immich burada 500 verir ve çalışmıyor sayılır. Kopyalanan sayfa adresi (`/photos`, `/admin/queues`) köke indirilir. Sürüm `GET /api/server/version` ile iletiye yazılır.

- **API anahtarı**: isteğe bağlı. Immich'te yönetici hesabıyla Hesap ayarları > API anahtarları altında `job.read` izinli bir anahtar açın (yalnız `queue.read` izni varsa `GET /api/queues` okunur). Verilirse `GET /api/jobs` ile her kuyruğun (küçük resim, meta veri, akıllı arama, yüz tanıma...) başarısız iş sayısı toplanır; toplam **En çok başarısız iş** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır, en çok başarısız iş olan beş kuyruk iletiye yazılır. Çalışan ve bekleyen işler iletide sayılır, duraklatılmış kuyruklar adıyla yazılır (çalışmıyor sayılmaz).
- **Kuyruklar**: isteğe bağlı, virgülle kuyruk adları (ör. `thumbnailGeneration`); sonda `*` önek demektir. Süzgece uyan kuyruk yoksa çalışmıyor sayılır.
- Başarısız işler Immich'te Yönetim > İşler ekranından temizlenene ya da yeniden çalıştırılana kadar sayılmaya devam eder.
- Yalnız okunur. Yönlendirmeler izlenmez; anahtar iletiye yazılmaz.

#### EMQX {#emqx}

Her denetimde EMQX 5'in `GET /api/v5/nodes` ucu API anahtarıyla (Basic kimlik: anahtar ve gizli anahtar) okunur. `node_status` değeri `running` olmayan düğüm sayısı **Çalışmayan düğüm sınırını** (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 düğüm adı iletiye yazılır. Toplam canlı bağlantı (`live_connections`, yoksa `connections`) ve sürüm iletiye eklenir.

- **API anahtarı**: Pano > Sistem > API Anahtarları ekranında oluşturulur; Viewer rolü yeterli. Adres pano portudur (varsayılan 18083).
- **Bağlantı kapasitesi**: isteğe bağlı (lisans ya da planlanan en çok bağlantı). Girilirse doluluk yüzdesi iletide görünür; **Bağlantı yüzdesi sınırını** (varsayılan 90) aşarsa çalışmıyor sayılır.
- Yalnız okunur. Yönlendirmeler izlenmez; gizli anahtar iletiye yazılmaz.

#### Technitium DNS {#technitium}

Her denetimde Technitium DNS Server web konsolundan (varsayılan 5380) `GET /api/dashboard/stats/get?type=LastHour` okunur; **API belirteci** `token` sorgu parametresiyle gider. Son bir saatte sunucu hatası (`ServerFailure`) yanıtlarının oranı **Hata oranı sınırını** (varsayılan %5) aşarsa izleyici çalışmıyor sayılır; 20 sorgudan az trafik varsa oran hesaplanmaz. Sorgu ve engellenen sayısı ile sürüm (`/api/user/session/get`) iletiye eklenir.

- **API belirteci**: konsolda sağ üst kullanıcı menüsü > Create API Token. Dashboard görüntüleme izni yeterli.
- **Blok listesi yaşı sınırı**: isteğe bağlı (0 kapalı). Girilirse `/api/settings/get` okunur (Settings görüntüleme izni gerekir); blok listesi adresi tanımlıysa son güncelleme, sonraki güncelleme zamanından güncelleme aralığı çıkarılarak bulunur ve bu kadar saatten eskiyse çalışmıyor sayılır.
- Yalnız okunur. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### TP-Link Omada {#omada}

Her denetimde Omada denetleyicisinden (5.9+ ya da Omada Cloud Essentials) Open API ile siteler ve cihazlar okunur. Denetleyicide **Ayarlar > Platform Tümleştirme > Open API** altında **İstemci** kipinde bir uygulama açın (salt görüntüleme rolü yeterlidir); Client ID ve Client Secret değerlerini girin. Her denetimde `POST /openapi/authorize/token?grant_type=client_credentials` ile erişim belirteci alınır, `GET /openapi/v1/{omadacId}/sites` ve her site için `.../sites/{siteId}/devices` sayfalı okunur. Bağlı olmayan (Disconnected, Heartbeat Missed, Isolated) cihaz sayısı **En çok bağlı olmayan cihaz** sınırını aşarsa izleyici çalışmıyor sayılır; ilk 5 ad iletiye yazılır. Benimsenmeyi bekleyen (Pending) cihazlar sayılmaz, iletide ayrıca gösterilir.

- **Adres**: tarayıcıdan kopyalanan pano adresi (`https://sunucu:8043/<omadacId>/login`) köke indirilir.
- Denenen: Omada 5.15.24 denetleyicisinde giriş, site listesi ve hata yanıtları. Cihaz durumları denetleyicinin kendi API belgesine göre yorumlanır, gerçek cihazla henüz denenmedi; bu yüzden tür deneyseldir.
- **Denetleyici kimliği (omadacId)**: isteğe bağlı; boşsa kimliksiz `GET /api/info` yanıtından okunur (denetleyici sürümü de buradan iletiye eklenir).
- **Siteler** ve **Cihazlar**: isteğe bağlı, virgülle adlar; sonda `*` önek demektir. Süzgece uyan yoksa çalışmıyor sayılır.
- Yalnız okunur. Yönlendirmeler izlenmez; istemci gizlisi iletiye yazılmaz.

#### Xen Orchestra {#xenorchestra}

Her denetimde Xen Orchestra arayüzünden `GET /rest/v0/hosts?fields=name_label,power_state` okunur; belirteç `authenticationToken` çerezinde gönderilir. Belirteci kullanıcı ayarlarındaki **Kimlik doğrulama belirteçleri** bölümünden ya da `xo-cli --createToken` ile açın. `power_state` değeri `Running` olmayan makine sayısı **En çok kapalı makine** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır; ilk beş makinenin adı iletiye yazılır.

- **Ana makineler**: isteğe bağlı, virgülle ana makine adları; sonda `*` önek demektir. Boşsa havuzdaki tüm ana makineler sayılır.
- **VM'ler**: isteğe bağlı, virgülle VM adları. Verilirse `GET /rest/v0/vms` okunur ve yalnız bu adlara uyan VM'ler aynı kuralla sayılır; kasıtlı kapalı VM'ler olağan olduğundan VM'lerin tümüne bakılmaz. Süzgece uyan yoksa çalışmıyor sayılır.
- Hiç ana makine görülmezse izleyici çalışmıyor sayılır: Xen Orchestra bağlantısı kopan havuzun ana makinelerini listeden düşürür, belirtecin kullanıcısı yönetici değilse de liste boş döner. Belirteç yönetici kullanıcıdansa `GET /rest/v0/servers` da okunur; etkin olup bağlı olmayan havuz çalışmıyor sayılır ve adı iletiye yazılır (devre dışı havuzlar sayılmaz).
- **Adres**: tarayıcıdan kopyalanan arayüz adresi (`/v6/...`, `/v5/#/home`) köke indirilir.
- REST API Xen Orchestra 5.x'in yeni sürümlerinde vardır; 404 yanıtı eski sürüm demektir. Yalnız okunur, makine değiştirilmez. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### Sentry {#sentry}

Her denetimde kendi barındırılan Sentry web adresinden kimliksiz `GET /_health/?full=1` okunur. `problems` listesi boş değilse ya da `healthy` içindeki bir denetim false ise (ör. arka plan işçileri bir süredir bildirim yapmadıysa) izleyici çalışmıyor sayılır; ilk 5 sorun iletiye yazılır. Düz `ok` dönen eski sürümler çalışıyor sayılır. Sürüm, yanıtta `X-Sentry-Version` başlığı varsa iletiye eklenir.

- **Adres**: Sentry kök adresi. Tarayıcıdan kopyalanan pano adresi (`/organizations/<org>/issues/?...`, `/settings/...`, `/auth/login/...`) köke indirilir.
- Veritabanı ya da Redis kesintisi Sentry'nin kendi sağlık ucunda ayrı denetim olarak görünmez; işçiler bildirim yapamadığı için Sentry'nin 5 dakikalık eşiğinden sonra "Background workers haven't checked in" sorunu olarak görünür. Sentry 25.7 `X-Sentry-Version` başlığını göndermez, sürüm iletide yer almaz.
- **API belirteci**: isteğe bağlı. Girilirse `GET /api/0/` `Authorization: Bearer` ile okunur; Sentry belirteci tanımazsa izleyici çalışmıyor sayılır. Bu, web işçisinin veritabanına ulaştığını da sınar. Kapsamsız bir kullanıcı belirteci yeterli.
- Yalnız okunur. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### mailcow {#mailcow}

Her denetimde mailcow arayüzünden `GET /api/v1/get/status/containers` **API anahtarıyla** (`X-API-Key` başlığı) okunur. Durumu `running` olmayan kapsayıcı sayısı **Çalışmayan kapsayıcı sınırını** (varsayılan 0) aşarsa izleyici çalışmıyor sayılır; ilk 5 kapsayıcının adı iletiye yazılır. **Posta kuyruğu sınırı** (varsayılan 100, 0 kapalı) girilirse `/api/v1/get/mailq/all` okunur; kuyruktaki ileti sayısı sınırı aşarsa çalışmıyor sayılır, ertelenmiş ileti sayısı iletide görünür. Sürüm (`/api/v1/get/status/version`) iletiye eklenir.

- **API anahtarı**: Sistem > Yapılandırma > Erişim > API bölümünde salt okunur anahtar yeterli. Bekci'nin (ya da denetimi yapan kontrol noktasının) IP adresini izinli listeye ekleyin; aksi halde mailcow anahtarı reddeder ve ileti eklenecek IP adresini söyler. Yanlış anahtarla yapılan denemeler mailcow'un fail2ban sayacına yazılır; düzeltmeden bırakmayın, Bekci'nin adresi engellenebilir.
- **Adres**: `https://` ile girin; mailcow `http://` adresini yönlendirir. Tarayıcıdan kopyalanan sayfa adresi (`/admin/dashboard`) köke indirilir.
- **Yok sayılan kapsayıcılar**: virgülle ayrılmış adlar (ör. `sogo, clamd`); kasıtlı kapattığınız kapsayıcılar sayılmaz. Tam ad varsa yalnız o atlanır (`postfix`, `postfix-tlspol` kapsayıcısını atlamaz), yoksa ad parçası aranır.
- **Posta kuyruğu**: mailcow en çok 10000 ileti listeler, bu yüzden sınır en çok 9999 olabilir. `postfix-mailcow` çalışmıyorsa mailcow kuyruğu boş gösterir; Bekci bu durumda kuyruğun okunamadığını yazar.
- **Hata iletileri**: Redis, veritabanı, dockerapi ya da php-fpm kapsayıcısı durunca mailcow API'si yanıt veremez; ileti hangisinin durmuş olabileceğini söyler.
- **Sınırlar**: yalnız kapsayıcının çalışıp çalışmadığına bakılır, Docker sağlık denetimi (`unhealthy`) görünmez. Silinmiş kapsayıcı listede hiç yer almaz ve sayılmaz.
- Yalnız okunur. Yönlendirmeler izlenmez; anahtar iletiye yazılmaz.

#### Grafana Loki {#loki}

Her denetimde Loki'nin `GET /ready` ucu okunur; yanıt 200 ve `ready` değilse izleyici çalışmıyor sayılır, 503 gövdesi (ör. `Ingester not ready`) iletiye yazılır. Sürüm `/loki/api/v1/status/buildinfo` ile iletiye eklenir.

- **Halka**: isteğe bağlı. ingester, distributor, compactor, scheduler, ruler ya da index-gateway seçilirse o halkanın sayfası JSON olarak okunur. `UNHEALTHY` üye sayısı **Sağlıksız üye sınırını** (varsayılan 0) aşarsa ya da halkada hiç üye yoksa çalışmıyor sayılır, ilk 5 kimlik iletiye yazılır. `JOINING`/`LEAVING` gibi geçişteki üyeler iletide görünür. Seçilen bileşen kurulumda çalışmıyorsa (404) ileti bunu söyler.
- **Kiracı**: isteğe bağlı `X-Scope-OrgID` başlığı. **Kullanıcı adı / Parola**: Loki Basic kimlikli bir ağ geçidi ya da vekil arkasındaysa.
- Yalnız okunur. Yönlendirmeler izlenmez; parola iletiye yazılmaz.

#### Grafana {#grafana}

Her denetimde Grafana'nın kimliksiz `GET /api/health` ucu okunur; yanıt 200 değilse ya da `database` alanı `ok` değilse (Grafana veritabanına ulaşamadığında 503 döner) çalışmıyor sayılır. Sürüm iletiye yazılır.

- **Hizmet hesabı belirteci**: isteğe bağlı. Grafana'da Yönetim > Hizmet hesapları altında Viewer rolüyle bir hesap ve `glsa_` belirteci açın. Verilirse Grafana yönetimli uyarı kuralları `GET /api/prometheus/grafana/api/v1/rules` ile okunur; tetiklenen (firing) kural sayısı **En çok tetiklenen kural** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır, ilk beş kuralın adı iletiye yazılır. Bekleyen (pending) kurallar iletide sayılır.
- Sorgusu hata veren ya da veri gelmeyen (`error`/`nodata`) kurallar iletide sayılır; **Hatalı kuralları kesinti say** açıksa onlar da sayılır.
- **Kurallar**: isteğe bağlı, virgülle kural adları; sonda `*` önek demektir. Süzgece uyan kural yoksa çalışmıyor sayılır. Yalnız Grafana yönetimli kurallar okunur; veri kaynağında (Prometheus, Loki) tanımlı kurallar için Alertmanager izleyicisini kullanın.
- Yalnız okunur. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### JFrog Artifactory {#artifactory}

Her denetimde Artifactory'nin kimliksiz `GET /api/system/ping` ucu okunur; yanıt 200 ve `OK` değilse izleyici çalışmıyor sayılır. Adreste yol yoksa `/artifactory` eklenir (JFrog Platform ve kendi barındırılan kurulumların varsayılanı); tarayıcıdan kopyalanan `/ui/...` adresi köke indirilir. Depo yolu (`/artifactory/<depo>`) yazmayın: Artifactory 401 döner.

- **Erişim belirteci**: isteğe bağlı. Verilirse `GET /api/storageinfo` ile dosya deposu özeti okunur; bu uç yönetici kapsamlı belirteç ister (yetkisiz belirteçte ileti 403 der). Sürüm `/api/system/version` ile iletiye eklenir.
- **Doluluk sınırını** (varsayılan %90, 0 kapatır) aşan dosya deposu çalışmıyor sayılır. S3 gibi bulut depolamada Artifactory yüzde vermezse doluluk atlanır, yalnız depolama türü yazılır.
- Yalnız okunur. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### Synology DSM {#synology}

Her denetimde DSM 6.2/7.x Web API'sinin `/webapi/entry.cgi` ucunda `SYNO.API.Auth` ile oturum açılır, ardından `SYNO.Storage.CGI.Storage` `load_info` ve `SYNO.Core.System` `info` okunur, sonda oturum kapatılır. Depolama bilgisi yönetici ister: `administrators` grubunda izleme için ayrı bir hesap açın. İki adımlı doğrulaması açık hesap kabul edilmez (ileti bunu söyler). Hiçbir değiştirme yöntemi çağrılmaz.

- Bozuk (`degraded`, `crashed`) depolama havuzu ya da birim izleyiciyi çalışmıyor sayar; normal dışı diğer durumlar iletiye eklenir.
- **Doluluk sınırını** (varsayılan %90, 0 kapatır) aşan birim çalışmıyor sayılır; en dolu birim iletiye yazılır.
- Durumu bozuk ya da SMART sonucu `normal` olmayan disk çalışmıyor sayılır.
- Her sorunda ilk 5 ad iletiye yazılır. Sürüm ve sistem sıcaklığı iletiye eklenir. Yönlendirmeler izlenmez; hata iletilerine parola ve oturum kimliği yazılmaz.

#### OpenMediaVault {#openmediavault}

Her denetimde OpenMediaVault 6/7/8 web arayüzünün `POST /rpc.php` ucunda `Session.login` ile oturum açılır, ardından `FileSystemMgmt.getList`, `MdMgmt.getList` (OMV 6: `RaidMgmt.getList`), `Smart.getList` ve `System.getInformation` okunur, sonda oturum kapatılır. OMV salt okunur yönetici rolü sunmadığından `openmediavault-admin` grubunda izleme için ayrı bir kullanıcı açın; OMV 8'de bu kullanıcının iki adımlı doğrulaması kapalı olmalıdır. Hiçbir değiştirme yöntemi çağrılmaz.

- OMV'de tanımlı olup eksik (`status` 3) ya da bağlı olmayan dosya sistemi izleyiciyi çalışmıyor sayar; biçimlendirilmekte olan dosya sistemi yalnız iletiye eklenir.
- **Doluluk sınırı** (varsayılan %90, 0 kapatır) aşan bağlı dosya sistemi çalışmıyor sayılır; en dolu dosya sistemi iletiye yazılır.
- SMART genel durumu `GOOD` olmayan disk çalışmıyor sayılır; yalnız geçmişte kötü öznitelik görülmüşse iletiye eklenir.
- `degraded`, `inactive` ya da `failed` durumundaki RAID dizisi çalışmıyor sayılır; eşitlenen dizi iletiye eklenir. OMV 7'den beri RAID yönetimi `openmediavault-md` eklentisindedir; eklenti yoksa RAID denetimi atlanır. RAID ya da SMART listesi başka bir nedenle okunamazsa neden iletiye yazılır.
- Her sorunda ilk 5 ad iletiye yazılır. Sürüm iletiye eklenir. Yönlendirmeler izlenmez; hata iletilerine parola ve sunucu hata izi yazılmaz.

#### Unraid {#unraid}

Her denetimde Unraid 7.2 ve sonrasındaki yerleşik API'ye `POST /graphql` ile GraphQL sorgusu gönderilir; API anahtarı `x-api-key` başlığında gider. Anahtarı Unraid'de **Settings > Management Access > API Keys** bölümünden **Viewer** rolüyle (ya da yalnız ARRAY okuma izniyle) oluşturun. Hiçbir değiştirme (mutation) gönderilmez.

- Dizi durumu `STARTED` değilse (ör. `STOPPED`) izleyici çalışmıyor sayılır.
- Parite, veri ve önbellek disklerinden durumu `DISK_OK` olmayanlar (devre dışı, eksik, geçersiz, yanlış disk; boş yuvalar `DISK_NP` sayılmaz) **En çok sorunlu disk** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 disk iletiye yazılır.
- **Disk sıcaklık sınırı** 0'dan büyükse bu sıcaklığı aşan disk izleyiciyi çalışmıyor sayar; uyuyan disklerin sıcaklığı okunmaz.
- Süren ya da başarısız parite denetimi ve Unraid sürümü iletiye eklenir (bu alanlar okunamazsa yok sayılır). Yönlendirmeler izlenmez; hata iletilerine anahtar yazılmaz.

#### TrueNAS {#truenas}

Her denetimde önce kimliksiz `GET /api/versions` sorulur. TrueNAS 25.04 ve sonrası sürüm listesini döndürür; bu sürümlerde API anahtarıyla WebSocket üzerinden (JSON-RPC, `/api/current`) `pool.query` ve `alert.list` okunur. TrueNAS REST API'yi kaldırdığı için yeni sürümlerde tek yol budur; arada ters vekil varsa WebSocket geçirmelidir. Eski SCALE ve CORE sürümlerinde `GET /api/v2.0/pool` ve `GET /api/v2.0/alert/list` okunur, anahtar `Authorization: Bearer` başlığında gönderilir. Anahtarı Credentials > API Keys bölümünde **Read-Only Admin** rolündeki bir kullanıcı için açın. Adresi her zaman `https://` ile yazın: TrueNAS 25.04 ve sonrası düz HTTP üzerinden kullanılan anahtarı iptal eder. İzleyici bu sürümlerde `http://` adrese anahtarı göndermez, çalışmıyor sayar ve nedenini yazar.

- `status` değeri `ONLINE` olmayan (ör. `DEGRADED`, `FAULTED`) ya da `healthy` değeri `false` olan havuz sorunlu sayılır. Sorunlu sayısı **En çok sorunlu havuz** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 havuzun adı durumuyla iletiye yazılır.
- Kapatılmamış (dismissed olmayan) `CRITICAL`, `ERROR`, `ALERT` ya da `EMERGENCY` düzeyli uyarılar sayılır; sayı **En çok kritik uyarı** sınırını (varsayılan 0) aşarsa çalışmıyor sayılır, ilk 5 uyarı sınıfı iletiye yazılır. `WARNING` uyarılar yalnız iletide sayılır.
- Sağlıklıyken sürüm (`system.version`) iletiye eklenir. Yönlendirmeler izlenmez.

#### oVirt / OLVM {#ovirt}

Her denetimde oVirt Engine ya da Oracle Linux Virtualization Manager'da `GET /ovirt-engine/api/hosts` Basic kimlik ve `Accept: application/json` ile okunur. Kullanıcı adı `kullanici@alan` biçimindedir (ör. `admin@internal`); `ReadOnlyAdmin` rolü yeterlidir. Tarayıcıdan kopyalanan yönetim sayfası adresi (`/ovirt-engine/webadmin/...`) köke indirilir.

- Durumu `up` olmayan ana makineler (ör. `non_responsive`, `non_operational`, `down`, `error`) çalışmıyor sayılır; bakımdakiler (`maintenance`, `preparing_for_maintenance`) yalnız iletide sayılır. Çalışmayan sayısı **En çok çalışmayan ana makine** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 ana makinenin adı durumuyla iletiye yazılır.
- **İzlenecek ana makineler** süzgeci (virgülle, sonda `*` önek) yalnız uyan ana makineleri sayar; hiçbiri uymazsa çalışmıyor sayılır.
- Sağlıklıyken `GET /ovirt-engine/api` ile sürüm iletiye eklenir. Yönlendirmeler izlenmez.
- Kurulmakta olan ana makine (`installing`) de çalışmıyor sayılır. oVirt yanlış parolaya yaklaşık 5 saniyede yanıt verir; zaman aşımını 10 saniyenin altına indirmeyin.

#### Octopus Deploy {#octopus}

Her denetimde Octopus Server'da dağıtım hedefleri `GET /api/{alan}/machines` ile sayfa sayfa okunur (alan boşsa varsayılan alan `GET /api/machines`); istek API anahtarıyla `X-Octopus-ApiKey` başlığında gönderilir. Anahtarı Profil > My API Keys bölümünde açın; `MachineView` izni olan salt okunur bir hizmet hesabı yeterlidir. Octopus Cloud adresleri (`https://ornek.octopus.app`) de çalışır; panelden kopyalanan sayfa adresi (`/app#/...`) köke indirilir.

- `HealthStatus` değeri `Unhealthy` ya da `Unavailable` olan hedefler sorunlu sayılır; devre dışı (`IsDisabled`) hedefler sayılmaz. Sorunlu hedef sayısı **En çok sorunlu hedef** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 hedefin adı durumuyla iletiye yazılır.
- Durum, Octopus'un kendi yaptığı son sağlık denetiminden gelir; bir hedefin düşmesi izleyicide ancak o denetimden sonra görünür. Sıklığı Octopus'ta makine politikasından (Machine Policy) ayarlayın. Hiç denetlenmemiş (`Unknown`) hedef arıza sayılmaz, sayısı iletiye yazılır.
- Alanda hedef yoksa ya da anahtar hiçbir hedefi görmüyorsa izleyici çalışıyor kalır, ileti bunu söyler. Belirli hedeflerin görünmesini şart koşmak için aşağıdaki süzgeci doldurun.
- `HasWarnings` yalnız iletiye yazılır; **Uyarılı hedefi sorunlu say** açıksa sorunlu sayılır.
- **Dağıtım hedefleri** süzgeci (virgülle, sonda `*` önek) yalnız uyan hedefleri sayar; hiçbiri uymazsa çalışmıyor sayılır.
- Sağlıklıyken `GET /api` ile sürüm iletiye eklenir. Yönlendirmeler izlenmez.

#### LibreNMS {#librenms}

Her denetimde LibreNMS'te `GET /api/v0/devices?type=down` okunur; istek API belirteciyle `X-Auth-Token` başlığında gönderilir. Belirteci Ayarlar > API > API Settings bölümünde açın; salt okunur (global read) bir kullanıcının belirteci yeter. Yoksayılan (ignore) ve devre dışı cihazlar sayılmaz. Kapalı cihaz sayısı **En çok kapalı cihaz** sınırını (varsayılan 0) aşarsa izleyici çalışmıyor sayılır, ilk 5 cihazın adı iletiye yazılır.

- **Cihazlar**: isteğe bağlı, virgülle cihaz adları; hostname, sysName ya da görünen adla eşleşir, sonda `*` önek demektir.
- **Açık uyarıda çalışmıyor say**: `GET /api/v0/alerts?state=1` ile açık uyarı varken de çalışmıyor sayılır; kapalıyken yalnız sayısı iletiye eklenir.
- Sağlıklıyken `GET /api/v0/system` ile sürüm iletiye eklenir. Yönlendirmeler izlenmez.

#### VMware vCenter {#vcenter}

Her denetimde vCenter Server'a Basic kimlikle `POST /api/session` gönderilip oturum açılır (7.0 U2 öncesi sürümlerde `/rest/com/vmware/cis/session` kendiliğinden denenir), dönen belirteçle `GET /api/vcenter/host` okunur ve denetim sonunda oturum `DELETE` ile kapatılır; böylece vCenter oturum sınırı dolmaz. **Salt okunur** (Read-only) rolde bir kullanıcı yeterlidir, ör. `izle@vsphere.local`. Bağlı (`CONNECTED`) olmayan ana makine sayısı **En çok bağlı olmayan ana makine** değerini (varsayılan 0) aşarsa izleyici çalışmıyor sayılır; iletide ilk 5 ana makine durumuyla (`disconnected`, `not_responding`) görünür. **İzlenecek ana makineler** doluysa (virgülle, sonda `*` önek) yalnız uyan adlar sayılır, hiçbiri uymazsa çalışmıyor sayılır. `GET /api/appliance/health/system` `orange` ya da `red` ise çalışmıyor sayılır; `yellow` iletide uyarı olarak görünür, **Sarı uygulama sağlığında çalışmıyor say** açıksa çalışmıyor sayılır; yetki yoksa yalnız not düşülür. Sürüm `GET /api/appliance/system/version` ile iletiye eklenir. Kendi imzalı sertifikada "TLS hatalarını yok say" açılabilir. ESXi ana makinesi doğrudan desteklenmez.

#### MikroTik RouterOS {#routeros}

Her denetimde RouterOS v7 yönlendiricide REST API ile `GET /rest/system/resource` okunur; istek Basic kimlikle gönderilir (REST, `www-ssl` ya da `www` hizmeti üzerinden çalışır; `www-ssl` önerilir, kendi imzalı sertifikada "TLS hatalarını yok say" açılabilir). İzleme için `read` ve `rest-api` izinli bir grupta salt okunur kullanıcı yeterlidir. `cpu-load` "En çok işlemci yükü" değerini (varsayılan %90) aşarsa ya da boş bellek (`free-memory` / `total-memory`) "En az boş bellek" yüzdesinin (varsayılan %10) altına inerse çalışmıyor sayılır; 0 ilgili denetimi kapatır. "İzlenecek arayüzler" doluysa (virgülle, sonda `*` önek) `GET /rest/interface` okunur: listedeki etkin bir arayüz `running` değilse ya da ad hiç bulunamazsa çalışmıyor sayılır, devre dışı arayüz sayılmaz; ilk beş ad iletiye yazılır. Sürüm, kart adı ve açık kalma süresi iletiye eklenir. Arayüz adı boşluk içerebilir (ör. `LAN bridge`); yapıştırılan `/webfig/` adresi köke indirilir. 401 yanlış kimlik ya da eksik `rest-api` izni, 500 (not allowed) eksik `read` izni, 404 RouterOS v7/REST eksikliği olarak açıklanır.

#### OpenWrt {#openwrt}

Her denetimde yönlendiricinin `/ubus` ucuna JSON-RPC ile `session login` gönderilip **Kullanıcı adı** (varsayılan `root`) ve **Parola** ile 60 saniyelik oturum açılır; aynı oturumla `system board` (model, sürüm), `system info` (açık kalma süresi, yük, bellek) ve `network.interface dump` okunur. Uç `uhttpd-mod-ubus` ve `rpcd` ile gelir (LuCI kuruluysa hazırdır). İzleme için `/etc/config/rpcd` içinde ayrı bir kullanıcı ve `/usr/share/rpcd/acl.d` altında `system` (board, info) ile `network.interface` (dump) okuma izni veren bir ACL önerilir.

- 1 dakikalık yük ortalaması **En çok yük** değerini aşarsa (varsayılan 0, kapalı) ya da kullanılabilir bellek **En az boş bellek** yüzdesinin altına inerse (varsayılan %10) çalışmıyor sayılır.
- **İzlenecek arayüzler** (varsayılan `wan`; virgülle mantıksal arayüz adları, sonda `*` önek) içinde `up` olmayan ya da hiç bulunamayan ad çalışmıyor sayılır, ilk beş ad iletiye yazılır. Alanı boşaltırsanız arayüz denetlenmez (ör. WAN'ı olmayan erişim noktası).
- Model, OpenWrt sürümü, açık kalma süresi, yük ve boş bellek iletiye eklenir; açık kalma 15 dakikadan kısaysa ileti "yeni başladı" der, böylece beklenmeyen yeniden başlama olay geçmişinde görünür.
- Yanlış kullanıcı ya da parola, ACL'de eksik izin (JSON-RPC `-32002`) ve eksik `/ubus` ucu (HTTP 404) iletide ayrı ayrı açıklanır; `rpcd` ya da `netifd` çalışmıyor veya takılmışsa ileti hizmetin adını verir. Kopyalanan LuCI sayfa adresi (`/cgi-bin/luci/...`) köke indirilir. Yönlendirmeler izlenmez; kendi imzalı sertifikada "TLS hatalarını yok say" açılabilir.

#### FortiGate {#fortigate}

Her denetimde FortiOS REST API'sinden `GET /api/v2/monitor/system/status` (model, sürüm) ve `GET /api/v2/monitor/system/resource/usage` (son 1 dakikalık CPU ve bellek kullanımı) okunur. Belirteci System > Administrators > **REST API Admin** ile, salt okunur bir yönetici profiliyle oluşturun; Bekci'nin (ya da denetimi yapan kontrol noktasının) adresi **Trusted Hosts** listesinde olmalıdır, yoksa FortiGate 401 döner.

- **CPU sınırı** ve **bellek sınırı** (varsayılan %90, 0 kapatır) aşılırsa izleyici çalışmıyor sayılır.
- **En az HA üyesi** 0'dan büyükse `GET /api/v2/monitor/system/ha-peer` okunur; kümedeki üye sayısı (bu cihaz dahil) bundan azsa izleyici çalışmıyor sayılır. Aktif-pasif çift için 2 yazın.
- Yönetim arayüzü çoğunlukla kendi imzalı sertifika kullanır; bu durumda **TLS doğrulamasını atla** seçeneğini açın. Adrese yönetim portunu yazın (ör. `https://fw.example.com:4443`).
- Yalnız okunur. Yönlendirmeler izlenmez; belirteç iletiye yazılmaz.

#### Beszel {#beszel}

Her denetimde Beszel merkezine `POST /api/collections/users/auth-with-password` ile **Kullanıcı adı** (e-posta) ve **Parola** gönderilip giriş yapılır, dönen belirteçle `GET /api/collections/systems/records` okunur. Yalnız bu kullanıcının görebildiği sistemler sayılır; hiç sistem göremiyorsa monitör çalışmıyor sayılır; ayrı bir salt okunur kullanıcı açmanız önerilir. Durumu `down` olan sistemlerin sayısı **En çok çalışmayan sistem** (varsayılan 0) sınırını aşarsa çalışmıyor sayılır; ilk beş sistemin adı iletiye yazılır.

- **Sistemler**: isteğe bağlı, virgülle sistem adları (büyük/küçük harf duyarsız); sonda `*` önek demektir, ör. `web-*`. Süzgece hiç sistem uymazsa çalışmıyor sayılır.
- Duraklatılmış (`paused`) sistemler sayılmaz; ilk bağlantısını bekleyen (`pending`) sistemler iletiye yazılır.
- Kullanıcı adı ya da parola yanlışsa (HTTP 400) ileti bunu söyler; yönlendirmeler izlenmez. OAuth ya da OTP zorunlu kullanıcılar desteklenmez.

#### Proxmox Backup Server {#pbs}

Her denetimde Proxmox Backup Server'da (varsayılan 8007) `Authorization: PBSAPIToken=<kimlik>:<sır>` başlığıyla `GET /api2/json/status/datastore-usage` okunur. Belirteci Configuration > Access Control > API Token bölümünde açın ve datastore'lar ile `/system/tasks` üzerinde Audit rolü verin (yetki kullanıcıya verilmişse belirtece ayrıca verilmelidir; Sys.Audit olmadan belirteç yalnız kendi görevlerini gördüğünden, görev penceresi açıkken izleyici çalışmıyor sayılır ve nedenini yazar). Kendi imzalı sertifikada "TLS hatalarını yok say" seçeneğini açın.

- Doluluk: bir datastore'un kullanımı "En çok doluluk" değerini (varsayılan %90, 0 kapalı) aşınca ya da datastore hata bildirince çalışmıyor sayılır; en dolu datastore iletiye yazılır.
- Görevler: "Başarısız görev penceresi" (varsayılan 24 saat, 0 kapalı) içinde `GET /api2/json/nodes/localhost/tasks?errors=1` ile bu sürede biten hatalı görevler okunur. Durumu `WARNINGS` ile başlayan görev iletiye yazılır; diğer hatalı yedek, doğrulama, budama, eşitleme ya da çöp toplama görevi çalışmıyor sayılır ve ilk 5'i iletiye eklenir.
- Datastore süzgeci: virgülle datastore adları; görevler de datastore'larına göre süzülür (eşitleme işinde yerel datastore). Listede olup bulunmayan datastore çalışmıyor sayılır.

#### SABnzbd {#sabnzbd}

Her denetimde SABnzbd sunucusunda `GET /api?mode=queue&output=json&apikey=` okunur (anahtar Config > General > Security bölümündeki API Key; NZB anahtarı yetmez). Alt yolda çalışan kurulumda adres alt yolla yazılır (ör. `https://ev.example/sabnzbd`). Sürüm, kuyruktaki iş sayısı, indirme hızı ve geçici/tamamlanan klasörlerdeki en küçük boş alan iletiye yazılır; `mode=warnings` uyarı sayısı da eklenir. "En az boş alan (GB)" 0'dan büyükse boş alan bunun altına inince çalışmıyor sayılır. Duraklatılmış kuyruk yalnız iletiye yazılır; "Duraklatılmış kuyruk çalışmıyor sayılsın" açıksa çalışmıyor sayılır. Yanlış anahtar HTTP 200 ile hata döndürür ve çalışmıyor sayılır; 403 genelde SABnzbd'nin yerel ağ dışı erişim kısıtıdır.

#### changedetection.io {#changedetection}

Her denetimde changedetection.io sunucusunda `x-api-key` başlığıyla `GET /api/v1/watch` okunur (anahtar Ayarlar > API bölümünde). `last_error` dolu izleme hatalı sayılır; hatalı izleme sayısı "İzin verilen hatalı izleme" değerini (varsayılan 0) aşınca çalışmıyor sayılır ve izlemeler başlık (yoksa adres) ve hata metniyle iletiye yazılır (ilk 5). Sınırın altındaki hatalar yalnız iletiye yazılır. Duraklatılmış izlemeler sayılmaz. "Etiket süzgeci" verilirse yalnız o etiketteki izlemeler sorulur (`?tag=`); uyan etkin izleme yoksa çalışmıyor sayılır. 401/403 anahtar hatası, 404 adres ya da eski sürüm (API 0.40 ile geldi) demektir; yönlendirme izlenmez.

#### Glances {#glances}

Her denetimde `glances -w` ile çalışan sunucuda `GET /api/4/alert` okunur; uç yoksa (404) eski sürümler için `/api/3/alert` denenir. Yalnız bitmemiş uyarılar (`end` -1) sayılır: `CRITICAL` uyarı varsa çalışmıyor sayılır ve uyarılar tür ve en yüksek değerle iletiye yazılır (ilk 5). `WARNING` iletiye yazılır, "Uyarıyı (WARNING) çalışmıyor say" açıksa çalışmıyor sayılır. Tür süzgecine virgülle uyarı türü (`MEM`, `CPU`, `LOAD`, `FS`, `SENSORS`...) yazılır, sonda `*` önek eşler. Glances `--password` ile korunuyorsa parola (kullanıcı adı boşsa `glances`) Basic kimlikle gönderilir. Sağlıklıyken `/api/4/system` ana makine adı iletiye eklenir. 401/403, 404 ve yönlendirme ayrı iletiyle çalışmıyor sayılır; yönlendirme izlenmez.

#### Cloudflare Tunnel {#cloudflared}

Her denetimde cloudflared bağlayıcısının metrik adresinde kimliksiz `GET /ready` okunur; yanıt hazır tünel bağlantısı sayısını (`readyConnections`) verir, bağlantı yoksa cloudflared 503 döner. Hazır bağlantı "En az bağlantı" değerinin (varsayılan 1) altındaysa çalışmıyor sayılır. "Beklenen bağlantı" (`--ha-connections`, varsayılan 4) değerinden az bağlantı iletiye yazılır, "Eksik bağlantıyı çalışmıyor say" açıksa çalışmıyor sayılır. Sağlıklıyken `GET /metrics` içindeki `build_info` satırından sürüm eklenir. Metrik adresi yeni sürümlerde rastgele port alır; cloudflared'i `--metrics 127.0.0.1:2000` (ya da Docker'da `0.0.0.0:2000`) ile başlatın ve adresi `/ready` olmadan yazın. Yönlendirmeler izlenmez.

#### Gotenberg {#gotenberg}

Her denetimde Gotenberg sunucusunda kimliksiz `GET /health` okunur; yanıt genel `status` alanını ve `details` altında `chromium`, `libreoffice` gibi bileşenleri `up` ya da `down` olarak verir (bir bileşen düşükse Gotenberg 503 döner, bileşende `error` alanı olabilir). `status` ya da bir bileşen `up` değilse, yanıt 200 değilse ya da gövde Gotenberg sağlık JSON'u değilse çalışmıyor sayılır; düşen bileşenler hatalarıyla iletiye yazılır. Sağlıklıyken `GET /version` ile sürüm iletiye eklenir. `API_ENABLE_BASIC_AUTH` açıksa kullanıcı adı ve parolayı girin; Basic kimlik iki isteğe de gönderilir. `/health` o zaman da kimliksiz olduğu için yanlış parola `/version` yanıtından (401) anlaşılır ve çalışmıyor sayılır. `API_ROOT_PATH` ayarlıysa adrese o yolu da yazın. Yönlendirmeler izlenmez.

#### Gotify {#gotify}

Her denetimde Gotify sunucusunda kimliksiz `GET /health` okunur; yanıt `health` ve `database` alanlarını `green` ya da başka bir değerle verir (veritabanına ulaşılamazsa Gotify 500 ve `database: red` döner). İki alandan biri `green` değilse, yanıt 200 değilse ya da gövde Gotify sağlık JSON'u değilse çalışmıyor sayılır; düşen alanlar değerleriyle iletiye yazılır. Sağlıklıyken kimliksiz `GET /version` ile sürüm iletiye eklenir. Gotify bir alt yolda yayınlanıyorsa adrese o yolu da yazın. Yönlendirmeler izlenmez.

#### BookStack {#bookstack}

Her denetimde BookStack sunucusunda kimliksiz `GET /status` okunur; yanıt `database`, `cache` ve `session` bileşenlerini `true`/`false` olarak verir (biri başarısızsa BookStack 500 döner; veritabanı tümüyle kapalıysa bileşen listesi gelmez, ileti bunu söyler). Bileşenlerden biri false ise, yanıt 200 değilse ya da gövde BookStack durum JSON'u değilse çalışmıyor sayılır; düşen bileşenler iletiye yazılır. BookStack bir alt yolda yayınlanıyorsa adrese o yolu da yazın (ör. `https://ornek.com/wiki`). Yönlendirmeler izlenmez.

#### Chatwoot {#chatwoot}

Her denetimde Chatwoot sunucusunda kimliksiz `GET /api` okunur; yanıt `version`, `queue_services` (Redis) ve `data_services` (PostgreSQL) alanlarını verir. İki servisten biri `ok` değilse, yanıt 200 değilse ya da gövde Chatwoot durum JSON'u değilse çalışmıyor sayılır; düşen servisler iletiye, sağlıklıyken sürüm iletiye yazılır. Chatwoot bu uçta PostgreSQL bağlantısını yenilemediği için veritabanı geri geldikten sonra da `failing` diyebilir; bu durumda olmayan bir gelen kutusu sorulur (`GET /public/api/v1/inboxes/bekci-denetim`, hiçbir şey yazmaz) ve JSON 404 dönerse veritabanı çalışıyor sayılır. `queue_services` yalnız Redis'e bakar: Sidekiq işçisi durmuşsa bu tür görmez. Kopyalanan pano adresi (`/app/accounts/1/dashboard`) köke iner. Chatwoot bir alt yolda yayınlanıyorsa adrese o yolu da yazın (ör. `https://ornek.com/destek`). Yönlendirme izlenmez: adres giriş sayfasına yönlendiriyorsa düzeltin.

#### Sonarr / Radarr (*arr) {#arr}

Her denetimde seçilen uygulamada API anahtarıyla (`X-Api-Key`) `GET /api/v3/health` (Sonarr, Radarr) ya da `GET /api/v1/health` (Lidarr, Readarr, Prowlarr) okunur. Hata türündeki bir sorun (ör. indirme istemcisine ulaşılamıyor) çalışmıyor sayılır; uyarılar (ör. dizinleyici erişilemiyor) iletiye yazılır, **Uyarıda çalışmıyor say** açıksa onlar da çalışmıyor sayılır. **Yok sayılan kaynaklar** (virgülle, ör. `UpdateCheck`) sayılmaz. Sürüm `/system/status` ucundan iletiye eklenir. Anahtar uygulamada Ayarlar > Genel altındadır; URL Base kullanılıyorsa adrese ekleyin. Reddedilen anahtar (401) çalışmıyor sayılır.

#### Gatus {#gatus}

Her denetimde Gatus sunucusunda `GET /api/v1/endpoints/statuses?page=1&pageSize=1` okunur ve her ucun (dış uçlar dahil) en yeni sonucuna bakılır. Son sonucu başarısız uç sayısı **En çok başarısız uç** değerini (varsayılan 0) aşarsa çalışmıyor sayılır; ilk beş başarısız uç `grup/ad: hata ya da başarısız koşul` biçiminde iletiye yazılır. Henüz sonucu olmayan uç sayılmaz. **Gruplar** (virgülle, büyük/küçük harf duyarsız) girilirse yalnız o gruplara bakılır, hiç uç bulunamayan grup çalışmıyor sayılır. Gatus `security.basic` ile korunuyorsa kullanıcı adı ve parola girin; OIDC desteklenmez. Yönlendirmeler izlenmez.

#### Frigate NVR {#frigate}

Her denetimde Frigate sunucusunda `GET /api/stats` okunur. Kimliksiz iç portu kullanın (`5000`, ör. `http://10.0.0.5:5000`); kimlikli 8971 portu 401 döner. `camera_fps` değeri 0 olan kamera görüntü vermiyor demektir ve çalışmıyor sayılır; düşen kameralar iletiye yazılır. Frigate'te kapatılan kamera (`GET /api/config` içinde `enabled: false`) sayılmaz, iletide "kapalı" olarak görünür. **Kameralar** (virgülle) girilirse yalnız o kameralar denetlenir, yanıtta olmayan ya da Frigate'te kapatılmış kamera çalışmıyor sayılır. **En çok çıkarım süresi (ms)** 0'dan büyükse `inference_speed` değeri sınırı aşan dedektör çalışmıyor sayılır. Sağlıklıyken sürüm iletiye eklenir. Frigate açılırken kameralar ilk 20-30 saniye 0 kare bildirir; yeniden başlatmada uyarı gelmesin diye tekrar sayısını buna göre seçin. Tarayıcıdan kopyalanan sayfa adresi (`/review`, `/#kamera`) kendiliğinden köke iner. Yönlendirmeler izlenmez.

#### Ory Kratos {#kratos}

Her denetimde Ory Kratos sunucusunda (yönetim 4434 ya da genel 4433) kimliksiz `GET /health/ready` okunur; bu uç veritabanı bağlantısını da denetler. 200 değilse ya da `status` alanı `ok` değilse çalışmıyor sayılır; yanıttaki hata (ör. veritabanına bağlanamama) iletiye yazılır (genel portta Kratos nedeni gizler, ayrıntı için yönetim portunu kullanın) ve `GET /health/alive` ile sürecin ayakta olup olmadığı belirtilir ("ayakta ama hazır değil"). Sağlıklıyken `GET /version` okunur, sürüm iletiye eklenir (yeni sürümlerde yalnız yönetim portunda var). Yönlendirmeler izlenmez.

#### PocketBase {#pocketbase}

Her denetimde PocketBase sunucusunda (varsayılan 8090) kimliksiz `GET /api/health` okunur; 200 değilse, gövde JSON değilse ya da `code` alanı 200 değilse çalışmıyor sayılır. PocketBase ters vekil arkasında bir alt yolda yayınlanıyorsa adrese o yolu da yazın (ör. `https://ornek.com/pb`). Yönlendirmeler izlenmez.

#### MLflow {#mlflow}

Her denetimde MLflow izleme sunucusunda (varsayılan 5000) kimliksiz `GET /health` okunur; 200 değilse ya da gövde `OK` değilse çalışmıyor sayılır. Ardından `GET /version` okunur ve sürüm iletiye yazılır. Yönlendirmeler izlenmez.

- **Kullanıcı adı ve parola**: isteğe bağlı. MLflow `--app-name basic-auth` ile çalışıyorsa verin; istekler Basic kimlikle gönderilir ve kimlik reddedilirse çalışmıyor sayılır. Kimlik verilmezse sürüm okunamadığında denetim yine çalışıyor sayılır.

#### Unleash {#unleash}

Her denetimde Unleash sunucusunda (varsayılan 4242) kimliksiz `GET /health` okunur; 200 değilse ya da health `GOOD` değilse çalışmıyor sayılır. Unleash veritabanı durunca da `GOOD` demeyi sürdürür; bu yüzden ardından veritabanına dokunan kimliksiz `GET /auth/reset/validate` ucu geçersiz bir belirteçle okunur: 5 saniyede yanıt gelmezse ya da 5xx dönerse çalışmıyor sayılır, 401 ve 404 sağlıklıdır. Yönlendirmeler izlenmez. Unleash alt yolda çalışıyorsa yolu adrese ekleyin.

- **Unleash Edge**: açıksa Unleash Edge'de (varsayılan 3063) `GET /internal-backstage/ready` okunur ve durum `READY` olmalıdır; Edge bayrakları üst Unleash'ten çekemediyse 503 `NOT_READY` verir.

#### Langfuse {#langfuse}

Her denetimde Langfuse web kapsayıcısında (varsayılan 3000) kimliksiz `GET /api/public/health` okunur; 200 değilse ya da durum `OK` değilse çalışmıyor sayılır. Yönlendirmeler izlenmez. Çalışırken ileti Langfuse sürümünü verir. Kopyalanan sayfa adresi (`/project/...`) köke indirilir.

- **Veritabanını da denetle**: açıksa isteğe `failIfDatabaseUnavailable=true` eklenir; Langfuse Postgres'e ulaşamıyorsa 503 verir ve çalışmıyor sayılır. Kapalıyken Postgres dursa da izleyici çalışıyor görünür.
- Bu uç ClickHouse ve Redis'e bakmaz; onlar için ayrı izleyici ekleyin.

#### Hugging Face TGI {#tgi}

Her denetimde Text Generation Inference sunucusunda `GET /health` okunur; 200 değilse (model yüklenirken ya da sağlıksızken TGI 503 verir) çalışmıyor sayılır. Yönlendirmeler izlenmez. Çalışırken ileti `GET /info` ile okunan model kimliğini ve TGI sürümünü verir.

- **Beklenen model**: girilirse `/info` içindeki `model_id` ile karşılaştırılır (büyük/küçük harf ayrımı yok); farklı model yüklüyse çalışmıyor sayılır.
- **Erişim belirteci**: TGI `--api-key` ile ya da kimlik doğrulayan bir vekilin arkasında çalışıyorsa Bearer belirteci olarak gönderilir. TGI `--api-key` ile yalnız üretim uçlarını korur, `/health` ve `/info` belirteçsiz açıktır; bu yüzden girilen belirteç her denetimde boş gövdeli `POST /tokenize` ile sınanır (yanıt üretilmez). Reddedilirse (401/403) çalışmıyor sayılır.
- `/v1`, `/docs`, `/health` gibi bir uçtan kopyalanan adres kendiliğinden köke iner.

#### vLLM {#vllm}

Her denetimde vLLM sunucusunda (varsayılan 8000) `GET /health` okunur; 200 değilse (motor hazır değilse vLLM 503 verir) çalışmıyor sayılır. Yönlendirmeler izlenmez.

- **Model**: girilirse `GET /v1/models` listesinde aranır (sunulan ad ya da Hugging Face adı); yoksa çalışmıyor sayılır ve sunulan modeller iletide görünür.
- **En çok bekleyen istek**: 0'dan büyükse `GET /metrics` içindeki `vllm:num_requests_waiting` (birden çok motor toplanır) bu sınırı aşınca çalışmıyor sayılır; ileti çalışan ve bekleyen istek sayısını verir.
- **Erişim belirteci**: vLLM `--api-key` ile başlatıldıysa `/v1` uçları Bearer belirteci ister; model denetimi için girin. Girilen belirteç model boşken de her denetimde sınanır, reddedilirse çalışmıyor sayılır.
- `/v1` ile biten ya da `/docs`, `/v1/models` gibi bir uçtan kopyalanan adres kendiliğinden köke iner.
- vLLM, motor takılıp isteklere yanıt vermediğinde de `/health` için 200 verebilir ve kuyruğu 0 gösterebilir (ör. açılıştan sonraki ilk istekte uzun derleme). Gerçek yanıt üretildiğini görmek için `POST /v1/completions` çağıran bir HTTP izleyicisi ekleyin.

#### Mattermost {#mattermost}

Her denetimde `GET /api/v4/system/ping?get_server_status=true` okunur (varsayılan 8065). Kimlik isteğe bağlıdır: kişisel erişim belirteci (Bearer); sunucu veritabanı ve dosya deposu durumunu kimliksiz istekte vermiyorsa gerekir. Şunlardan biri olursa çalışmıyor sayılır:

- `status` değeri `OK` değilse.
- `database_status` değeri `OK` değilse: Mattermost veritabanına ulaşamıyor.
- `filestore_status` değeri `OK` değilse: yerel disk ya da S3 dosya deposuna yazılamıyor (**Dosya deposunu yok say** ile kapatılır).

Sunucu ayrıntı vermezse yalnız genel durum değerlendirilir ve ileti bunu söyler.

#### Zammad {#zammad}

Her denetimde `GET /api/v1/monitoring/health_check?token=<belirteç>` okunur. **İzleme belirteci** zorunludur: Zammad'da Yönetim > Sistem > İzleme sayfasında görünür, gizli saklanır ve hata iletilerinde adres gösterilmez. Yanıtta `healthy` değeri `false` ise çalışmıyor sayılır; ileti sorun sayısını ve ilk sorunları (ör. e-posta kanalı hatası, çalışmayan zamanlanmış iş, birikmiş arka plan işleri) içerir. Belirteç reddedilirse (HTTP 401/403) ya da Zammad veritabanına ulaşamazsa (HTTP 500) çalışmıyor sayılır.

Adres alanına Zammad'ın kök adresi yazılır; İzleme sayfasındaki sağlık adresi olduğu gibi yapıştırılırsa kök adrese indirilir. Sorun metinleri Zammad'dan geldiği için İngilizcedir. Duran zamanlayıcı hemen değil, Zammad'ın kendi payı (işin aralığına ek yaklaşık 8 dakika) dolunca bildirilir. Zammad bu uçta Elasticsearch'ü ve websocket hizmetini denetlemez; onlar için ayrı izleyici ekleyin.

- **Yok sayılan sorunlar** (gelişmiş): virgülle ayrılmış metin parçaları (büyük/küçük harf duyarsız). Bunlardan birini içeren sorunlar çalışmıyor saymaz; tüm sorunlar yok sayılırsa ileti yok sayılan sorun sayısını söyler.

#### Camunda 8 / Zeebe {#zeebe}

Her denetimde Zeebe ağ geçidinin REST API'sinden (varsayılan 8080; gRPC 26500 değil) `GET /v2/topology` okunur, 8.5 ve öncesinde `/v1/topology` denenir. Ağ geçidi hiçbir broker görmüyorsa, lideri olmayan bölüm varsa çalışmıyor sayılır; ileti broker ve bölüm sayısını, sorunlu ilk bölümleri içerir.

- **Beklenen broker sayısı**: ağ geçidinin gördüğü broker bundan azsa çalışmıyor sayılır; 0 ise kümenin bildirdiği boyut (`clusterSize`).
- **En çok sağlıksız bölüm kopyası**: `unhealthy` ya da `dead` bölüm kopyası sayısı bunu aşarsa çalışmıyor sayılır (varsayılan 0).
- **Erişim belirteci** ya da **kullanıcı adı / parola** (gelişmiş): OIDC ile korunan ağ geçidinde Bearer belirteci, Basic kimlik doğrulaması açık kurulumda (8.8+) kullanıcı; ikisi birlikte verilmez, gizli saklanır. Kimlik doğrulama kapalıysa boş bırakılır.

#### VictoriaMetrics vmalert {#vmalert}

Her denetimde vmalert HTTP adresinde (varsayılan 8880) `GET /api/v1/rules` okunur. Değerlendirmesi hata veren (`health: err`) kural sayısı **En çok hatalı kural** değerini (varsayılan 0) aşarsa çalışmıyor sayılır; ilk hatalar `grup/kural: hata` biçiminde iletide görünür. **Gruplar** virgülle girilirse yalnız o kural gruplarına bakılır, bulunamayan grup çalışmıyor sayılır.

**En çok tetiklenen uyarı** 0'dan büyükse `GET /api/v1/alerts` okunur ve (grup süzgeci varsa yalnız o gruplardaki) `firing` uyarı sayısı bu değeri aşarsa çalışmıyor sayılır; `pending` sayılmaz. vmalert `-httpAuth.username` ile korunuyorsa kullanıcı adı ve parola Basic kimlikle gönderilir. Yönlendirmeler izlenmez.

#### Grafana Tempo {#tempo}

Her denetimde `GET /ready` okunur (varsayılan port 3200). 503 yanıtı çalışmıyor sayılır; Tempo'nun bildirdiği neden (ör. ingester ısınma süresi) iletide görünür.

Ardından `GET /status/services` okunur ve **Running** olmayan servis (Failed, Terminated, Starting, Stopping) varsa çalışmıyor sayılır; hata nedeni iletiye eklenir. **Servisler** alanına virgülle ad yazılırsa yalnız bu servislere bakılır ve listede olmayan servis çalışmıyor sayılır. Bu uç olmayan eski sürümlerde yalnız `/ready` sonucu kullanılır. Servis adları sürüme göre değişir: Tempo 3'te `ingester` ve `compactor` yoktur, yerlerini `live-store` ve `backend-scheduler` almıştır; adları `/status/services` çıktısından alın.

Mikroservis kipinde her bileşen (distributor, live-store, querier...) kendi adresiyle ayrı izleyici olarak eklenebilir. Tempo bir vekilin arkasındaysa kullanıcı adı ve parola Basic kimlikle gönderilir. Yönlendirmeler izlenmez.

#### Centrifugo {#centrifugo}

Her denetimde `GET /health` okunur (Centrifugo `health.enabled` açık olmalı; `internal_port` kullanılıyorsa o adres verilir). 200 dışı yanıt çalışmıyor sayılır.

**API anahtarı** (`http_api.key`) verilirse sunucu API'sinde `POST /api/info` okunur ve çalışmıyor sayılır:

- kümedeki düğüm sayısı **En az düğüm** değerinin (formda 1) altına düşerse,
- tüm düğümlerdeki bağlı istemci toplamı **En çok istemci** değerini aşarsa (0 = kapalı).

Yönlendirmeler izlenmez. Anahtar hem `X-API-Key` hem `Authorization: apikey` başlığıyla gönderilir.

#### Redpanda {#redpanda}

Yönetim API'sinden (herhangi bir düğüm, varsayılan port 9644) her denetimde `GET /v1/cluster/health_overview` okunur. **Yönetim API adresi** Kafka portu (9092) değil, yönetim API'sidir. Şunlardan biri olursa çalışmıyor sayılır:

- Denetleyici (controller) seçilmemiş ya da kurtarma kipinde (`recovery_mode_enabled`) düğüm var.
- **En çok kapalı düğüm**: kapalı düğüm sayısı bunu aşarsa (0: hepsi açık olmalı). İlk 5 düğüm kimliği iletide. Diski dolmak üzere olan düğümler de iletide görünür ama tek başına kesinti açmaz.
- **En çok lidersiz bölüm** ve **En çok eksik kopyalı bölüm**: sayılar bu sınırları aşarsa (ikisi de 0). Sıralı yeniden başlatmada eksik kopyalı bölümler kısa süre görülebilir; gerekirse sınırı artırın ya da yeniden deneme sayısını yükseltin.
- **En az küme düğümü**: kümedeki düğüm sayısı bunun altına düşerse. 0: kapalı.
- `admin_api_require_auth` açıksa gelişmiş ayarlarda süper kullanıcı (SCRAM) adı ve parolası verilir; Basic kimlikle gönderilir, parola API yanıtlarında gizlenir.

#### Kafka Connect {#kafka-connect}

Kafka Connect REST API'sinden (genelde 8083) önce `/` ile sürüm, sonra `/connectors?expand=status` ile tüm bağlayıcıların ve görevlerinin durumu tek istekte okunur (2.3 öncesi sürümlerde bağlayıcı başına `/connectors/<ad>/status`). **Kafka Connect adresi** herhangi bir işçinin adresi olabilir; REST API yalnız iç ağda açılmalıdır.

- **Bağlayıcılar**: virgülle ayrılmış bağlayıcı adları; yalnız bunlar okunur, bulunamayan bağlayıcı çalışmıyor sayılır. Boşsa tüm bağlayıcılar denetlenir.
- **Başarısız sınırı**: `FAILED` bağlayıcı ve görev sayısı bunu aşarsa çalışmıyor sayılır (0 = tek başarısız görev bile); iletide ilk hatanın yığın izinden ilk satır gösterilir. Hiçbir işçiye atanmamış (`UNASSIGNED`) bağlayıcı ve görev de başarısız sayılır; bilerek durdurulan `PAUSED` ve `STOPPED` sayılmaz, iletide "çalışmayan" olarak listelenir. Kafka 3.9 ve sonrasında işçinin `/health` ucu da yoklanır: Kafka kümesine ulaşamayan işçi bağlayıcıları çalışıyor gösterse de izleyici çalışmıyor olur.
- **Kullanıcı adı / parola**: REST API Basic kimlik doğrulamasıyla korunuyorsa gerekir; parola gizli saklanır.

#### AdGuard Home / Pi-hole {#dnsfilter}

Reklam ve izleyici engelleyen DNS sunucusunun engellemesinin gerçekten açık olduğuna bakar; biri "5 dakikalığına" kapatıp unuttuğunda olay açılır.

- **AdGuard Home**: `/control/status` giriş kullanıcısıyla (Basic kimlik) okunur; `running` yanlışsa ya da koruma (`protection_enabled`) kapalıysa çalışmıyor sayılır. Geçici kapatma da kapalı sayılır.
- **Pi-hole (v6 ve üstü)**: `/api/auth` ile arayüz parolasıyla oturum açılır, `/api/dns/blocking` `enabled` değilse çalışmıyor sayılır; her denetimin sonunda oturum kapatılır (oturum sınırı dolmaz). İki adımlı doğrulama açıksa Ayarlar > Web arayüzü / API bölümünden **uygulama parolası** oluşturup onu girin. Pi-hole v5 (`/admin/api.php`) desteklenmez.
- **Engelleme listelerini denetle**: süzme kapalıysa, etkin liste yoksa ya da listeler boşsa (0 kural; çoğunlukla listeler indirilemiyor) çalışmıyor sayılır. Pi-hole'da gravity alan adı sayısı ve son güncelleme `/api/stats/summary` ile okunur. **Liste yaşı sınırı** verilirse en eski etkin liste bu kadar saattir güncellenmediyse de çalışmıyor sayılır.
- Parola gizli saklanır; adres, ürün ya da kullanıcı adı değişince yeniden girilmesi gerekir.

#### Nextcloud {#nextcloud}

Nextcloud kök adresindeki `status.php` kimliksiz okunur; yanıt alınamazsa, kurulum tamamlanmamışsa, **bakım kipi** açıksa ya da **veritabanı yükseltmesi bekliyorsa** (güncelleme sonrası `occ upgrade` çalıştırılmamış) monitör çalışmıyor olur. Nextcloud alt yolda çalışıyorsa adresi yoluyla yazın (`https://example.com/nextcloud`). Yönlendirmeler izlenmez: HTTP adresi HTTPS'e yönleniyorsa adresi `https://` ile yazın.

- **serverinfo belirteci** (isteğe bağlı, gizli saklanır): sunucuda `occ config:app:set serverinfo token --value <belirteç>` ile tanımlanır, `NC-Token` başlığıyla gönderilir; yönetici hesabı gerekmez. Verilirse serverinfo ucundan veri klasörünün boş alanı ve bekleyen güncellemeler iletide görünür; belirteç yanlışsa HTTP 401 iletisi gösterilir.
- **En az boş alan (GB)**: boş alan bunun altına inerse çalışmıyor sayılır (0 = kapalı; belirteç gerekir).
- **Güncelleme varsa çalışmıyor say**: açıksa bekleyen çekirdek ya da uygulama güncellemesi olayı açar; kapalıyken yalnız iletide görünür.

#### Syncthing {#syncthing}

Syncthing arayüzünün (GUI, genelde 8384) REST API'si **API anahtarı** ile okunur (Eylemler > Ayarlar > Genel; `X-API-Key` olarak gönderilir, gizli saklanır). Önce `/rest/system/status` okunur; anahtar yanlışsa HTTP 403 iletisi gösterilir. Arayüz yalnız `127.0.0.1` dinliyorsa denetimi aynı sunucudaki ajana (kontrol noktası) yaptırın.

- **Cihazları denetle**: `/rest/config/devices` ve `/rest/system/connections` ile eklenmiş cihazların bağlantısına bakılır; duraklatılmış cihazlar sayılmaz. Bağlı olmayan cihaz sayısı **Bağlı olmayan cihaz sınırı**nı aşarsa çalışmıyor sayılır. **Cihazlar** süzgecine ad ya da kimlik (tam ya da ilk 7 karakter) yazılabilir; dizüstü gibi ara sıra açılan cihazları dışarıda bırakmak için kullanın.
- **Klasörleri denetle**: her klasör için `/rest/db/status` okunur. Durumu `error` olan klasör (ör. `folder marker missing`, klasör yolu kayıp) ya da eşitlenemeyen öğe sayısı **Eşitlenemeyen öğe sınırı**nı aşan klasör çalışmıyor sayılır; ilk hatalı dosya `/rest/folder/errors` ile iletiye eklenir. Duraklatılmış klasörler atlanır. **Klasörler** süzgecine kimlik ya da etiket yazılabilir.
- Süzgeçte adı geçip bulunamayan cihaz ya da klasör çalışmıyor sayılır.

#### Kong Gateway {#kong}

Kong yönetim API'sinden (admin, genelde 8001) ya da durum API'sinden (`status_listen`, genelde 8100) önce `/status` okunur: `database.reachable` false ise çalışmıyor sayılır. Sonra `/status/ready` (Kong 3.3+) okunur; HTTP 503 dönerse (ör. DB-less kipte yapılandırma yüklenmemişse) çalışmıyor sayılır, eski sürümlerde 404 yok sayılır. İletide etkin bağlantı ve toplam istek sayısı gösterilir. **Kong yönetim adresi** yalnız iç ağda açılmalıdır.

- **Yönetim belirteci**: RBAC açıksa `Kong-Admin-Token` başlığıyla gönderilir, gizli saklanır; 401/403 yanıtı çalışmıyor sayılır.
- **Upstream'ler**: virgülle ayrılmış upstream adları; her biri için `/upstreams/<ad>/health` okunur (yönetim API'si gerekir; durum API'si adresiyle çalışmıyor sayılır). 100'den çok hedefi olan upstream'in tüm hedefleri okunur. `UNHEALTHY` ya da `DNS_ERROR` hedefler sağlıksız sayılır, `HEALTHCHECKS_OFF` sayılmaz; bulunamayan ya da hiç hedefi olmayan upstream çalışmıyor sayılır.
- **Sağlıksız hedef sınırı**: sağlıksız hedef sayısı bunu aşarsa çalışmıyor sayılır (0 = tek sağlıksız hedef bile).
- **Etkin bağlantı sınırı**: `connections_active` bunu aşarsa çalışmıyor sayılır (0 = kapalı).

#### Envoy {#envoy}

Envoy yönetim arayüzünden (admin, genelde 9901) önce `/ready` okunur: `LIVE` dışında bir durumla HTTP 503 dönerse (ör. `PRE_INITIALIZING`) çalışmıyor sayılır. Sonra `/clusters?format=json` ile her kümenin uçları (host) okunur. Etkin sağlık denetimi (`failed_active_health_check`) ya da aykırı uç denetimi (`failed_outlier_check`) başarısız olan, EDS durumu `UNHEALTHY`, `DRAINING` ya da `TIMEOUT` olan, etkin denetimi zaman aşımına düşen uç sağlıksız sayılır; `DEGRADED` sağlıksız sayılmaz. İletide ilk beş sağlıksız uç `küme/adres (neden)` biçiminde gösterilir. **Envoy yönetim adresi** admin dinleyicisinin adresidir (ör. `http://envoy.example.com:9901`). Yönetim arayüzü kimlik istemez ve yapılandırmayı değiştiren uçlar da içerir: yalnız iç ağda açın.

- **Kümeler**: virgülle ayrılmış küme adları; verilirse yalnız bunlar sayılır; bulunamayan ya da hiç ucu olmayan (ör. adı çözülemeyen) küme çalışmıyor sayılır. Boş: tüm kümeler; uçsuz kümeler yalnız iletide yazılır, hiçbir kümede uç yoksa çalışmıyor sayılır.
- **Sağlıksız uç sınırı**: sağlıksız uç sayısı bunu aşarsa çalışmıyor sayılır (0 = tek sağlıksız uç bile).

#### Caddy {#caddy}

Caddy yönetim API'sinden (genelde 2019) `/reverse_proxy/upstreams` okunur. Hata sayısı (`fails`) sıfırdan büyük upstream hatalı sayılır; iletide ilk beş hatalı upstream adresi hata sayısıyla gösterilir. `fails` pasif sağlık denetimiyle dolar: `reverse_proxy` içinde `fail_duration` ayarlı değilse hep 0 kalır. Etkin sağlık denetiminin (`health_uri`) düşürdüğü upstream bu listede görünmez; Bekci onu aynı adresin `/metrics` ucundaki `caddy_reverse_proxy_upstreams_healthy` ölçüsünden okur ve hatalı sayar. **Caddy yönetim adresi** yalnız şema, ad ve bağlantı noktasıdır (ör. `http://caddy.example.com:2019`). Yönetim API'si kimlik istemez; varsayılan olarak yalnız `localhost:2019` dinler, uzaktan denetim için `admin` adresini iç ağda açın (joker olmayan adreste dinliyorsa `origins` ayarına Bekci'nin kullandığı adresi ekleyin, yoksa HTTP 403 döner).

- **Upstream adresleri**: virgülle ayrılmış adresler (Caddyfile'daki gibi, ör. `app1:8080`); verilirse yalnız bunlar sayılır ve listede bulunmayan adres çalışmıyor sayılır. Boş: tüm upstream'ler; hiç upstream yoksa çalışmıyor sayılır.
- **Hatalı upstream sınırı**: hatalı upstream sayısı bu sınırı aşarsa çalışmıyor sayılır (0: tek hatalı upstream yeter).

#### Traefik {#traefik}

Traefik API ucundan `/api/overview` okunur; HTTP, TCP ve UDP yönlendirici, servis ve ara katmanlarındaki hata sayıları toplanır. Hatalı yönlendirici (ör. var olmayan servise bağlı) ya da servis varsa adları `?status=disabled` ile alınır ve iletide ilk hata metniyle birlikte gösterilir. **Traefik adresi** API'nin yayınlandığı adrestir (`api.insecure=true` ile genelde `http://traefik.example.com:8080`); alt yolda yayınlanıyorsa yolu da yazın.

- **Denetim**: API özeti (varsayılan), API özeti ve `/ping`, ya da yalnız `/ping` (API kapalıysa). `/ping` Traefik ayarında `ping` etkinse `OK` döner.
- **İzin verilen hata**: hata toplamı bunu aşarsa çalışmıyor sayılır (varsayılan 0). **Uyarıları da say** açıksa uyarılar da toplama eklenir.
- **Kimlik**: pano ve API `basicauth` ara katmanının arkasındaysa kullanıcı adı ve parola; parola gizli saklanır.

#### Prometheus Pushgateway {#pushgateway}

Pushgateway'in `/-/healthy` ve `/api/v1/metrics` uçları okunur. **Pushgateway adresi** HTTP adresidir (varsayılan 9091). Sağlık denetimi 200 dönmezse çalışmıyor sayılır. Her grup (job ve gruplama etiketleri) için `push_time_seconds` son başarılı itmenin zamanıdır; cron ya da yedek gibi toplu işlerin hâlâ çalışıp çalışmadığını buradan anlarsınız.

- **En çok itme yaşı (dk)**: bir grubun son başarılı itmesi bundan eskiyse çalışmıyor sayılır (formda 60). İşin çalışma aralığından biraz uzun seçin; 0: kapalı.
- **İşler**: virgülle ayrılmış job adları. Boşsa tüm gruplar değerlendirilir; doluysa yalnız bu işler ve hiç grubu olmayan (hiç itmemiş ya da grubu silinmiş) iş de çalışmıyor sayılır.
- Grubun son itmesi reddedildiyse (`last_push_successful` false) çalışmıyor sayılır. Web yapılandırmasında Basic kimlik açıksa gelişmiş ayarlardan kullanıcı adı ve parola girilir.

#### Prometheus hedefleri {#prom-targets}

Prometheus API ucundan `/api/v1/targets?state=active` okunur; kazıma hedeflerinden `health` değeri `down` olanlar sayılır. Tek monitörle tüm exporter'ların (node_exporter, mysqld_exporter, ...) kazınıp kazınmadığı izlenir. **Prometheus adresi** şema, ad, bağlantı noktası ve gerekirse alt yoldur (ör. `http://prometheus.example.com:9090` ya da `https://x.example.com/prometheus`); VictoriaMetrics ve Thanos Query aynı ucu verir.

- **İzin verilen çalışmayan hedef**: `down` hedef sayısı bunu aşarsa çalışmıyor sayılır (varsayılan 0). İleti ilk beş hedefi `iş/instance` biçiminde ve ilk hedefin `lastError` metnini gösterir. Henüz kazınmamış (`unknown`) hedefler sayılmaz.
- **İşler**: virgülle `job` adları (etiket yoksa kazıma havuzu adı). Boşsa tüm etkin hedeflere bakılır; yazılan bir işin hiç hedefi yoksa (yanlış ad, servis keşfi boş döndü) çalışmıyor sayılır.
- **Kimlik**: `web.config.yml` ya da önündeki vekil Basic kimlik istiyorsa kullanıcı adı ve parola, Bearer istiyorsa belirteç girilir; ikisi birlikte kullanılmaz, sırlar gizli saklanır.

#### Patroni {#patroni}

Bir üyenin Patroni REST API ucundan (genelde 8008, PostgreSQL portu 5432 değil) `/cluster` okunur; kümedeki her üye tek yanıtta gelir, bu yüzden tek monitör yeter (o üye düşerse başka üye için ikinci monitör açılabilir). **Patroni adresi** yalnız şema, ad ve bağlantı noktasıdır (ör. `http://pg1.example.com:8008`); tarayıcıdan kopyalanan `/cluster` ya da `/patroni` adresi köke indirilir.

- Çalışan lider (`leader`, bekleme kümesinde `standby_leader`) yoksa çalışmıyor sayılır; `pause` açıksa iletide "bakım kipi açık" yazar.
- **Sağlıksız üye sınırı**: `running` ya da `streaming` dışındaki üyeler (ör. `stopped`, `starting`, `crashed`) sayılır; sayı sınırı aşarsa çalışmıyor sayılır (0: tek üye yeter). İleti ilk beş üyeyi durumuyla gösterir.
- **En az sağlıklı üye**: durdurulan ya da çöken üye, Patroni TTL süresi (varsayılan 30 sn) dolunca `/cluster` listesinden tamamen düşer ve sağlıksız sayılmaz; bu yüzden kümedeki üye sayısını buraya yazın, sağlıklı üye sayısı altına inerse çalışmıyor sayılır (0: denetlenmez).
- DCS (etcd, Consul, ZooKeeper) erişilemezse Patroni `/cluster` için HTTP 503 döner; ileti bunu belirtir.
- **Gecikme sınırı (MB)**: en geri replikanın `lag` değeri bunu aşarsa ya da gecikme `unknown` ise çalışmıyor sayılır (0: denetlenmez).
- **Kullanıcı adı / parola**: `restapi.authentication` GET isteklerinde de isteniyorsa (varsayılan Patroni ayarında `/cluster` kimliksiz okunur) Basic kimlikle gönderilir; parola gizli saklanır.

#### Consul {#consul}

Önce `/v1/status/leader` ucunu okur: yanıt boşsa kümede lider yoktur (Raft çoğunluğu kaybolmuş) ve monitör çalışmıyor sayılır. Lider varsa `/v1/health/state/critical` ile kritik durumdaki sağlık denetimlerini sayar. **Consul adresi** yalnız şema, ad ve bağlantı noktasıdır (ör. `http://consul.example.com:8500`).

- **Servisler**: virgülle ayrılmış servis adları; boşsa tüm kritik denetimler, düğüm denetimleri (ör. `serfHealth`) dahil sayılır.
- **Kritik denetim sınırı**: kritik denetim sayısı bu sınırı aşarsa çalışmıyor sayılır (0: tek bir kritik denetim yeter). İleti ilk beş servisi `servis@düğüm` biçiminde gösterir.
- **ACL belirteci**: ACL açık kümede `X-Consul-Token` başlığıyla gönderilir; `node:read` ve `service:read` yetkili bir belirteç yeterlidir. Belirteç gizli alan olarak saklanır, düzenleme ekranında gösterilmez.

#### Alertmanager {#alertmanager}

Bir Prometheus Alertmanager sunucusunun adresinden (genelde 9093) önce `/-/ready` okunur; 200 dönmezse çalışmıyor sayılır. Ardından `/api/v2/status` okunur: küme durumu `ready` değilse (`settling`: açılışta eşlerle uzlaşma sürüyor) çalışmıyor sayılır; küme kapalı (`--cluster.listen-address=""`, tek düğüm) kurulum geçerlidir. **Alertmanager adresi** şema, ad ve bağlantı noktasıdır; `--web.route-prefix` kullanılıyorsa önek de yazılır (ör. `http://am.example.com:9093/alertmanager`).

- **En az eş sayısı**: kümede görülen eş sayısı (bu düğüm dahil) bunun altına düşerse çalışmıyor sayılır; ileti görülen eşlerin adreslerini gösterir. Eşi kopan ya da bölünen küme yinelenen bildirimlere yol açar. 0: denetlenmez. Küme kapalıyken sınır verilmişse çalışmıyor sayılır.
- **Kullanıcı adı / Parola** (gelişmiş): yalnız `web.config.file` ile Basic kimlik açıksa gerekir. Parola gizli alan olarak saklanır.

#### Couchbase {#couchbase}

Bir düğümün yönetim adresinden (genelde 8091, HTTPS 18091) `/pools/default` okunur. Her düğümün `status` ve `clusterMembership` alanına bakılır: `healthy` olmayan (`unhealthy`, `warmup`) ya da yük devri yapılmış (`inactiveFailed`) düğüm sağlıksızdır. **Couchbase adresi** yalnız şema, ad ve bağlantı noktasıdır (ör. `http://cb.example.com:8091`); tarayıcıdan kopyalanan pano adresi (`/ui/index.html#/...`) köke indirilir. Couchbase 8.0 yük devri yapılan erişilemeyen düğümü listeden tamamen çıkarır: o zaman geriye yalnız dengesiz küme kalır, ileti bunu yazar; böyle bir durumda kırmızı görmek için **Dengesiz kümede uyar** seçeneğini açın.

- **Sağlıksız düğüm sınırı**: sağlıksız düğüm sayısı bu sınırı aşarsa çalışmıyor sayılır (0: tek düğüm yeter). İleti ilk beş düğümün adını ve durumunu gösterir.
- **Dengesiz kümede uyar**: açıksa küme yeniden dengeleme isterken (`balanced` false; ör. düğüm eklendi ya da çıkarıldı) çalışmıyor sayılır; yeniden dengeleme sürerken sayılmaz. Eklenip henüz dengelenmemiş (`inactiveAdded`) düğümler her durumda iletide yazılır.
- **Kullanıcı adı / Parola**: Basic kimlikle gönderilir, zorunludur. Herhangi bir Couchbase kullanıcısı küme düğümlerini okuyabilir (yalnız bir kovaya yetkili kullanıcı da); salt okunur **Read-Only Admin** rolü önerilir, izin yoksa 403 ipucu gösterilir. Kümeye katılmamış düğüm 404 verir. Parola gizli alan olarak saklanır.

#### CouchDB {#couchdb}

Bir düğümün HTTP adresinden (genelde 5984) `/_up` okunur; yanıt `{"status":"ok"}` değilse (ör. düğüm bakım kipindeyse `maintenance_mode`) monitör çalışmıyor sayılır. **CouchDB adresi** yalnız şema, ad ve bağlantı noktasıdır (ör. `http://couch.example.com:5984`).

- **Küme düğümlerini denetle**: açıksa `/_membership` okunur; `cluster_nodes` içinde olup bu düğümün bağlı olmadığı (`all_nodes` içinde yer almayan) düğümler eksik sayılır. İleti ilk beş eksik düğümün adını gösterir. Bu uç sunucu yöneticisi ister.
- **Eksik düğüm sınırı**: bağlı olmayan küme düğümü sayısı bu sınırı aşarsa çalışmıyor sayılır (0: tek eksik düğüm yeter).
- **Kullanıcı adı / Parola**: Basic kimlikle gönderilir; küme denetimi için sunucu yöneticisi, `require_valid_user` açıksa `/_up` için de gerekir. Parola gizli alan olarak saklanır.

#### Nomad {#nomad}

Önce `/v1/status/leader` ucunu okur: yanıt boşsa (ya da sunucu "No cluster leader" derse) kümede lider yoktur ve monitör çalışmıyor sayılır. Lider varsa `/v1/nodes` ile istemci düğümlerini sayar. **Nomad adresi** yalnız şema, ad ve bağlantı noktasıdır (ör. `http://nomad.example.com:4646`); tarayıcıdan kopyalanan `/ui/...` adresi de kabul edilir.

- **Veri merkezleri**: virgülle ayrılmış veri merkezi adları; boşsa tüm düğümler sayılır. Süzgece uyan düğüm yoksa (ya da kümede hiç istemci yoksa) monitör çalışmıyor sayılır.
- **Sağlıksız düğüm sınırı**: durumu `ready` olmayan (`down`, `disconnected`, `initializing`) düğüm sayısı bu sınırı aşarsa çalışmıyor sayılır (0: tek düğüm yeter). İleti ilk beş düğümü durumuyla gösterir.
- **Boşaltılan düğümleri de say**: açıksa `drain` durumundaki ya da zamanlamaya kapalı (`ineligible`) düğümler de sağlıksız sayılır; bakım için boşaltılan düğümler bildirim üretmesin istiyorsanız kapalı bırakın.
- **ACL belirteci**: ACL açık kümede `X-Nomad-Token` başlığıyla gönderilir; `node:read` yetkili bir belirteç yeterlidir. Belirteç gizli alan olarak saklanır.

#### PgBouncer {#pgbouncer}

PgBouncer'ın yönetim konsoluna (sanal `pgbouncer` veritabanı, genelde 6432 portu) bağlanır ve `SHOW POOLS` çalıştırır. Kullanıcı `pgbouncer.ini` dosyasında `stats_users` (yalnız okuma) ya da `admin_users` içinde olmalıdır; değilse ileti bunu söyler.

- **Havuzlar**: virgülle ayrılmış veritabanı adları; boşsa yönetim konsolu dışındaki tüm havuzlar sayılır. Listedeki bir havuz PgBouncer'da yoksa monitör çalışmıyor sayılır.
- **Bekleyen istemci sınırı**: havuzlarda sunucu bağlantısı bekleyen istemci (`cl_waiting`) toplamı bu sınırı aşarsa çalışmıyor sayılır (0: kapalı).
- **En uzun bekleme sınırı**: bir istemcinin beklediği en uzun süre (`maxwait`) bu kadar saniyeyi aşarsa çalışmıyor sayılır (0: kapalı, varsayılan 5 sn). İleti en uzun bekleyen `veritabanı/kullanıcı` havuzunu gösterir.
- Parola gizli alan olarak saklanır; kullanıcı adı ya da SSL modu değişirse yeniden girilmelidir.

#### CockroachDB {#cockroach}

Bir düğümün DB Console (HTTP) portundaki (genelde 8080; SQL portu 26257 değil) kimliksiz `/health?ready=1` ucu okunur. Düğüm boşaltılıyorsa (drain), canlı değilse ya da kümeye ulaşamıyorsa CockroachDB 503 döner ve monitör çalışmıyor sayılır; CockroachDB'nin hata iletisi gösterilir.

- **Düğümleri denetle**: `/api/v2/nodes/` ile kümedeki tüm düğümlerin canlılığı okunur, bu yüzden tek monitör tüm kümeyi görür (o düğüm düşerse başka düğüm için ikinci monitör açılabilir). `DEAD` ya da `UNAVAILABLE` düğüm sayısı **Sağlıksız düğüm sınırı**nı aşarsa çalışmıyor sayılır; kalıcı çıkarılan (`DECOMMISSIONED`) düğümler sayılmaz. **Boşaltılan düğümleri de say** açıksa `DRAINING` ve `DECOMMISSIONING` da sayılır.
- Düzgün kapatılan düğüm, `server.time_until_store_dead` süresi (varsayılan 5 dakika) dolana dek `DRAINING` görünür: bu sürede monitör çalışıyor kalır, ileti boşaltılan düğüm sayısını yazar. Hemen haber almak için **Boşaltılan düğümleri de say** seçeneğini açın.
- Güvenli (sertifikalı) kümede düğüm listesi giriş ister: SQL parolası olan bir kullanıcı açıp yalnız okuma yetkisi verin (admin gerekmez), monitörde kullanıcı adı ve parolayı yazın. Her denetimde `/api/v2/login/` ile oturum açılır, sonunda kapatılır.

```text
CREATE USER bekci WITH PASSWORD 'uzun-bir-parola';
GRANT SYSTEM VIEWCLUSTERMETADATA TO bekci;
```

- Kümenin kendi sertifika yetkilisi kullanılıyorsa HTTPS adreste **TLS hatalarını yok say** seçilmelidir. `--insecure` kümede kullanıcı adı gerekmez.

#### ProxySQL {#proxysql}

ProxySQL'in yönetim arayüzüne (MySQL protokolü, varsayılan 6032 portu) bağlanır ve `stats_mysql_connection_pool` tablosunu okur. Varsayılan `admin:admin` ve `stats:stats` kullanıcıları yalnız yerelden bağlanabilir; uzaktan denetim için salt okunur yeni bir kullanıcı ekleyin:

```text
SET admin-stats_credentials='stats:stats;bekci:<parola>';
LOAD ADMIN VARIABLES TO RUNTIME;
SAVE ADMIN VARIABLES TO DISK;
```

- **Sağlıksız arka uç sınırı**: `SHUNNED` ya da `OFFLINE_HARD` durumundaki arka uç sayısı bu sınırı aşarsa çalışmıyor sayılır (varsayılan 0). İleti hostgroup, adres ve durumu gösterir.
- Kapsamdaki bir hostgroup'ta hiç `ONLINE` arka uç kalmazsa sınırdan bağımsız olarak çalışmıyor sayılır.
- **Hostgroup'lar**: virgülle ayrılmış numaralar (ör. `10,20`); boşsa tümüne bakılır, yazılan ama bulunamayan hostgroup çalışmıyor sayılır.
- **OFFLINE_SOFT arka uçları sağlıksız say**: kapalıyken bakım için elle boşaltılan arka uçlar sayılmaz.

#### MariaDB MaxScale {#maxscale}

Her denetimde MaxScale REST API'sinden (varsayılan 8989) `GET /v1/servers` ve `GET /v1/monitors` okunur; Basic kimlik doğrulaması kullanılır (varsayılan `admin` / `mariadb`, salt okunur `basic` hesap yeterli). REST API dışarıdan erişilecekse `admin_host` ayarı açılmalıdır. Şunlardan biri olursa çalışmıyor sayılır:

- `Down` ya da `Running` olmayan sunucu sayısı **En çok kapalı sunucu** sınırını aşarsa (varsayılan 0); ilk 5 sunucu iletide. `Maintenance`, `Draining` ve `Drained` durumundaki sunucular bilerek dışarıda sayılır.
- `Master` durumunda sunucu yoksa (yalnız okuma yönlendirmesinde **Master olmadan da çalışıyor say** ile kapatılır).
- Bir izleme modülü (`mariadbmon`, `galeramon`) `Running` değilse: sunucu durumları güncellenmez.
- **Sunucular** (gelişmiş): virgülle ayrılmış MaxScale sunucu adları; boşsa tümü. Bulunamayan sunucu çalışmıyor sayılır.

#### ArangoDB {#arangodb}

Her denetimde `GET /_admin/server/availability` okunur (varsayılan 8529). Kimlik isteğe bağlıdır: Basic (kullanıcı adı + parola) ya da **JWT belirteci** (Bearer), ikisi birlikte verilemez. Verilirse ayrıca `GET /_api/user/<kullanıcı>` ile sınanır (kullanıcının `_system` veritabanına erişimi gerekmez); reddedilirse çalışmıyor sayılır. Şunlardan biri olursa çalışmıyor sayılır:

- Sunucu HTTP 503 döndürürse: başlıyor, kapanıyor ya da etkin yedekte (active failover) izleyen sunucu.
- Sunucu salt okunur kipteyse (**Salt okunur kipte de çalışıyor say** ile kapatılır).
- **Küme sağlığına bak** açıkken koordinatörden `GET /_admin/cluster/health` okunur; `Status` değeri `GOOD` olmayan düğüm (DBServer, koordinatör, agent) sayısı **En çok sağlıksız düğüm** sınırını aşarsa (varsayılan 0); ilk 5 düğüm iletide. Adres bir koordinatör değilse ileti bunu söyler.

#### YugabyteDB {#yugabyte}

Her denetimde yb-master web arayüzünün (varsayılan 7000) `GET /api/v1/health-check` ucu okunur. Kapalı tablet sunucusu sayısı **En çok kapalı düğüm** sınırını (varsayılan 0) ya da eksik kopyalı tablet sayısı **En çok eksik kopyalı tablet** sınırını (varsayılan 0) aşarsa, yeni sürümlerde lidersiz tablet varsa çalışmıyor sayılır; ileti ilk 5 kapalı düğümün kimliğini içerir. Lider olmayan master lidere yönlendirir (en çok 3 yönlendirme izlenir). Düğüm eklerken ya da yeniden dengelerken eksik kopyalı tablet sayısı kısa süre artabilir; gerekirse sınırı yükseltin.

#### Pgpool-II {#pgpool}

Pgpool-II'nin PostgreSQL portuna (varsayılan 9999) bağlanır ve `SHOW POOL_NODES` çalıştırır; bu komutu Pgpool kendisi yanıtlar. Pgpool üzerinden bağlanabilen herhangi bir kullanıcı yeterlidir (`pool_hba.conf` ve arka uçtaki `pg_hba.conf` izin vermeli).

- **Çalışmayan düğüm sınırı**: `down` ya da `quarantine` durumundaki düğüm sayısı bu sınırı aşarsa çalışmıyor sayılır (varsayılan 0). `unused` düğümler sayılmaz. İleti düğüm numarası, adresi ve durumu gösterir.
- Çalışan bir birincil düğüm (`primary`, yerel replikasyon kipinde `main`) kalmazsa sınırdan bağımsız olarak çalışmıyor sayılır.
- **Replikasyon gecikmesi sınırı (MB)**: en geri replikanın `replication_delay` değeri bu sınırı aşarsa çalışmıyor sayılır (0: kapalı). Değerin dolması için Pgpool'da `sr_check_period` açık olmalı.
- **pg_status down düğümü de say** (Pgpool 4.3+): Pgpool düğümü `up` görse de PostgreSQL gerçekte kapalıysa (`pg_status` down) çalışmayan sayılır.
- Parola gizli alan olarak saklanır; kullanıcı adı, veritabanı ya da SSL modu değişirse yeniden girilmelidir.

#### S3 yedek tazeliği {#s3}

S3 uyumlu bir depoda (AWS S3, Cloudflare R2, MinIO, Backblaze B2, Wasabi, Hetzner Object Storage...) kovadaki ya da **Önek** altındaki nesneleri listeler (ListObjectsV2) ve **en yeni** nesneye bakar. En yeni nesne **En büyük yaş** saatinden eskiyse (günlük yedek için 26 önerilir) ya da **En küçük boyut** (KB) altındaysa monitör çalışmıyor olur; ileti nesnenin adını, yaşını ve boyutunu gösterir. Önek altında hiç nesne yoksa da çalışmıyor sayılır. `/` ile biten boş "klasör" nesneleri sayılmaz. Nesneler ada göre döndüğü için tümü taranır; 20.000 nesneden fazlası varsa yalnız ilk 20.000'e bakılır (ileti bunu belirtir), bu durumda öneki daraltın.

**Uç nokta** yalnız şema ve sunucu adıdır (ör. `https://s3.eu-central-1.amazonaws.com`, `https://<hesap>.r2.cloudflarestorage.com`, `http://minio:9000`); kova adı ayrı alana yazılır. **Bölge** boşsa `us-east-1`, R2 için `auto`. MinIO ve çoğu kendi kurulumu için **Yol biçimi adresleme**yi açın; kapalıyken istek `kova.uç-nokta` adresine gider (AWS). İstekler AWS imza sürümü 4 ile imzalanır; yalnız listeleme izni yeterlidir, nesne içeriği okunmaz. Örnek AWS IAM ilkesi:

```
{"Version": "2012-10-17", "Statement": [{"Effect": "Allow", "Action": "s3:ListBucket", "Resource": "arn:aws:s3:::yedekler"}]}
```

Erişim anahtarı boşsa istek imzasız gönderilir (genel okunur kova). Her kontrol en az bir liste isteği yaptığı için en kısa kontrol aralığı 5 dakikadır.

#### HAProxy {#haproxy}

HAProxy istatistik sayfasının CSV çıktısını okur (`<stats uri>;csv`; `;csv` kendiliğinden eklenir). **İstatistik sayfası adresi** yapılandırmadaki `stats uri` adresidir:

```
frontend stats
  bind 127.0.0.1:8404
  stats enable
  stats uri /stats
  stats auth bekci:gizli-parola
```

Bir arka ucun tamamı çalışmıyorsa (BACKEND satırı DOWN) monitör her zaman çalışmıyor olur. Bunun dışında her arka uçta DOWN durumundaki sunucular sayılır; sayı **İzin verilen çalışmayan sunucu** değerini (varsayılan 0) aşarsa monitör çalışmıyor olur ve ileti arka ucu ve sunucu adlarını gösterir. Bakımdaki (MAINT), boşaltılan (DRAIN), denetimsiz sunucular ile "UP 1/3" gibi geçiş durumları sayılmaz. **Arka uçlar** alanına virgülle ad yazılırsa yalnız onlara bakılır; yazılan ad çıktıda yoksa (yanlış ad ya da yapılandırma değişti) monitör çalışmıyor olur. Boşsa sunucusu olan tüm arka uçlara bakılır. `stats auth` kullanıyorsanız kullanıcı adı ve parolayı girin; yanlışsa ileti bunu ayrıca belirtir.

#### Proxmox VE {#proxmox}

Proxmox VE API'sinden tek istekle (`/api2/json/cluster/resources`) düğüm, VM/CT ve depolama bilgisini okur. **Proxmox adresi** yalnız şema, ad ve bağlantı noktasıdır (ör. `https://pve.example.com:8006`); kümede herhangi bir düğümün adresi yeterlidir. Kendi imzalı sertifikada **TLS hatalarını yok say** seçeneğini açın.

Salt okunur bir API belirteci oluşturun (Datacenter > Permissions > API Tokens) ve `/` yolunda **PVEAuditor** rolü verin. Ayrıcalık ayrımı (Privilege Separation) açıksa belirtecin yetkisi kullanıcınınkiyle kesişimdir: rol hem kullanıcıya hem belirtece verilmelidir. Komut satırından:

```
pveum user add bekci@pve
pveum user token add bekci@pve izle --privsep 1
pveum acl modify / --users bekci@pve --roles PVEAuditor
pveum acl modify / --tokens 'bekci@pve!izle' --roles PVEAuditor
```

**API belirteci kimliği** `bekci@pve!izle`, **API belirteci sırrı** komutun verdiği değerdir (panelde gizli saklanır). Denetim:

- **Düğümler** boşsa kümedeki tüm düğümler, doluysa yalnız yazılanlar çevrimiçi olmalı; yazılan düğüm yoksa monitör çalışmıyor olur.
- **Çalışması gereken VM/CT** alanındaki her numara bulunmalı ve `running` durumunda olmalı; ileti çalışmayanların numarasını, adını ve durumunu gösterir.
- **Depolama doluluk sınırı** 0'dan büyükse seçili düğümlerdeki etkin depolamaların doluluğu bu oranı aşmamalı ve hepsi erişilebilir olmalı (bağlı olmayan disk ya da yanıt vermeyen NFS sunucusu çalışmıyor sayılır). Devre dışı depolamaya bakılmaz; kullanmadığınız depolamayı Proxmox'ta devre dışı bırakın. Paylaşılan depolamanın (NFS, Ceph) doluluğu bir kez sayılır.

Yanlış belirteç ve yetki eksikliği ayrı iletiyle bildirilir. Proxmox yetkisiz belirtece hata vermez, yalnız düğümleri gösterir: VM/CT ya da depolama denetimi istenmişken hiçbiri görünmüyorsa monitör çalışmıyor olur. Durumlar düğümdeki `pvestatd` hizmetinden gelir; bu hizmet durursa Proxmox yaklaşık 5 dakika eski durumu bildirir, sonra monitör çalışmıyor olur.

#### Kafka {#kafka}

Dış kütüphane kullanmadan Kafka tel protokolüyle **Broker adresleri** listesindeki ilk erişilen broker'a bağlanır (virgülle ayrılmış `host:port`, en çok 10; port yazılmazsa 9092) ve küme bilgisini alır. İletide broker sayısı ve denetleyici görünür. Kafka 2.x/3.x/4.x (KRaft dahil) ve Redpanda ile uyumludur.

**Konu (topic)** doluysa konunun var olduğuna ve her bölümün bir lideri olduğuna bakılır: konu yoksa ya da lidersiz bölüm varsa monitör çalışmıyor olur. Eşlemesi eksik (ISR kopya sayısının altında) bölümler yalnız iletide belirtilir, monitörü düşürmez.

**TLS kullan** SSL dinleyicisine bağlanır. **Kimlik doğrulama** için SASL/PLAIN, SCRAM-SHA-256 ve SCRAM-SHA-512 seçilebilir; PLAIN parolayı açık gönderdiği için TLS ile birlikte kullanın. SCRAM'da broker'ın imzası da doğrulanır. Yalnız küme bilgisini okuyabilen bir kullanıcı yeterlidir:

```bash
kafka-configs.sh --bootstrap-server kafka1:9092 --alter \
  --add-config 'SCRAM-SHA-512=[password=guclu-bir-parola]' \
  --entity-type users --entity-name bekci
kafka-acls.sh --bootstrap-server kafka1:9092 --add \
  --allow-principal User:bekci --operation Describe --topic olaylar
```

**Deneme iletisi yaz** (konu doluyken) her denetimde konunun 0. bölümüne `bekci deneme <zaman>` değerli küçük bir ileti yazar (acks=1, bölüm liderine bağlanılır): okumanın yanında yazma yolunun da çalıştığını gösterir. Kullanıcıya bu konu için `--operation Write` yetkisi verin ve iletiler tüketicilerinizi şaşırtmasın diye ayrı bir denetim konusu kullanın (ör. `retention.ms` kısa). Yazma başarısızsa (yetki yok, yeterli eşleme yok, lidere erişilemiyor) monitör çalışmıyor olur ve neden iletide görünür.

**Tüketici grubu** (konu doluyken) yazılırsa grubun bu konudaki gecikmesi ölçülür: grup koordinatöründen kayıtlı ofsetler (OffsetFetch), her bölümün liderinden son ofset (ListOffsets) alınır ve farkları toplanır. İletide `grup <ad> gecikmesi <sayı>` görünür; ofseti kaydedilmemiş bölümler toplama girmez ve sayısı iletide belirtilir. **En çok gecikme** sıfırdan büyükse toplam bu sayıyı aştığında monitör çalışmıyor olur ve ileti en geri kalan bölümü gösterir. Grup konuda hiç ofset kaydetmemişse (grup adı yanlış ya da tüketici hiç çalışmamış) da monitör çalışmıyor olur. Kullanıcıya grup için Describe yetkisi verin:

```bash
kafka-acls.sh --bootstrap-server kafka1:9092 --add \
  --allow-principal User:bekci --operation Describe --group siparis-isleyici
```

Broker seçilen yöntemi desteklemiyorsa ileti desteklenen yöntemleri listeler; kullanıcı adı ya da parola yanlışsa bunu ayrıca belirtir.

#### Elle izleyici {#elle}

Bekci dışında izlenen bir sistemin ya da planlı bir işin durumunu durum sayfasında ve olay akışında göstermek içindir. Bekci bir şeyi denetlemez, kontrol aralığı ve tekrar deneme yoktur. **Monitör tipi** olarak **Elle** seçip kaydedin; ayrıntı sayfasındaki **Çalışıyor** / **Çalışmıyor** düğmeleri (isteğe bağlı açıklamayla) durumu hemen değiştirir. **Çalışmıyor** olay açar ve bildirim gönderir, **Çalışıyor** olayı kapatır. Betikten de değiştirilebilir (tam yetkili API anahtarı, editör ya da yönetici):

```
curl -X POST https://⟦bekci.ornek.com⟧/api/monitors/⟦ID⟧/manual \
  -H "Authorization: Bearer ⟦ANAHTAR⟧" -H "Content-Type: application/json" \
  -d '{"status":"down","msg":"Depo bakımda"}'
```

#### Gelen uyarı (Alertmanager / Grafana) {#gelen-uyari}

Prometheus Alertmanager ya da Grafana'da zaten kurduğunuz uyarıları Bekci'ye webhook ile gönderip tek yerde olay, bildirim, onay ve nöbet akışından geçirmek içindir. Bu tipte Bekci bir şeyi denetlemez, kontrol aralığı yoktur. **Monitör tipi** olarak **Gelen uyarı** seçip kaydedin; ayrıntı sayfasındaki **Bağlantı bilgileri** kartında **Belirteç oluştur** düğmesine basın. Belirteç (`bki_` ile başlar) yalnız bir kez gösterilir; kaybederseniz **Belirteci yenile** ile yenisini alırsınız ve eskisi hemen geçersiz olur. Belirteci yalnız düzenleyici ve yöneticiler oluşturabilir.

Alertmanager için `alertmanager.yml` içine bir alıcı ekleyin (kart aynı örneği adres ve belirteçle doldurulmuş verir):

```yaml
receivers:
  - name: bekci
    webhook_configs:
      - url: https://⟦bekci.ornek.com⟧/api/incoming
        send_resolved: true
        http_config:
          authorization:
            type: Bearer
            credentials: ⟦BELIRTEC⟧
```

Grafana'da **Uyarılar > Kişi noktaları** altında Webhook türünde yeni kişi noktası açın, URL'ye `https://⟦bekci.ornek.com⟧/api/incoming` yazın, isteğe bağlı ayarlarda **Authorization** başlığı türünü Bearer, kimlik bilgisini belirteç yapın ve bildirim ilkesine bağlayın. Başlık eklenemeyen araçlarda belirteç adrese de yazılabilir (`/api/incoming/⟦BELIRTEC⟧`), ama adres günlüklere düşebileceği için başlık önerilir. Elle deneme:

```bash
curl -fsS -X POST https://⟦bekci.ornek.com⟧/api/incoming \
  -H "Authorization: Bearer ⟦BELIRTEC⟧" -H "Content-Type: application/json" \
  -d '{"version":"4","status":"firing","alerts":[{"status":"firing","labels":{"alertname":"DiskDolu","severity":"critical","instance":"db1:9100"},"annotations":{"summary":"db1 diski %95"}}]}'
```

Nasıl çalışır:

- Her uyarı (parmak izi) **ayrı bir olay** açar; aynı uyarı yeniden `firing` gelirse yeni olay ve bildirim olmaz. `resolved` gelince olay kapanır ve düzelme bildirimi gider. Çözülmüş bir uyarı yeniden tetiklenirse yeni olay açılır.
- Olay başlığı `summary` açıklaması, yoksa `alertname`; ileti `description`. Şiddet `severity` etiketinden okunur (yoksa `critical`). Olay ayrıntısındaki **Uyarı ayrıntıları** kartında etiketler, açıklamalar ve kaynak, pano, sessize alma bağlantıları görünür; Bekci bu adreslere istek atmaz.
- **Çalışmıyor sayılan şiddetler** (varsayılan `critical, error, page`) içinde açık uyarı varsa monitör çalışmıyor görünür; yalnız diğer şiddetler açıksa monitör çalışır ama iletide açık uyarı sayısı yazar. Ayrıntı sayfasında **Açık uyarılar** tablosu yer alır.
- **Otomatik kapanma (dk)**: 0 kapalıdır; 30-10080 arası bir değerde bu süre boyunca yeniden `firing` gelmeyen olay "kaynak bildirmedi" kaydıyla kapanır. Değer Alertmanager `repeat_interval` ayarından büyük olmalı, yoksa süren uyarılar kapanıp yeniden açılır.
- **İzinli IP / ağlar** doluysa (en çok 20 adres ya da CIDR) başka adresten gelen istek 404 alır.
- **Sunucu etiketi** (varsayılan `instance`, boş = kapalı): etiket değerinin ana makine kısmı (`web1:9100`, `https://web1.example.com/metrics` -> `web1`, `web1.example.com`) bir sunucu ajanının adıyla ya da bildirdiği host adıyla birebir eşleşirse olay o sunucunun **Olaylar** sekmesinde de görünür. Olay monitörün olayı olarak kalır: onu yalnız monitörü görebilen kullanıcılar görür, sunucu silinse de olay silinmez.
- **Eşleme kuralları** (en çok 20) sırayla denenir, etiketleri uyan ilk kural uygulanır: **Uyarıyı yok say** (olay açılmaz), **Şiddeti değiştir** ya da **Bildirim kanalları** (monitörün kanalları yerine yalnız seçilenler). Değer `~` ile başlarsa düzenli ifadedir ve değerin tamamına uymalıdır (ör. `~db-.*`).
- Bildirim kuralları (gecikme, sessiz saat, yükseltme), onay, susturma, bakım ve monitör bağımlılığı diğer olaylardaki gibi uygulanır. Hatırlatma gönderilmez; tekrar için Alertmanager `repeat_interval` zaten çalışır.
- Sınırlar: istek gövdesi en çok 1 MiB, istekte en çok 500 uyarı, IP başına dakikada 120, monitör başına dakikada 600 istek. Bir monitörde aynı anda en çok 1000 açık uyarı tutulur; fazlası tek bir "kota doldu" olayında toplanır, uyarı sessizce kaybolmaz. Duraklatılmış monitör istekleri kabul eder ama olay açmaz.
- Yanıtlar: başarıda 200 ve açılan/kapanan/güncellenen sayıları; biçim hatası 400 (Alertmanager yeniden denemez), veritabanı sorunu 503 (yeniden dener), yanlış belirteç 404. Eski Grafana uyarı biçimi (`evalMatches`) desteklenmez, birleşik uyarıları (Grafana 9 ve sonrası) kullanın.

**Diğer kaynaklar (alan eşlemesi)**. Zabbix, Sentry, Datadog ya da kendi betiğiniz gibi Alertmanager/Grafana biçiminde göndermeyen kaynaklar için formun gelişmiş ayarlarındaki **Eşleme** alanlarını doldurun; biri doluysa gövde bu yollarla okunur. Yollar nokta ayrımlıdır, sayı dizi indisidir (`data.alerts`, `items.0.title`). **Uyarı listesi yolu** boşsa kök kullanılır: dizi ise her öğe ayrı uyarı, nesne ise tek uyarıdır. **Durum alanı** **Düzeldi değerleri**nden birine eşitse (varsayılan `resolved, ok, recovered, resolve, closed, up, normal, 0`) uyarı kapanır, değilse açılır; durum alanı yoksa her istek açılış sayılır, kapanış için **Otomatik kapanma** kullanılır. **Kimlik alanı** aynı uyarının açılış ve kapanışını eşleştirir (boşsa başlıktan türetilir). Uyarının skaler alanları (`host`, `event.id` gibi) etiket olur; eşleme kuralları ve sunucu etiketi bunlarla çalışır. Zabbix örneği: durum `event.value`, düzeldi değeri `0`, başlık `trigger.name`, kimlik `event.id`, şiddet `event.severity`.

Mobil uygulamada bu tip düzenlenmez; olaylar uygulamada da görünür ve onaylanabilir.

### Yıllık takvim {#yillik-takvim}

Monitör ayrıntı sayfasındaki **Yıllık takvim** kartı son 365 günü haftalara bölünmüş bir ısı haritası olarak gösterir: her kare bir gün, renk o günün çalışma oranıdır (tam %100, %99,9 ve üstü, %99 ile %99,9 arası, %99 altı, veri yok). Karenin üstüne gelince tarih, oran ve başarısız denetim sayısı görünür; başlıkta yıllık oran ve kesintili gün sayısı yazar. Günler sunucunun saat dilimine göre ayrılır. Veri `GET /api/monitors/{id}/series?range=365d` ucundan gelir.

### Monitör bağımlılığı {#bagimlilik}

Bir yönlendirici ya da ana bağlantı düşünce arkasındaki her site için ayrı bildirim almamak için monitör formundaki **Bağımlılık** kartında **Üst monitör** seçin (ör. siteler için yönlendiricinin ping monitörü). Üst monitör çalışmıyorken alt monitörün olayı yine açılır ve olay listesinde görünür, ama bildirimi gönderilmez; olay geçmişine bastırma nedeni yazılır. Üst monitör henüz doğrulanmamış bir hata içindeyse (bekliyor) alt monitörün bildirimi bekletilir. Üst düzelir ama alt hâlâ çalışmıyorsa alt monitörün bildirimi o anda gider; bildirimi gitmemiş bir olayın düzelme bildirimi de gönderilmez. Bir monitör kendisine ya da döngü oluşturacak şekilde bağlanamaz.

## 3. Bildirim kanalı ekleyin {#bildirim}

Bir monitör çalışmadığında haberiniz olsun diye en az bir kanal ekleyin. WhatsApp, Telegram, e-posta, Slack, Discord, Microsoft Teams, Webex, Zulip, DingTalk, WeCom, Feishu/Lark, Threema, ntfy, PagerDuty, Opsgenie, Splunk On-Call, SIGNL4, incident.io, Squadcast, Rootly, Nextcloud Talk, PagerTree, Prometheus Alertmanager, AWS SNS, webhook ve diğerleri dahil 47 kanal vardır. Alertmanager kanalı `/api/v2/alerts` adresine `alertname`, `alertkey`, `severity` ve sizin eklediğiniz etiketlerle uyarı gönderir, düzelince uyarıyı kapatır (`endsAt`); açık uyarı hatırlatmalarla yenilenir, düzelme gelmezse 24 saat sonra kendiliğinden çözülür. incident.io kanalı HTTP uyarı kaynağına (kaynak kimliği + Bearer belirteci) gönderir ve düzelince aynı `deduplication_key` ile kapatır; Nextcloud Talk kanalı `occ talk:bot:install` ile kurulan bot üzerinden gönderir ve her isteği bot sırrıyla HMAC-SHA256 imzalar. Squadcast kanalı hizmetin Incident Webhook adresine gönderir ve aynı `event_id` ile kapatır; Rootly kanalı Bearer belirteciyle Generic Webhook uyarı kaynağına gönderir (`title`, `description` eşlenir; kapatma `external_id` + `status: resolved`).

1. **Bildirimler** sayfasında **Yeni kanal** düğmesine basın.
2. **Tip** listesinden kanalı seçin ve istenen bilgileri girin (ör. Telegram için **Bot token’ı** ve **Sohbet kimliği (chat ID)**).
3. **Test gönder** ile deneyin; test mesajı birkaç saniye içinde gelmelidir.
4. Yeni monitörlerde bu kanal otomatik seçili gelsin diye **Yeni monitörlere varsayılan olarak ekle** kutusunu işaretleyin. Mevcut monitörlerinize de eklemek için **Mevcut tüm monitörlere ekle** kutusunu işaretleyin.
5. **Kaydet** düğmesine basın.

Bildirimler kısa bir başlıkla gelir: kesinti, düzelme (hâlâ çalışmayan konumlar varsa listelenir), kısmi erişim kesintisi, SSL uyarısı, alan adı bitişi (uyarı ya da kritik); e-posta hem HTML hem düz metin içerir. Kayıtlı bir kanala **Örnek bildirimleri gönder** ile her türden birer örnek gönderebilirsiniz. Geçici bir hata (ağ, HTTP 5xx/429) olursa gönderim 5 ve 20 saniye sonra yeniden denenir; sonuç olayın işlem geçmişine yazılır.

**Twilio sesli arama**. Twilio kanalında **Gönderim biçimi** SMS, **Sesli arama** ya da **SMS + sesli arama** olabilir. Aramada alıcı numaralar sırayla aranır ve olay başlığı (notlarıyla, adresler okunmadan) panel diline göre Türkçe ya da İngilizce sesle **Okuma sayısı** kadar (1-3, varsayılan 2) okunur. Arama SMS ile aynı Account SID, Auth token ve gönderen numarayı kullanır; gönderen numaranın Twilio'da ses yeteneği açık olmalıdır ve arama ücreti Twilio hesabınızdan düşer.

**Telegram düğmeleri**. Telegram kanalında **Onayla / 1 sa ertele düğmeleri** açıksa sorun bildirimlerine (kesinti, hatırlatma, sunucu uyarısı, yavaşlama, gelen uyarı) iki satır içi düğme eklenir. Panel botun güncellemelerini kendisi yoklar (getUpdates): genel adres gerekmez, ama botta webhook kurulu olmamalı ve aynı bot başka bir yerde yoklanmamalıdır. Düğmeye basan kişi önce **Hesap > Telegram onayı** kartından kod alır ve bota özel sohbetten `/start <kod>` yazar; kod 10 dakika geçerli ve tek kullanımlıktır. Yalnız bağlı editör ve yöneticiler, görebildikleri olayları onaylayıp erteleyebilir; işlem kaydına kaynak olarak `telegram` yazılır.

**E-postada onay bağlantısı**. E-posta kanalında **Onay bağlantısı** açıksa (varsayılan kapalı) açık olaya ait sorun bildirimlerine "Onayla / 1 sa ertele" bağlantısı eklenir. Bağlantı giriş istemez: açılan sayfa yalnızca olayı gösterir, işlem ancak sayfadaki düğmeye basınca yapılır (e-posta istemcilerinin bağlantı ön taraması olayı onaylamaz). Her bağlantı tek kullanımlıktır ve 24 saat geçerlidir; işlem kaydına `E-posta bağlantısı: <kanal adı>`, olaya onaylayan olarak `E-posta (<kanal adı>)` yazılır. E-postayı alan (ya da kendisine iletilen) herkes kullanabileceğinden bu seçeneği yalnız güvendiğiniz alıcıların olduğu kanallarda açın. Bağlantı panelin genel adresiyle kurulur; `BASE_URL` tanımlı değilse eklenmez ([ortam değişkenleri](/docs/ortam-degiskenleri/)).

**Slack'te onay düğmesi**. Slack kanalında **Onay düğmesi** açıksa aynı bağlantı mesajın altında "Onayla / ertele" düğmesi olarak gelir; düğme onay sayfasını tarayıcıda açar (Slack uygulaması kurmak gerekmez, gelen webhook yeter). Kurallar e-postadakiyle aynıdır; işlem kaydına `Slack bağlantısı: <kanal adı>`, olaya `Slack (<kanal adı>)` yazılır. Kanaldaki herkes kullanabilir.

**Webhook** kanalı JSON gönderir: `event` (`down`, `up`, `reminder`, `location_down`, `location_up`, `cert`, `domain`, `server_alert`, `server_resolved`, `test`), `title`, `text`, `message`, `time`, `downtime_seconds` (düzelmede), `cert_days` (SSL uyarısında), `domain` ve `domain_days` (alan adı uyarısında), `monitor` (`id`, `name`, `type`, `target`, `url`), `incident` (`id`, `url`; olaya bağlı bildirimlerde), `locations` (çok konumlu monitörde çalışmayan konumlar: `name`, `message`) ve `server` (yalnızca sunucu uyarılarında: `id`, `name`, `metric`, `value`, `threshold`, `minutes`). Örnek gövde kanal penceresinde görünür.

### Bildirim kuralları {#bildirim-kurallari}

Kanal penceresinin **Kurallar** bölümü kanalın ne zaman ve neyi alacağını belirler. Varsayılan: tüm olaylar, her saat, gecikmesiz (mevcut kanallar değişmez).

| Kural | Ne yapar |
|---|---|
| **Alınacak olaylar** | İşareti kaldırılan türler (ör. düzelme, hatırlatma, SSL) bu kanala gitmez. ile ayrı seçilir: "yalnızca kesintiyi istiyorum" diyen bir kanal kurabilirsiniz. |
| **Sessiz saatler** | Başlangıç-bitiş (kanalın saat diliminde; `22:00`–`07:00` gibi gece yarısını aşan pencere olabilir). **Yalnızca kritik olanlar geçsin** kipinde kesinti, sunucu uyarısı ve kontrol noktası bildirimleri ile bunların düzelmesi hemen gider; yavaş yanıt, kısmi erişim kesintisi ve SSL uyarısı pencerenin bitimine ertelenir. **Hiçbir bildirim gitmesin** kipinde her şey ertelenir. Ertelenen sorun bildirimi pencere bitince yalnızca sorun hâlâ sürüyorsa gönderilir ("Sessiz saatler bitti" notuyla); hatırlatmalar atılır. |
| **Gecikme** | "Yalnızca N dakika sürerse bildir": kısa kesintilerde (ör. iki dakikalık yeniden başlatma) bildirim gelmez. süre dolunca sorun hâlâ sürüyorsa "Gecikmeli bildirim" notuyla gider; gitmediyse o olayın düzelmesi ve hatırlatmaları da gitmez. |
| **Eskalasyon** | "N dakikadır süren her olayı buraya da bildir": kanal monitöre ya da sunucuya bağlı olmasa da bu kadar dakikadır açık kalan her kesinti, sunucu uyarısı ve kontrol noktası kesintisi "Eskalasyon" notuyla gelir; olay kapanınca de gelir. Nöbetçi yöneticinin kanalı için uygundur. |
| **Toplu kesinti özeti** | "Toplu kesinti özeti (sn)", 0 = kapalı, en çok 600: ilk kesinti bildirimi bu kadar saniye bekler; bu sürede başka izleyiciler de düşerse hepsi tek iletide gider ("5 izleyici çalışmıyor" ve her biri için neden). Düzelmeler de aynı şekilde toplanır; pencerede tek bildirim kaldıysa olağan ileti gider. Yalnız izleyici kesinti/düzelme bildirimleri toplanır (sunucu uyarısı, sertifika, hatırlatma, eskalasyon hemen gider); her olayın geçmişine ayrı kayıt düşer. Gecikme ve sessiz saat kuralları önce uygulanır. |
| **Hız sınırı** | "Hız sınırı (saatte ileti)", 0 = kapalı, en çok 1000: bir saatlik pencerede kanala en çok bu kadar ileti gider (toplu özet tek ileti sayılır). Fazlası gönderilmez; olay geçmişinde "kanalın saatlik hız sınırı doldu" olarak görünür ve yeniden denenmez. Sınıra ulaşınca kanala tek "Bildirim hız sınırına ulaşıldı" uyarısı gider (pencerenin bittiği saatle). Sayaç bellekte tutulur, panel yeniden başlayınca sıfırlanır; nöbet kanalları ve örnek bildirimler sınırın dışındadır. |
| **Bildirim dili** | Kanal başına dil (ayarlardaki genel dili geçersiz kılar); test ve örnek bildirimleri de bu dilde gider. |

Atlanan ve ertelenen bildirimler nedeniyle birlikte olayın **işlem geçmişine** yazılır ("kanal bu olay türünü almıyor", "sessiz saatler", "gecikme kuralı"…). Ertelenmiş bildirimler veritabanında bekler; uygulama yeniden başlasa da kaybolmaz. **Test gönder** ve **Örnek bildirimleri gönder** kurallardan etkilenmez.

### Olayı onaylama ve susturma {#olay-onay}

Kesinti sürerken hatırlatmaları kesmek için monitörü durdurmanız gerekmez. Olay sayfasındaki **Onayla** düğmesi ("haberim var, üzerinde çalışıyorum"; isteğe bağlı not) olayı onaylar: o olay için **hatırlatma bildirimi ve eskalasyon gitmez**, olay kapanınca düzelme bildirimi yine gider. **Sustur** aynı şeyi seçtiğiniz süre için yapar (30 dakika – 7 gün); süre dolunca hatırlatma ve eskalasyon kendiliğinden devam eder. Onayı ve susturmayı aynı düğmelerle geri alabilirsiniz. Onaylayan, saat ve not olay listesinde, olay sayfasında ve işlem geçmişinde görünür; işlem kaydına da yazılır. Gecikme kuralı ya da sessiz saat yüzünden kuyrukta bekleyen **ilk** sorun bildirimi onaydan etkilenmez (onay "beni tekrar rahatsız etme" demektir, ilk uyarıyı susturmak değil).

Bir kanalın onayları da almasını istiyorsanız (ör. nöbet aracına "biri baktı" bilgisi gitsin) kanal kurallarında **Olay onayı** türünü seçin; bu tür yalnızca açıkça seçilen kanallara gider, süzgeçsiz kanallar almaz. Webhook'ta `event: "acked"` ve `ack: { by, note }` alanlarıyla gelir.

### Olayları birleştirme {#olay-birlestirme}

Aynı arıza birden çok izleyiciyi düşürdüğünde (ör. bir sunucudaki beş site) olayları tek olay altında toplayabilirsiniz. **Olaylar** sayfasında **Seç** ile seçim kipine geçin, ilgili olayları işaretleyin ve **Birleştir**'e basın; açılan pencerede **Ana olay**ı seçin. Seçilen olaylar ana olaya bağlanır; listede ana olayın altında katlanır (**+N bağlı**), ana olayın sayfasında **Bağlı olaylar** kartında görünür, bağlı olayın sayfasında da hangi olaya bağlı olduğu yazar.

- **Onay ve susturma:** ana olayı onaylamak ya da susturmak bağlı açık olaylara da uygulanır; hatırlatma ve eskalasyon hepsinde durur. Birleştirme anında ana olay zaten onaylıysa bağlanan olaylar da onaylı olur.
- **Bildirim:** birleştirme anında kanallara ileti gitmez; daha önce giden bildirimler geri alınmaz. Bağlı olay düzelince olağan "düzeldi" bildirimi gider.
- **Süreler:** her olay kendi başlangıç, bitiş ve nedenini korur; kesinti süreleri ve çalışma süresi yüzdesi değişmez. Pro SLA raporunda bağlı olaylar kesinti süresine katılır, ana olay da raporda olduğu sürece **olay sayısına** ayrıca katılmaz.
- **Kurallar:** yalnız tek düzey bağlantı vardır (bağlı bir olay ana olay olamaz, ana olay başka olaya bağlanamaz); elle açılan olay yalnız ana olay olabilir; tek seferde en çok 100 olay. Birleştirme editör ve yöneticilere açıktır, yalnız görebildiğiniz olaylar seçilebilir.
- **Ayırma:** **Bağlı olaylar** kartındaki **Ayır** bağlantıyı kaldırır; olay onaylıysa onaylı kalır. Birleştirme ve ayırma olay geçmişine ve işlem kaydına yazılır.

API: `POST /api/incidents/merge` (`{"parent_id": 12, "ids": [13, 14]}`), `POST /api/incidents/{id}/unmerge`, `GET /api/incidents/{id}/children`.

### Olay istatistikleri {#olay-istatistik}

**Olaylar** sayfasının üstündeki şerit, listedeki süzgece (tür, arama, izleyici, tarih aralığı) uyan olayların özetini gösterir: **toplam**, **süren**, **MTTA** (olay başından ilk onaya kadar geçen ortalama süre; yalnız onaylanan olaylar) ve **MTTR** (olay başından kapanışa kadar geçen ortalama süre; yalnız kapanan olaylar) ile en çok olay çıkaran beş izleyici ve toplam kesinti süreleri. Tarih aralığı seçilmezse son 30 günde başlayan olaylar sayılır. Birleştirilmiş olaylar ana olayda bir kez sayılır. Başlıktaki **N olay devam ediyor** rozeti ise 30 günle sınırlı değildir: süzgece (seçildiyse tarih aralığı dahil) uyan tüm süren olayları sayar.

API: `GET /api/incidents/stats` (liste ile aynı süzgeç parametreleri: `kind`, `open`, `monitor_id`, `server_id`, `from`, `to`, `q`).

### Olay iç notları ve olay sonrası {#olay-notlari}

Olay sayfasındaki **İç notlar** kartı ekip içi kayıt içindir ("ne denendi, kim bakıyor, sonraki adım"). Notları yalnızca editör ve yöneticiler görür ve yazar; durum sayfasına, bildirimlere ve RSS akışına çıkmaz. Not en çok 5000 karakterdir; yazan kişi ya da bir yönetici silebilir.

**Olay sonrası** kartına kök neden, etki ve önlemleri yazın. Basit Markdown desteklenir (`#`, `##`, `###` başlıklar, `-`/`*`/`1.` maddeler, paragraflar; HTML ve bağlantı işlenmez), en çok 20000 karakter. Kaydedilen metin taslaktır; **Durum sayfasında yayınla** işaretlenirse olayın göründüğü durum sayfalarında olayın altında açılır bir **Olay sonrası raporu** bölümü olarak görünür. İzleyici hesapları yalnızca yayınlanmış metni görür. Metni boşaltıp kaydederseniz kayıt silinir. Not ve olay sonrası değişiklikleri işlem kaydına yazılır.

### Bildirim yollarım {#bildirim-yollarim}

**Ayarlar → Hesabım → Bildirim yollarım** size ulaşmak için sırayla denenecek yolları belirler: iOS uygulaması, tarayıcı bildirimi, e-posta (hesabınızda adres olmalı) ya da bir bildirim kanalı. En çok 5 adım eklenir, her adımın gecikmesi 0-60 dakikadır ve önceki adımdan küçük olamaz; aynı yöntem iki kez seçilemez (ör. önce iOS uygulaması hemen, 5 dakika sonra e-posta). Bu sırayı nöbet çizelgesi (Pro) kullanır: olay sizi bu adımlarla arar, olay onaylanınca sonraki adımlar gönderilmez. **Kendime deneme gönder** kayıtlı adımların her birine gecikmesiz bir deneme bildirimi gönderir ve adım başına sonucu gösterir (kanal kurallarından geçmez, dakikada test sınırı vardır). Yöneticiler kullanıcıların yollarını görebilir ama değiştiremez.

> [!CHECK]
> Test bildirimi kanalınıza ulaştı ve kanal **Bildirimler** listesinde görünüyor. Bir monitörün kanallarını monitörün düzenleme sayfasından da değiştirebilirsiniz.

## 4. Durum sayfası oluşturun (isteğe bağlı) {#durum-sayfasi}

Durum sayfası, müşterilerinize servislerinizin durumunu, planlı bakımları ve geçmiş olayları gösteren herkese açık bir sayfadır.

1. **Durum sayfaları** bölümünde **Yeni sayfa** düğmesine basın.
2. **Başlık** yazın (ör. “Acme Servis Durumu”) ve **Adres (kısa ad)** alanına küçük harf, rakam ve tireden oluşan bir ad verin (ör. `acme`).
3. **Gruplar ve monitörler** bölümünde bir grup adı yazın (ör. “Web siteleri”) ve **Monitör ekle** ile monitörlerinizi seçin.
4. **Yayında** anahtarını açın. İsterseniz **Sayfa şifresi** ile sayfayı şifreleyebilirsiniz.
5. **Sayfayı oluştur** düğmesine basın.

> [!CHECK]
> Sayfanız `https://⟦bekci.ornek.com⟧/durum/⟦acme⟧` adresinde açılır. Giriş yapmamış bir tarayıcıda (ör. gizli pencerede) açıp deneyin.

**Yalnız panel kullanıcıları:** sayfa düzenleyicisindeki **Yalnız panel kullanıcıları** anahtarı açıksa sayfayı yalnızca panele giriş yapmış kullanıcılar görür; giriş yapmamış ziyaretçi kilit ekranında **Panel hesabıyla giriş yap** bağlantısını görür ve girişten sonra sayfaya geri döner. Panelin giriş kuralları (2FA zorunluluğu, giriş IP izin listesi, oturum zaman aşımı) burada da geçerlidir. Sayfaya şifre de koyarsanız şifreyi bilen ziyaretçi de açabilir (ikisinden biri yeterli). Bu kipte gömme bileşen, rozet, bakım takvimi (.ics) ve Statuspage uyumlu JSON kapanır; RSS yalnızca sayfayı açabilen kullanıcıya verilir. Oturum çerezi panelin adresine bağlı olduğundan özel alan adında çalışmaz; sayfayı `/durum/<kısa ad>` adresinden paylaşın.

Sayfayı `durum.ornek.com` gibi ayrı bir alan adından yayınlamak için sayfanın **Özel alan adı** alanını kullanın; alan adının DNS kaydı sunucunuzu göstermelidir. Caddy'li kurulumda HTTPS sertifikası otomatik alınır, Caddy'ye dokunmanız gerekmez; alanın altındaki rozet **Etkin** olunca hazırdır ([ayrıntı](/docs/kurulum/caddy/#durum-alan-adi)). Coolify ya da başka bir vekil kullanıyorsanız alan adını vekile de eklemeniz gerekir ([Caddy kullanmıyorsanız](/docs/kurulum/caddy/#durum-alan-adi-vekil)).

**Pencereler:** **Uptime pencereleri** ile her monitör satırında hangi yüzdelerin yazılacağını seçin (24 saat, 7, 30, 90 gün; birden fazlası seçilirse yan yana gösterilir, hiçbiri seçili değilse çubuk görünümüne göre tek pencere). **Olay penceresi** (7/14/30/90 gün) "Son olaylar" bölümünün ve RSS akışının kaç günlük geçmişi göstereceğini belirler. Bu pencereden eski olaylar için sayfanın altındaki **Olay geçmişi** bağlantısı `/durum/<ad>/gecmis` arşivini açar: olaylar ay ay listelenir (önceki/sonraki ay düğmeleri, ay başına en çok 500 olay); sayfanın şifre ve "yalnız panel kullanıcıları" kuralları burada da geçerlidir, olaylar bölümü kapalı sayfada arşiv de yoktur. Aynı veri `GET /api/public/pages/<ad>/history?month=YYYY-MM` ile alınabilir.

**Elle açılan olaylar ve güncellemeler:** Otomatik tespit edilmeyen bir sorunu (ör. ödeme sağlayıcısında yavaşlama) **Olaylar → Olay aç** ile duyurabilirsiniz: durum sayfası, başlık, önem (küçük/büyük/kritik), etkilenen monitörler ve ilk açıklama. Olay sayfada başlığı, önemi ve aşamasıyla görünür; **Güncelleme yaz** ile aşama (İnceleniyor → Neden bulundu → İzleniyor → Çözüldü) ve metin eklersiniz, her güncelleme sayfada ve RSS akışında ayrı kayıt olur; **Çözüldü** aşaması olayı kapatır. Otomatik açılan olaylara da güncelleme yazabilirsiniz ("nedeni bulduk, düzeltiyoruz"); onların kapanışını monitör belirler. İzleyici ve müşteri hesapları olayları yalnızca okur.

**Planlı bakım bloğu:** Sayfadaki monitörleri etkileyen (ya da tüm monitörleri kapsayan) etkin bakım pencereleri — süren ve 7 gün içinde başlayacak olanlar — sayfanın **Planlı bakım** bölümünde ve RSS akışında görünür. Bölümün yeri ve görünürlüğü **Dizilim → Bölümler** listesinden ayarlanır; pencere yoksa bölüm çizilmez.

**Duyurular:** Sayfa düzenleyicisinin altındaki **Duyurular** kartından planlı bakım ya da bilgi notu ekleyin. Duyuru eklerken **Diğer sayfalara da ekle** ile aynı duyurunun kopyasını seçtiğiniz sayfalara ya da tüm sayfalara tek seferde bırakabilirsiniz; kopyalar sonradan her sayfada ayrı düzenlenir.

**Özel CSS:** Sayfa düzenleyicisinin **Görünüm** kartındaki **Özel CSS** alanıyla herkese açık sayfanın görünümünü değiştirebilirsiniz (renk, yazı tipi boyutu, boşluk). Sayfanın kök öğesi `.sv`'dir; kurallarınızı bunun altına yazın (ör. `.sv { --accent: #0a7f5a }`). En çok 20 KB; `@import`, dış adresli `url(https://…)` ve HTML kaydedilmez (yalnızca `data:` ve sayfanın kendi adresleri), sayfa güvenlik politikası da dış kaynağı zaten engeller. Düzenleyicideki önizleme CSS'i yalnızca sayfa alanına uygular. Alanı boşaltıp kaydederseniz özel CSS kaldırılır.

**Ziyaretçi analitiği:** **Görünüm** kartındaki **Ziyaretçi analitiği** alanından Plausible, Umami ya da Google Analytics 4 seçip site alan adını, web sitesi kimliğini ya da `G-` ile başlayan ölçüm kimliğini girin. Plausible ve Umami'yi kendiniz barındırıyorsanız **Kendi sunucunuz** alanına kökünü yazın (ör. `https://istatistik.ornek.com`, yolsuz); boşsa sağlayıcının bulutu kullanılır. Betik yalnızca herkese açık sayfada (ve özel alan adında) yüklenir; sayfanın güvenlik politikası yalnızca o sayfa için ve yalnızca seçilen sağlayıcının adreslerine açılır. Yönetim paneli ve düzenleyici önizlemesi etkilenmez. Serbest betik eklenemez. Ziyaretçileri bilgilendirmek (çerez/gizlilik metni) sayfa sahibine düşer; Plausible ve Umami çerez kullanmaz.

**Arama motorlarından gizle:** sayfa düzenleyicisindeki **Arama motorlarından gizle** anahtarı açıksa sayfa ve sayfa verisi `X-Robots-Tag: noindex, nofollow` başlığıyla, sayfa ayrıca `<meta name="robots">` etiketiyle döner; Google ve benzerleri sayfayı arama sonuçlarında göstermez. Varsayılan kapalıdır. Bu bir erişim kısıtı değildir: bağlantıyı bilen yine açabilir; erişimi kısıtlamak için **Sayfa şifresi** ya da **Yalnız panel kullanıcıları** seçeneğini kullanın.

### E-posta aboneliği {#abonelik}

Ziyaretçiler sayfanızdaki **Abone ol** düğmesiyle kesinti, çözüm, bakım ve duyuruları e-postayla alabilir.

**Açmak için:** önce bir SMTP e-posta kanalı kurup **Ayarlar → Giriş ve SSO → Sistem e-postası** altında seçin ([ayrıntı](/docs/giris-ve-sso/#sifremi-unuttum)); abone e-postaları bu kanalla gider. Sonra sayfa düzenleyicisinde **Güncellemelere abone olma** anahtarını açın. Sistem e-postası yoksa anahtarın altında uyarı görünür ve sayfada düğme çıkmaz. Düğme yalnızca yayındaki sayfada görünür; şifreli sayfada ziyaretçi önce şifreyi girmelidir.

**Abone olma ve onay:** ziyaretçi e-posta adresini yazar; sayfada birden çok grup varsa yalnızca ilgilendiği grupları da seçebilir (hiçbiri seçilmezse tüm sayfa). Adrese onay bağlantısı gider; bağlantı 24 saat geçerlidir ve tek kullanımlıktır. Onaylanmadan hiçbir bildirim gönderilmez; 7 gün içinde onaylanmayan kayıtlar kendiliğinden silinir. Aynı adrese iki onay e-postası arasında en az 10 dakika beklenir. Kötüye kullanıma karşı bir IP adresi 15 dakikada en çok 5 abonelik isteği gönderebilir.

**Ne gönderilir:** sayfadaki monitörlerin kesinti ve düzelmeleri, elle açılan olayların açılışı ve çözülmesi, sayfayı etkileyen planlı bakımlar ve duyurular. Güncellemeler 60 saniyelik pencerede tek e-postada birleşir (kısa süren kesinti ile düzelmesi aynı e-postaya düşer); bir aboneye saatte en çok 6 e-posta gider. E-posta, abonenin kayıt olduğu dilde (Türkçe ya da İngilizce) yazılır.

**Bakım hatırlatması:** sayfa düzenleyicisindeki **Bakım hatırlatması** seçimi (hatırlatma yok ya da 1-168 saat önce; yeni ve mevcut sayfalarda 24 saat) planlı bakım başlamadan o kadar önce abonelere hatırlatma gönderir; bakım başlayınca ve bitince de birer ileti gider. Tekrarlı bakımda her tekrar için ayrı gönderilir. Hatırlatma anından sonra oluşturulan bakım için hatırlatma gitmez (yalnızca başladı/bitti); 15 dakikadan fazla geç kalan ileti atlanır, panel yeniden başlasa da aynı ileti ikinci kez gitmez. Webhook ve Slack aboneleri de aynı iletileri alır.

**Grup seçimi:** grup seçen abone yalnızca o gruplardaki monitörlerin kesinti ve düzelmelerini alır. Bakımlar, duyurular ve elle açılan olaylar her aboneye gider. Seçilen grubun adı sonradan değiştirilir ya da grup silinirse abone tüm sayfanın bildirimini almaya başlar.

**Tercihler ve çıkış:** her bildirim e-postasının altında **Abonelikten çık** bağlantısı vardır ve aboneliği hemen bitirir. Sayfada seçilebilir grup varsa yanında **Hangi grupların bildirimini alacağınızı değiştirin** bağlantısı da bulunur; sayfanın abonelik panelini açar ve abone grup seçimini buradan değiştirir. E-postalar `List-Unsubscribe` ve `List-Unsubscribe-Post` (tek tıkla çıkış, RFC 8058) başlıklarını taşır; Gmail ve Outlook'un kendi "abonelikten çık" düğmesi doğrudan çalışır. Bağlantılar e-postanın gönderilmesinden sonra 60 gün geçerlidir; abone silinirse eski bağlantıların hepsi geçersiz olur.

**CSV ile içe aktarma:** **Aboneler** kartındaki **CSV içe aktar** ile başka bir hizmetten ya da listeden adres taşıyabilirsiniz (editör ve yönetici; sayfa yayında, abonelik açık ve sistem e-postası seçili olmalı). Her satırda bir adres; `email` başlıklı sütun varsa o, yoksa ilk sütun okunur, `,` ve `;` ayraçları kabul edilir. Bir seferde en çok 1000 adres; kayıtlı adresler atlanır, mevcut abonelere dokunulmaz, geçersiz adresler sonuçta listelenir. Varsayılan olarak her yeni adres onay bekleyen abone olarak eklenir ve sayfanın onay e-postasını alır (e-postalar 300 ms arayla gider); onaylamayan bildirim almaz ve 7 gün sonra silinir. Yalnızca yönetici **Bu adresler önceden açık rıza verdi** kutusunu işaretleyebilir: adresler e-posta gönderilmeden onaylı eklenir. Bu seçim, rızanın sizde kayıtlı olduğunu beyan etmektir; kip ve sayılar işlem kaydına yazılır.

**Aboneleri yönetme:** sayfa düzenleyicisindeki **Aboneler** kartı onaylı ve onay bekleyen adresleri, kayıt/onay tarihini ve abonenin seçtiği grupları gösterir. Buradan bir aboneyi silebilir ya da listeyi **CSV indir** ile dışa aktarabilirsiniz (editör ve yönetici). Sayfa silinince aboneleri de silinir. Yedekte ne taşındığı için [Güncelleme ve yedek](/docs/guncelleme-yedek/) sayfasına bakın.

> [!NOTE]
> Abone adresleri kişisel veridir. Ziyaretçiyi bilgilendirmek (aydınlatma metni) sayfa sahibine düşer; Bekci abone olmayı onay e-postasıyla tamamlar (çift onay); tek istisna, yöneticinin rızası kayıtlı listeyi CSV ile onaylı içe aktarmasıdır.

### Etiket tabanlı kurallar {#etiket-kurallari}

Yüzlerce monitörde "müşteri = X" olanlar aynı kanala gitsin, aynı durum sayfasında görünsün ve o müşterinin hesabına düşsün istiyorsanız monitörleri **etiketleyin** (Ayarlar → Etiketler; monitör formunda etiket ve isteğe bağlı değer) ve etiketi kural olarak kullanın. Üç yerde çalışır:

| Nerede | Nasıl | Ne olur |
|---|---|---|
| **Bildirim kanalı** | Kanal penceresinde **Etikete göre bağla**: etiket ve isteğe bağlı değer (boş = etiketin her değeri) | O etiketi taşıyan her monitör (sonradan etiketlenenler dahil) kanalı kendiliğinden kullanır. Monitör formunda bu kanal "etiketle bağlı" olarak işaretli ve kilitli görünür. |
| **Durum sayfası grubu** | Grup başlığının altındaki **Etikete bağla** | Grup, etiketi taşıyan monitörlerle ada göre dolar (açıkça eklediğiniz monitörler önce, kendi adlarıyla). Sayfanın başka bir grubunda açıkça listelenen monitör etiketle ikinci kez eklenmez. |
| **Müşteri (kısıtlı izleyici)** | Kullanıcı formunda **Etikete göre görebileceği monitörler** | Kullanıcı, seçtiğiniz monitörlere ek olarak o etiketi taşıyan monitörleri görür; etiketi alan yeni monitör anında hesabına düşer. |

**Öncelik kuralı:** etiket kuralları her zaman **birleşim** olarak uygulanır. Açık seçimler (monitör formundaki kanallar, kullanıcıya seçilen monitörler, gruba eklenen monitörler) hiçbir zaman etiketle silinmez ya da daraltılmaz; etiket yalnızca ekler. Etiket silinirse ona bağlı kurallar da silinir, açık seçimler kalır. Kurallar yedek dosyasında etiket adıyla saklanır ve geri yüklemede yeniden bağlanır.

## 5. Dil ayarları {#dil}

Bekci'nin arayüzü Türkçe ve İngilizcedir. Üç ayrı dil ayarı vardır:

| Ne | Nereden | Kimi etkiler |
|---|---|---|
| Arayüz dili | **Ayarlar → Hesabım → Dil → Arayüz dili** (giriş ekranında da dil seçici var) | Yalnızca sizin hesabınızı; giriş yaptığınız her cihazda geçerlidir |
| Durum sayfası dili | Durum sayfası düzenleyicisinde **Sayfa dili** | O sayfanın ziyaretçilerini (durum metinleri, tarihler, süreler) |
| Bildirim dili | **Ayarlar → Genel → Bildirim dili** | Tüm kanallara giden bildirim mesajlarını |

**Çok dilli durum sayfası:** düzenleyicideki **English metinleri** (sayfa dili İngilizceyse **Türkçe metinleri**) kartına başlık, açıklama ve alt bilgi yazarsanız, tarayıcısı o dilde olan ziyaretçi sayfayı o dilde ve bu metinlerle görür; alt bilgide **Türkçe / English** bağlantıları çıkar (`?lang=en` ile de seçilebilir). Aynı kartta **Grup adları** altında her grubun o dildeki adını da yazabilirsiniz. Boş bıraktığınız alan sayfanın kendi metnini kullanır. Duyuru formundaki **English metni** bölümüne duyurunun o dildeki başlık ve metnini yazabilirsiniz. Bu ayarlar yedekle birlikte taşınır. İzleyici adları, planlı bakımlar ve olay güncellemeleri çevrilmez.

**Tema:** panel varsayılan olarak cihazınızın açık/koyu ayarını izler. **Ayarlar → Hesabım → Tema** ile açık ya da koyu temayı sabitleyebilir, kenar çubuğundaki (telefonda **Daha fazla** menüsündeki) güneş/ay düğmesiyle anında değiştirebilirsiniz; tercih hesabınızda saklanır. Herkese açık durum sayfaları ziyaretçinin cihaz ayarını izler, panel temasından etkilenmez.

## 6. Telefonunuza ekleyin {#telefon}

Bekci'yi telefonunuza bir uygulama gibi ekleyebilirsiniz; mağazadan bir şey indirmeniz gerekmez:

- **iPhone ve iPad:** Paneli **Safari** ile açın → **Paylaş** düğmesi → **Ana Ekrana Ekle**.
- **Android:** Paneli **Chrome** ile açın → sağ üstteki menü → **Uygulamayı yükle** (bazı sürümlerde **Ana ekrana ekle**).

Ana ekrandaki simgeden açıldığında tam ekran çalışır ve canlı güncellenir. Android'de **Uygulamayı yükle** seçeneği yalnızca panel HTTPS ile açıldığında görünür; `http://SUNUCU-IP:8080` gibi bir adreste görünmez.

### Tarayıcı bildirimleri (Web Push) {#web-push}

Üçüncü bir uygulama kurmadan telefonunuza ya da bilgisayarınıza kesinti bildirimi alabilirsiniz:

1. **Bildirimler → Yeni kanal → Tarayıcı bildirimi (Web Push)** ile bir kanal açın ve monitörlerine bağlayın. **Kullanıcılar** alanı boşsa cihaz kaydetmiş herkese gider; virgülle ayrılmış kullanıcı adları yazarsanız yalnızca onlara. Diğer kanallar gibi [bildirim kuralları](#bildirim-kurallari) (olay süzgeci, sessiz saatler, gecikme, eskalasyon) burada da geçerlidir.
2. Her kullanıcı **Ayarlar → Hesabım → Tarayıcı bildirimleri → Bu cihazda aç** der ve tarayıcının izin sorusunu onaylar; **Test gönder** ile dener. Birden çok cihaz kaydedilebilir (en fazla 10); listeden kaldırılır.

Bildirim, uygulama kapalıyken de gelir; tıklanınca ilgili olay sayfası açılır. Müşteri (kısıtlı) hesaplar yalnızca görebildikleri monitörlerin bildirimini alır. Sunucu, VAPID anahtar çiftini ilk ihtiyaçta üretip veritabanında (`settings` tablosu, `vapid` satırı) saklar; anahtar değişirse eski abonelikler çalışmaz, panel bunu cihazda gösterir ve bildirim o cihazda yeniden açılır; push servisinin "abonelik yok" (404/410) dediği cihazlar listeden kendiliğinden düşer. İçerik push servisine şifreli gider (RFC 8291); Google/Apple/Mozilla sunucuları metni okuyamaz.

Sınırlamalar: panel **HTTPS** ile açılmalı. **iPhone ve iPad**'de (iOS 16.4+) bildirimler yalnızca ana ekrana eklenen uygulamada çalışır; Safari sekmesinde çalışmaz — önce **Ana Ekrana Ekle**, sonra uygulamayı açıp bildirimleri açın. Android Chrome, masaüstü Chrome/Edge/Firefox ve macOS Safari 16+ doğrudan destekler. Tarayıcı "rahatsız etme" kipindeyse ya da pil tasarrufu arka plan bağlantısını kesiyorsa bildirim gecikebilir.

## TV / duvar ekranı {#tv}

Ofis ya da NOC ekranı için **İzleyiciler** sayfasının başlığındaki **TV ekranı** düğmesi (adres `#/tv`) kenar çubuğusuz, kendini canlı güncelleyen bir pano açar. Üstte genel durum cümlesi, sayaçlar ve saat; altında sorunlu izleyiciler büyük kartlarda (en yeni kesinti önce), geri kalanı sıkı ızgarada durur.

- **Tek etiket:** `#/tv?tag=<etiket kimliği>` panoyu bir etikete daraltır (ör. yalnız müşteri ya da ekip izleyicileri).
- **Otomatik sayfa çevirme:** Pano ekrana sığmıyorsa 12 saniyede bir bir ekran aşağı iner, sonda başa döner. Dokunma, fare tekerleği ya da tuşa basma bunu 60 saniye durdurur; `?scroll=0` tamamen kapatır (`#/tv?tag=3&scroll=0` gibi birleştirilebilir).
- **Ekran kararmaz:** Tarayıcı destekliyorsa (Wake Lock) ekran açık tutulur; sağ üstteki düğme tam ekrana geçirir.

Panoyu açık tutmak için salt görüntüleme yetkili (izleyici rolünde) ayrı bir kullanıcıyla giriş yapmanız önerilir.

## Canlı topoloji {#topoloji}

**Canlı topoloji** Pro özelliğidir (lisans; eski **#/topology** bağlantısı Pro sayfasına gider, lisans yoksa sayfa kilitli görünür). Ücretsiz sürümde kontrol noktaları arasındaki bağlantı matrisi ve şeması **Ayarlar > Kontrol noktaları** sayfasında kalır.

**Canlı topoloji** sayfası monitörleri, kontrol noktalarını, sunucuları ve bildirim kanallarını tek ekranda gösterir. Sayfa canlı akışla güncellenir; akış koparsa kısa aralıklarla yoklamaya geçer.

- **Sorun çizelgesi:** Üstte o an sorunlu olan öğeleri görürsünüz.
- **İlişki:** Bir sunucuya, noktaya, kanala ya da monitöre tıklayın. Yalnız ilişkili olanlar kalır, bağlantılar çizgiyle gösterilir ve ayrıntı şeridi açılır.
- **Arama ve süzme:** Arama kutusu dört sütunda birden arar; **Yalnız sorunlular** gerisini gizler.
- **Gruplama:** Rol, konum, müşteri, bölge, sağlayıcı, etiket ya da türe göre gruplayabilirsiniz. Değer girilmemiş öğeler **Belirtilmemiş** grubunda toplanır.
- **Kanal teslimi:** Kanal satırlarında son gönderim, son hata ve saatlik gönderim sayısı görünür.

Rol, bölge, sağlayıcı ve kod alanlarını kontrol noktası ve sunucu ayarlarından doldurursunuz. İzleyici rolündeki hesaplar etiketleri ve bildirim kanallarını görmez. Müşteri hesapları yalnız kendilerine atanan kayıtları görür.

### Monitörün çalıştığı sunucu {#calistigi-sunucu}

Monitör formundaki **Çalıştığı sunucu** alanı isteğe bağlıdır. Monitörü topolojide bir sunucuya bağlar; denetimi etkilemez. Hedef, kayıtlı bir sunucunun IP adresi, ana makine adı, adı ya da DNS kaydıyla eşleşirse form öneri gösterir. **Bu sunucuyu seç** ile kabul edene ve kaydedene kadar bağ oluşmaz.

## Sonra ne yapabilirsiniz? {#sonra}

- **Sunucularınızı izleyin:** CPU, RAM, disk ve ağ ölçümleri için [sunucu ajanını kurun](/docs/sunucu-ajani/).
- **Başka konumlardan kontrol edin:** Monitörlerinizi başka bir şehirden ya da ağdan da kontrol etmek için bir [kontrol noktası](/docs/sunucu-ajani/#kontrol-noktasi) ekleyin.
- **Ekibinizi ekleyin:** **Ayarlar → Kullanıcılar** bölümünden **Yönetici**, **Editör** ya da **İzleyici** rolünde hesaplar açın; müşterileriniz için yalnızca kendilerine atanan monitörleri gören hesaplar oluşturabilirsiniz.
- **Planlı bakımlarda bildirimleri susturun:** **Bakım** bölümü.
- **Başka bir servisten taşıyın:** **Ayarlar → Yedekle / Geri yükle** bölümünden başka bir izleme aracından yedeğinizi ya da hesabınızı içe aktarın.
- **Çok sayıda monitörü toplu ekleyin:** **Ayarlar → Yedekle / Geri yükle → Toplu monitör (CSV)** bölümünden monitörleri CSV olarak indirip hesap tablosunda düzenleyebilir ya da CSV ile toplu ekleyebilirsiniz. Sütunlar `name, type, target, interval, timeout, tags, active, description`; etiketler `ad` ya da `ad=değer` biçiminde, `;` ile ayrılır. CSV ile `http`, `tcp` (hedef `ana-makine:port`), `ping`, `dns`, `tlscert` ve `push` türleri eklenir; aynı ad ve hedefli monitör atlanır, hatalı satırlar önizlemede gösterilir. Bildirim kanalları ve gelişmiş ayarlar CSV'ye girmez (tam taşıma için JSON yedeği).
- **Yedeklemeyi ayarlayın:** [Güncelleme, yedek ve geri dönüş](/docs/guncelleme-yedek/).
- **Prometheus/Grafana'ya bağlayın:** `GET /metrics` ucu monitör durumu, yanıt süresi ve uptime ile sunucu ajanlarının CPU, RAM, disk ve ağ ölçümlerini verir ([metrik listesi](/docs/entegrasyonlar/#prometheus)). **Ayarlar → API anahtarları** bölümünden bir anahtar alın ve `Authorization: Bearer upk_…` başlığıyla ya da Basic kimlikle (kullanıcı `metrics`, şifre anahtar) çağırın; anahtarın izleyici yetkisi yeter.
