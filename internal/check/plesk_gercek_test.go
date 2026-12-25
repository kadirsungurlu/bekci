package check

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestPleskPanoAdresi(t *testing.T) {
	for in, want := range map[string]string{
		"https://h:8443/": "https://h:8443",
		"https://h:8443/login_up.php?success_redirect_url=%2F": "https://h:8443",
		"https://h:8443/smb/web/view":                          "https://h:8443",
		"https://h:8443/admin/server/services?x=1#a":           "https://h:8443",
		"https://h:8443/enterprise/control/agent.php":          "https://h:8443",
		"https://h/panel":                                      "https://h/panel",
	} {
		got, err := pleskChecker{}.Normalize(json.RawMessage(`{"key":"k","url":"` + in + `"}`))
		if err != nil || !strings.Contains(string(got), `"url":"`+want+`"`) {
			t.Errorf("%s -> %s %v", in, got, err)
		}
	}
}

// Servis listesi Plesk Obsidian 18.0.83'ten ölçüldü: PHP 8.3'ü kullanan site yok.
func TestPleskBostaPHP(t *testing.T) {
	list := []pleskService{
		{"web", "Web Server (Apache)", "running"}, {"smtp", "SMTP Server (Postfix)", "running"},
		{"pop3", "Courier POP3 server", "none"},
		{"plesk-php83-fpm", "PHP-FPM 8.3.38", "stopped"}, {"plesk-php84-fpm", "PHP-FPM 8.4.29", "running"},
	}
	up, msg := pleskVerdict(list, "")
	if en := i18n.Message("en", msg); !up || en != "Plesk: 3 services running (stopped PHP-FPM: plesk-php83-fpm)" {
		t.Fatalf("%v %q %q", up, msg, en)
	}
	if up, msg = pleskVerdict(list, "web,plesk-php83-fpm"); up || msg != "Plesk: 1 servis çalışmıyor: plesk-php83-fpm" {
		t.Fatalf("süzgeç: %v %q", up, msg)
	}
	if up, msg = pleskVerdict(list, "smtp server (postfix)"); !up {
		t.Fatalf("ad: %q", msg)
	}
	list[1].State = "stopped"
	if up, msg = pleskVerdict(list, ""); up || msg != "Plesk: 1 servis çalışmıyor: smtp" {
		t.Fatalf("durmuş: %v %q", up, msg)
	}
}

// Hata yanıtları Plesk Obsidian 18.0.83'ten ölçüldü.
func TestPleskHataYanitlari(t *testing.T) {
	for _, d := range []struct{ code, text, en string }{
		{"11003", "PleskAPIInvalidSecretKeyException : key is not found", "Plesk API key rejected: no such key on the server"},
		{"11003", "PleskAPIInvalidSecretKeyException : Invalid secret key usage. Please check logs for details.", "Plesk API key rejected: the key cannot be used from this IP address"},
		{"11003", "baska", "Plesk API key rejected: baska"},
		{"1006", "Access to API via HTTP is not allowed due to security reasons. Use HTTPS instead.", "Plesk API does not work over http://: enter the address as https://<server>:8443"},
		{"1002", "DB query failed: (2002) SQLSTATE[HY000] [2002] No such file or directory", "Plesk cannot reach its own database (MySQL/MariaDB may be stopped)"},
	} {
		if en := i18n.Message("en", pleskErr{"error", d.code, d.text}.message()); en != d.en {
			t.Errorf("%s: %q", d.code, en)
		}
	}
	for code, want := range map[int]string{405: "maintenance mode (HTTP 405)", 503: "maintenance mode (HTTP 503)", 502: "sw-engine", 404: "responded with HTTP 404"} {
		if en := i18n.Message("en", pleskStatus(code, "")); !strings.Contains(en, want) {
			t.Errorf("%d: %q", code, en)
		}
	}
}
