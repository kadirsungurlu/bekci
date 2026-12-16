# Gelen uyarı entegrasyonu (ÜRÜN-19) — tasarım

Amaç: Prometheus Alertmanager ve Grafana (birleşik uyarı) webhook'larını Bekci olayına çevirmek;
olay Bekci'nin kanal, onay, erteleme, yükseltme, nöbet, bakım ve mobil akışından geçsin.
Rakipte: Better Stack "Incoming webhooks", PagerDuty Events/Alertmanager entegrasyonu.
Bugün Bekci'de yalnız elle olay API'si var (kind manual, durum sayfası içindir, bildirim yoktur).

## 1. Dayanılacak yapı (gelistirme 210d9a6)
- Push monitörü: `/api/push/{token}` (api/misc.go push, IP sınırı `pushRL`, CSRF muaf, log'da token maskelenir),
  zamanlayıcısız runner (engine/runner.go `TypePush` dalları), sonuç `pushCh` ile runner goroutine'ine gider.
- Olaylar: `incidents.kind` (store/incident_kinds.go `IncidentKinds`), `data` türe özgü JSON, işlem geçmişi `incident_events`.
- Bildirim: notify Event `IncidentID` dolu ise teslim kaydı, gecikme, sessiz saat, yükseltme `ProblemOf/IsProblemStart` üzerinden.
- Onay/erteleme: api/incidents_ack.go (kind manual dışında genel); nöbet kanalı (Pro) olay kimliğiyle çalışır.
- Görünürlük: monitör üzerinden (kullanıcı kısıtı, müşteri kapsamı), bakım monitör üzerinden.

## 2. Kararlar
- D1 Model: yeni monitör türü `incoming` ("Gelen uyarı"). Her entegrasyon bir monitördür. Böylece kanal seçimi,
  etiketler, görünürlük, müşteri kapsamı, bakım, bağımlılık (ÜRÜN-2), durum sayfası ve mobil liste yeni kod istemeden gelir.
  Zamanlayıcı yok (push gibi); check paketi yalnız tür kaydı + doğrulama + `Target` = "Alertmanager/Grafana webhook".
- D2 Olay birimi: her uyarı parmak izi (fingerprint) AYRI olaydır, kind `incoming`, `monitor_id` = entegrasyon monitörü.
  Gerekçe: Alertmanager bir istekte farklı sorunları gruplar; tek olay onayı/yükseltmeyi anlamsızlaştırır.
  Aynı parmak izi açıkken tekrar `firing` gelirse yeni olay ve bildirim YOK (yalnız `last_seen`, ek açıklama değiştiyse geçmişe kayıt).
  Çözülen parmak izi yeniden `firing` olursa yeni olay açılır.
- D3 Monitör durumu: açık `incoming` olaylarından türetilir. `down_severities` (varsayılan `critical,error,page`)
  kümesinde açık uyarı varsa DOWN, yalnız diğer şiddetler açıksa UP + ileti "N uyarı açık (warning)", hiç yoksa UP.
  Her istek bir kalp atışı yazar (durum değişmese de; uptime grafiği istek alındığını gösterir). Monitör DOWN'a geçince
  runner'ın kendi `monitor` olayı AÇILMAZ (çift bildirim olur): `incoming` türünde runner olay açma/kapama yolunu atlar,
  yalnız durum ve kalp atışı yazar.
- D4 Bildirim türleri: `incoming` (sorun) ve `incoming_resolved` (düzeldi). `ProblemOf(incoming_resolved) = incoming`,
  `IsProblemStart(incoming)`, `IsCritical`: şiddet `down_severities` içindeyse kritik. Kanal `Accepts` olay seçimi ve
  bildirim kuralları (gecikme, sessiz saat, yükseltme) bu yolla otomatik uygulanır. Hatırlatma (resend_every) bu türde YOK
  (Alertmanager `repeat_interval` zaten tekrar gönderir; tekrarlar D2 gereği bildirim üretmez). Onay bildirimi (acked) genel yoldan.
- D5 Biçimler: aynı JSON zarfı. Alertmanager v4 (`version:"4"`, `groupKey`, `status`, `alerts[]` {status, labels,
  annotations, startsAt, endsAt, generatorURL, fingerprint}); Grafana birleşik uyarı (`orgId`, `state`, `title`, `message`,
  `alerts[]` aynı alanlar + `values`, `dashboardURL`, `panelURL`, `silenceURL`). Ayırt etme: `orgId` varsa grafana, değilse
  alertmanager; ikisi tek ayrıştırıcıdan geçer. `fingerprint` yoksa: etiketlerin ada göre sıralı `ad=değer\n` dizisinin
  SHA-256'sının ilk 16 onaltılık hanesi (19a: ad ve değer Go `strconv.Quote` ile tırnaklı, yeni satır çakışması olmasın). Eski Grafana (legacy, `evalMatches`) DESTEKLENMEZ: 400 + açık ileti.
- D6 Olay metni: başlık = `annotations.summary` > `labels.alertname` > "Uyarı"; ileti = `annotations.description` (ilk 1000 rune);
  şiddet = `labels.severity` (küçük harf, yoksa `critical`). `data` = {source, fingerprint, severity, labels, annotations,
  generator_url, dashboard_url, silence_url, starts_at}. Dış adresler yalnız http/https ise saklanır ve yalnız
  bağlantı olarak gösterilir; Bekci bu adreslere ASLA istek atmaz (SSRF yüzeyi yok).
- D7 Kapanma: uyarı `status:"resolved"` -> olay kapanır, `resolved_at = min(endsAt, şimdi)` (endsAt başlangıçtan önceyse şimdi).
  `auto_resolve_min` (varsayılan 0 = kapalı, izinli 30-10080): bu süre boyunca yeniden `firing` gelmezse olay
  "kaynak bildirmedi, zaman aşımıyla kapandı" kaydıyla kapanır. Belgede: değer Alertmanager `repeat_interval`dan büyük olmalı.
  İstek içinde olmayan açık uyarılar kapatılmaz (Alertmanager yalnız grubun uyarılarını gönderir).
- D8 Uç: `POST /api/incoming/{token}` ve `POST /api/incoming` + `Authorization: Bearer <token>` (Alertmanager
  `http_config.authorization`, Grafana "Authorization header" ile adres içinde sır taşımadan). CSRF muaf (push gibi), log maskesi
  `/api/incoming/***`. Belirteç 192 bit rastgele (`bki_` öneki), DB'de yalnız SHA-256 özeti (`monitors` dışında yeni tablo,
  aşağıda); oluşturma ve yenilemede bir kez gösterilir. Yanlış belirteç 404 (push ile aynı, var/yok ayırt edilmez).
- D9 Sınırlar: IP başına 120 istek/dk (yeni `ipLimiter`), monitör başına 600/dk; gövde en çok 1 MiB (413); istekte en çok
  500 uyarı (fazlası 400); etiket/açıklama başına en çok 64 anahtar, anahtar 128, değer 2048 rune (fazlası kırpılır, olayda işaret);
  monitör başına aynı anda en çok 1000 açık uyarı (aşan yeni uyarılar tek "kota doldu" olayında toplanır, sessiz kayıp yok).
  (19c-2: kota olayı ayrılmış parmak izi `bekci:kota`, şiddet `info` (DOWN yapmaz), bildirim gider, sonraki aşımlar geçmişe kayıt; açık sayı sınırın altına inince kapanır.)
  İsteğe bağlı `allow_ips` (CIDR listesi, en çok 20): eşleşmeyen IP 404.
- D10 Duraklatılmış monitör: 200 + `{"ok":true,"ignored":N,"paused":true}`; olay açılmaz. Bakımda: olay açılır, bildirim
  mevcut bakım kuralıyla bastırılır (monitör olaylarıyla aynı davranış).
- D11 Yanıt: 200 `{"ok":true,"opened":a,"resolved":b,"updated":c,"ignored":d}`; Alertmanager 4xx'i yeniden denemez, 5xx'i dener:
  DB hatası 503, biçim hatası 400.
- D12 Eşleme (19e): `routes` listesi (en çok 20, sırayla, ilk eşleşen): {match: {etiket: değer ya da `~regex`}, severity?:
  ezilecek şiddet, channels?: kanal kimlikleri (monitörün kanallarının YERİNE), drop?: true (yok say)}. Ek olarak `server_label`
  (varsayılan `instance`, boş = kapalı): değerin ana makine kısmı bir sunucu ajanının adı/host adıyla tam eşleşirse olayın
  `server_id`si doldurulur -> sunucu ayrıntısı Olaylar sekmesinde ve zaman çizelgesinde görünür. Görünürlük yine monitörden.
  KARAR (19e-3, 2026-12-16): olay satırının `server_id`si DOLDURULMAZ (o alan sunucu olayı anlamı taşır, IsServerIncident ve
  görünürlük ona göre çalışır, sunucu silinince ON DELETE CASCADE olayı siler). Bağ `incoming_alerts.server_id` (migration 74,
  ON DELETE SET NULL); her yeni firing'de yeniden belirlenir; ad/host adı iki sunucuda aynıysa eşleşme yok. Sunucu Olaylar
  sekmesi (GET /api/servers/{id}/incidents) bu olayları da getirir, monitörü göremeyene süzülür. Sınır: çözülmüş uyarı kaydı
  30 gün sonra silinince bağ da gider; zaman çizelgesine (server_events) yazılmaz.
- D13 Genel durum sayfası: `incoming` monitörü sayfaya eklenebilir; genel sayfada yalnız monitör durumu ve "Sorun" başlığı görünür,
  etiket/açıklama/adresler ASLA (iç bilgi sızar). Olay ayrıntısında (oturumlu) Etiketler + Açıklamalar kartı ve dış bağlantılar.
- D14 İşlem kaydı: monitör oluşturma/belirteç yenileme mevcut monitör kaydıyla; gelen istekler kaydedilmez (yük), olay geçmişi yeterli.
- D15 Ajan/konum: tür yalnız ana panelde; konum seçimi, ajan işi yok (`checksFor` gibi iş listesine girmez).

## 3. Şema (migration 66, 67)
- 66 `incoming_tokens` (monitor_id PK -> monitors ON DELETE CASCADE, token_hash TEXT UNIQUE, created_at, last_used_at).
- 67 `incoming_alerts` (monitor_id, fingerprint, incident_id -> incidents ON DELETE SET NULL, status firing/resolved,
  severity, first_seen, last_seen, PRIMARY KEY (monitor_id, fingerprint)); dizin (monitor_id, status). Çözülen kayıtlar 30 gün
  sonra cleanup.go ile silinir. SQLite ve PG aynı SQL (özel tür yok).

## 4. İşleyiş (eşzamanlılık)
api işleyicisi belirteci özetten çözer, gövdeyi ayrıştırır (saf paket `internal/incoming`), `engine.Incoming(ctx, monitorID, []Alert)`
çağırır; engine bunu runner goroutine'ine kanal ile iletir (push `pushCh` kalıbı). Tüm açma/kapama ve durum hesabı tek goroutine'de,
tek DB işleminde: `incoming_alerts` upsert + `incidents` insert/update + `incident_events`. Bildirimler işlem tamamlandıktan sonra.
Aynı monitöre eşzamanlı iki istek sıraya girer; çift olay olamaz (PK ayrıca korur).

## 5. Arayüz (19d)
- MonitorForm tür listesinde "Gelen uyarı": şiddet eşlemesi (down_severities çipleri), auto_resolve_min, allow_ips, (19e) routes.
- Kayıttan sonra "Bağlantı bilgileri" kartı: tam adres + Bearer örneği, Alertmanager `receivers` YAML ve Grafana kişi noktası adımları
  kopyala kutusuyla; belirteç yalnız ilk gösterimde, sonra "Yenile" (onay ile, eskisi hemen geçersiz).
- MonitorDetail: kalp atışı yerine "Açık uyarılar" tablosu (başlık, şiddet, başlangıç, son görülme) + son 50 olay.
- IncidentDetail: `incoming` olayında Etiketler/Açıklamalar kartı, Grafana/Alertmanager bağlantıları (yeni sekme, rel=noopener).
- Metinler TR+EN; iOS: tür listede görünür, düzenleme "yalnız web panelinde" notuyla (ÜRÜN-15f kalıbı).

## 6. Bilinçli olarak dışarıda
- Bekci'den Alertmanager'a susturma (silence) yazmak (dış istek + kimlik), Grafana eski biçimi, Zabbix/Datadog biçimleri (sonra
  aynı ayrıştırıcıya yeni giriş olarak eklenebilir), uyarı başına hatırlatma.

## 7. Parçalar (her biri 20-25 dk; KUYRUK P0)
- 19a `internal/incoming` saf ayrıştırıcı: AM v4 + Grafana, fingerprint geri dönüşü, kırpma, şiddet, başlık/ileti; tablolu test
  (gerçek örnek gövdeler testdata/, legacy Grafana 400). Kod başka paketi değiştirmez.
- 19b store: migration 66/67, belirteç üret/özet/çöz, `incoming_alerts` upsert, açık uyarı sayıları; check türü `incoming`
  (doğrulama: down_severities, auto_resolve_min, allow_ips); monitör oluşturmada belirteç; testler SQLite + PG.
- 19c uç + engine: `POST /api/incoming[/{token}]`, sınırlar (D8-D11), runner `incoming` dalı (olay açma/kapama, durum, kalp atışı,
  runner olayını atlama), notify türleri incoming/incoming_resolved + ProblemOf/IsProblemStart/IsCritical + i18n; api testi:
  firing -> olay + bildirim, tekrar -> bildirim yok, resolved -> kapanır, duraklatılmış, yanlış belirteç 404, 413, ack.
- 19d arayüz (bölüm 5) + 1920/390.
- 19e routes + server_label + auto_resolve döngüsü (D7, D12) + test. (Parça 1 auto_resolve yapıldı: engine/incoming.go incomingAutoResolve, runner dakikada bir tarar; 19e-2 routes yapıldı: check.IncomingRoute + Route, engine handleIncoming, notify Event.Channels; zaman aşımı düzelmesi kurallar varken yalnız sorunu almış kanallara; arayüzde düzenleyici yok, form korur; server_label 19e-3.)
- 19f belge: site 07 TR+EN `#gelen-uyari` (Alertmanager YAML, Grafana adımları, sınırlar), openapi, 13-entegrasyonlar bağlantısı.

VM KABUL: gerçek Alertmanager 0.28 + Prometheus (send_resolved, repeat_interval, Bearer) ve Grafana 11/12 kişi noktası ile uçtan uca.
