---
id: support
title: Destek
nav: Destek
description: Bekci iOS uygulaması için sık sorulan sorular ve bize nasıl ulaşacağınız.
section: Bekci
order: 2
path: /destek/
---

Bekci iOS uygulaması kendi kurduğunuz Bekci paneline bağlanır. Sorunların çoğu panel adresi, ağ erişimi ya da panel ayarlarıyla ilgilidir; aşağıdaki yanıtlar önce bunlara bakar. Panelin kendisi için [belgelere](/docs/) ve [sorun giderme sayfasına](/docs/sorun-giderme/) göz atın.

## Panele bağlanamıyorum {#baglanamiyorum}

- Panel adresini tarayıcıda yazdığınız biçimde, `https://` ile girin (ör. `https://uptime.ornek.com`). İnternet üzerindeki paneller için geçerli sertifikalı HTTPS gerekir; `http://` yalnızca yerel ağ adreslerinde (ör. `http://192.168.1.10:8080`) çalışır.
- Telefonun tarayıcısında aynı adresi açın. Açılmıyorsa sorun ağdadır: panel yalnızca iç ağdan ya da VPN üzerinden erişilebiliyor olabilir.
- Uygulama için panel sürümü 1.10 ya da üstü gerekir. Eski panelde "Bu panel mobil uygulamayı henüz desteklemiyor" uyarısını görürsünüz; paneli [güncelleyin](/docs/guncelleme-yedek/).
- Panel bir ters vekil (Nginx, Caddy, Cloudflare) arkasındaysa `/api/mobile/` yollarının engellenmediğinden emin olun.
- Yalnızca denemek istiyorsanız giriş ekranındaki **Örnek paneli dene** düğmesiyle panel olmadan uygulamayı gezebilirsiniz.

## İki adımlı doğrulama (2FA) {#2fa}

Hesabınızda 2FA açıksa parolanızdan sonra uygulama doğrulama kodunu ister. Kimlik doğrulayıcı uygulamanızdaki 6 haneli kodu girin; kodlar 30 saniyede bir değişir, telefonunuzun saatinin otomatik ayarlı olduğundan emin olun. Doğrulayıcıya erişiminiz yoksa kurtarma kodlarınızdan birini kullanabilirsiniz. Kurtarma kodlarınız da yoksa panel yöneticiniz web panelinde Ayarlar > Kullanıcılar bölümünden 2FA'nızı sıfırlayabilir.

## SSO (OIDC) ile giriş {#oidc}

Paneliniz ve uygulama sürümünüz SSO (OIDC) ile mobil girişi destekliyorsa giriş ekranında SSO düğmesi görünür; oturum sistem tarayıcısında açılır ve uygulamaya geri döner. Düğme görünmüyorsa paneli güncelleyin ya da panel yöneticinizden hesabınız için yerel bir parola tanımlamasını isteyin; uygulama kullanıcı adı ve parolayla da giriş yapar.

## Bildirim gelmiyor {#bildirim}

1. iOS Ayarlar > Bildirimler > Bekci bölümünde bildirimlerin açık olduğunu kontrol edin. Odak (Rahatsız Etme) kipi bildirimleri susturabilir.
2. Uygulamada Daha fazla > Uygulama ekranında bildirim izninin durumunu görebilirsiniz; hangi olayların bildirileceğini panel belirler.
3. Panel yöneticinizin iOS bildirimlerini etkinleştirmiş olması gerekir: panel ya kendi Apple anahtarıyla doğrudan gönderir ya da push.bekci.app rölesini kullanır. İkisi de ayarlı değilse test bildirimi bir hata ile döner.
4. Olayın bildirim kurallarının sizi kapsadığını kontrol edin: bildirim yalnızca izleyicinin bağlı olduğu kanallar ve sizin görebildiğiniz izleyiciler için gelir.

Bildirimlerin hangi veriyle iletildiğini [gizlilik politikasında](/gizlilik/#bildirimler) bulabilirsiniz.

## Cihazı kaldırma {#cihaz-kaldirma}

- Bu cihaz için: Daha fazla > Hesap > Bu cihazı panelden kaldır. Cihazın panel erişimi iptal edilir ve bildirim kaydı silinir.
- Başka bir cihazınız için (ör. kaybolan telefon): Daha fazla > Hesap > Bu cihaz ekranındaki diğer cihazlar listesinden ya da web panelinde hesap ayarlarındaki mobil cihazlar bölümünden kaldırın.
- Parolanızı değiştirdiğinizde tüm mobil cihazların erişimi kendiliğinden kaldırılır.

## Bize ulaşın {#iletisim}

Hata bildirimi, öneri ya da sorularınız için [GitHub üzerinden kayıt açın](https://github.com/kadirsungurlu/bekci/issues). Kayıtta uygulama ve panel sürümünü ve sorunu nasıl tekrarlayabileceğimizi yazın; parola, erişim anahtarı ya da panel adresi gibi gizli bilgileri paylaşmayın.
