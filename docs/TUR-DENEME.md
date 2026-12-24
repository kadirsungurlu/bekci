# Gerçek serviste denenen izleyici türleri

Kaynak: `internal/check/deneysel.go` (deneysel liste). Bir tür gerçek servise karşı
denenince satırı buraya eklenir ve deneysel listeden çıkarılır; `TestDeneyselListe`
ikisinin tutarlılığını denetler. v1.10.0 ile gelen 16 temel tür (http, tcp, ping, dns,
tlscert, docker, grpc, mongodb, mqtt, mssql, mysql, postgres, redis, smtp, snmp, websocket)
, genel `http_steps` ve servise bağlı olmayan iç türler (`group`, `incoming`, `manual`, `push`) bu tabloda değil, kararlı sayılır.

Deneme ölçütü (SAĞLAM-4): servis çalışırken başarılı, servis durunca düşer, yanlış parola
ayrı ileti, gerçek hata durumu (alarm, kırmızı küme, ölü düğüm vb.) düşer.

| Tür | Servis ve sürüm | Tarih | Sonuç | Kanıt |
|---|---|---|---|---|
| `dnsfilter` | AdGuard Home v1.0.2, Pi-hole v6 | 2026-12-17 | geçti: açık/kapalı/yanlış parola; oturum kapatma ölçüldü | ÜRÜN-223, gelistirme de5a238 |
| `ct` | crt.sh (canlı servis, kadir.app) | 2026-12-16 | geçti: 10 sertifika up; crt.sh 502/404 için yeniden deneme | ÜRÜN-38, gelistirme 7bbe879 + ebb2863 |
| `pgbouncer` | PgBouncer 1.26.2 | 2026-12-18 | geçti: SHOW POOLS, bekleyen istemci sınırı | ÜRÜN-172 |
| `nextcloud` | Nextcloud 35.0.4 | 2026-12-19 | geçti | ÜRÜN-232, gelistirme c8b2922 + f0734ad |
| `pgpool` | bitnami Pgpool-II 4 + PostgreSQL 17 | 2026-12-19 | geçti: erişilemeyen düğüm -> down | ÜRÜN-233, gelistirme 2e75666 |
| `proxysql` | ProxySQL 2.7.1 | 2026-12-19 | geçti: ONLINE up, SHUNNED/ONLINE yok down | ÜRÜN-220, gelistirme 30b5463 |
| `syncthing` | syncthing/syncthing:latest | 2026-12-19 | geçti: klasör işareti kayıp ve kopuk cihaz olayları | ÜRÜN-222, gelistirme 0a53914 |
| `unbound` | Unbound 1.22 | 2026-12-19 | geçti: remote-control istatistikleri | ÜRÜN-241, gelistirme f06673c |
| `trino` | trinodb/trino 484 koordinatör + işçi | 2026-12-19 | geçti: işçi durunca 0 etkin işçi, inactive listelendi | ÜRÜN-252, gelistirme 16ee9bd |
| `pushgateway` | prom/pushgateway | 2026-12-19 | geçti (BEKCI_TEST_PGW) | ÜRÜN-270, gelistirme eed8f69 |
| `garage` | dxflrs/garage v2.1.0 | 2026-12-19 | geçti: yönetim API sağlığı | ÜRÜN-271, gelistirme 7fd0257 |
| `apisix` | apache/apisix (yaml kipi) | 2026-12-19 | geçti: 1 sağlıklı + 1 ölü düğümle down, süzgeç + sınır up | ÜRÜN-272, gelistirme 464a81a |
| `rabbitmq` | RabbitMQ 4.4.2 | 2026-12-23 | geçti: kuyruk/tüketici sınırı, bellek alarmı, yanlış parola; etiketsiz kullanıcı iletisi düzeltildi | SAĞLAM-4a |
| `kafka` | Apache Kafka 4.3.1 (KRaft, 2 broker) | 2026-12-23 | geçti: konu, yazma, grup gecikmesi, PLAIN + SCRAM-256/512, lidersiz bölüm; KRaft denetleyici kimliği ve EOF iletisi düzeltildi | SAĞLAM-4a |
| `elasticsearch` | Elasticsearch 9.2.0 | 2026-12-23 | geçti: yeşil/sarı/kırmızı küme, düğüm sınırı, yanlış parola | SAĞLAM-4a |
| `minio` | MinIO RELEASE.2026-12-21T00-09-29Z (Chainguard derlemesi, 4 düğüm) | 2026-12-23 | geçti: 2 düğüm durunca yazma çoğunluğu yok, bakım 412, okuma ve ayakta kipleri; sağlık ucu kimliksiz, parola denemesi uygulanmaz | SAĞLAM-4a |
| `argocd` | Argo CD 3.6.7 (k3s 1.34) | 2026-12-23 | geçti (düzeltildi): alan süzgeci sağlığı hiç getirmiyordu, Degraded/Missing uygulama düşürmüyordu; bozuk/eksik/ilerleyen/sağlıklı, sınır, yanlış belirteç 401, yetkisiz hesap (0 uygulama, uyarılı ileti), durma | SAĞLAM-4b |
| `n8n` | n8n (latest, 2026-12-23) | 2026-12-23 | geçti (düzeltildi): olmayan iş akışı kimliği artık düşer; başarısız yürütme, sınır, yanlış anahtar 401, dar anahtar 403, PostgreSQL durunca 503 | SAĞLAM-4b |
| `authentik` | authentik 2026.11.1 | 2026-12-23 | geçti (düzeltildi): işçi ucu taşınmıştı (işçi yok denetimi çalışmıyordu), geçersiz belirteç 403 yetkisizlikten ayrıldı; bağlı olmayan outpost, işçi durması, PostgreSQL durması | SAĞLAM-4b |
| `vmalert` | vmalert + VictoriaMetrics (latest, 2026-12-23) | 2026-12-23 | geçti (ileti düzeltildi: kural hatasının sonu görünür): hatalı kural, tetiklenen sınırı, grup, yanlış parola 401, veri kaynağı durması | SAĞLAM-4b |
| `grafana` | Grafana 13.4.1 | 2026-12-23 | geçti (ileti düzeltildi): tetiklenen, error/nodata kuralı, süzgeç, yanlış belirteç ve rolsüz hesap 401, PostgreSQL durması | SAĞLAM-4b |
| `consul` | Consul 2.1.1 (dev, ACL deny) | 2026-12-24 | geçti (düzeltildi): ACL deny iken belirteçsiz ya da node:read/service:read eksik belirteçte Consul 200 + boş liste verir, "kritik denetim yok" deniyordu; artık düğüm/servis listesi boşsa ve süzgeçteki servis görünmüyorsa düşer. Kritik TTL denetimi, sınır, yanlış belirteç 403, durma | SAĞLAM-4c |
| `vault` | Vault 2.2.3 | 2026-12-24 | geçti: açık/etkin, mühürlü, başlatılmamış (inmem), durma; sağlık ucu kimliksiz, parola denemesi uygulanmaz; yedek (standby) tek düğümde denenmedi | SAĞLAM-4c |
| `nats` | NATS 2.15.4 (JetStream) | 2026-12-24 | geçti (ileti düzeltildi: server_name yokken 56 karakterlik kimlik yazılmaz): bağlantı doluluğu 3/3, durma; izleme ucu kimliksiz; yavaş tüketici gerçek serviste denenmedi | SAĞLAM-4c |
| `influxdb` | InfluxDB 2.10.3 | 2026-12-24 | geçti: sağlık, başarısız görev (olmayan kova) ve görev süzgeci, yanlış belirteç 401, durma | SAĞLAM-4c |
| `clickhouse` | ClickHouse 26.12.5.12 + ayrı Keeper | 2026-12-24 | geçti: ping, ReplicatedMergeTree, Keeper durunca salt okunur replika, yanlış parola, replikasız sunucuda replika denetimi açık iletiyle düşer, durma | SAĞLAM-4c |
| `keycloak` | Keycloak 26.8.4 (start-dev, PostgreSQL 18) | 2026-12-24 | geçti (ileti düzeltildi): ready/live/started, ana port 8080 yerine yönetim 9000 ipucu, PostgreSQL durunca ready 503 + denetim adı, durma. Metrikler kapalıyken (KC_METRICS_ENABLED yok) Keycloak veritabanı denetimini hiç vermiyor, veritabanı düşse de UP; ileti artık bunu söylüyor | SAĞLAM-4d |
| `gitea` | Gitea 28.5.0 (PostgreSQL 18) | 2026-12-24 | geçti: sağlıklı + sürüm, PostgreSQL durunca HTTP 424 database:ping, durma; sağlık ucu kimliksiz, parola denemesi uygulanmaz | SAĞLAM-4d |
| `jenkins` | Jenkins 2.580.3 LTS | 2026-12-24 | geçti (ileti düzeltildi: kimlik girilmemişken anonim okuma kapalı diye söyler): bağlanmamış ajan çevrimdışı, sınır, düğüm süzgeci, olmayan düğüm, kuyruk bekleme süresi (etiketsiz iş), yanlış belirteç 401, kimliksiz 403, durma | SAĞLAM-4d |
| `jenkins_job` | Jenkins 2.580.3 LTS | 2026-12-24 | geçti: başarılı/başarısız derleme, biten derlemesi olmayan iş, olmayan iş, yanlış belirteç, durma | SAĞLAM-4d |
| `sonarqube` | SonarQube Community 26.12 | 2026-12-24 | geçti (ileti düzeltildi: kök bağlamda alt yol 200 HTML verir, "okunamadı" yerine adres ipucu): STARTING düşer, UP kimliksiz, GREEN sistem parolasıyla, yanlış parola 403 / belirteç 401, durma. RED/YELLOW gerçek serviste kurulamadı (Elasticsearch öldürülünce tüm süreç kapanıyor; birim testi var). Not: disk %90 üstündeyse Elasticsearch açılmıyor | SAĞLAM-4d |
| `haproxy` | HAProxy 3.3.20 | 2026-12-24 | geçti (hata düzeltildi: `stats uri /` kullanan yolsuz adres "invalid port" veriyordu, `stats uri /x/` sonundaki eğik çizgi kırpılıyordu): çalışan / yarım / tümü düşmüş / bakımda / denetimsiz arka uç, sunucu sınırı, olmayan arka uç, yanlış parola, durma. Bakımdaki tek sunuculu arka uç düşer (HAProxy de 503 verir) | SAĞLAM-13 |
| `traefik` | Traefik 3.8.3 | 2026-12-24 | geçti (düzeltildi: tarayıcıdan kopyalanan `/dashboard/#/` adresi kabul edilir): API ve ping kipleri, basic auth, yanlış parola, olmayan servis/ara katmanlı yönlendirici, hata sınırı, API kapalı, durma. Yalnız uyarı üreten durum kurulmadı (birim testi var) | SAĞLAM-13 |
| `etcd` | etcd 3.6.7, üç üye | 2026-12-24 | geçti: sağlık, metrik ve doluluk, NOSPACE alarmı, 6 lider değişimi, çoğunluk yokken RAFT NO LEADER, istemci sertifikası (mTLS; sertifikasız ve CA'sız düşer), durma. Doluluk sınırı alarm kaldırıldıktan sonra denendi (%95,5 > %50) | SAĞLAM-13 |
| `memcached` | Memcached 1.6.47 | 2026-12-24 | geçti: bağlantı doluluğu, dakikada çıkarma ve isabet oranı sınırı gerçek yükle, memcached olmayan port, durma. SASL desteklenmez | SAĞLAM-13 |
| `alertmanager` | Alertmanager 0.35.1, iki eşli küme | 2026-12-24 | geçti: eş sayısı, eşin düşmesi, küme kapalı, yol öneki, basic auth, yanlış parola, durma. "settling" anı yakalanmadı (birim testi var) | SAĞLAM-13 |
| `ldap` | OpenLDAP 2.6.15 | 2026-12-24 | geçti (düzeltildi: DN girilip parola boş bırakılınca sunucu ayarına göre kimlik sınanmadan "tamam" deniyordu, artık parola zorunlu): anonim, parolalı, StartTLS, LDAPS, arama, olmayan ve ACL ile gizli kayıt, yanlış parola 49, anonim yasak, TLS zorunlu, güvenilmez sertifika, durma. Active Directory'de denenmedi | SAĞLAM-14 |
| `sftp` | OpenSSH 10.6p2 (PAM) | 2026-12-24 | geçti (düzeltildi: ed25519 ya da rsa anahtarı sabitlenince yanlış "anahtar değişmiş"; yalnız klavye etkileşimli giriş kabul eden sunucuda doğru parola reddediliyordu; zorunlu komut iletisi): parola, anahtar, şifreli anahtar, anahtar + parola, yol var/yok/izinsiz, alt sistem kapalı, yanlış parola, durma | SAĞLAM-14 |
| `ftp` | vsftpd 3.0.5, ProFTPD 1.3.9g | 2026-12-24 | geçti: düz, explicit ve implicit TLS, TLS zorunlu, anonim, yol var/yok, yanlış parola, bağlantı sınırı 421, durma | SAĞLAM-14 |
| `imap` | Dovecot 2.4.5 | 2026-12-24 | geçti (düzeltildi: karşılamadan sonra kopan sunucu kullanıcı adı yokken çalışıyor sayılıyordu; birim testiyle): TLS, STARTTLS, düz, tırnak ve ters bölü içeren parola, yanlış parola, düz metin giriş yasağı, güvenilmez sertifika, yanlış kapı, durma | SAĞLAM-14 |
| `pop3` | Dovecot 2.4.5 | 2026-12-24 | geçti (düzeltildi: `imap` ile aynı): aynı durumlar | SAĞLAM-14 |

`mongodb` (temel tür) da SAĞLAM-4a'da MongoDB 8 üç üyeli küme + kimlikle denendi: rol, durmuş üye,
yetkisiz kullanıcı doğru; yanlış parola ve reddedilen bağlantı iletileri düzeltildi.
| `caddy` | Caddy 2.11.9 | 2026-12-24 | geçti (düzeltildi: etkin sağlık denetiminin düşürdüğü upstream çalışıyor görünüyordu, artık /metrics ölçüsünden okunuyor): pasif ve etkin hata, sınır, süzgeç, vekilsiz, `origins` 403, yanlış kapı, durma | SAĞLAM-15 |
| `loki` | Loki 3.6.24 (tek ve iki üyeli küme) | 2026-12-24 | geçti (düzeltildi: kapalı halkanın iletisi): ingester, distributor, compactor, scheduler halkaları, açılışta 503, üye düşmesi ve sınır, vekilde doğru ve yanlış parola, durma | SAĞLAM-15 |
| `solr` | Solr 10.1.0 (BasicAuth ve SolrCloud), 9.11.0 | 2026-12-24 | geçti (düzeltildi: tarayıcıdan kopyalanan `/solr/#/` adresi, yetkisiz kullanıcının iletisi): ping ve ping hatası, bozuk ve olmayan çekirdek, süzgeç, yanlış parola, durma | SAĞLAM-15 |
| `couchdb` | CouchDB 3.5.4 (iki düğüm) | 2026-12-24 | geçti (düzeltildi: `/_utils/` pano adresi reddediliyordu): üyelik, düğüm düşmesi ve sınır, bakım kipi, zorunlu kimlik, yanlış parola, durma | SAĞLAM-15 |
| `zookeeper` | ZooKeeper 3.10.0 (üç üyeli küme ve tek) | 2026-12-24 | geçti: lider, takipçi, takipçi sayısı, rol, yalnız `srvr`, çoğunluk kaybı ve dönüş, durma | SAĞLAM-15 |
| `ssh` | OpenSSH 10.3p1, Dropbear 2026.95 | 2026-12-24 | geçti (düzeltildi: ecdsa ya da rsa parmak izi sabitlenince yanlış "anahtar değişmiş"; `PerSourcePenalties` reddinin iletisi): OpenSSH ile sabitsiz, ed25519/ecdsa/rsa/ecdsa-521 sabit, liste, yabancı anahtar, sürüm satırı, geçici ret, kapalı kapı, durma; 5 sn aralıkta ceza oluşmadı; Dropbear ile yalnız sabitsiz | SAĞLAM-16 |
| `beanstalkd` | Beanstalkd 1.13 | 2026-12-24 | geçti (düzeltildi: boşaltma kipinde (SIGUSR1) sunucu işi reddederken yeşil kalıyordu): genel, tüp, olmayan tüp, hazır ve gömülü sınırları, boşaltma, yanlış kapı, durma. Kimlik doğrulaması yok | SAĞLAM-17 |
| `gearman` | gearmand 1.1.21 | 2026-12-24 | geçti: genel, işçisiz ve olmayan işlev, işçinin ölmesi, işlev ve toplam kuyruk sınırı, yanlış kapı, durma. Kimlik doğrulaması yok | SAĞLAM-17 |
| `mosquitto` | Mosquitto 2.1.4 | 2026-12-24 | geçti (düzeltildi: yanlış parola ve ağ hatası ham İngilizce geliyordu; `mqtt` de aynı): anonim, parola, yanlış parola, $SYS izni yok, `sys_interval 0`, TLS (güvenilmez, yoksay, düz ve TLS karışık), ws, gerçek abonelerle en az ve en çok istemci, durma | SAĞLAM-17 |
| `clamav` | ClamAV 1.5.5 | 2026-12-24 | geçti (düzeltildi: `EnableVersionCommand no` iken "protokole uymuyor"): sürüm, EICAR, eski imza (258 saat) down, freshclam sonrası up, VERSION kapalı, yanlış kapı, durma. Kimlik doğrulaması yok | SAĞLAM-17 |
| `rspamd` | Rspamd 4.3.4 | 2026-12-24 | geçti (düzeltildi: sayaçlar yeniden başlatmada korunduğundan bütün geçmişin oranı ilk denetimde yanlış düşürüyordu): salt okunur ve yönetim parolası, yanlış parola, parolasız, `secure_ip`, GTUBE ile iki denetim arası %100 red, yeniden başlatma, normal işçi kapısı, durma | SAĞLAM-17 |
| `bind` | BIND 9.20.32 | 2026-12-24 | geçti (düzeltildi: izinsiz adrese ham `EOF` iletisi; SERVFAIL sayacının adı `QrySERVFAIL`): açılıştan beri ve iki denetim arası SERVFAIL (%83) sınırı, yeniden başlatma, `allow` dışı adres, yanlış ve kapalı kapı, durma. Kimlik doğrulaması yok | SAĞLAM-18 |
| `powerdns` | Authoritative 5.1.8 (PostgreSQL), Recursor 5.4.9 | 2026-12-24 | geçti (düzeltildi: 1 ms altı sınır iletide 0 görünüyordu): ikisi de; veritabanı durunca SERVFAIL %100, Recursor'da ölü iletici, gecikme sınırı, yanlış sunucu, durma. Yanlış anahtar ve anahtarsız Authoritative'de 401; Recursor web sunucusu parolası yokken istatistiği anahtarsız verir (PowerDNS davranışı, belgede) | SAĞLAM-18 |
| `dnsdist` | dnsdist 2.1.4 | 2026-12-24 | geçti (düzeltildi: hiç arka uç yokken yeşildi; `acl` reddinde ham `EOF`): genel, havuz, olmayan havuz, bir arka uç düşünce sınır 0 ve 1, yanlış anahtar, `acl` dışı adres, durma | SAĞLAM-18 |
| `radius` | FreeRADIUS 3.2.11 | 2026-12-24 | geçti: kabul, yanlış parola (`accept` ve `any`), kullanıcısız, 40 karakter parola, yanlış sır, kapalı kapı, durma | SAĞLAM-18 |
| `tomcat` | Tomcat 11 | 2026-12-24 | geçti (düzeltildi: tarayıcıdan kopyalanan `/manager/html` adresi yanıltıcı 403 veriyordu): genel, bağlayıcı ve olmayan bağlayıcı, %100 meşgul iş parçacığı ve düzelme, yığın sınırı, yanlış parola, rolsüz kullanıcı, `RemoteAddrValve`, yanlış yol, durma | SAĞLAM-18 |
| `envoy` | Envoy 1.36 | 2026-12-24 | geçti (düzeltildi: süzgeçteki ucu olmayan küme yeşildi, artık çalışmıyor; süzgeçsizken iletide): etkin denetimi düşen uçta sınır 0 ve 1, süzgeç, olmayan küme, adı çözülemeyen küme, yanlış adres, durma. Drain ve aykırı uç denetimi denenmedi | SAĞLAM-19 |
| `kong` | Kong 3.9.5 (PostgreSQL) | 2026-12-24 | geçti (düzeltildi: 100'den sonraki hedefler okunmuyordu; durum API'sinde yanıltıcı "upstream bulunamadı"): 130 ölü hedefte sınır 129 ve 130, hedefsiz ve olmayan upstream, durum API'si, veritabanı durunca, yanlış adres. RBAC belirteci (Enterprise) denenmedi. `tcp` türü etkin denetimde Kong ölü hedefleri HEALTHY bildirdi, `http` türünde UNHEALTHY | SAĞLAM-19 |
| `homeassistant` | Home Assistant 2026.12.3 | 2026-12-24 | geçti (düzeltildi: kurtarma kipinde yeşildi): kullanılamayan varlık (API ile oluşturuldu) sınır 0 ve 1, bilinmeyen durum, süzgeç, süzgece uymayan, yanlış belirteç, bozuk yapılandırma, durma | SAĞLAM-19 |
| `jellyfin` | Jellyfin 12.4.0 | 2026-12-24 | geçti (düzeltildi: tarayıcıdan kopyalanan `/web/#/home` adresi kabul edilmiyordu): anahtarsız ve anahtarlı, görev süzgeci, olmayan görev, yanlış anahtar, yanlış adres, durma. Elle durdurulan görev `Cancelled` olur, sayılmaz; `Failed`/`Aborted` görev ve bekleyen yeniden başlatma gerçekte üretilmedi | SAĞLAM-19 |
| `ntp` | chrony | 2026-12-24 | geçti (düzeltildi: eşitlenmemiş sunucu boş kodlu ret iletisi veriyordu): eşitli, eşitlenmemiş, stratum sınırı, kapalı kapı, durma. Saat farkı sınırı ve gerçek KoD yalnız birim testinde | SAĞLAM-19 |

Yeniden deneme: `BEKCI_TEST_GERCEK=<liste.json> go test ./internal/check -run TestGercekServis -v`
(liste biçimi `internal/check/gercek_test.go` başında).
