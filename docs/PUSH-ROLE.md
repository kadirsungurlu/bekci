# iOS bildirimleri: doğrudan APNs ve push rölesi (506 / 507)

Bekci iOS uygulamasına bildirim, "iOS uygulaması" (`ios`) bildirim kanalıyla gider.
Kanal, kullanıcıların uygulamada kaydettiği cihaz belirteçlerine (`mobile_devices.push_token`) gönderir.
Gönderimin iki yolu var. Panel açılışta hangisinin etkin olduğunu seçer, `GET /api/mobile/info` içinde `push_mode` olarak bildirir.

| Sıra | Yol | Ne zaman | Ayar |
|---|---|---|---|
| 1 | Doğrudan (`direct`) | Panelde APNs anahtarı varsa | `APNS_KEY_FILE`, `APNS_KEY_ID`, `APNS_TEAM_ID`, isteğe bağlı `APNS_TOPIC` (varsayılan `app.kadir.bekci`) |
| 2 | Röle (`relay`) | Anahtar yoksa ve röle adresi verilmişse | `RELAY_URL` (ör. `https://push.bekci.app`), isteğe bağlı `RELAY_KEY` |
| - | Yok | İkisi de yoksa | Kanal "yapılandırılmamış" hatası verir, `features.push=false` |

- Anahtar (`AuthKey_XXXXXXXXXX.p8`) yalnız dosyadan okunur. Veritabanına, yedeğe, depoya girmez.
  Docker'da salt okunur bağlayın: `-v /root/apns/AuthKey.p8:/run/secrets/apns.p8:ro` + `APNS_KEY_FILE=/run/secrets/apns.p8`.
- Anahtar dosyası okunamazsa panel günlüğe yazar ve röleye (varsa) düşer.
- Ortak istemci `apns` (açık paket): HTTP/2, ES256 JWT (40 dakikada bir yenilenir), `ErrBadToken`. Röle (507) aynı paketi kullanır.
- Kendi barındıranlar için: mağazadaki uygulamanın paket kimliği bizim, APNs anahtarı da bizde. Self-host panel ya röleyi kullanır ya da kendi derlediği uygulama ve anahtarıyla doğrudan gönderir.

## Bildirim yükü

Panel yükü hazırlar; röle içeriği değiştirmez, saklamaz, günlüğe yazmaz.

```json
{
  "aps": {
    "alert": { "title": "Ödeme API kesintide", "body": "Hata: bağlantı reddedildi" },
    "sound": "default",
    "category": "BEKCI_INCIDENT",
    "thread-id": "inc-42",
    "interruption-level": "time-sensitive"
  },
  "kind": "down",
  "incident_id": 42,
  "monitor_id": 7,
  "server_id": 3,
  "url": "/#/incidents/42",
  "panel_id": "5b0c…"
}
```

| Olay | category | interruption-level | Öncelik |
|---|---|---|---|
| Sorun başlangıcı ya da hatırlatma, olay kimliği var | `BEKCI_INCIDENT` (eylemler: Onayla, 1 saat ertele) | time-sensitive | 10, 1 saat geçerli |
| Sorun başlangıcı, olay kimliği yok | `BEKCI_INFO` | time-sensitive | 10 |
| Düzelme, onay ve diğer olay bildirimleri | `BEKCI_RESOLVED` (ses yok) | active | 5 |
| Diğer (test, sertifika, alan adı) | `BEKCI_INFO` | active | 5 |

- `thread-id` ve `apns-collapse-id`: olay varsa `inc-<id>`. Aynı olayın açılış, onay ve kapanışı bildirim merkezinde tek başlık altında toplanır.
- Metin cihazın diline göre (kayıttaki `locale`: `en*` İngilizce, `tr*` Türkçe, yoksa panelin bildirim dili).
- Müşteri (kısıtlı) kullanıcı yalnız görebildiği monitör ve sunucuların bildirimini alır.
- Eylemler uygulamada tanımlıdır. Onayla `POST /api/incidents/{id}/ack`, 1 saat ertele `POST /api/incidents/{id}/snooze {"minutes":60}` çağırır.
  Uygulama açılmaz, Face ID istemez (müdahale düzeyi).

## Röle sözleşmesi

```
POST {RELAY_URL}/v1/push
Content-Type: application/json
X-Bekci-Panel: <panel_id>
Authorization: Bearer <RELAY_KEY>      (RELAY_KEY ayarlıysa)

{
  "panel_id":   "<panel kimliği, lisans panel_id ile aynı UUID>",
  "token":      "<onaltılık APNs cihaz belirteci>",
  "env":        "sandbox" | "production",
  "topic":      "<isteğe bağlı; boşsa rölenin paket kimliği>",
  "payload":    { "aps": { ... }, ... },      // en çok 4 KB
  "collapse_id":"inc-42",                     // isteğe bağlı, en çok 64 bayt
  "priority":   10 | 5,                       // isteğe bağlı, varsayılan 10
  "expiration": 1767225600,                   // isteğe bağlı, unix; 0 = yeniden deneme yok
  "push_type":  "liveactivity"                // isteğe bağlı; boş = alert (545)
}
```

| Yanıt | Anlamı | Panelin davranışı |
|---|---|---|
| `200 {"ok":true}` | APNs kabul etti | gönderildi |
| `410 {"reason":"Unregistered"}` ya da `400 {"reason":"BadDeviceToken" \| "DeviceTokenNotForTopic"}` | belirteç geçersiz | cihazın `push_token` alanı silinir |
| `401` / `403` | panel tanınmıyor ya da anahtar yanlış | hata, kanal "gönderilemedi" |
| `429` | panel ya da belirteç hız sınırı | hata (dispatcher yeniden dener) |
| `5xx` | röle ya da APNs geçici hatası | hata (dispatcher yeniden dener) |

Rölenin uyması gerekenler (507; uygulama Pro deposunda `pushrole/` + `cmd/push-role`, işletim belgesi orada `docs/PUSH-ROLE-SUNUCU.md`):
- Panel kaydı: ilk istekte kendiliğinden (IP başına saatte sınırlı). İlk istek `RELAY_KEY` taşıyorsa anahtar panele bağlanır, sonra zorunludur (401 `BadRelayKey`).
  Anahtarsız kaydolmuş panele sonradan anahtar bağlanmaz; anahtar röle yöneticisinden alınır. Röle kayıt kapalı kipteyse bilinmeyen panel 403 `PanelUnknown`, kapatılmış panel 403 `PanelBlocked`.
- Rölenin kendi ret nedenleri: `BadPanelId`, `BadEnvironment`, `BadDeviceToken` (biçim), `BadCollapseId`, `BadPriority`, `BadPayload`, `TopicDisallowed` (400), `PayloadTooLarge` (413), `RelayNotConfigured` (503), `ApnsUnreachable` (502).
- APNs yanıt nedenini (`reason`) olduğu gibi geri verir, durum kodunu korur.
- İlk istekte `panel_id` kaydedilir. Kötüye kullanımda panel kimliği kapatılır. Hız sınırı panel ve belirteç başına uygulanır.
- Günlüğe yalnız zaman, panel kimliğinin kısaltması, belirtecin son 6 karakteri ve sonuç yazılır. Yük yazılmaz.
- Panel adresi röleye gönderilmez.

## Canlı Etkinlik (545)

Açık olay iPhone'da kilit ekranında ve Dynamic Island'da görünür (olay adı, geçen süre, durum).
- Belirteçler `POST /api/mobile/push` ile gelir: `type: "activity_start"` cihazın başlatma belirteci (iOS 17.2+), `type: "activity"` + `incident_id` bir etkinliğin güncelleme belirteci. `DELETE /api/mobile/push?type=activity[&incident_id=N]` ya da `?type=activity_start` siler.
- Yeni olayda iOS kanalı bildirimi giden cihaza başlatma belirteci varsa etkinlik de uzaktan başlatılır (`event: start`, ses yok).
- Onay, onay kaldırma, susturma: `event: update`. Olay kapanınca `event: end`, etkinlik 15 dakika kilit ekranında kalır, kayıtlar silinir.
- Gönderim `apns-push-type: liveactivity`, konu `<paket kimliği>.push-type.liveactivity`. Röleye `push_type: "liveactivity"` gider, `topic` boş bırakılır; röle soneki kendi paket kimliğine ekler.

```json
{"aps":{"timestamp":1767225600,"event":"update",
  "content-state":{"status":"acked","started":1767225000,"by":"kadir"}}}
```
`content-state.status`: `open`, `acked`, `snoozed` (`until`), `resolved` (`ended`). Başlatmada ayrıca `attributes-type: IncidentActivityAttributes`, `attributes: {incidentID, title, kind}` ve `alert`.

## Deneme

- Uygulama: `POST /api/mobile/push/test`. Yalnız o cihaza gider, cihaz başına dakikada 5.
  Yanıt `200 {ok, mode}`, `409` kayıt yok, `410` belirteç geçersiz (silindi), `503` yapılandırılmamış.
- Panel: Bildirimler > "iOS uygulaması" kanalı > Test gönder (kanaldaki kullanıcıların tüm cihazlarına).
