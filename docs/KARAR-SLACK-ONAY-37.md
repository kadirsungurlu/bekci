# ÜRÜN-37 karar notu: Slack'te etkileşimli onay (Onayla / Ertele)

Durum: KARAR NOTU (2026-12-17). Kod yok. Kaynak: docs/URUN-BOSLUK-2026-12.md 3. tur #37 (Better Stack, PagerDuty).

## Ne isteniyor
Slack kanalına düşen kesinti bildiriminde "Onayla" ve "1 sa ertele" düğmeleri; basınca olay panelde onaylanır,
mesaj güncellenir, işlem kaydına kim bastığı yazılır.

## Bugün olan (kanıt: grep, gelistirme)
- Slack kanalı yalnız gelen webhook: `notify/kanal/providers.go` `slack.Send` -> `{"text": ev.Text()}`. Bot belirteci yok.
- Telegram düğmeleri (ÜRÜN-24) `api/telegram_bot.go`: getUpdates uzun yoklama, genel adres gerekmez; basan hesap bağlama koduyla panel kullanıcısına eşlenir.
- E-posta onay bağlantısı (ÜRÜN-67) `api/ack_link.go` + `notify/dispatcher.go withAckLink`: tek kullanımlık 24 sa belirteç, `GET /onay/{token}` yalnız gösterir, `POST` onaylar/erteler. Yalnız `ch.Type == "email"` ve BASE_URL (ya da olay bağlantısı kökü) varken.
- `go.mod`: `github.com/coder/websocket` zaten doğrudan bağımlılık (yeni bağımlılık gerekmeden WebSocket istemcisi mümkün).

## Seçenekler
| | Yol | Artı | Eksi |
|---|---|---|---|
| A | Slack uygulaması + Interactivity Request URL (`POST /api/slack/interact`, imza `X-Slack-Signature` v0 HMAC) | Slack'in olağan yolu | Panelin internetten erişilebilir olması şart; çoğu iç ağ kurulumunda çalışmaz |
| B | Slack uygulaması + Socket Mode (uygulama belirteci `xapp-`, `apps.connections.open` -> WebSocket) | Genel adres gerekmez (Telegram yoklamasının karşılığı); düğmeye basınca mesaj yerinde güncellenir; basan Slack kullanıcısı bilinir | Kullanıcı Slack uygulaması kurar (manifest verilebilir), iki belirteç saklanır (bot `xoxb-` + `xapp-`); kanal gönderimi webhook yerine `chat.postMessage`; Slack kullanıcısı -> panel kullanıcısı eşlemesi (e-posta ile `users.info` ya da bağlama kodu) |
| C | Mevcut onay bağlantısını Slack'e taşı: Block Kit "bağlantı düğmesi" (url button) `/onay/{token}` sayfasını açar | Slack uygulaması YOK, bugünkü gelen webhook yeter; kod küçük (withAckLink'i slack'e aç + blok gövdesi); güvenlik modeli ÜRÜN-67 ile aynı (GET işlem yapmaz) | Bir tık daha (tarayıcı sayfasında Onayla); basan kişi bilinmez, kayıtta "Slack bağlantısı: <kanal>"; BASE_URL gerekir (yalnız kullanıcının tarayıcısının panele erişmesi yeter, Slack'in değil) |

## Öneri
1. Hemen: C (yeni P0 ÜRÜN-37a, 20-25 dk). Slack kanalına `ack_links` seçeneği (varsayılan kapalı, e-postadaki gibi);
   açıkken açık olay bildirimi `{"text": ..., "blocks": [section, actions{button url=/onay/<tok> "Onayla / Ertele"}]}`.
   `withAckLink` koşulu `email|slack`; işlem kaydı kaynağı kanal türüne göre ("Slack bağlantısı: <kanal>").
   Aynı kalıp Discord/Teams/Google Chat'e sonradan bir satırla açılır.
2. Ürün yolu (talep gelirse): B (Socket Mode). Yeni kanal türü `slack_app` (bot + uygulama belirteci, kanal kimliği),
   tek WebSocket yoklayıcısı backgroundTasks'ta (telegram_bot.go kalıbı), `block_actions` -> ack/snooze, `chat.update` ile mesajı
   "Onaylandı: <kişi>" yap. Eşleme: Slack kullanıcısının e-postası panel kullanıcısı e-postasıyla eşleşirse (users:read.email),
   yoksa Hesap sayfasında bağlama kodu. Rol/görünürlük denetimi Telegram ile aynı. Tahmin 3 parça (Go uç + kanal, arayüz, belge).
3. A yapılmaz: genel adres şartı Bekci'nin kendi kurulum kitlesine uymuyor; B aynı deneyimi adressiz verir.

## Açık sorular (kullanıcı)
- B'ye ne zaman geçilsin: Slack kullanan ekip var mı? Yoksa C yeterli.
- C'de varsayılan: yeni Slack kanallarında `ack_links` açık mı gelsin (e-postada kapalı)?

## VM KABUL
- C: gerçek Slack çalışma alanında düğmeden onay; Slack bağlantı önizlemesinin (unfurl) onaylamadığını görme.
