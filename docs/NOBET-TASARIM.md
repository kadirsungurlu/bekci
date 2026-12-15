# Nöbet çizelgesi tasarımı (ÜRÜN-11, 2026-12-15)

Durum: TASARIM, kod yok. Kaynak: docs/URUN-BOSLUK-2026-12.md #11 (Better Stack on-call, PagerDuty schedules).
Paket: docs/PRO-PAKET.md tablosunda "Nöbet çizelgesi" zaten **Pro** sütununda. Bu belge buna uyar:
çizelge, devralma ve nöbet yükseltmesi Pro (bekci-pro); açık depoda yalnız genel eklenti noktaları ve kişisel iletişim yolları.

## 1. Bugün ne var (dayanılacak yapı, gelistirme de2216b)
- Kanal düzeyi kurallar: `notifications.quiet_hours` (saat dilimli pencere, kip critical/none), `delay_min`, `escalate_min`
  (N dk açık kalan her olay bu kanala; store/notification_rules.go, notify/dispatcher.go escalate), yedek kanal `fallback` (migration 61).
- Olay onayı / susturma: `incidents.acked_at/acked_by` (migration 29, api/incidents_ack.go; mobil kapsamda da açık).
- Kişiye giden kanallar: iOS (`ios.go`, `Users` = kullanıcı adları), web push (`webpush.go`, `Users`), e-posta (kullanıcı `email`).
- Eksik olan: "şu an kim nöbetçi" bilgisi, nöbet değişimi, kişiye göre kanal seçimi, onaylanmazsa sıradakine geçme.

## 2. Kavramlar
- **Çizelge** (schedule): ad, saat dilimi (IANA), katılımcılar (sıralı kullanıcı listesi), dönüş türü, devir anı.
  - Dönüş türü: `daily` (her gün devir saati HH:MM), `weekly` (haftanın günü + HH:MM), `custom` (N saat; 12 sa vardiya gibi).
  - Başlangıç tarihi (yerel) + ilk nöbetçi sırası. Hesap: geçen dönem sayısı mod katılımcı sayısı.
- **Katman** (layer): tek çizelgede en çok 3 katman; üstteki katmanın boş bıraktığı saatleri alttaki doldurur.
  Örnek: katman 1 mesai dışı (19:00-09:00, hafta sonu) kısıtlı pencere, katman 2 tüm gün. İlk sürümde 1 katman; katman alanı şemada baştan var.
- **Devralma** (override): [başlangıç, bitiş) aralığında belirli kullanıcı nöbetçi. Çakışan devralmalarda en son oluşturulan kazanır.
  "Ben devralıyorum (N saat)" kısayolu (editör+, yalnız kendisi), yönetici herkes adına.
- **Kişisel iletişim yolları** (contact methods): kullanıcının kendi sıralı adımları, ör. "hemen iOS push, 5 dk sonra e-posta, 10 dk sonra SMS".
  Yöntemler: `ios`, `webpush`, `email` (kullanıcı e-postası), `channel:<id>` (var olan bir kanal, ör. kişinin Telegram sohbeti, NetGSM/Twilio numarası).
- **Nöbet kanalı**: yeni kanal türü `oncall` (Pro, notify.RegisterKind ile). Hedef = çizelge kimliği. Monitörler ona sıradan kanal gibi bağlanır;
  gönderimde o anın nöbetçisi bulunur, onun iletişim adımları çalışır.
- **Nöbet yükseltmesi** (oncall escalation): `oncall` kanalının ayarı: `ack_timeout_min` (varsayılan 15), `then` = `next` (çizelgedeki sıradaki kişi)
  | `schedule:<id>` (ikinci çizelge, ör. yöneticiler) | `channel:<id>`; `repeat` (0-3) tur. Olay onaylanınca (`acked_at`) ya da kapanınca durur.

## 3. Hesap kuralları (saf fonksiyon, `oncall.Who(s Schedule, overrides, t) (userID, until)`)
1. t'yi kapsayan devralma varsa o (en son oluşturulan).
2. Yoksa katmanlar yukarıdan aşağı: katmanın kısıt penceresi t'yi kapsıyorsa dönüş hesabı.
3. Dönüş hesabı **yerel takvimle** yapılır (saniye sayarak değil): `daily`/`weekly` devir anları yerel tarih + HH:MM'den
   `time.Date(..., loc)` ile kurulur; yaz saati geçişinde 23/25 saatlik nöbet olur, kayma olmaz. `custom` UTC saat sayar (vardiya sabit uzunlukta).
4. Devre dışı / silinmiş kullanıcı atlanmaz, **boşluk** sayılır (sıra kaymasın diye): o dönem için çizelgenin `gap_fallback`ı
   (yedek kanal ya da tüm yöneticiler) kullanılır ve işlem kaydına + yöneticiye "nöbet boşluğu" uyarısı gider.
5. `until` = bir sonraki devir anı (ya da devralma bitişi); arayüz "kime, ne zamana kadar" gösterir.
Bu fonksiyon tablolu testle kapanır: DST (Europe/Istanbul sabit, Europe/Berlin Mart/Ekim), artık gün, katman boşluğu, devralma çakışması.

## 4. Bildirim akışı
1. Olay açılır -> `Dispatcher.Notify` -> `oncall` kanalı -> `Who(now)` -> kişinin iletişim adımları kuyruğa (`notification_queue`, mevcut kalıcı kuyruk;
   her adım `delay` ile, sebep `oncall_step`).
2. Kanalın sessiz saatleri `oncall` kanalında YOK SAYILIR (nöbetin amacı bu); kişisel adımlar ilgili kanalın kendi sessiz saatine uymaz.
   Düzelme bildirimi yalnız sorun bildirimini almış kişiye gider (mevcut `notification_deliveries` eşleşmesi kişi başına anahtar ile).
3. `ack_timeout_min` dolmuş, olay açık ve onaysızsa `then` adımı; her yükseltme olay geçmişine `oncall_escalated` kaydı ("<kişi> 15 dk onaylamadı, <sonraki>").
4. Devir anında açık olay varsa yeni nöbetçiye "devraldığın açık olaylar" özeti (tek ileti) gider; eski nöbetçinin bekleyen adımları iptal edilmez (onay herkesi durdurur).
5. Onay her yoldan aynı uç: web, mobil (bildirim eylemi "Onayla", mobil kapsamda zaten açık), e-postadaki imzalı bağlantı (yeni, kısa ömürlü belirteç; ayrı parça).
6. iOS: nöbet bildirimi `interruption-level: time-sensitive` (critical alert Apple izni ister; açık soru 2). Web push `requireInteraction`.

## 5. Şema (Pro migration'ları, `pro_migrations` n>=1000)
- `oncall_schedules` (id, name, tz, rotation `daily|weekly|custom`, handoff_time, handoff_weekday, shift_hours, start_date, gap_fallback, created_at)
- `oncall_layers` (id, schedule_id, ord, restrict JSON (gün + saat pencereleri; boş = hep)), `oncall_members` (layer_id, ord, user_id)
  UYGULAMA (11d, 2026-12-15): ayrı tablolar yerine `oncall_schedules.layers` JSON (oncall.Layer listesi; en çok 3x50, tek okumada Who). Migration 1004 (1003 müşteri kanalı).
- `oncall_overrides` (id, schedule_id, user_id, start_at, end_at, created_by, created_at)
- Açık depoda (ücretsiz, kişisel ayar): `user_contacts` (id, user_id, ord, method, target, delay_min) — Pro yoksa yalnız "Hesap > Bildirim yollarım"
  olarak görünür ve kullanılmaz; ayrı migration (son+1, şu an 65).
- `oncall_pages` (incident_id, schedule_id, user_id, step, sent_at, acked_at) — kimin hangi adımda arandığı; olay ayrıntısı ve rapor buradan.
  UYGULAMA (11e, 2026-12-15): `notification_queue` yerine Pro `oncall_steps` (migration 1005; incident_id, notification_id, schedule_id, user_id, step, method, event, state pending|sent|failed|skipped, due_at, done_at, payload) = kişisel adım kuyruğu + arama geçmişi (oncall_pages yerine). Açık depoda kanca `notify.RegisterRouter` (kanal türü gönderimi üstlenir, sessiz saat atlanır) + `api.SendContact`. Kişisel adımı olmayana iOS + e-posta; olaysız bildirimde yalnız gecikmesiz adımlar.

## 6. API (Pro, kapı `nobet`, GET de 402 değil: nöbetçiyi görmek ücretsiz gösterge için açık olabilir -> açık soru 1)
- `GET/POST /api/pro/nobet/cizelgeler`, `GET/PUT/DELETE /api/pro/nobet/cizelgeler/{id}` (yönetici)
- `GET /api/pro/nobet/cizelgeler/{id}/takvim?from&to` (dilimler: başlangıç, bitiş, kullanıcı, kaynak rotation|override)
- `POST /api/pro/nobet/cizelgeler/{id}/devralma` (editör yalnız kendi adına), `DELETE .../devralma/{oid}`
- `GET /api/pro/nobet/simdi` (tüm çizelgelerin şu anki nöbetçisi; görüntüleyici; mobil `home`a da eklenir)
- `GET /api/pro/nobet/ical/{belirteç}` (kişisel takvim aboneliği, belirteç SHA-256 özetli, iptal edilebilir)
- Açık depo: `GET/PUT /api/auth/contacts` (kendi iletişim adımları), yönetici `GET /api/users/{id}/contacts`.
- İşlem kaydı: çizelge oluştur/değiştir/sil, devralma, iletişim adımı değişikliği, nöbet boşluğu.

## 7. Arayüz
- Pro menüde "Nöbet": çizelge listesi (ad, şu an nöbetçi, ne zamana kadar, sonraki kişi), düzenleyici (katılımcı sürükle-sırala, dönüş, devir saati,
  saat dilimi), 14 günlük yatay takvim şeridi (kişi başına renk, devralmalar taralı), "Devral" düğmesi.
- Hesap > "Bildirim yollarım": sıralı adımlar + "Kendime deneme gönder".
- Genel bakış başlığında küçük "Nöbetçi: <ad>" göstergesi (yalnız çizelge varsa); olay ayrıntısında "Arananlar" zaman çizelgesi (oncall_pages).
- iOS: ana ekranda nöbetçi satırı, "Devral" eylemi (müdahale düzeyi, Face ID onayı gerekmez); ayrı iOS parçası.

## 8. Bilinçli olarak dışarıda
- Telefonla sesli arama (Twilio Voice) ilk turda yok; SMS kanalları var. Takvim dışa aktarma yalnız ICS, Google/Outlook iki yönlü eşitleme yok.
- Ücret/izin günü yönetimi, adil dağıtım istatistiği (sonraki tur raporu).

## 9. Açık sorular (kullanıcı)
1. Ücretsiz sürümde "Nöbetçi" göstergesi (salt okuma) görünsün mü, yoksa tamamen kilitli menü mü? Öneri: kilitli menü (PRO-PAKET ile tutarlı).
2. iOS critical alert (sessizi deler) için Apple'a özel izin başvurusu yapılsın mı? Öneri: şimdilik time-sensitive.
3. Nöbet kanalında kanal sessiz saatlerini yok saymak varsayılan mı, seçenek mi? Öneri: varsayılan yok say, seçenekle uy.

## 10. Parçalar (her biri 20-25 dk; sıra bağımlılığa göre)
- ÜRÜN-11a açık depo: `user_contacts` migration + `GET/PUT /api/auth/contacts` + doğrulama (yöntem izin listesi, en çok 5 adım, gecikme 0-60) + test.
- ÜRÜN-11b açık depo: Hesap > "Bildirim yollarım" arayüzü (TR+EN) + "kendime deneme".
- ÜRÜN-11c Pro: `oncall` paketi saf `Who()` + tablolu testler (DST, katman, devralma, boşluk). Şema yok.
- ÜRÜN-11d Pro: şema (1003+) + store CRUD + `/api/pro/nobet/cizelgeler` uçları + kapı `nobet` + işlem kaydı + test.
- ÜRÜN-11e Pro: `oncall` kanal türü (RegisterKind) + kişisel adımları kalıcı kuyruğa koyma + düzelme eşleşmesi + test.
- ÜRÜN-11f Pro: nöbet yükseltmesi (ack_timeout, then, repeat) + `oncall_pages` + olay geçmişi kaydı + test.
  UYGULAMA (2026-12-15): kanal ayarı then/ack_timeout_min (vars. 15, 1-240)/repeat (0-3); oncall_steps'te `escalate` işareti (Step = tur) vadesinde olay açık+onaysızsa hedef adımları kuyruğa + olay geçmişi `oncall_escalated` (data from/to/min/round/channel). next = bu olayda aranmamış ilk sonraki nöbetçi (Who ileri devirler), kalmadıysa boşluk yedeği. Pro ic/internal/api/pro_nobet_yukselt.go, test TestProNobetYukseltme.
- ÜRÜN-11g Pro: arayüz liste + düzenleyici + 14 gün şeridi + devralma.
- ÜRÜN-11h Pro: devralma kısayolu, `GET /simdi`, genel bakış göstergesi, olay ayrıntısında "Arananlar".
- ÜRÜN-11i Pro: ICS aboneliği; ÜRÜN-11j iOS: nöbetçi satırı + devral + time-sensitive.
- ÜRÜN-11k belge: site 13-entegrasyonlar (en 13-integrations) içine "Nöbet" bölümü ya da yeni 17-nobet.md (TR+EN) + openapi.
VM KABUL (toplu): iki kullanıcılı gerçek panelde devir anı (yerel saatle), onaylanmayan olayın sıradakine geçmesi, iOS/web push/e-posta adımları.
