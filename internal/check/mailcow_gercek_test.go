package check

import (
	"net/http"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

// Gövdeler mailcow 2026-12a (mailcow-dockerized) üzerinde 2026-12-25 ölçüldü.
func TestMailcowGercekHatalar(t *testing.T) {
	const h500 = "<center style='font-family:sans-serif;'>Connection to %s failed.<br /><br />The following error was reported:<br/>0 - getaddrinfo failed"
	for _, tc := range []struct {
		code       int
		body, want string
	}{
		{401, `{"type":"error","msg":"api access denied for ip 172.17.0.1"}`, "mailcow bu IP adresine API izni vermiyor: 172.17.0.1 adresini API'nin izinli IP listesine ekleyin"},
		{401, `{"type":"error","msg":"authentication failed"}`, "mailcow API anahtarını reddetti: anahtar yanlış ya da API kapalı"},
		{500, strings.Replace(h500, "%s", "dockerapi container", 1), "mailcow arayüzü dockerapi'ye ulaşamıyor (dockerapi-mailcow durmuş olabilir)"},
		{500, strings.Replace(h500, "%s", "Redis", 1), "mailcow arayüzü Redis'e ulaşamıyor (redis-mailcow durmuş olabilir)"},
		{500, strings.Replace(h500, "%s", "database", 1), "mailcow arayüzü veritabanına ulaşamıyor (mysql-mailcow durmuş olabilir)"},
		{502, "<html>502 Bad Gateway</html>", "mailcow arayüzü yanıt vermiyor (HTTP 502): php-fpm-mailcow durmuş ya da açılıyor olabilir"},
		{301, "", "mailcow yönlendirdi (HTTP 301): adresi https:// ile ve MAILCOW_HOSTNAME adıyla girin"},
		{400, "<center>The plain HTTP request was sent to HTTPS port</center>", "Bu port HTTPS bekliyor: adresi https:// ile girin"},
		{200, "null", "mailcow kapsayıcı listesi boş: dockerapi-mailcow yanıt vermiyor olabilir"},
	} {
		ok, msg := mailcowContainers(MailcowConfig{}, tc.code, []byte(tc.body))
		if ok || msg != tc.want {
			t.Errorf("%d: %v %q, beklenen %q", tc.code, ok, msg, tc.want)
		}
		if en := i18n.Message("en", msg); en == msg {
			t.Errorf("çeviri yok: %q", msg)
		}
	}
}

func TestMailcowGercekYoksay(t *testing.T) {
	body := []byte(`{"postfix-mailcow":{"container":"postfix-mailcow","state":"exited"},
		"postfix-tlspol-mailcow":{"container":"postfix-tlspol-mailcow","state":"running"},
		"olefy-mailcow":{"container":"olefy-mailcow","state":"paused"}}`)
	for ign, want := range map[string]string{
		"":              "mailcow'da 2/3 kapsayıcı çalışmıyor (sınır 0): olefy-mailcow (paused), postfix-mailcow",
		"postfix":       "mailcow'da 1/2 kapsayıcı çalışmıyor (sınır 0): olefy-mailcow (paused)",
		"olefy,postfix": "mailcow çalışıyor: 1/1 kapsayıcı",
		"olefy,postf":   "mailcow kapsayıcılarının hepsi yok sayılıyor: yok sayma listesini daraltın",
	} {
		if _, msg := mailcowContainers(MailcowConfig{Ignore: ign}, http.StatusOK, body); msg != want {
			t.Errorf("%q: %q, beklenen %q", ign, msg, want)
		}
	}
	if !mailcowPostfixDown(body) || mailcowPostfixDown([]byte(`{}`)) || mailcowPostfixDown([]byte(`null`)) {
		t.Error("postfix durumu")
	}
}
