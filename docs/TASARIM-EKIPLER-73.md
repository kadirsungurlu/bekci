# ÜRÜN-73 tasarım notu: ekipler (kullanıcı grubu)

Durum: TASARIM NOTU (2026-12-17). Kod yok. Kaynak: docs/URUN-BOSLUK-2026-12.md 6. tur #73
(Better Stack "Teams", PagerDuty "Teams": kanal, izleyici, yükseltme ekibe bağlanır).

## Ne isteniyor
Kullanıcıları ekip olarak toplamak ve işi kişiye değil ekibe bağlamak: "bu izleyiciler Altyapı ekibinin",
"kesinti Altyapı ekibine bildirilsin", "Olaylar'da yalnız ekibimin olayları". Kişi ekipten çıkınca ayarları
tek tek değiştirmek gerekmesin.

## Bugün olan (kanıt: grep, gelistirme 1a1953b)
- Rol üç düzey (admin/editor/viewer), kullanıcı başına: `store/users.go User.Role`.
- Görünürlük kısıtı kullanıcı başına: `AllMonitors=false` + açık seçim (`PickedMonitorIDs`) + etiket kuralı
  (`user_tags`, migration 30) + sunucular (`user_servers`, migration 12). Ekip yok; 10 kişilik grup için 10 kez seçilir.
- Bildirim yönlendirme kanal başına: `notification_tags` (migration 30, etiketi taşıyan izleyiciler kanala gider),
  yükseltme `notifications.escalate_min` (migration 23). Kanal bir kişiye değil hedefe (Slack, e-posta adresi) bağlı.
- Kişisel iletişim yolları `user_contacts` (ÜRÜN-11a; ios | webpush | email | channel:<id>, gecikmeli adımlar);
  ücretsizde yalnız kayıt, Pro nöbet kanalı (`pro/ic/internal/api/pro_nobet_kanal.go`, tür `oncall`) kullanır.
- Pro müşteri (570, `pro/ic/internal/store/pro_musteri.go`, migration 1000): customer_users/monitors/servers/pages/tags.
  Müşteri kullanıcısı bellekte viewer'a indirilir ve yalnız kapsamı görür (`store/user_scope.go applyRestriction`).

## Ekip ile müşteri farkı (karışmaması için)
| | Müşteri (Pro, var) | Ekip (öneri) |
|---|---|---|
| Kimler | Dış kullanıcı (son müşteri) | Kurum içi kullanıcı |
| Rol | Zorla viewer | Kullanıcının kendi rolü korunur |
| Görünürlük | Yalnız kapsam (kısıt) | Kısıt YOK (ilk sürüm); süzgeç ve sahiplik |
| Amaç | Paylaşım, rapor, logo | Sahiplik, bildirim, nöbet |
Bir kullanıcı hem ekipte hem müşteride olabilir; müşteri kapsamı her zaman üstündür (applyRestriction değişmez).

## Öneri
Ekip = ad + üyeler + sahiplik kuralı. Sahiplik yeni sütunla değil, mevcut etiket kalıbıyla (`team_tags`,
`notification_tags` / `user_tags` ile aynı biçim): "service=odeme etiketli izleyiciler Ödeme ekibinin".
Sebep: etiket kuralları zaten durum sayfası, kanal ve kullanıcı kısıtında çalışıyor; izleyici formuna yeni alan
eklemeden toplu sahiplik verir, CSV/şablon/içe aktarma etkilenmez. Sunucular ilk sürümde sahiplikte yok
(sunucu etiketi yok; gerekirse team_servers ayrı madde).

1. Kayıt (ücretsiz): `teams(id, name, created_at)`, `team_users(team_id, user_id, PK)`, `team_tags(team_id, tag_id, value, PK)`;
   CRUD yalnız yönetici, işlem kaydı team.create/update/delete. Kullanıcı silinince CASCADE.
2. Süzgeç (ücretsiz): `GET /api/monitors?team=<id>` ve `GET /api/incidents?team=<id>|mine` (mine = üyesi olduğum ekipler);
   Olaylar ve İzleyiciler sayfasında "Ekip" süzgeci, mobil ana ekranda ileride.
3. "Ekibe bildir" kanal türü `team` (ücretsiz): {team_id}. Gönderim anında üyelerin kişisel yollarının İLK adımı
   (gecikmesiz) paralel gider; yolu yoksa e-postası. Kişi değişince kanal değişmez. Gecikmeli adımlar, onay
   beklemeli zincir Pro nöbette kalır (ücretsiz/Pro çizgisi bozulmaz). Mevcut notify.RegisterRouter + api.SendContact
   yolu (Pro nöbet kanalının kullandığı) açık depoda zaten var; team kanalı bunun üstüne kurulur.
4. Pro nöbet: çizelgeye `team_id` (isteğe bağlı); katman düzenleyicisi kişi seçerken ekip üyelerini önerir, ekipten
   çıkan kişi katmanda uyarı alır (otomatik silinmez: nöbet çizelgesini sessizce değiştirmek tehlikeli).

Bilinçli olarak YOK: ekibe göre görünürlük kısıtı (rolün yanında ikinci bir yetki ekseni; hata riski yüksek,
mevcut kısıt + Pro müşteri yetiyor), iç içe ekip, ekip yöneticisi rolü (yetki yalnız yönetici).

## Parçalar (her biri 20-25 dk)
- 73a Go: migration 92 (teams, team_users, team_tags; SQLite + PG), /api/teams CRUD (admin), işlem kaydı TR+EN,
  `?team=` süzgeci (izleyici + olay; mine), test SQLite+PG, openapi.
- 73b arayüz: Ayarlar > Ekipler (liste + düzenleyici: üye seçimi, TagRulePicker), Olaylar/İzleyiciler "Ekip" süzgeci TR+EN.
- 73c kanal türü `team` (notify kayıt + lib/notifyTypes.ts şeması), deneme gönderimi, test; belge 07/14 TR+EN.
- 73d (Pro) nöbet çizelgesi team_id + üye önerisi.

## Açık sorular (kullanıcı kararı)
- K1: Ekipler ücretsiz mi? Öneri: 73a-73c ücretsiz (Better Stack ücretsizde de ekip var; Kuma'da yok, fark yaratır),
  73d Pro.
- K2: Ekibe göre görünürlük kısıtı istenir mi? Öneri: hayır (yukarıda gerekçe); talep gelirse ayrı tasarım.
- K3: Sahiplik etiket kuralıyla mı, izleyicide `team_id` sütunuyla mı? Öneri: etiket (toplu, mevcut kalıp);
  sütun tek bakışta okunur ama formda, CSV'de, şablonda, içe aktarmada ayrıca işlenmeli.

VM KABUL: yok (not).
