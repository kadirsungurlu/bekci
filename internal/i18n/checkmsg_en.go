package i18n

// checkEN kontrol sonucu, olay geçmişi ve sunucu ajanı metinlerinin
// İngilizce karşılıkları (bkz. Message). Anahtar, üreten Go kodundaki Türkçe
// metnin (veya fmt biçim dizgesinin) BİREBİR aynısıdır; kod değişirse burası
// da güncellenmelidir (TestProducerCoverage kaynak kodu tarar ve eksik
// girdiyi yakalar; eşleşmeyen mesaj Türkçe gösterilir, hata olmaz).
//
// Kalıplar: %s / %d / %q / %.0f değişken parçadır; "%%" düz % işaretidir.
// Yakalanan %s/%q parçaları da çevrilmeye çalışılır (iç içe mesajlar:
// "Proxy hatası: Zaman aşımı" → "Proxy error: Timeout").
//
// Terimler: çalışıyor/çalışmıyor → up/down, bakım → maintenance, kontrol
// noktası/konum → location, alt monitör → child monitor.
var checkEN = map[string]string{
	// ---------------------------------------------------------------------
	// Ağ hataları (check.describeErr) — tüm tiplerde ortak
	// ---------------------------------------------------------------------
	"Zaman aşımı":                     "Timeout",
	"zaman aşımı":                     "timeout",
	"Alan adı bulunamadı: %s":         "Domain not found: %s",
	"DNS hatası: %s":                  "DNS error: %s",
	"Bağlantı reddedildi":             "Connection refused",
	"Hedefe ulaşılamıyor":             "Target unreachable",
	"Bağlantı karşı taraftan kesildi": "Connection reset by peer",
	"SSL sertifika hatası: %s":        "SSL certificate error: %s",
	"Ayar okunamadı: %s":              "Could not read settings: %s",
	"İstek oluşturulamadı: %s":        "Could not create request: %s",
	"Bağlantı ayarı geçersiz: %s":     "Invalid connection settings: %s",
	"Bağlanılamadı: %s":               "Could not connect: %s",
	"İç hata":                         "Internal error",

	// ---------------------------------------------------------------------
	// HTTP (http.go, http_extras.go, detail.go)
	// ---------------------------------------------------------------------
	"çok fazla yönlendirme":                                         "too many redirects",
	"Çok fazla yönlendirme (en fazla %d)":                           "Too many redirects (max %d)",
	"OAuth2 token alınamadı: %s":                                    "Could not get OAuth2 token: %s",
	"yanıtta access_token yok":                                      "no access_token in the response",
	"Yanıt başlığı yok: %s":                                         "Response header missing: %s",
	"Yanıt başlığı beklenen değere eşit değil: %s = %q":             "Response header does not equal expected value: %s = %q",
	"Yanıt başlığı beklenen metni içermiyor: %s ~ %q":               "Response header does not contain expected text: %s ~ %q",
	"Yanıt başlığı düzenli ifadeye uymuyor: %s ~ %q":                "Response header does not match regex: %s ~ %q",
	"Yanıt süresi sınırı aşıldı: %d ms (en fazla %d ms)":            "Response time limit exceeded: %d ms (max %d ms)",
	"GraphQL yanıtı JSON değil":                                     "GraphQL response is not JSON",
	"GraphQL hatası (%d): %s":                                       "GraphQL error (%d): %s",
	"GraphQL hatası: %s":                                            "GraphQL error: %s",
	"GraphQL yanıtında data yok":                                    "GraphQL response has no data",
	"Yanıt gövdesi okunamadı: %s":                                   "Could not read response body: %s",
	"Kelime bulundu (olmaması gerekiyordu): %q":                     "Keyword found (it should be absent): %q",
	"Kelime bulunamadı: %q":                                         "Keyword not found: %q",
	"Yanıt geçerli bir JSON değil":                                  "Response is not valid JSON",
	"JSON alanı yok: %s":                                            "JSON field missing: %s",
	"JSON: %s beklenen değerle eşleşmedi (beklenen: %s %s)":         "JSON: %s did not match the expected value (expected: %s %s)",
	"JSON: %s sayısal değil":                                        "JSON: %s is not numeric",
	"Prometheus: %s metriği bulunamadı":                             "Prometheus: metric %s not found",
	"Prometheus: %s koşulu sağlamadı, %d/%d seri (beklenen: %s %s)": "Prometheus: %s failed the condition, %d/%d series (expected: %s %s)",
	"Prometheus seçicisi geçersiz (ör. up{job=\"api\"})":            "Invalid Prometheus selector (e.g. up{job=\"api\"})",
	"Prometheus eşik değeri sayı olmalı":                            "Prometheus threshold must be a number",
	"Kök sertifika (CA) okunamadı":                                  "Could not read the root certificate (CA)",
	"İstemci sertifikası yüklenemedi: %s":                           "Could not load the client certificate: %s",
	"Proxy adresi okunamadı":                                        "Could not parse the proxy URL",
	"Proxy hatası: %s":                                              "Proxy error: %s",
	"(ikili içerik, %d bayt)":                                       "(binary content, %d bytes)",
	"(ikili içerik, %d bayttan büyük)":                              "(binary content, larger than %d bytes)",

	// ---------------------------------------------------------------------
	// DNS
	// ---------------------------------------------------------------------
	"NTP sunucusu isteği reddetti (Kiss-o'-Death: %s)":                             "NTP server refused the request (Kiss-o'-Death: %s)",
	"NTP sunucusu eşitlenmemiş (alarm durumu)":                                     "NTP server is not synchronized (alarm state)",
	"NTP yanıtı gelmedi (zaman aşımı)":                                             "No NTP response (timeout)",
	"Saat farkı %d ms, sınır %d ms (stratum %d)":                                   "Clock offset %d ms, limit %d ms (stratum %d)",
	"Stratum %d, sınır %d (saat farkı %d ms)":                                      "Stratum %d, limit %d (clock offset %d ms)",
	"UDP port kapalı (ICMP port erişilemez)":                                       "UDP port closed (ICMP port unreachable)",
	"Yanıt yok, port kapalı bildirimi de yok (açık ya da süzülmüş)":                "No reply and no port-closed notice (open or filtered)",
	"UDP yanıtı gelmedi (zaman aşımı)":                                             "No UDP reply (timeout)",
	"UDP yanıtı alındı (%d bayt)":                                                  "UDP reply received (%d bytes)",
	"SIP yanıtı değil (geçersiz durum satırı)":                                     "Not a SIP response (invalid status line)",
	"SIP yanıtı gelmedi (zaman aşımı)":                                             "No SIP response (timeout)",
	"RADIUS yanıtı gelmedi (zaman aşımı; sır ya da istemci kaydı yanlış olabilir)": "No RADIUS response (timeout; the secret or client registration may be wrong)",
	"RADIUS yanıtı doğrulanamadı (paylaşılan sır yanlış)":                          "RADIUS response could not be verified (wrong shared secret)",
	"RADIUS yanıtı bozuk":                                                          "Malformed RADIUS response",
	"Beklenmeyen RADIUS yanıt kodu %d":                                             "Unexpected RADIUS response code %d",
	"RADIUS %s":                                                                    "RADIUS %s",
	"RADIUS %s: %s":                                                                "RADIUS %s: %s",
	"%d/%d oyuncu":                                                                 "%d/%d players",
	"%s: %d/%d oyuncu":                                                             "%s: %d/%d players",
	"Oyuncu sayısı %d, en az %d bekleniyor":                                        "Player count %d, at least %d expected",
	"Minecraft yanıtı bozuk":                                                       "Malformed Minecraft response",
	"Minecraft durum yanıtı okunamadı":                                             "Could not read the Minecraft status response",
	"Minecraft sunucusu yanıt vermeden bağlantıyı kapattı":                         "The Minecraft server closed the connection without replying",
	"A2S yanıtı bozuk":                                                             "Malformed A2S response",
	"A2S yanıtı parçalı geldi (desteklenmiyor)":                                    "A2S response arrived split (not supported)",
	"A2S yanıtı gelmedi (zaman aşımı)":                                             "No A2S response (timeout)",
	"A2S meydan okuması tamamlanamadı":                                             "A2S challenge could not be completed",
	"Saat farkı %d ms, stratum %d":                                                 "Clock offset %d ms, stratum %d",
	"Kara listede: %s":                                                             "Blacklisted: %s",
	"Listede değil (%d IP, %d liste)":                                              "Not listed (%d IP, %d lists)",
	"Listede değil (%d IP, %d liste); sorgulanamayan: %s":                          "Not listed (%d IP, %d lists); could not query: %s",
	"Hiçbir liste sorgulanamadı (çözücü engelleniyor olabilir)":                    "No list could be queried (the resolver may be blocked)",
	"%s için A ya da MX kaydı bulunamadı":                                          "No A or MX record found for %s",
	"DNSSEC doğrulanmadı: sunucu yanıtı doğrulanmış (AD) olarak işaretlemedi":      "DNSSEC not validated: the server did not mark the answer as authenticated (AD)",
	"Yetkili sunucular bulunamadı: %s":                                             "Authoritative servers not found: %s",
	"Yetkili sunucu %s: %s":                                                        "Authoritative server %s: %s",
	"Yetkili sunucular farklı yanıt veriyor: %s":                                   "Authoritative servers disagree: %s",
	"NS kaydı bulunamadı":                                                          "No NS record found",
	"adres bulunamadı":                                                             "address not found",
	"DNS yanıtı: %s":                                                               "DNS response: %s",
	"%s kaydı bulunamadı":                                                          "No %s record found",
	"Beklenen değer yok (%s); gelen: %s":                                           "Expected value not found (%s); got: %s",

	// ---------------------------------------------------------------------
	// Docker
	// ---------------------------------------------------------------------
	"Endpoint geçersiz: %s":                        "Invalid endpoint: %s",
	"İçerik ifadesi en fazla %d karakter olabilir": "Content expression can be at most %d characters",
	"İçerik ifadesi geçersiz: %s":                  "Invalid content expression: %s",
	"soket yolu boş":                               "socket path is empty",
	"bilinmeyen endpoint biçimi (unix://, tcp:// veya http(s):// olmalı)": "unknown endpoint format (must be unix://, tcp:// or http(s)://)",
	"Konteyner bulunamadı: %s":                  "Container not found: %s",
	"Docker API hatası: HTTP %d":                "Docker API error: HTTP %d",
	"Docker API yanıtı okunamadı: %s":           "Could not read the Docker API response: %s",
	"Konteyner çalışmıyor (durum: %s)":          "Container is not running (state: %s)",
	"Konteyner çalışıyor ama sağlık durumu: %s": "Container is running but its health status is: %s",
	"Çalışıyor (sağlıklı)":                      "Running (healthy)",
	// Konteyner durumları (check.dockerStatusTR)
	"oluşturuldu":          "created",
	"çalışıyor":            "running",
	"duraklatıldı":         "paused",
	"yeniden başlatılıyor": "restarting",
	"kaldırılıyor":         "removing",
	"sona erdi":            "exited",
	"öldü":                 "dead",

	// ---------------------------------------------------------------------
	// Grup
	// ---------------------------------------------------------------------
	"%d monitör":                        "%d monitors",
	"1 monitör":                         "1 monitor",
	"Grup durumu okunamadı":             "Could not read the group status",
	"Alt monitörlerin durumu okunamadı": "Could not read the child monitor statuses",
	"%d/%d alt monitör çalışmıyor: %s":  "%d/%d child monitors down: %s",
	"%d alt monitör bekliyor: %s":       "%d child monitors pending: %s",
	"1 alt monitör bekliyor: %s":        "1 child monitor pending: %s",
	"Değerlendirilecek alt monitör yok": "No child monitors to evaluate",
	"Tüm alt monitörler çalışıyor (%d)": "All child monitors up (%d)",
	// Grup mesajının sonundaki ek: " (2 bakımda, 1 durdurulmuş)"
	"%s (%d bakımda)":                 "%s (%d in maintenance)",
	"%s (%d durdurulmuş)":             "%s (%d paused)",
	"%s (%d bakımda, %d durdurulmuş)": "%s (%d in maintenance, %d paused)",
	"%d bakımda":                      "%d in maintenance",
	"%d durdurulmuş":                  "%d paused",
	"%s ve %d diğer":                  "%s and %d more",
	// İzleyiciye giden ad içermeyen grup mesajları (api.groupMessageFor)
	"Tüm alt monitörler çalışıyor":            "All child monitors are up",
	"Alt monitörlerden en az biri çalışmıyor": "At least one child monitor is down",
	"Alt monitörler kontrol ediliyor":         "Checking child monitors",

	// ---------------------------------------------------------------------
	// gRPC
	// ---------------------------------------------------------------------
	"Bağlantı oluşturulamadı: %s":                                    "Could not create the connection: %s",
	"Sunucuya bağlanılamadı":                                         "Could not connect to the server",
	"Servis bulunamadı (health check tanımlı değil)":                 "Service not found (no health check defined)",
	"Sunucu sağlık kontrolünü desteklemiyor (grpc.health.v1.Health)": "Server does not support health checks (grpc.health.v1.Health)",
	"Yetkilendirme hatası: %s":                                       "Authorization error: %s",
	"gRPC hatası (%s): %s":                                           "gRPC error (%s): %s",
	"Servis durumu: %s":                                              "Service status: %s",

	// ---------------------------------------------------------------------
	// MongoDB, MySQL, PostgreSQL, MSSQL (sql_common.go)
	// ---------------------------------------------------------------------
	"Ping başarılı":                         "Ping successful",
	"Sorgu çalıştırılamadı: %s":             "Could not run the query: %s",
	"Sorgu sonucu okunamadı: %s":            "Could not read the query result: %s",
	"Sorgu sonuç döndürmedi (beklenen: %q)": "Query returned no rows (expected: %q)",
	"Beklenmeyen sonuç: %q (beklenen: %q)":  "Unexpected result: %q (expected: %q)",
	"Sorgu başarılı (%d satır)":             "Query successful (%d rows)",
	"Sorgu başarılı (1 satır)":              "Query successful (1 row)",
	"Giriş başarısız: kullanıcı adı veya şifre yanlış ya da SQL Server kimlik doğrulaması kapalı (%d)": "Login failed: wrong username or password, or SQL Server authentication is disabled (%d)",
	"Veritabanı açılamadı: veritabanı yok ya da kullanıcının erişim izni yok (%d)":                     "Could not open the database: it does not exist or the user has no access (%d)",

	// ---------------------------------------------------------------------
	// MQTT
	// ---------------------------------------------------------------------
	"Broker'a bağlanıldı":                      "Connected to the broker",
	"Abonelik hatası: %s":                      "Subscription error: %s",
	"Abonelik zaman aşımına uğradı":            "Subscription timed out",
	"Mesaj alındı: %s":                         "Message received: %s",
	"%q konusunda mesaj gelmedi (zaman aşımı)": "No message on topic %q (timeout)",

	// ---------------------------------------------------------------------
	// Ping, TCP, TLS sertifikası, WebSocket, Push
	// ---------------------------------------------------------------------
	"Ping gönderilemedi: %s":                                "Could not send ping: %s",
	"Yanıt yok (%d paketin hiçbiri dönmedi)":                "No reply (none of the %d packets came back)",
	"%d/%d paket":                                           "%d/%d packets",
	"%d/%d paket, %%%.0f kayıp":                             "%d/%d packets, %.0f%% loss",
	"Paket kaybı sınırı aşıldı: %%%.0f (en fazla %%%d); %s": "Packet loss limit exceeded: %.0f%% (max %d%%); %s",
	"Gidiş-dönüş sınırı aşıldı: %d ms (en fazla %d ms); %s": "Round-trip limit exceeded: %d ms (max %d ms); %s",
	"Port açık":                                   "Port open",
	"Sunucu sertifika sunmadı":                    "Server presented no certificate",
	"Sertifika geçerli, bitiş: %s":                "Certificate valid, expires: %s",
	"Sunucu %s kabul ediyor (en az %s isteniyor)": "Server accepts %s (at least %s required)",
	"Ara sertifika eksik: sunucu yayımcı sertifikasını göndermiyor (AIA: %s)": "Missing intermediate certificate: the server does not send its issuer (AIA: %s)",
	"Ara sertifika eksik: sunucu yayımcı sertifikasını göndermiyor":           "Missing intermediate certificate: the server does not send its issuer",
	"Sertifika geçerli, bitiş: %s; OCSP denetlenemedi: %s":                    "Certificate valid, expires: %s; OCSP check failed: %s",
	"Sertifika geçerli, bitiş: %s; OCSP: iptal yok":                           "Certificate valid, expires: %s; OCSP: not revoked",
	"Sertifika iptal edilmiş (OCSP, %s)":                                      "Certificate revoked (OCSP, %s)",
	"sertifika yok":                                                           "no certificate",
	"yayımcı sertifikası yok":                                                 "issuer certificate not available",
	"sertifikada OCSP adresi yok":                                             "certificate has no OCSP address",
	"yanıt okunamadı":                                                         "response could not be read",
	"yanıt süresi dolmuş":                                                     "response expired",
	"yanıtçı sertifikayı tanımıyor":                                           "responder does not know the certificate",
	"geçersiz OCSP adresi":                                                    "invalid OCSP address",
	"istek oluşturulamadı":                                                    "request could not be built",
	"yanıtçıya ulaşılamadı (%s)":                                              "responder unreachable (%s)",
	"yanıtçı HTTP %d döndü":                                                   "responder returned HTTP %d",
	"Mesaj gönderilemedi: %s":                                                 "Could not send the message: %s",
	"Yanıt okunamadı: %s":                                                     "Could not read the response: %s",
	"Bağlantı kuruldu":                                                        "Connection established",
	"Belirtilen sürede push sinyali gelmedi":                                  "No push signal received within the expected time",
	"Push alındı":                                                             "Push received",
	"Açık uyarı yok":                                                          "No open alerts",
	"%d uyarı açık (%s)":                                                      "%d alerts open (%s)",
	"Push: hata bildirildi":                                                   "Push: failure reported",
	"Push alındı, çalışma süresi %d sn":                                       "Push received, run time %d s",
	"Çıkış kodu %d":                                                           "Exit code %d",
	"%s (çıkış kodu %d)":                                                      "%s (exit code %d)",
	"İş bitmedi: başlangıçtan sonra %d sn içinde bitti sinyali gelmedi": "Job did not finish: no completion signal within %d s of start",
	"En uzun çalışma süresi 0-86400 saniye arasında olmalı":             "Maximum run time must be between 0 and 86400 seconds",

	// ---------------------------------------------------------------------
	// Gelen uyarı (incoming)
	// ---------------------------------------------------------------------
	"Şiddet adı en çok 64 karakter olabilir":                "Severity name can be at most 64 characters",
	"En çok %d şiddet seçilebilir":                          "At most %d severities can be selected",
	"Otomatik kapanma 0 (kapalı) ya da %d-%d dakika olmalı": "Auto resolve must be 0 (off) or %d-%d minutes",
	"Geçersiz IP ya da ağ: %s":                              "Invalid IP or network: %s",
	"En çok %d IP ya da ağ girilebilir":                     "At most %d IPs or networks can be entered",
	"Sunucu etiketi en çok 128 karakter olabilir":           "Server label can be at most 128 characters",
	"Gelen uyarı bekleniyor":                                "Waiting for incoming alerts",
	"Kaynak bildirmedi, zaman aşımıyla kapandı":             "Source stopped reporting, closed by timeout",
	"Uyarı":              "Alert",
	"Uyarı kotası doldu": "Alert quota reached",
	"Aynı anda en çok %d açık uyarı tutulur; yeni uyarılar kaydedilmiyor": "At most %d open alerts are kept at once; new alerts are not recorded",
	"%d uyarı kota nedeniyle kaydedilmedi":                                "%d alerts were not recorded due to the quota",
	"Açık uyarı sayısı sınırın altına indi":                               "Open alert count dropped below the limit",
	"Açıklama değişti":                                                    "Description changed",
	"En çok %d eşleme kuralı girilebilir":                                 "At most %d routing rules can be entered",
	"Kural %d: etiket adı boş olamaz":                                     "Rule %d: label name cannot be empty",
	"Kural %d: etiket adı en çok 128, değer en çok 512 karakter olabilir": "Rule %d: label name can be at most 128 and value at most 512 characters",
	"Kural %d: geçersiz düzenli ifade (%s)":                               "Rule %d: invalid regular expression (%s)",
	"Kural %d: en çok %d etiket koşulu olabilir":                          "Rule %d: at most %d label conditions allowed",
	"Kural %d: şiddet adı en çok 64 karakter olabilir":                    "Rule %d: severity name can be at most 64 characters",
	"Kural %d: geçersiz kanal":                                            "Rule %d: invalid channel",
	"Kural %d: en çok %d kanal seçilebilir":                               "Rule %d: at most %d channels can be selected",
	"Kural %d: şiddet, kanal ya da yok say seçilmeli":                     "Rule %d: choose a severity, channels or ignore",

	// ---------------------------------------------------------------------
	// Redis
	// ---------------------------------------------------------------------
	"Anahtar bulunamadı: %s":               "Key not found: %s",
	"Anahtar bulundu: %s":                  "Key found: %s",
	"Beklenmeyen değer: %q (beklenen: %q)": "Unexpected value: %q (expected: %q)",

	// ---------------------------------------------------------------------
	// SFTP / FTP
	// ---------------------------------------------------------------------
	"Özel anahtar okunamadı: %s":                             "Could not read the private key: %s",
	"Sunucu anahtarı değişmiş: %s (beklenen %s)":             "Server host key changed: %s (expected %s)",
	"Giriş reddedildi (kullanıcı adı, parola ya da anahtar)": "Login rejected (username, password or key)",
	"SSH bağlantısı kurulamadı: %s":                          "Could not establish the SSH connection: %s",
	"SSH oturumu açılamadı: %s":                              "Could not open an SSH session: %s",
	"Sunucu SFTP alt sistemini açmadı":                       "Server did not open the SFTP subsystem",
	"SFTP başlatılamadı: %s":                                 "Could not start SFTP: %s",
	"SFTP girişi tamam":                                      "SFTP login OK",
	"SFTP girişi tamam (sunucu anahtarı %s)":                 "SFTP login OK (host key %s)",
	"SFTP girişi tamam, klasör var: %s":                      "SFTP login OK, directory exists: %s",
	"SFTP girişi tamam, dosya var: %s (%d bayt)":             "SFTP login OK, file exists: %s (%d bytes)",
	"SFTP girişi tamam, dosya var: %s":                       "SFTP login OK, file exists: %s",
	"Yol bulunamadı: %s":                                     "Path not found: %s",
	"Yola erişim izni yok: %s":                               "No permission to access the path: %s",
	"Yol denetlenemedi (SFTP durum %d): %s":                  "Could not check the path (SFTP status %d): %s",
	"Yol denetlenemedi: %s":                                  "Could not check the path: %s",
	"Karşılama okunamadı: %s":                                "Could not read the greeting: %s",
	"AUTH TLS reddedildi: %s":                                "AUTH TLS rejected: %s",
	"Giriş yapılamadı: %s":                                   "Could not log in: %s",
	"Giriş reddedildi (%d %s)":                               "Login rejected (%d %s)",
	"FTP girişi tamam":                                       "FTP login OK",
	"FTP girişi tamam, klasör var: %s":                       "FTP login OK, directory exists: %s",
	"FTP girişi tamam, dosya var: %s":                        "FTP login OK, file exists: %s",

	// IMAP / POP3
	"STARTTLS reddedildi: %s":             "STARTTLS rejected: %s",
	"Giriş reddedildi: %s":                "Login rejected: %s",
	"IMAP sunucusu yanıt veriyor":         "IMAP server is responding",
	"POP3 sunucusu yanıt veriyor":         "POP3 server is responding",
	"%s sunucusu yanıt veriyor (%s)":      "%s server is responding (%s)",
	"IMAP girişi tamam":                   "IMAP login OK",
	"POP3 girişi tamam":                   "POP3 login OK",
	"Kullanıcı adı ya da parola çok uzun": "Username or password too long",
	"beklenmeyen karşılama: %s":           "unexpected greeting: %s",
	"beklenmeyen yanıt: %s":               "unexpected response: %s",
	"yanıt satırı çok uzun":               "response line too long",
	"yanıt çok uzun":                      "response too long",

	// E-posta gidiş-dönüş (mailrt)
	"İleti %s sn'de ulaştı":                      "Message arrived in %s s",
	"İleti %d sn içinde posta kutusuna ulaşmadı": "Message did not reach the mailbox within %d s",
	"IMAP araması başarısız: %s":                 "IMAP search failed: %s",
	"IMAP: %s":                                   "IMAP: %s",
	"IMAP karşılama okunamadı: %s":               "Could not read the IMAP greeting: %s",
	"IMAP STARTTLS reddedildi: %s":               "IMAP STARTTLS rejected: %s",
	"IMAP girişi reddedildi: %s":                 "IMAP login rejected: %s",
	"IMAP girişi yapılamadı: %s":                 "IMAP login failed: %s",
	"IMAP klasörü açılamadı: %s":                 "Could not open the IMAP folder: %s",
	"SMTP: %s":                                   "SMTP: %s",
	"SMTP karşılama okunamadı: %s":               "Could not read the SMTP greeting: %s",
	"SMTP EHLO başarısız: %s":                    "SMTP EHLO failed: %s",
	"SMTP STARTTLS başarısız: %s":                "SMTP STARTTLS failed: %s",
	"SMTP girişi reddedildi: %s":                 "SMTP login rejected: %s",
	"SMTP gönderen reddedildi: %s":               "SMTP sender rejected: %s",
	"SMTP alıcı reddedildi: %s":                  "SMTP recipient rejected: %s",
	"SMTP DATA reddedildi: %s":                   "SMTP DATA rejected: %s",
	"SMTP iletiyi kabul etmedi: %s":              "SMTP did not accept the message: %s",

	// ---------------------------------------------------------------------
	// SMTP
	// ---------------------------------------------------------------------
	"Banner okunamadı: %s":                "Could not read the banner: %s",
	"Banner beklenen metni içermiyor: %s": "Banner does not contain the expected text: %s",
	"EHLO başarısız: %s":                  "EHLO failed: %s",
	"STARTTLS gönderilemedi: %s":          "Could not send STARTTLS: %s",
	"SSL handshake hatası: %s":            "SSL handshake error: %s",
	"STARTTLS sonrası EHLO başarısız: %s": "EHLO after STARTTLS failed: %s",
	"Sunucu yanıt verdi":                  "Server responded",

	// ---------------------------------------------------------------------
	// SNMP
	// ---------------------------------------------------------------------
	"Yanıtta değer yok":                "No value in the response",
	"OID bulunamadı: %s":               "OID not found: %s",
	"OID değeri: %s":                   "OID value: %s",
	"OID değeri: %s (beklenen: %s %s)": "OID value: %s (expected: %s %s)",
	"OID değeri sayısal değil: %s":     "OID value is not numeric: %s",

	// ---------------------------------------------------------------------
	// Motor (engine): bakım, ters mod, çok konumlu kontrol, olay geçmişi
	// ---------------------------------------------------------------------
	"Bakımda":                              "In maintenance",
	"Bakımda (%s)":                         "In maintenance (%s)",
	"Ters mod: hedef erişilebilir (%s)":    "Upside down mode: target is reachable (%s)",
	"Ters mod: hedef erişilemiyor (%s)":    "Upside down mode: target is unreachable (%s)",
	"Ters mod: hedef erişilemiyor":         "Upside down mode: target is unreachable",
	"Ana sunucu":                           "Main server",
	"Kontrol noktalarına ulaşılamıyor":     "Check locations unreachable",
	"%s (ulaşılamayan: %s)":                "%s (unreachable: %s)",
	"Kontrol noktasına ulaşılamıyor":       "Check location unreachable",
	"Kontrol noktalarından sonuç gelmiyor": "No results from check locations",
	"%s (sonuç gelmeyen: %s)":              "%s (no results from: %s)",
	"%d/%d konum çalışıyor — %s":           "%d/%d locations up — %s",
	"Sonuç gelmiyor":                       "No results",
	"Çalışıyor":                            "Up",
	"Çalışmıyor":                           "Down",
	"Çalışmıyor: %s":                       "Down: %s",
	"Bakım penceresi başladı; kontroller sürüyor, bildirim gönderilmiyor": "Maintenance window started; checks continue, no notifications are sent",
	"Bakım penceresi bitti": "Maintenance window ended",
	"Hatırlatma bildirimi":  "Reminder notification",
	// Kısmi kesinti (engine/partial.go)
	"Tüm konumlar çalışıyor":                            "All locations are up",
	"Tam kesintiye dönüştü":                             "Escalated to a full outage",
	"Kısmi kesintiden dönüştü":                          "Escalated from a partial reachability outage",            // eski kayıtlar
	"Konum kesintisinden dönüştü":                       "Escalated from a partial reachability outage",            // eski kayıtlar
	"Tam kesinti bitti; konum kesintisi sürüyor":        "Full outage over; partial reachability outage continues", // eski kayıtlar
	"Kısmi erişim kesintisinden dönüştü":                "Escalated from a partial reachability outage",
	"Tam kesinti bitti; kısmi erişim kesintisi sürüyor": "Full outage over; partial reachability outage continues",
	"Konum ayarı kaldırıldı; olay kapatıldı":            "Location settings removed; incident closed",
	// Sunucu olayları (store/incident_kinds.go)
	"Sunucuya ulaşılamıyor":   "Server unreachable",
	"Sunucudan veri gelmiyor": "No data from the server",
	"Uyarı kuralı kaldırıldı veya kapatıldı; olay kapatıldı":                    "Alert rule removed or disabled; incident closed",
	"Sertifika yenilendi veya artık görünmüyor; olay kapatıldı":                 "Certificate renewed or no longer visible; incident closed",
	"Sunucu devre dışı bırakıldı veya metrik toplama kapatıldı; olay kapatıldı": "Server disabled or metric collection turned off; incident closed",
	// store.AddIncidentEvents
	"Kayıt sınırına ulaşıldı; bu olayın sonraki ayrıntıları kaydedilmiyor": "Record limit reached; further details of this incident are not recorded",
	// notify.Dispatcher (bildirim gönderim kaydı)
	"Bildirim gönderildi":             "Notification sent",
	"Bildirim gönderilemedi":          "Notification could not be sent",
	"Bildirim gönderilmedi":           "Notification was not sent",
	"Konteyner listede yok":           "Container is not in the list",
	"Bildirim ertelendi":              "Notification deferred",
	"Bağlı etkin bildirim kanalı yok": "No active notification channel attached",
	// api.incidentNote (kullanıcı işlemi)
	"Monitör ayarları değiştirildi":                 "Monitor settings changed",
	"Monitör durduruldu; olay kapatıldı":            "Monitor paused; incident closed",
	"Monitörün hedefi değiştirildi; olay kapatıldı": "Monitor target changed; incident closed",

	// ---------------------------------------------------------------------
	// Sunucu ajanı: metrik toplanamama nedeni (metrics paketi, ajanda üretilir)
	// ---------------------------------------------------------------------
	"Ajan konteyner içinde çalışıyor ama sunucunun /proc ve /sys dizinleri bağlanmamış; kurulum komutunu güncelleyin":        "The agent runs in a container but the server's /proc and /sys directories are not mounted; update the install command",
	"HOST_PROC=%s altında /proc bulunamadı; sunucunun kök dizini bağlanmamış (-v /:/host:ro), kurulum komutunu kontrol edin": "No /proc found under HOST_PROC=%s; the server's root directory is not mounted (-v /:/host:ro), check the install command",
	"Sunucu metrikleri şimdilik yalnızca Linux ve Windows'ta toplanabiliyor":                                                 "Server metrics can currently only be collected on Linux and Windows",
	"HOST_ROOT verilmemiş, diskler okunamıyor":                                                                               "HOST_ROOT is not set, disks cannot be read",
	"cpu süreleri boş":      "cpu times are empty",
	"Docker API yanıtı: %d": "Docker API response: %d",
	// Sertifika şeffaflığı (CT)
	"CT kaynağı okunamadı, denetim atlandı: %v":     "Could not read the CT source, check skipped: %v",
	"Geçerli sertifika yok":                         "No valid certificates",
	"%d geçerli sertifika; en yeni: %s":             "%d valid certificates; newest: %s",
	"İzin verilmeyen sağlayıcıdan %d sertifika: %s": "%d certificates from a disallowed issuer: %s",
	"crt.sh'ye bağlanılamadı: %v":                   "Could not connect to crt.sh: %v",
	"crt.sh HTTP %d döndü":                          "crt.sh returned HTTP %d",
	"crt.sh yanıtı okunamadı: %v":                   "Could not read crt.sh response: %v",
	"crt.sh yanıtı JSON değil: %v":                  "crt.sh response is not JSON: %v",
	// Dış durum sayfası (Statuspage)
	"Durum sayfasına bağlanılamadı: %v":                                    "Could not connect to the status page: %v",
	"Durum sayfası yanıtı okunamadı: %v":                                   "Could not read the status page response: %v",
	"Durum sayfası HTTP %d döndü":                                          "Status page returned HTTP %d",
	"Durum sayfası yanıtı 1 MiB sınırını aşıyor":                           "Status page response exceeds the 1 MiB limit",
	"Durum sayfası yanıtı JSON değil: %v":                                  "Status page response is not JSON: %v",
	"Yanıt Statuspage biçiminde değil (status ya da components alanı yok)": "Response is not in Statuspage format (no status or components field)",
	"Bileşen %s: %s; olaylar: %s":                                          "Component %s: %s; incidents: %s",
	"Bileşen %s: %s (eşiğin altında); olaylar: %s":                         "Component %s: %s (below threshold); incidents: %s",
	"Bileşen %s: %s":         "Component %s: %s",
	"Bileşen bulunamadı: %s": "Component not found: %s",
	"Yanıtta genel durum (status) yok; bir bileşen adı girin": "Response has no overall status; enter a component name",
	"Durum %s: %s; olaylar: %s":                               "Status %s: %s; incidents: %s",
	"Durum %s (eşiğin altında): %s; olaylar: %s":              "Status %s (below threshold): %s; incidents: %s",
	"Durum %s: %s": "Status %s: %s",
	// Microsoft SNDS
	"SNDS engel: %s; kırmızı: %s; sarı: %s":                                     "SNDS block: %s; red: %s; yellow: %s",
	"Engel yok; son günde trafik verisi yok":                                    "No block; no traffic data for the last day",
	"Engel yok; son gün %d IP: %d yeşil, sarı: %s":                              "No block; last day %d IPs: %d green, yellow: %s",
	"SNDS'ye bağlanılamadı: %v":                                                 "Could not connect to SNDS: %v",
	"SNDS yanıtı okunamadı: %v":                                                 "Could not read SNDS response: %v",
	"SNDS anahtarı reddetti (HTTP %d)":                                          "SNDS rejected the key (HTTP %d)",
	"SNDS HTTP %d döndü":                                                        "SNDS returned HTTP %d",
	"SNDS yanıtı CSV değil (anahtar geçersiz ya da erişim kapatılmış olabilir)": "SNDS response is not CSV (the key may be invalid or access revoked)",
	"SNDS CSV ayrıştırılamadı: %v":                                              "Could not parse SNDS CSV: %v",
	// RabbitMQ
	"RabbitMQ alarmı etkin: %s":                                   "RabbitMQ alarm in effect: %s",
	"Beklenmeyen HTTP yanıtı: %d":                                 "Unexpected HTTP response: %d",
	"RabbitMQ %s, alarm yok, toplam %d mesaj":                     "RabbitMQ %s, no alarms, %d messages in total",
	"Kuyruk bulunamadı: %s":                                       "Queue not found: %s",
	"Kuyruk durumu: %s":                                           "Queue state: %s",
	"Kuyrukta %d mesaj, sınır %d (%d tüketici)":                   "Queue has %d messages, limit %d (%d consumers)",
	"Kuyrukta %d tüketici, en az %d gerekli (%d mesaj)":           "Queue has %d consumers, at least %d required (%d messages)",
	"Kuyrukta %d mesaj, %d tüketici":                              "Queue has %d messages, %d consumers",
	"Yanıt RabbitMQ yönetim API'si gibi görünmüyor":               "Response does not look like the RabbitMQ management API",
	"Kimlik doğrulama başarısız (kullanıcı adı ya da parola)":     "Authentication failed (username or password)",
	"Kullanıcının yetkisi yok (en az monitoring etiketi gerekli)": "User is not authorized (at least the monitoring tag is required)",
	// Kafka
	"En az bir broker adresi gerekli":                     "At least one broker address is required",
	"Yanıt Kafka protokolüne uymuyor":                     "The response does not match the Kafka protocol",
	"Kafka kümesi: %d broker, denetleyici %d":             "Kafka cluster: %d brokers, controller %d",
	"Konu bulunamadı: %s":                                 "Topic not found: %s",
	"Konuya erişim yetkisi yok: %s":                       "Not authorized to access topic: %s",
	"Konu hatası: %s (kod %d)":                            "Topic error: %s (code %d)",
	"%d/%d bölümün lideri yok (%s)":                       "%d/%d partitions have no leader (%s)",
	"%d bölüm, %d bölümde eksik eşleme (%d broker)":       "%d partitions, %d under-replicated (%d brokers)",
	"%d bölüm, hepsinin lideri var (%d broker)":           "%d partitions, all have a leader (%d brokers)",
	"ApiVersions hata kodu %d":                            "ApiVersions error code %d",
	"Broker SASL kimlik doğrulamasını desteklemiyor":      "The broker does not support SASL authentication",
	"Broker %s yöntemini kabul etmiyor (desteklenen: %s)": "The broker does not accept the %s mechanism (supported: %s)",
	"Broker geçersiz SCRAM yanıtı verdi":                  "The broker sent an invalid SCRAM response",
	"SCRAM anahtarı türetilemedi":                         "Could not derive the SCRAM key",
	"Broker SCRAM imzası doğrulanamadı":                   "The broker's SCRAM signature could not be verified",
	"Broker'ın Metadata sürümü desteklenmiyor":            "The broker's Metadata version is not supported",
	"Deneme iletisi için konu gerekli":                    "A topic is required for the test message",
	"Deneme iletisi yazılamadı: %s":                       "Could not write the test message: %s",
	"deneme iletisi yazıldı (bölüm 0, %d ms)":             "test message written (partition 0, %d ms)",
	"%s; deneme iletisi yazıldı (bölüm 0, %d ms)":         "%s; test message written (partition 0, %d ms)",
	"Bölüm 0'ın lideri bulunamadı":                        "Leader of partition 0 not found",
	"Bölüm 0 liderine (%s) bağlanılamadı: %s":             "Could not connect to the partition 0 leader (%s): %s",
	"Broker'ın Produce sürümü desteklenmiyor":             "The broker's Produce version is not supported",
	"Bağlanılan broker bölümün lideri değil":              "The connected broker is not the partition leader",
	"Konuya yazma yetkisi yok: %s":                        "Not authorized to write to topic: %s",
	"Yeterli eşleme yok (NOT_ENOUGH_REPLICAS)":            "Not enough replicas (NOT_ENOUGH_REPLICAS)",
	"Broker yazmayı zamanında onaylamadı":                 "The broker did not acknowledge the write in time",
	"Produce hata kodu %d":                                "Produce error code %d",
	// Çok adımlı HTTP (http_steps)
	"En az bir adım gerekli":                            "At least one step is required",
	"Adım %d/%d '%s': %s":                               "Step %d/%d '%s': %s",
	"%d adım, %d ms":                                    "%d steps, %d ms",
	"Geçersiz yer tutucu: %s":                           "Invalid placeholder: %s",
	"Değişken tanımlı değil: %s":                        "Variable is not defined: %s",
	"Başlıkta kullanılan değer satır sonu içeriyor: %s": "A value used in a header contains a line break: %s",
	"Geçerli bir http:// veya https:// adresi değil":    "Not a valid http:// or https:// URL",
	"'%s' değişkeni bulunamadı (%s)":                    "Variable '%s' not found (%s)",
	"'%s' değişkeninin değeri çok uzun":                 "The value of variable '%s' is too long",
	// engine/trace.go traceSummary (ÜRÜN-59)
	"%s:%d hedefe %d atlamada ulaşıldı": "%s:%d reached in %d hops",
	"%s:%d: hiçbir atlamadan yanıt yok": "%s:%d: no hop responded",
	"%s:%d: son yanıt veren atlama %s":  "%s:%d: last responding hop %s",
}
