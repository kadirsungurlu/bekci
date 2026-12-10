# iOS gerçek cihaz kabul listesi (554'ten kalanlar)

Tek oturumda, gerçek iPhone ve (varsa) iPad ile denenir. Her adımda beklenen sonuç
yazılıdır; tutmayan adımın numarasını ve bir ekran görüntüsünü not etmek yeterli.

## Ön koşullar
- TestFlight'tan son yapı (gelistirme üzerindeki en son TestFlight numarası) kurulu.
- Panel en az mobil SSO içeren sürümde (1.11.1 adayı, migration 60). Canlı panel henüz
  bu sürümde değilse SSO adımı (A) panel yükseltilene kadar ertelenir; B-D yine yapılır.
- Panelde OIDC ayarlı (Ayarlar > Giriş ve SSO > Tek oturum açma) ve bir kullanıcı SSO kimliğine bağlı.
  Sağlayıcının izinli yönlendirme adresleri panelin mevcut geri dönüş adresidir; uygulama
  için ayrıca adres eklenmez (uygulamaya dönüş `bekci://oidc` ile panel yapar).
- Cihazda Face ID (ya da Touch ID) ve cihaz parolası tanımlı.

## A. SSO ile giriş
1. Uygulamayı ilk kez aç, panel adresini yaz, "Tek oturum (SSO) ile giriş"e bas.
   Beklenen: sistem oturum sayfası açılır, sağlayıcının giriş ekranı gelir.
2. Sağlayıcıda giriş yap. Beklenen: uygulamaya kendiliğinden dönülür, Durum sekmesi açılır.
3. Panelde Ayarlar > Hesap > Mobil cihazlar: cihaz listede; İşlem kaydında "SSO ile giriş yaptı".
4. Adres alanı boşken SSO düğmesine bas. Beklenen: "adres" uyarısı, imleç adres alanına gider.
5. (İsteğe bağlı) SSO kimliği panelde hiçbir kullanıcıyla eşleşmeyen hesapla dene.
   Beklenen: "SSO hesabınız bu panelde bir kullanıcıyla eşleşmedi" iletisi, uygulama açık kalır.
6. Sağlayıcı sayfasında Vazgeç. Beklenen: giriş ekranına dönülür, hata kutusu çıkmaz ya da kısa ileti.

## B. Face ID uygulama kilidi
1. Daha fazla > Uygulama > "Uygulama kilidi"ni aç. Beklenen: Face ID sorulur, onaylanınca anahtar açık kalır.
2. Uygulamayı arka plana al, 2 sn sonra geri dön. Beklenen: içerik gizli, "Bekci kilitli" ekranı,
   Face ID kendiliğinden sorulur; onaylanınca kaldığın sayfa açılır.
3. Uygulama değiştiricide (yukarı kaydırıp bekle) Bekci önizlemesi. Beklenen: içerik görünmez.
4. Açık bir alt sayfa (ör. bakım formu) varken arka plana al, dön. Beklenen: kilit alt sayfanın da üstünü kapatır.
5. Face ID'yi bilerek başarısız et, sonra "Kilidi aç" ile cihaz parolasını gir. Beklenen: açılır.
6. Uygulamayı tamamen kapatıp aç. Beklenen: açılışta kilit sorulur.
7. Kilidi kapat. Beklenen: arka plandan dönüşte kilit yok.

## C. iPad bölünmüş görünüm (iPad varsa)
1. Yatay konumda aç. Beklenen: solda liste, sağda ayrıntı (Olaylar, Sunucular, İzleyiciler).
2. Sunucular: bir sunucu seç. Beklenen: CPU/Bellek/Disk sütunları eşit genişlikte, taşma yok.
3. Olay ayrıntısında alt eylem çubuğu (Onayla / Ertele) ayrıntı sütunu içinde kalır.
4. Dikey konuma çevir, sonra Slide Over / Split View'da uygulamayı dar aç.
   Beklenen: telefon yerleşimine geçer, metin kesilmez, sekmeler çalışır.
5. Klavye bağlıysa: arama alanı ve geri tuşu çalışır (isteğe bağlı).

## D. Cihaz kaldırma
1. Daha fazla > Hesap > "Bu cihazı panelden kaldır" > onayla.
   Beklenen: giriş ekranına dönülür; panelde Mobil cihazlar listesinden cihaz düşer.
2. Bu sırada bildirim gönderen bir olay oluştur (ya da kanal Test gönder). Beklenen: cihaza bildirim GELMEZ.
3. Yeniden giriş yap; Daha fazla > Bu cihaz > Diğer cihazlar'dan başka bir cihazı kaldır
   (yönetim düzeyi gerekir). Beklenen: Face ID onayı sorulur, cihaz listeden düşer.
4. Uçak kipinde 1. adımı dene. Beklenen: "Cihaz kaldırılamadı" iletisi, oturum açık kalır.

## Sonuç bildirimi
Tutmayan adımları "A3, C2" gibi numarayla ve ekran görüntüsüyle iletmen yeterli;
düzeltmeler kuyruğa P0 olarak girer.
