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
- Yalıtım: `--internal` ağ; betik ağ dışa kapalı değilse paneli açmadan durur. Ajan bağlantısı, DNS geçişi ve yeni cihazda lisans bu provada DENENMEDİ.

## Prova 1 (2026-12-23, v1.10.0 canlısı; tarihçe, `bin/tasima.sh al` + `prova`)
- Kopya `/root/yedek/tasima-prova-20261223/` (700/600): `bekci.dump` 21 MB (-Fc), `ayar.tgz`, `bekci-data.tgz` 141 MB, `caddy-data.tgz`.
- Süreler: pg_dump sunucu içinde 9,9 sn; ağ üzerinden döküm 47 sn (~0,5 MB/sn); bekci-data 141 MB ~4 dk; geri yükleme 21-27 sn (`timescaledb_pre_restore`, `pg_restore --no-owner`, `-j` YOK, `post_restore`); panel açılışı 2-6 sn, `db_mode=timescale`, 9 izleyici motoru başladı.
- Yalıtım: `--internal` Docker ağı. Kanıt: kopyanın ntfy bildirimi `lookup ntfy.kadir.app ... server misbehaving` ile düştü; dış SMTP, ajan bağlantısı, izleyici isteği gidemez. Bildirimler bu yüzden kapalı (kanala dokunmadan).
- Sayım (canlı / kopya): izleyici 9/9, kullanıcı 3/3, durum sayfası 1/1, kanal 2/2, kontrol noktası/sunucu 5/5, API anahtarı 3/3, şema 57/57, olay 389/389 (açılıştan sonra kopyada +1: dış ağ yok diye izleyici düştü, beklenen). heartbeats/server_events farkı dökümden sonra canlıda gelen yeni kayıtlar.
- Not: ilk denemede canlıda `alpine` imajı çekildi, hemen silindi; betik artık canlıda var olan DB imajını kullanıyor (canlıya yeni imaj inmez).

## Geçiş günü (kullanıcı onayıyla, sırayla)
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

## Geri dönüş
Eski sunucu 2027-01-05'e kadar dokunulmadan durur: 11. adım geri alınır (`docker compose start bekci caddy`, ntfy), Cloudflare A kayıtları 94.249.184.70'e döner. Geçişten sonra yeni sunucuda yazılan veri eski DB'ye geçmez (kabul edilen kayıp: geçişten dönüşe kadar olan atışlar/olaylar). Silinme tarihinden sonra geri dönüş yok: son `son.dump` ve `/root/yedek/tasima-*` derleme makinesinde kalır.

## Prova yinelemek / temizlemek
`bin/tasima.sh hepsi` (al + temizle + prova, ~6 dk), `bin/tasima.sh temizle` (yalnız `bekci-dene-tasima*` kapsayıcı, birim, ağ). Döküm klasörü elle silinir.
