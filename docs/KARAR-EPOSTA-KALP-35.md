# ÜRÜN-35 karar notu: e-postayla kalp atışı

Durum: KARAR NOTU (2026-12-17). Kod yok; uygulama için kullanıcı/yönetici seçimi bekler.
Kaynak: docs/URUN-BOSLUK-2026-12.md 3. tur #35 (Healthchecks.io: her denetime `<uuid>@hc-ping.com` adresi).

## Ne isteniyor
Yedekleme yazılımı, NAS, yönlendirici gibi yalnız e-posta gönderebilen cihazlar işi bitince bir adrese posta atar;
posta gelmezse push izleyicisi gibi DOWN olur. Konu/gövdede "failed/error" geçerse hemen DOWN (Healthchecks "fail" sözcüğü).

## Bugün olan (kanıt: grep, gelistirme 9d98e57)
- `GET|POST /api/push/{token}` (api/server.go) + push gövdesinin ilk 10 KB'ı son çıktı olarak saklanır (ÜRÜN-57, store/push_output.go).
- IMAP istemcisi var: check/mailrt.go (`mailRTIMAP`, `mailRTSearch` UID SEARCH, `mailRTDelete`), check/mail.go (imap/pop3 denetimi).
- Gelen SMTP dinleyicisi YOK; panel imajında 25. port açılmıyor, compose'ta da yok.

## Seçenekler
| | Yol | Artı | Eksi |
|---|---|---|---|
| A | Panele gömülü gelen SMTP (25/2525), adres `<push-belirteci>@<alan>` | Healthchecks ile birebir | MX kaydı + 25. port (çoğu bulutta kapalı, ev hattında engelli), spam/kötüye kullanım yüzeyi, TLS sertifikası, kuyruk; Docker'da port yetkisi; çoğu kurulumda çalışmaz |
| B | Panel bir posta kutusunu IMAP ile yoklar; `bekci+<slug>@alan` (artı adresleme) ya da konudaki belirteç eşleşir -> push sinyali | Gelen port/MX gerekmez; mevcut IMAP kodu; kullanıcının var olan kutusu (Gmail uygulama parolası, Plesk kutusu) | Gecikme = yoklama aralığı (60 sn); kutu kimliği sır olarak saklanır; işlenen ileti silinir/taşınır |
| C | Dış e-posta yönlendirme -> webhook (Cloudflare Email Workers, Mailgun/SendGrid Inbound Parse) `POST /api/push/{token}` | Sıfır kod, bugün çalışır | Kullanıcı dış hizmet kurar; belge işi |

## Öneri
1. Hemen (kod yok, 20 dk): C'yi belgele: site 07 push bölümüne "E-postadan sinyal" alt başlığı
   (Cloudflare Email Routing + Worker örneği: gelen postanın konusu/gövdesi `fetch(POST /api/push/<belirteç>)` ile, "fail" sözcüğünde `?status=down`).
2. Ürün yolu: B. Tasarım:
   - Ayarlar > Genel "Gelen posta kutusu" (IMAP host/port/tls/kullanıcı/parola, klasör; parola settings'te maskeli, monitorSecrets kalıbı).
   - Push izleyicisine `email_match` (varsayılan: slug; adres `kutu+<slug>@alan` ya da konuda `[bekci:<slug>]`), `fail_words` (varsayılan `fail,error,hata,başarısız`).
   - Tek yoklayıcı (engine, 60 sn): UNSEEN UID SEARCH, başlık + ilk 10 KB gövde, eşleşen izleyiciye engine push sinyali (gövde ÜRÜN-57 son çıktısına),
     işlenen ileti `\Deleted` + EXPUNGE (ya da "Bekci" klasörüne MOVE). Eşleşmeyen dokunulmaz.
   - Gönderen doğrulaması yok (SMTP düzeyinde sahte gönderen kolay): eşleşme anahtarı belirteç kadar gizli olmalı -> slug yerine izleyicinin push belirteci önerilir; slug yalnız isteğe bağlı.
   - Parçalar: 35a ayar + yoklayıcı + test (sahte IMAP, check/mail_test kalıbı), 35b form alanları + TR/EN + belge 07, 35c openapi/işlem kaydı.
3. A yapılmaz (kurulumların çoğunda 25. port yok; güvenlik yüzeyi bir izleme panelinin işi değil).

## Açık soru (karar sahibi)
- B'ye geçilsin mi, yoksa yalnız C belgesi yeterli mi? Pro mu ücretsiz mi (öneri: ücretsiz, push'un uzantısı).
