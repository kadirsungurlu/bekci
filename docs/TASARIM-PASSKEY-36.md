# ÜRÜN-36 tasarım notu: passkey / WebAuthn ile iki adımlı doğrulama

Durum: TASARIM NOTU (2026-12-17). Kod yok. Uygulama parçaları en altta (36a-36e); 36a'ya başlamadan önce
"Kararlar" bölümündeki K1-K3 onaylanmalı (bağımlılık, alan adı zorunluluğu, parolasız giriş kapsamı).
Kaynak: docs/URUN-BOSLUK-2026-12.md 3. tur #36.

## Bugün olan (kanıt: grep, gelistirme)
- 2FA yalnız TOTP + kurtarma kodu: api/twofactor.go (`verifySecondFactor` method "totp"/"recovery",
  `beginTwoFactorLogin` -> `{two_factor_required, challenge}`, `finishTwoFactor` web ve mobil ortak,
  `resetUserTwoFactor` yönetici sıfırlaması), store/twofactor.go (migration 6: users.totp_*, recovery_codes).
- 2FA zorunluluğu (ÜRÜN-54): api/auth.go `need2FA` -> Require2FA off/admins/all; OIDC, API anahtarı, mobil muaf.
- Dış adres: BASE_URL, yoksa yönetici oturumundan öğrenilen adresler (api/dis_adres.go `learnOrigin`, `knownBase`).
- Mobil: iOS uygulaması kendi Secure Enclave P-256 anahtarıyla tehlikeli işlemleri imzalar (521, api/mobile_confirm.go);
  bu WebAuthn değildir, dokunulmaz.
- CSP (api/server.go) `navigator.credentials` kullanımını engellemez; değişiklik gerekmez.

## Bağımlılık ölçümü (2026-12-17)
`github.com/go-webauthn/webauthn v0.18.2` (BSD-3) dolaylı olarak getirir: fxamacker/cbor, go-webauthn/x, golang-jwt/jwt/v5,
google/go-tpm, google/uuid, go-viper/mapstructure, tinylib/msgp, philhofer/fwd, x448/float16.
Boş bir ikiliye eklenince boyut 1,9 MB -> 10,2 MB (tek başına ölçüm; Bekci'de x/crypto, uuid ortak olduğundan fark daha az,
36a'da gerçek ikilide ölçülür).

## Kararlar (öneri)
- K1 Kütüphane: go-webauthn kullan. Kendi kodumuzu yazmıyoruz (NTLM/Kafka/SFTP'de kütüphanesiz gittik, ama burada CBOR/COSE
  ayrıştırma + imza doğrulama güvenlik sınırında; yaygın, denetlenmiş kütüphane daha az risk). Tasdik (attestation) "none":
  cihaz modeli doğrulanmaz, AAGUID yalnız görüntü adı için saklanır. Böylece TPM/Apple tasdik yolları çalışmaz ama paket gelir;
  ikili boyutu kabul edilmezse seçenek B: yalnız ES256/RS256/EdDSA + "none" destekleyen ~400 satırlık kendi doğrulayıcı
  (fxamacker/cbor tek bağımlılık). Öneri A.
- K2 RP kimliği (alan adı): BASE_URL ayarlıysa onun sunucu adı. BASE_URL yoksa passkey ekleme kapalı ve arayüz nedenini söyler
  ("Passkey için Ayarlar'da panel adresi (BASE_URL) gerekir"). Öğrenilen adreslerden seçmiyoruz: RP kimliği değişirse
  kayıtlı tüm passkey'ler çalışmaz, bu yüzden tek ve sabit kaynak. Origin denetimi: BASE_URL kökü (+ loopback geliştirme).
  HTTPS zorunlu (tarayıcı kuralı; localhost hariç). Alan adı değişirse kullanıcılar TOTP/kurtarma koduyla girip yeniden ekler;
  sürüm notu ve belge bunu söyler.
- K3 Kapsam: ilk sürümde passkey YALNIZ ikinci adım (parola + passkey). Parolasız giriş (keşfedilebilir kimlik, kullanıcı adı yok)
  ayrı parça 36c, isteğe bağlı ayar. Neden: 2FA zorunluluğu, giriş IP listesi, hız sınırı parola yolunda kurulu; ikinci adım
  bunların hepsini olduğu gibi kullanır.
- K4 Kurtarma: passkey eklemek 2FA'yı açar; ilk 2FA yöntemi (TOTP ya da passkey) açılırken kurtarma kodları üretilir (bugünkü akış
  `twoFactorEnable` ile aynı). Son passkey silinirse ve TOTP yoksa 2FA kapanır (Require2FA açıksa engellenir: 400).
- K5 Mobil: passkey'li kullanıcının iOS girişi. Kendi barındırılan panellerde "associated domains" kurulamaz, uygulama içinde WebAuthn
  yok. Çözüm 36e: mobil giriş ekranında "Tarayıcıyla giriş" (ASWebAuthenticationSession, mevcut OIDC mobil akışı 503'ün kodu/
  tek kullanımlık değişimi aynen: oidc_mobile_codes). O gelene kadar passkey'li kullanıcı mobilde kurtarma kodu ya da TOTP kullanır;
  mobil login/2fa yanıtı `methods` listesiyle bunu söyler.

## Veri (36a, migration N = son+1)
```
CREATE TABLE webauthn_credentials (
  id INTEGER PRIMARY KEY,            -- PG: BIGSERIAL (RegisterMigrationDialect)
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  cred_id BLOB NOT NULL UNIQUE,      -- PG: BYTEA
  public_key BLOB NOT NULL,          -- COSE anahtarı
  sign_count BIGINT NOT NULL DEFAULT 0,
  aaguid BLOB, transports TEXT NOT NULL DEFAULT '',
  backup_eligible INTEGER NOT NULL DEFAULT 0, backup_state INTEGER NOT NULL DEFAULT 0,
  name TEXT NOT NULL DEFAULT '', created_at BIGINT NOT NULL, last_used_at BIGINT NOT NULL DEFAULT 0);
CREATE TABLE webauthn_sessions (     -- tören durumu, 5 dk, tek kullanım
  id_hash TEXT PRIMARY KEY, user_id INTEGER NOT NULL, kind TEXT NOT NULL, data TEXT NOT NULL, expires_at BIGINT NOT NULL);
ALTER TABLE users ADD COLUMN webauthn_handle BLOB;  -- 64 bayt rastgele, ilk kayıtta; kullanıcı kimliği dışarı sızmaz
```
- Kullanıcı başına en çok 10 passkey. sign_count geri giderse (0 değilse) doğrulama reddedilir + işlem kaydı (kopya anahtar şüphesi).
- Yedeğe girmez (TOTP sırrı gibi); kullanıcı silinince CASCADE. webauthn_sessions saatlik bakımda budanır.

## Uçlar
- Oturumlu (Hesap > İki adımlı doğrulama), hepsi parola tekrar ister (`checkPassword`, bugünkü kurulum gibi):
  `GET /api/auth/passkeys`, `POST /api/auth/passkeys/register/begin` -> PublicKeyCredentialCreationOptions
  (residentKey preferred, userVerification preferred, excludeCredentials = mevcutlar), `POST .../register/finish {name, credential}`,
  `PUT /api/auth/passkeys/{id}` (ad), `DELETE /api/auth/passkeys/{id}`. İşlem kaydı passkey.add/remove.
- Giriş ikinci adım: `beginTwoFactorLogin` yanıtına `methods: ["totp","passkey","recovery"]` (sahip olunanlar).
  `POST /api/auth/login/2fa/passkey/begin {challenge}` -> RequestOptions (allowCredentials = kullanıcınınkiler),
  `POST /api/auth/login/2fa/passkey/finish {challenge, credential}` -> `finishTwoFactor` ile ortak tamamlayıcı
  (challenge harcanır, `limited` hız sınırı, `denyLoginIP`), işlem kaydı detail "2FA passkey".
- `verifySecondFactor` method "passkey" eklenir; `need2FA`, `twoFactorStatus` passkey'i 2FA sayar (`totp_enabled OR passkey var`).
- `resetUserTwoFactor` (yönetici) passkey'leri de siler.
- openapi.yaml güncellenir.

## Arayüz (36b)
- settings/TwoFactor: "Passkey'ler" kartı: liste (ad, eklenme, son kullanım, eşitlenebilir rozeti backup_state), Ekle (ad + parola),
  yeniden adlandır, sil (ConfirmDialog). BASE_URL yoksa ya da `window.PublicKeyCredential` yoksa kart açıklamalı EmptyState.
- Auth.svelte 2FA adımı: passkey varsa önce "Passkey ile doğrula" düğmesi (otomatik başlatma YOK; kullanıcı hareketi gerekir),
  altında "Kod gir" bağlantısı. Hatalar (NotAllowedError iptal, InvalidStateError) TR+EN düz metin.
- ForceTwoFactor (ÜRÜN-54) ekranında passkey de seçenek.
- base64url <-> ArrayBuffer dönüşümü lib/webauthn.ts (tarayıcı JSON yardımcıları `PublicKeyCredential.parseCreationOptionsFromJSON`
  varsa onlar, yoksa elle).

## Güvenlik notları
- Origin ve RP kimliği kütüphanede sabit BASE_URL'den; istek Host başlığına güvenilmez.
- userVerification "preferred": passkey ikinci adım olduğundan UV zorunlu değil (parola zaten birinci etken). 36c parolasız girişte
  "required".
- Tören durumu sunucuda (webauthn_sessions, özet anahtarlı), çerezde değil; 5 dk, tek kullanım.
- CSRF: mevcut `X-Uptime: 1` kuralı yeter; giriş uçları zaten muafiyet listesinde değil, aynı kalır.

## Parçalar (KUYRUK'a)
- 36a (Go): bağımlılık + migration + kayıt/giriş uçları + `verifySecondFactor`/`need2FA`/sıfırlama; testler kütüphanenin
  sanal doğrulayıcı yerine elle üretilmiş ES256 kimlikle (testdata) kayıt -> giriş -> sign_count geri gitme reddi; SQLite + PG.
- 36b (arayüz): TwoFactor kartı + Auth/ForceTwoFactor adımı TR+EN, 1920 + 390.
- 36c (isteğe bağlı): parolasız giriş (keşfedilebilir kimlik, `POST /api/auth/passkey/begin|finish`, ayar passkey_login).
- 36d belge: site 14 güvenlik TR+EN (BASE_URL + HTTPS şartı, alan adı değişince yeniden ekleme, mobil durum).
- 36e mobil "Tarayıcıyla giriş" köprüsü (iOS + /api/mobile/web-login, oidc mobil akışıyla ortak).

VM KABUL: Playwright CDP sanal doğrulayıcısı (`WebAuthn.addVirtualAuthenticator`) ile kayıt + giriş e2e; gerçek cihazda
Safari/iCloud Anahtar Zinciri ve Chrome + Android passkey'i ile HTTPS test panelinde giriş.
