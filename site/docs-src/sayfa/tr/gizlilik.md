---
id: privacy
title: Gizlilik politikası
nav: Gizlilik
description: Bekci iOS uygulaması ve bekci.app sitesi hangi veriyi nereye gönderir, neyi hiç toplamaz.
section: Bekci
order: 1
path: /gizlilik/
---

Son güncelleme: 9 Aralık 2026. Bu metin Bekci iOS uygulaması ("uygulama") ve bekci.app sitesi için geçerlidir.

## Kısaca {#kisaca}

- Bekci kendi sunucunuzda çalışan bir izleme panelidir. Uygulama yalnızca sizin girdiğiniz panel adresine bağlanır.
- Bekci geliştiricisi sizin hakkınızda veri toplamaz, saklamaz, satmaz. Uygulamada hesap açma, analitik, reklam, izleme (tracking) ya da üçüncü taraf SDK yoktur.
- Uygulamada gördüğünüz izleyiciler, olaylar, sunucular ve kullanıcılar sizin panelinizin veritabanındadır; bu verinin sorumlusu paneli kuran kişi ya da kurumdur.

## Uygulama hangi veriyi nereye gönderir {#veri-akisi}

| Veri | Nereye gider | Neden |
|---|---|---|
| Panel adresi, kullanıcı adı, parola, 2FA kodu | Yalnızca sizin paneliniz | Oturum açmak için. Parola cihazda saklanmaz. |
| Cihaz erişim anahtarı | Panelinizde özet olarak, cihazda Anahtarlık'ta | Sonraki isteklerde kimlik doğrulama |
| Cihaz adı ve model | Yalnızca sizin paneliniz | Hesap > Bu cihaz ve panelde cihaz listesi |
| Bildirim ve Canlı Etkinlik belirteçleri (push token) | Sizin paneliniz; bildirim açıksa ileti için push.bekci.app rölesi ve Apple | Olay bildirimi göndermek için |

Uygulama konum, kişiler, fotoğraflar, sağlık verisi, reklam kimliği (IDFA) ya da cihazdaki başka uygulamalar hakkında hiçbir bilgiye erişmez.

## Bildirimler ve push.bekci.app rölesi {#bildirimler}

Bildirimleri yalnızca siz açarsanız ve panel yöneticiniz iOS bildirimlerini etkinleştirdiyse alırsınız. Apple'ın bildirim hizmeti (APNs) bir uygulama anahtarı gerektirdiği için paneller iki yoldan birini kullanır:

- **Doğrudan:** Panel kendi Apple anahtarıyla Apple'a gönderir. Bu durumda Bekci altyapısı hiç devreye girmez.
- **Röle:** Panel bildirimi push.bekci.app adresindeki röleye gönderir, röle de Apple'a iletir. Röle yalnızca iletim için şunları alır: panel kimliği (rastgele bir değer), cihaz belirteci ve bildirim metni (ör. izleyici adı ve durum).

Röle bildirim metnini ve panel adresini saklamaz, günlüğe yazmaz. İşletim günlüğünde yalnızca zaman, panel kimliğinin ilk 8 karakteri, belirtecin son 6 karakteri, Apple bildirim ortamı (deneme ya da yayın), panelin bağlandığı ağın özeti (IPv4'te /24, IPv6'da /48 ağ adresi; tam IP adresi yazılmaz), gönderim sonucu ve süresi bulunur; bu günlük en çok 14 gün saklanır, sonra kendiliğinden silinir. Kalıcı olarak yalnızca panel kimliği, panel anahtarının özeti ve sayaçlar tutulur (kötüye kullanımı sınırlamak için).

Bildirimleri istediğiniz an iOS Ayarlar > Bildirimler > Bekci bölümünden kapatabilirsiniz; cihazı panelden kaldırdığınızda belirteç de silinir.

## Face ID {#face-id}

Silme gibi tehlikeli işlemler Face ID onayı ister. Yüz verisi Apple tarafından cihazda işlenir ve uygulamaya hiç verilmez. Onay için Secure Enclave içinde bir imza anahtarı oluşturulur; gizli anahtar cihazdan çıkmaz, panele yalnızca açık anahtar ve imzalar gider.

## Cihazda saklananlar {#cihazda}

Erişim anahtarı ve onay anahtarı iOS Anahtarlık'ta, panel adresi ve görünüm tercihleri uygulamanın kendi ayarlarında durur. Ana ekran araç takımı (widget) bağlı panelin adresini ve son özeti yalnızca cihazdaki ortak Anahtarlık grubunda tutar. "Örnek paneli dene" kipi hiçbir panele bağlanmaz; veriler cihazda üretilir.

## Cihazı kaldırma ve hesap silme {#silme}

- **Bu cihazı kaldırmak:** Uygulamada Daha fazla > Hesap > Bu cihazı panelden kaldır (ya da Çıkış yap). Cihazın panel erişimi iptal edilir, bildirim kaydı panelden silinir ve cihazdaki oturum ile anahtarlar temizlenir. Diğer cihazlarınızı Daha fazla > Hesap > Bu cihaz ekranından ya da web panelinden kaldırabilirsiniz.
- **Hesabı silmek:** Hesaplar sizin panelinizde durur; Bekci geliştiricisinde hesabınız yoktur. Uygulamada Daha fazla > Hesap > Hesabı sil size bu yolu gösterir: hesabınızın silinmesini panel yöneticinizden isteyin (web paneli: Ayarlar > Kullanıcılar). Silinen kullanıcının tüm cihazlarının erişimi de kalkar. Paneli kendiniz kurduysanız kullanıcıyı oradan silebilirsiniz.
- Uygulamayı silmek cihazdaki verileri de siler.

## bekci.app sitesi {#site}

Site çerez, analitik ya da üçüncü taraf betik kullanmaz. Sunucu, güvenlik ve işletim için standart erişim günlüğü (IP adresi, adres, zaman) tutabilir.

## Çocuklar {#cocuklar}

Uygulama sunucu ve hizmet izlemeye yönelik bir yönetim aracıdır; çocuklara yönelik değildir ve bilerek çocuklardan veri toplamaz.

## Değişiklikler ve iletişim {#iletisim}

Bu politika değişirse güncel metin bu sayfada yayımlanır ve tarih güncellenir. Sorularınız için [GitHub üzerinden yazın](https://github.com/kadirsungurlu/bekci/issues). Destek sayfası: [/destek/](/destek/).
