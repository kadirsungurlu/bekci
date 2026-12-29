# Canlı Bekci taşıma planı (TAŞIMA-1)

Neden: canlı sunucu `uptime` (uptime.kadir.app, 94.249.184.70, SKRIME) **2027-01-05 12:26'da siliniyor**.
Yeni sunucu ve geçiş günü kullanıcı kararı; bu belge yalnız provanın sonucu ve geçiş günü adımlarıdır.
Araç: proje klasöründe `bin/tasima.sh` (`al | prova | imajlar | say | temizle | hepsi`); imaj adlarını canlıdan okur.

## Canlıdaki yapı (2026-12-29 okundu, v1.11.0 sonrası)
| Parça | Yer | Not |
|---|---|---|
| Bekci (Pro) | `/root/docker/uptime/docker-compose.yml` proje `bekci`, imaj `ghcr.io/kadirsungurlu/bekci-pro:sha-6984c4a` (v1.11.0) | `.env`: UPTIME_DOMAIN, STATUS_DOMAIN=status.kadir.app, ACME_EMAIL, POSTGRES_PASSWORD, DATABASE_URL, UPTIME_IMAGE/TAG, TRUSTED_PROXY |
| DB | `bekci-timescaledb:2.32.2-pg18-yamali` (yerelde yamalı imaj), birim `bekci_bekci-db`, 256 MB | şema 122, Pro 1006 |
| Uygulama verisi | birim `bekci_bekci-data` 149 MB (yalnız `backups/`) | |
| Caddy | `bekci-caddy:2.11.9-yamali-20261223`, `Caddyfile` (uptime, status, ntfy, on-demand TLS), birim `bekci_caddy-data` | LE sertifikaları |
| ntfy | `/root/docker/ntfy` (`ntfy-yamali:v2.38.3`, `ntfy-data/` 228 KB: user.db, cache.db), ağ `bekci_default` | |
| DNS | Cloudflare: uptime / ntfy / status.kadir.app A 94.249.184.70, **proxied**, TTL otomatik | Geçiş = A içeriğini değiştirmek, anında |
| Lisans | Pro, cihaza bağlı (`/etc/machine-id` + product_uuid) | Yeni sunucuda yeni cihaz kimliği: lisans yeniden verilmeli |

Dört imaj derleme makinesinde aynı kimlikle var (2026-12-29 `bin/tasima.sh imajlar`: 4/4 aynı); yeni sunucuya `docker save | ssh <hedef> docker load` ile gider (ghcr girişi gerekmez).

## Prova 2 (2026-12-29, v1.11.0 canlısı; GÜNCEL)
- Kopya `/root/yedek/tasima-prova-20261229/` (gerçek veri ve sırlar içerir, 700/600). Canlıda kapsayıcı açılmadı: birimler ssh üzerinden diskten okundu.
- Süreler: pg_dump ağ üzerinden 10 sn (22 MB), bekci-data 18 sn (142 MB), geri yükleme 27 sn, panel açılışı 2 sn; `db_mode=timescale`, panel günlüğünde ERROR 0.
- Sayım canlı = kopya: izleyici 9, olay 436, kullanıcı 3, durum sayfası 1, kanal 2, kontrol noktası 5, API anahtarı 3, sunucu uyarı kuralı 195, mobil cihaz 1, server_events 16041, şema 122, Pro 1006. heartbeats 181910 / 181898: fark dökümden sonra canlıya gelen kayıtlar.
- Yalıtım: `--internal` ağ; betik ağ dışa kapalı değilse paneli açmadan durur. Ajan bağlantısı ve yeni cihazda lisans "cp yolu" provasında denendi (aşağıda); DNS geçişi DENENMEDİ.

## Prova 1 (2026-12-23, v1.10.0 canlısı; tarihçe, `bin/tasima.sh al` + `prova`)
- Kopya `/root/yedek/tasima-prova-20261223/` (700/600): `bekci.dump` 21 MB (-Fc), `ayar.tgz`, `bekci-data.tgz` 141 MB, `caddy-data.tgz`.
- Süreler: pg_dump sunucu içinde 9,9 sn; ağ üzerinden döküm 47 sn (~0,5 MB/sn); bekci-data 141 MB ~4 dk; geri yükleme 21-27 sn (`timescaledb_pre_restore`, `pg_restore --no-owner`, `-j` YOK, `post_restore`); panel açılışı 2-6 sn, `db_mode=timescale`, 9 izleyici motoru başladı.
- Yalıtım: `--internal` Docker ağı. Kanıt: kopyanın ntfy bildirimi `lookup ntfy.kadir.app ... server misbehaving` ile düştü; dış SMTP, ajan bağlantısı, izleyici isteği gidemez. Bildirimler bu yüzden kapalı (kanala dokunmadan).
- Sayım (canlı / kopya): izleyici 9/9, kullanıcı 3/3, durum sayfası 1/1, kanal 2/2, kontrol noktası/sunucu 5/5, API anahtarı 3/3, şema 57/57, olay 389/389 (açılıştan sonra kopyada +1: dış ağ yok diye izleyici düştü, beklenen). heartbeats/server_events farkı dökümden sonra canlıda gelen yeni kayıtlar.
- Not: ilk denemede canlıda `alpine` imajı çekildi, hemen silindi; betik artık canlıda var olan DB imajını kullanıyor (canlıya yeni imaj inmez).

## Geçiş günü (kullanıcı onayıyla, sırayla)
80/443'ü boş bir sunucu içindir. Hedef `cp` ise aşağıdaki "cp yolu" bölümü uygulanır.

Ön hazırlık (kesintisiz, önceki gün):
1. Yeni sunucu: Docker, `/root/docker/uptime` ve `/root/docker/ntfy`; güvenlik duvarında 80/443 (tcp+udp).
2. İmajlar: `for i in <4 imaj>; do docker save $i | ssh <hedef> docker load; done`.
3. `bin/tasima.sh al` ile ayar + `bekci-data` + `caddy-data` kopyası; hedefe aç (`ayar.tgz` -> `/root/docker`, birimler `docker volume create` + tar ile). `bekci-data` yalnız yedek klasörü: önceden kopyalamak yeter.
4. Hedefte `docker compose up -d db` (boş), sağlıklı olunca durdurmadan bekle.

Kesinti (tahmin ~2-3 dk; prova ölçümleriyle):
5. Canlıda `cd /root/docker/uptime && docker compose stop bekci` (yeni atış/olay yazılmasın; db açık kalır).
6. `ssh uptime 'docker exec bekci-db-1 pg_dump -U bekci -d bekci -Fc' > son.dump` (10-47 sn; ağ hızına bağlı). ntfy: `docker compose stop` sonrası `ntfy-data/` yeniden kopyalanır (SQLite dosyaları çalışırken alınan kopyaya güvenme).
7. Hedefte: `timescaledb_pre_restore()` -> `pg_restore --no-owner -U bekci -d bekci < son.dump` -> `timescaledb_post_restore()` (~25 sn).
8. Hedefte `docker compose up -d` ve ntfy; `curl -s localhost` yerine `docker compose exec bekci wget -qO- 'http://127.0.0.1:8080/healthz?detail=1'`.
9. Sayım: `bin/tasima.sh say` eşdeğeri sorgu canlı DB (durmuş uygulama ile) ve hedef arasında aynı olmalı (olay dahil).
10. Cloudflare: uptime, ntfy, status.kadir.app A içeriği = yeni IP, proxied açık kalsın (`cf-dns` skill). Proxy olduğu için yayılma beklemesi yok.
11. Canlıda `docker compose stop caddy` ve ntfy (eski sunucu istek almasın; veri silinmez).

Ajanların geçişi: 5 ajan paneli `https://uptime.kadir.app` adıyla bulur (cp'deki uptime-agent ve uptime-probe ortamında doğrulandı; diğerleri aynı kurulum komutuyla, geçiş günü Kontrol noktaları sayfasından teyit); DNS değişince kendiliğinden yeni sunucuya bağlanır, ajan tarafında iş yok. Ajanın IP kilidi ajanın kendi IP'si olduğundan değişmez. Doğrulama: Ayarlar > Kontrol noktaları hepsi çevrimiçi, Sunucular listesi güncel metrik. Mesh yedek kanal belirteçleri DB'de, taşınır.

Sonra: Pro lisansı yeni cihaz için yeniden (`/root/.config/bekci/lisanslar/`, CLAUDE.md "CANLI PRO"), yoksa panel ücretsiz kipte açılır (veri kaybı yok, Pro sayfaları kilitli). Push rölesi ve VAPID DB'de: web push abonelikleri sürer. `TRUSTED_PROXY` yeni `bekci_default` ağının alt ağına göre güncellenir.

## cp yolu: Plesk nginx'inin arkasında (TAŞIMA-2b)
Hedef `cp` (185.210.92.175) seçilirse 80/443 Plesk nginx'inde kalır ve **bizim Caddy hiç açılmaz**. Panel `127.0.0.1:18080`, ntfy `127.0.0.1:18081` dinler; status.kadir.app ayrı süreç değil, aynı panelin özel alan adıdır. "Geçiş günü" bölümünün yerine bu bölüm uygulanır.

Okunan durum (2026-12-29): 8 çekirdek, 7,8 GB kullanılabilir bellek, 56 GB boş disk, Docker 29.10, Compose 5.8, Plesk 18.0.83, nginx 1.30.9; 18080-18099 boş. Cloudflare aralıkları `real_ip` ile tanımlı, nginx'in gördüğü adres gerçek istemcidir. Plesk'te `uptime.kadir.app` aboneliği var (içi boş site, süresi dolmuş varsayılan Plesk sertifikası); `ntfy` ve `status` yok. Plesk'te Cloudflare eklentisi yok: alt alan açmak Cloudflare DNS'ini değiştirmez.

**Karar öncesi bilinmesi gereken:** cp izlenen sunuculardan biridir ve posta/site barındırır. Panel oraya taşınınca cp düşerse kesinti bildirimi de çıkmaz; dışarıdan ayrı bir izleyici gerekir.

### Prova (2026-12-29, bu makinede, dışa kapalı ağ)
Kurgu: canlı dökümü + canlı Pro imajı, önünde cp'deki Plesk vhost dosyasının aynısı (yalnız adres, sertifika ve günlük yolu değişti) + aşağıdaki ek yönergeler. Alıcılar (kanal, abone, mobil cihaz) önce silindi, 0/0/0. cp'nin kendisinde hiçbir şey denenmedi.

| Denenen | Sonuç |
|---|---|
| Ajan nginx üzerinden (`https://uptime.kadir.app`) | çevrimiçi, IP kilidi ajanın kendi adresine kuruldu |
| Panel 20 sn kapalı | açılış komutundan 3 sn sonra ajan yeniden bağlandı |
| nginx yeniden başlatma | ajan çevrimiçi kaldı; ilk ölçümde son görülme 9 sn, sonrakinde 7 sn |
| ntfy WebSocket ve JSON aboneliği | ikisi de mesajı aldı, 50 sn arayla gönderilen ikinci mesaj dahil; anonim istek 403 |
| Canlı akış (SSE `/api/events`) | ilk bayt 0,02 sn, tamponlanmıyor |
| Gerçek IP | `CF-Connecting-IP` oturuma yazıldı; uydurma `X-Forwarded-For` yok sayıldı |
| HTTP -> HTTPS, status.kadir.app, oturum çerezi | 301, 200, `Secure` |
| Let's Encrypt doğrulama yolu | panele değil Plesk'in klasörüne gidiyor (yenileme çalışabilir) |
| Yerel porta bağlanan adres | Docker ağ geçidi; `TRUSTED_PROXY` bu yüzden ağ geçidinin /32'si |

Denenmedi: gerçek Cloudflare kenarı, 1 saatlik boşta bağlantı.

### Plesk komutlarının provası (2026-12-29, bu makinede, resmi Plesk kapsayıcısı)
Plesk 18.0.83.3 ve nginx 1.30.9, cp ile aynı sürüm; işletim sistemi farklı (kapsayıcı Ubuntu 24.04, cp AlmaLinux 9.9). Sertifikalar deneme CA'sından, arkada başlıkları geri döndüren deneme sunucusu. Deneme lisansı tek alan adına izin verdiği için `kadir.app` ve `uptime.kadir.app` iki ayrı kapsayıcıda denendi. Ön hazırlık 4 ve 5'teki `plesk` komutları belgede yazdığı gibi çalıştı, düzeltme gerekmedi.

| Denenen | Sonuç |
|---|---|
| Alt alan açma, sertifika yükleme ve bağlama (`ntfy`, `status`, `uptime`) | hepsi 0 döndü; nginx her adda doğru sertifikayı sundu |
| `yaz` üç ad için, ardından `nginx -t` | 0, "successful" |
| İstekler (`ntfy`, `status`; HTTPS) | doğru porta gitti; uydurma `X-Forwarded-For` ve `CF-Connecting-IP` arkaya ulaşmadı |
| HTTP | üç adda da 301 |
| 3 MB POST ve WebSocket (`ntfy`) | geçti, 101 |
| Geri dönüş 4. adım, üç ad | 0, `nginx -t` temiz, Plesk'in kendi sayfası geri geldi |

Bilinmesi gerekenler:
- `/plesk-stat`, `/webstat`, `/awstats-icon`, `/ftpstat` ile başlayan yollar panele değil Plesk'e gider (`/plesk-stat/` denendi: 401); Plesk'in kendi regex bloğu bizimkinden önce gelir. Panel bu yolları kullanmaz, ntfy konusu bu adlarla başlamamalı.
- Plesk, adı başka sunucuya çözülen alan adını açmayı reddedebilir ("resolves to another server"). cp'de bu denetim kapalı (`domain_resolution_checker 0`, 2026-12-29). 4. adımda bu ileti çıkarsa ayar değişmiştir; dur ve sor.
- `yaz` yalnız kendi alanı için değil, bütün nginx yapılandırması geçerliyse başarılı olur. Bu yüzden 4. adımdan önce cp'de `nginx -t` çalıştır; hata varsa başlama (2026-12-29'da temizdi).

### Ön hazırlık (kesintisiz)
1. İmajlar (Caddy gerekmez), derleme makinesinde:
   ```
   for i in ghcr.io/kadirsungurlu/bekci-pro:sha-6984c4a bekci-timescaledb:2.32.2-pg18-yamali ntfy-yamali:v2.38.3; do docker save $i | ssh cp docker load; done
   ```
   Sürüm o gün değişmişse adları `bin/tasima.sh imajlar` verir.
2. Kopya: `YEDEK=/root/yedek/tasima-gecis bin/tasima.sh al`, sonra ayar ve uygulama verisi:
   ```
   cd /root/yedek/tasima-gecis
   ssh cp 'ls -d /root/docker/uptime /root/docker/ntfy'     # ikisi de YOK olmalı; varsa dur
   ssh cp 'umask 077; mkdir -p /root/docker && tar xzf - -C /root/docker' < ayar.tgz
   ssh cp 'docker volume create --label com.docker.compose.project=bekci --label com.docker.compose.volume=bekci-data bekci_bekci-data'
   ssh cp 'tar xzf - -C /var/lib/docker/volumes/bekci_bekci-data/_data && chown -R 1000:1000 /var/lib/docker/volumes/bekci_bekci-data/_data' < bekci-data.tgz
   ```
3. cp'ye özgü ek dosyalar (ana compose dosyaları değişmez; `docker compose config` ile doğrulandı):
   ```
   ssh cp
   cat > /root/docker/uptime/docker-compose.cp.yml <<'E'
   services:
     bekci:
       ports: ["127.0.0.1:18080:8080"]
       environment:
         TRUSTED_PROXY: 172.30.77.1/32
     caddy:
       profiles: [caddy]
   networks:
     default:
       ipam:
         config: [{subnet: 172.30.77.0/24, gateway: 172.30.77.1}]
   E
   cat > /root/docker/ntfy/docker-compose.cp.yml <<'E'
   services:
     ntfy:
       ports: ["127.0.0.1:18081:80"]
   E
   echo 'COMPOSE_FILE=docker-compose.yml:docker-compose.cp.yml' >> /root/docker/uptime/.env
   echo 'COMPOSE_FILE=docker-compose.yml:docker-compose.cp.yml' >> /root/docker/ntfy/.env
   ip route | grep 172.30.77 ; cd /root/docker/uptime && docker compose up -d db
   ```
   Alt ağ sabittir: cp'de 172.18.0.0/16 başka bir projededir, canlıdaki `TRUSTED_PROXY` değeri burada yanlış olur. `ip route` satırı boş dönmeli.
4. Plesk alt alanları ve sertifikalar. Canlıdaki Let's Encrypt sertifikaları 2027 Şubat sonuna kadar geçerli, geçişte onlar kullanılır:
   ```
   # derleme makinesinde
   mkdir -m 700 /tmp/ler && tar xzf /root/yedek/tasima-gecis/caddy-data.tgz -C /tmp/ler
   ssh cp 'mkdir -m 700 /root/ler'
   for a in uptime ntfy status; do d=$(find /tmp/ler -type d -name $a.kadir.app); scp $d/$a.kadir.app.crt $d/$a.kadir.app.key cp:/root/ler/; done
   rm -rf /tmp/ler
   # cp'de
   nginx -t                                                                         # hata varsa dur
   cd /root/ler
   for a in uptime ntfy status; do
     openssl x509 -in $a.kadir.app.crt -out $a.pem                                  # yalnız yaprak
     awk '/BEGIN CERT/{n++} n>1' $a.kadir.app.crt > $a.ca.pem                       # ara sertifika
   done
   for a in ntfy status; do plesk bin subdomain --create $a -domain kadir.app -www-root /$a.kadir.app -ssl true -ssl-redirect true; done
   plesk bin certificate --create bekci-uptime -domain uptime.kadir.app -key-file uptime.kadir.app.key -cert-file uptime.pem -cacert-file uptime.ca.pem
   plesk bin subscription --update uptime.kadir.app -certificate-name bekci-uptime
   for a in ntfy status; do
     plesk bin certificate --create bekci-$a -domain kadir.app -key-file $a.kadir.app.key -cert-file $a.pem -cacert-file $a.ca.pem
     plesk bin subdomain --update $a -domain kadir.app -certificate-name bekci-$a
   done
   rm -rf /root/ler
   ```
5. nginx ek yönergeleri. Plesk'in kendi `location /` bloğu durur; ikinci bir `location /` "duplicate location" hatası verir, bu yüzden regex kullanılır (regex düz önekten önce gelir). Plesk dosyayı 80 ve 443 bloklarının ikisine de ekler, yönlendirme satırı onun içindir:
   ```
   yaz() {  # yaz <alan adı> <port>
   cat > /var/www/vhosts/system/$1/conf/vhost_nginx.conf <<E
   set \$bekci_baglanti "";
   if (\$http_upgrade) { set \$bekci_baglanti upgrade; }
   location ~ ^/ {
   	if (\$scheme = http) { return 301 https://\$host\$request_uri; }
   	proxy_pass http://127.0.0.1:$2;
   	proxy_http_version 1.1;
   	proxy_set_header Host \$host;
   	proxy_set_header X-Real-IP \$remote_addr;
   	proxy_set_header X-Forwarded-For \$remote_addr;
   	proxy_set_header X-Forwarded-Proto \$scheme;
   	proxy_set_header CF-Connecting-IP "";
   	proxy_set_header Upgrade \$http_upgrade;
   	proxy_set_header Connection \$bekci_baglanti;
   	proxy_buffering off;
   	proxy_request_buffering off;
   	proxy_cache off;
   	proxy_connect_timeout 5s;
   	proxy_read_timeout 1h;
   	proxy_send_timeout 1h;
   	client_max_body_size 200m;
   }
   E
   plesk sbin httpdmng --reconfigure-domain $1
   }
   yaz uptime.kadir.app 18080; yaz status.kadir.app 18080; yaz ntfy.kadir.app 18081
   nginx -t
   ```
   Bekci ajanı WebSocket kullanmaz (düz HTTPS yoklama); `Upgrade` satırları ntfy içindir. HSTS başlığını panel kendisi gönderir, nginx'te yinelenmez. nginx tek işçi ve 1024 bağlantıyla çalışıyor, her açık panel sekmesi ve ntfy aboneliği iki bağlantı tutar; bugünkü yük için yeterli.
6. cp'nin cihaz kimliğini önceden al ve lisansı hazırla (aşağıda "Pro lisansı"):
   ```
   ssh cp 'printf "bekci-cihaz-v1\n%s\n%s" "$(tr A-Z a-z </sys/class/dmi/id/product_uuid)" "$(tr A-Z a-z </etc/machine-id)" | sha256sum | cut -c1-32'
   ```

### Geçiş (kesinti tahmini 2-3 dk)
1. Eskiyi durdur, son dökümü al (derleme makinesinde). Birinci satırdan sonra eski panel yazmaz, eski ntfy kapalıdır:
   ```
   cd /root/yedek/tasima-gecis
   ssh uptime 'cd /root/docker/uptime && docker compose stop bekci && cd ../ntfy && docker compose stop'
   ssh uptime 'docker exec bekci-db-1 pg_dump -U bekci -d bekci -Fc' > son.dump && ls -l son.dump
   ssh uptime 'tar czf - -C /root/docker ntfy/ntfy-data' > ntfy-son.tgz
   ```
2. cp'ye yükle:
   ```
   ssh cp 'docker exec bekci-db-1 psql -U bekci -d bekci -qc "CREATE EXTENSION IF NOT EXISTS timescaledb" -c "SELECT timescaledb_pre_restore();"'
   ssh cp 'docker exec -i bekci-db-1 pg_restore -U bekci -d bekci --no-owner' < son.dump      # -j YOK
   ssh cp 'docker exec bekci-db-1 psql -U bekci -d bekci -qc "SELECT timescaledb_post_restore();"'
   ssh cp 'rm -rf /root/docker/ntfy/ntfy-data && tar xzf - -C /root/docker' < ntfy-son.tgz
   ssh cp 'cd /root/docker/uptime && docker compose up -d && cd ../ntfy && docker compose up -d'
   ```
3. DNS'ten önce cp'yi doğrudan sına; üçü de geçmeden devam etme:
   ```
   for a in uptime status; do curl -s -o /dev/null -w "$a %{http_code}\n" --resolve $a.kadir.app:443:185.210.92.175 https://$a.kadir.app/; done
   curl -s --resolve ntfy.kadir.app:443:185.210.92.175 https://ntfy.kadir.app/v1/health
   ssh cp "docker exec bekci-bekci-1 wget -qO- 'http://127.0.0.1:8080/healthz?detail=1'"          # db_mode timescale
   for h in uptime cp; do ssh $h "docker exec bekci-db-1 psql -U bekci -d bekci -Atc 'select (select count(*) from monitors),(select count(*) from users),(select count(*) from probes),(select max(version) from schema_version)'"; done   # iki satır aynı
   ```
4. Cloudflare: `uptime`, `ntfy`, `status` A kayıtlarının içeriği 185.210.92.175; **vekil açık kalır** (`cf-dns`).
5. Lisansı gir, sonra denetle: Kontrol noktaları sayfasında 5 ajan çevrimiçi, yeni oturumun IP'si gerçek istemci adresi (172.30.77.1 görünüyorsa `TRUSTED_PROXY` yanlış), telefonda ntfy deneme bildirimi.
6. Eski sunucuda `docker compose stop caddy`. Veri silinmez.

Sertifika yenileme: birkaç gün içinde üç ad için Plesk > SSL It! üzerinden Let's Encrypt çıkarılır; taşınan sertifikalar kendiliğinden yenilenmez, yapılmazsa Şubat 2027 sonunda dolar. `status` dışında yeni bir özel durum sayfası alan adı eklenirse Caddy'nin otomatik sertifikası artık yoktur: her ad için 4. ve 5. hazırlık adımı yinelenir.

### Geri dönüş (cp yolu)
1. Cloudflare'de üç A kaydı yeniden 94.249.184.70.
2. `ssh uptime 'cd /root/docker/uptime && docker compose start bekci caddy && cd ../ntfy && docker compose start'`; eski panelin lisansı kendi cihazına bağlı olduğundan geçerli kalır.
3. cp'de paneli durdur (iki panel birden bildirim göndermesin): `ssh cp 'cd /root/docker/uptime && docker compose stop && cd ../ntfy && docker compose stop'`.
4. Plesk'i eski haline getir: `ssh cp 'for a in uptime ntfy status; do rm /var/www/vhosts/system/$a.kadir.app/conf/vhost_nginx.conf; plesk sbin httpdmng --reconfigure-domain $a.kadir.app; done'`. Açılan alt alanlar ve sertifikalar zararsızdır, kalabilir.

Geçişten sonra cp'de yazılan atış ve olaylar eskiye dönmez. Eski sunucunun silinme tarihi (2027-01-05 12:26) sonrası bu yol yoktur.

### Pro lisansı: başka cihazda ne olur
Deneme imza anahtarıyla derlenmiş yerel ikiliyle gösterildi; gerçek lisans üretilmedi.

| Adım | Sonuç |
|---|---|
| Canlı imaj + taşınan gerçek lisans, yeni cihaz kimliği | `etkin: false`, neden `cihaz`; Pro uç 402, ücretsiz uç 200, veri yerinde |
| Deneme lisansı cihaz A'ya üretildi, A'da girildi | 200, Pro uç 200 |
| Aynı veri cihaz B'de açıldı | neden `cihaz`, Pro uç 402; eski anahtarı yeniden girmek 400 "Lisans başka bir cihaza bağlı" |
| B'nin kimliğiyle yeni anahtar üretilip girildi | 200, Pro uç 200; yeniden başlatmadan sonra da etkin |

Yeniden verme (gerçek lisans, kullanıcı onayıyla), bekci-pro deposunda:
```
go run ./cmd/bekci-lisans uret --tur omur-cevrimdisi --musteri "<eski lisanstaki ad>" --cihaz <cp cihaz kimliği> --ozellik '*' > yeni-lisans.txt
```
Çıktı panelde Ayarlar > Lisans'a yapıştırılır. Aynı sayfadaki cihaz kimliği, hazırlıkta hesaplananla aynı olmalıdır; değilse sayfadaki esas alınır. Eski lisans dosyasının üzerine yazma: geri dönüşte eski sunucunun anahtarı odur.

## Geri dönüş (Caddy'li yol)
Eski sunucu 2027-01-05'e kadar dokunulmadan durur: 11. adım geri alınır (`docker compose start bekci caddy`, ntfy), Cloudflare A kayıtları 94.249.184.70'e döner. Geçişten sonra yeni sunucuda yazılan veri eski DB'ye geçmez (kabul edilen kayıp: geçişten dönüşe kadar olan atışlar/olaylar). Silinme tarihinden sonra geri dönüş yok: son `son.dump` ve `/root/yedek/tasima-*` derleme makinesinde kalır.

## Prova yinelemek / temizlemek
`bin/tasima.sh hepsi` (al + temizle + prova, ~6 dk), `bin/tasima.sh temizle` (yalnız `bekci-dene-tasima*` kapsayıcı, birim, ağ). Döküm klasörü elle silinir.
