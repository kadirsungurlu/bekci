# ÜRÜN-72 tasarım notu: olay birleştirme (aynı kökten olayları tek olay altında)

Durum: 72a Go YAPILDI (2026-12-17: store/incident_merge.go migration 91, api/incidents_merge.go, GET .../children; dispatcher değişmedi: birleştirmede ebeveynin onay/susturması açık çocuklara kopyalanır, sonrakiler yayılır). 72b/72c bekliyor. Kaynak: docs/URUN-BOSLUK-2026-12.md 6. tur #72 (Better Stack, PagerDuty).

## Ne isteniyor
Bir ağ/ortak bağımlılık düşünce 30 izleyici 30 ayrı olay açar. Nöbetçi bunları "tek olay" olarak görmek,
tek kez onaylamak, tek not/olay sonrası yazmak ister. PagerDuty "merge incidents", Better Stack "incident grouping".

## Bugün olan (kanıt: grep, gelistirme)
- `incidents` tablosu tek kökten: kind (monitor/server_*/mesh/incoming/manual), monitor_id|server_id, acked_at/acked_by/snoozed_until
  (store/incident_ack.go), notlar/olay sonrası (store/incident_notes.go), geçmiş (incident_events). Üst/alt olay sütunu YOK.
- Bildirim tarafında gürültü zaten iki yerde azaltılıyor: ÜRÜN-2 bağımlılık (engine/depends.go, tanımlıysa alt izleyici susar) ve
  ÜRÜN-46 toplu kesinti özeti (notify/group.go, kanal group_sec penceresinde tek ileti; olaylar ayrı kalır, docs/TOPLU-KESINTI-46.md).
- Ack bildirimi durdurur (notify/ack_test.go TestAckStopsReminderAndEscalation): hatırlatma + eskalasyon olay başına.
- SLA/uptime olaydan değil heartbeat özetinden (stats_hourly) hesaplanır; Pro SLA raporu olay listesini yalnız döküm için okur
  (pro ic/internal/store/pro_rapor.go SLAOlaylari, kind='monitor').
- Genel durum sayfası: izleyici kesintileri + elle olaylar (api/public_incidents.go); neden gösterilmez.

## Seçenekler
| | Yol | Artı | Eksi |
|---|---|---|---|
| A | Elle birleştirme: `incidents.parent_id` (aynı tabloda), yönetici/editör listede çoklu seçip "Birleştir" | Küçük şema; olaylar kendi zaman/neden kaydını korur; geri alınabilir (ayır) | Elle; gece 03:00'te kimse birleştirmez, ilk bildirim dalgası yine gider |
| B | Otomatik gruplama: açılış anında kural (aynı etiket/sunucu/konum + N sn pencere) varsa yeni olay açık "ana" olaya bağlanır | Bildirim tek gider (ana olay), ack tek | Yanlış gruplama riski (ilgisiz iki kesinti); kural dili + açıklama gerekir; ÜRÜN-46 ile çakışır |
| C | Hiç birleştirmeme, yalnız görünüm: olay listesinde aynı dakikada açılanları "kesinti dalgası" olarak katla + toplu onay | Şema yok, en ucuz; mevcut toplu işlem kalıbı | Gerçek tek olay değil: not/olay sonrası yine tek tek |

## Öneri
1. İlk sürüm A + C'nin toplu onayı (2 parça):
   - 72a Go: migration `incidents.parent_id INTEGER REFERENCES incidents(id) ON DELETE SET NULL` (+ dizin);
     `POST /api/incidents/merge {parent_id, ids[]}` ve `POST /api/incidents/{id}/unmerge` (editör+, görünürlük Server.canSeeIncident
     her olay için; yalnız aynı müşteri kapsamı, elle olay `manual` ebeveyn olabilir ama çocuk olamaz; zincir yok: ebeveynin ebeveyni
     olmaz, çocuk çocuk edinemez); işlem kaydı `incident.merge/unmerge`; incident_events'e her iki tarafa `merged` kaydı.
     Ack/snooze ebeveyne yapılınca açık çocuklara da uygulanır (tek tx, AckIncident döngüsü) -> hatırlatma/eskalasyon hepsinde durur.
     Birleştirilmiş çocuğun yeni hatırlatması gitmez (dispatcher: parent_id dolu + ebeveyn ack'li ise ack gibi davran).
     Test SQLite + PG: birleştir, ack yayılımı, ayır, kapsam reddi, döngü reddi.
   - 72b arayüz: olay listesinde seçim + "Birleştir" (ebeveyn seçimi), IncidentDetail "Bağlı olaylar" kartı (çocuk listesi, Ayır),
     çocukta "Şu olaya bağlı" satırı; liste varsayılan çocukları ebeveyn altında katlar; TR+EN; openapi; belge 07 TR+EN (72c).
2. Bildirim (D1): birleştirme GEÇMİŞE dönük bildirimi değiştirmez; birleştirme anında kanala ileti GİTMEZ (gürültü azaltma amacı).
   Çocuklar düzelince olağan "düzeldi" iletisi gider ama ebeveyn ack'liyse ÜRÜN-46 grup penceresi zaten toplar. Ayrı "birleştirildi"
   bildirimi yok.
3. Genel sayfa (D2): monitör kesintileri aynı kalır (her izleyici kendi satırında, çünkü abone grup seçimi ÜRÜN-53 izleyiciye bağlı).
   Ebeveyn bir `manual` olaysa genel sayfada yalnız o gösterilir, çocuk monitör kesintileri o olayın "etkilenen izleyiciler" listesine
   katılır ve ayrı satır olarak gizlenir. Ebeveyn monitör olayıysa genel sayfa değişmez.
4. SLA (D3): etkisi yok. Uptime heartbeat'ten; birleştirme kesinti süresini değiştirmez, olay sayısını raporda değiştirir:
   Pro SLA raporundaki "olay sayısı" çocukları saymaz (parent_id IS NULL), süre toplamı değişmez. Bu ayrım raporda dipnotla yazılır.
5. Otomatik gruplama (B) şimdi yapılmaz: bağımlılık (ÜRÜN-2) + grup özeti (ÜRÜN-46) bildirim tarafını zaten karşılıyor;
   talep gelirse B, açılışta "aynı sunucu (monitors.server_id) + 120 sn" tek kuralıyla, varsayılan kapalı ayar olarak eklenir.

## Açık sorular (kullanıcı)
- Birleştirme yetkisi editör mü, yalnız yönetici mi? (Öneri: editör, ack ile aynı.)
- Mobil (iOS) olay listesinde birleştirme ilk sürümde yok; yalnız "bağlı olay" satırı gösterilsin mi?
- Otomatik gruplama (B) için talep var mı?

## VM KABUL
- 72a/72b sonrası: 5 izleyiciyi aynı anda düşürüp listeden birleştir, ebeveyni onayla -> çocuklarda hatırlatma/eskalasyon gitmez;
  ayır -> çocuk eski durumuna (onaylı kalır) döner; Pro SLA raporunda süre aynı, olay sayısı düşer.
