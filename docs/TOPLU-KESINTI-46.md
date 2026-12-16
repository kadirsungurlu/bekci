# Toplu kesinti özeti (ÜRÜN-46)

Sorun: ağ ya da ortak bir bağımlılık düşünce N izleyici aynı dakika içinde
ayrı ayrı bildirim üretir (telefona 30 ileti). Bağımlılık (ÜRÜN-2) yalnız
tanımlıysa susturur.

## Kararlar
- D1 Kanal ayarı: `notifications.group_sec` (migration 77, 0 = kapalı, en çok
  600 sn). Varsayılan kapalı: mevcut kanalların davranışı değişmez.
- D2 Kapsam: yalnız monitör olaylarının `down` ve `up` bildirimleri. Hatırlatma,
  sertifika, sunucu uyarıları, mesh, gelen uyarı, eskalasyon, örnek bildirim ve
  yönlendirilen (nöbet) kanallar hemen gider.
- D3 Yer: kural hattının sonunda (tür süzgeci, eşleştirme, gecikme, sessiz saat
  sonrası), gönderimden hemen önce. Böylece gecikme ve sessiz saat kuralları
  önce uygulanır; ertelenenler vadede yine pencereye girer.
- D4 Pencere: kanal + tür başına ilk bildirim pencereyi açar (kayan değil,
  sabit). Bitince tek bildirim kaldıysa olağan ileti, birden çoksa tek özet:
  başlık "N izleyici çalışmıyor / tekrar çalışıyor", gövde her monitör için bir
  satır (kesintide neden, düzelmede süre), en çok 20 ad + "ve N daha".
- D5 Kayıt: her olayın teslimat tablosuna ve işlem geçmişine ayrı kayıt
  (`grouped: N`); eşleştirme (düzelme yalnız kesinti gittiyse) ve eskalasyon
  bozulmaz.
- D6 Bellekte tutulur; panel kapanırken bekleyen pencereler hemen gönderilir.
  Çökmede en çok bir pencerelik bildirim kaybolabilir (kabul edildi; kuyruğa
  yazmak her kesintide ek DB yazımı demek).
- D7 Bildirim gecikmesi en çok `group_sec` kadar artar; arayüz bunu söyler.

## Parçalar
- 46a (yapıldı): store + API (`group_sec`, PUT'ta yoksa korunur) + dispatcher
  (notify/group.go) + test (TestGroupSummary) + openapi.
- 46b (yapıldı): arayüz (bildirim kanalı formu, kurallar bölümünde "Toplu kesinti özeti"
  0/30/60/120/300 sn), TR+EN, site belgesi 07 (bildirim kuralları).
