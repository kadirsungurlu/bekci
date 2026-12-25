package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestPleskCheck(t *testing.T) {
	body := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/enterprise/control/agent.php" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		req, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(req), "<services_state/>") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Header.Get("KEY") != "K-123" {
			w.Write([]byte(`<?xml version="1.0"?><packet version="1.6.9.1"><system><status>error</status><errcode>1001</errcode><errtext>Authentication failed</errtext></system></packet>`))
			return
		}
		w.Write([]byte(body))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := pleskChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return pleskChecker{}.Check(context.Background(), raw)
	}
	svc := func(id, name, state string) string {
		return "<srv><id>" + id + "</id><title>" + name + "</title><state>" + state + "</state></srv>"
	}
	set := func(s ...string) {
		body = `<?xml version="1.0" encoding="UTF-8"?><packet version="1.6.9.1"><server><get><result><status>ok</status><services_state>` + strings.Join(s, "") + `</services_state></result></get></server></packet>`
	}
	cfg := `{"url":"` + srv.URL + `/enterprise/control/agent.php","key":"K-123"}`
	set(svc("web", "Web Server (Apache)", "running"), svc("mail", "SMTP Server (Postfix)", "running"), svc("spamassassin", "SpamAssassin", "unknown"))
	ok := "Plesk: 2 servis çalışıyor"
	if r := run(cfg); !r.Up || r.Message != ok {
		t.Fatalf("temiz: %+v", r)
	}
	if en := i18n.Message("en", ok); en != "Plesk: 2 services running" {
		t.Fatalf("çeviri: %q", en)
	}
	set(svc("web", "Web", "running"), svc("mail", "Mail", "stopped"), svc("dns", "DNS", "Stopped"))
	down := "Plesk: 2 servis çalışmıyor: mail, dns"
	if r := run(cfg); r.Up || r.Message != down {
		t.Fatalf("durmuş: %+v", r)
	}
	if en := i18n.Message("en", down); en != "Plesk: 2 services not running: mail, dns" {
		t.Fatalf("çeviri: %q", en)
	}
	// süzgeç: id ya da ad, büyük/küçük harf; unknown süzgeçte down
	set(svc("web", "Web Server (Apache)", "running"), svc("mail", "Mail", "stopped"), svc("spamassassin", "SpamAssassin", "unknown"))
	if r := run(`{"url":"` + srv.URL + `","key":"K-123","services":" WEB , web server (apache)"}`); !r.Up || r.Message != "Plesk: 2 servis çalışıyor" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","key":"K-123","services":"web,spamassassin"}`); r.Up || r.Message != "Plesk: 1 servis çalışmıyor: spamassassin" {
		t.Fatalf("süzgeç unknown: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","key":"K-123","services":"web,fail2ban"}`); r.Up || r.Message != "Plesk: servis bulunamadı: fail2ban" {
		t.Fatalf("süzgeç yok: %+v", r)
	}
	set()
	if r := run(cfg); r.Up || r.Message != "Plesk servis listesi boş" {
		t.Fatalf("boş: %+v", r)
	}
	body = `<packet><server><get><result><status>error</status><errcode>1006</errcode><errtext>Permission denied</errtext></result></get></server></packet>`
	if r := run(cfg); r.Up || r.Message != "Plesk API hata verdi: Permission denied" {
		t.Fatalf("result error: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","key":"yanlis"}`); r.Up || r.Message != "Plesk API anahtarı reddedildi: Authentication failed" {
		t.Fatalf("1001: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "Plesk API key rejected: Authentication failed" {
		t.Fatalf("çeviri: %q", en)
	}
	body = `<html>Plesk login</html>`
	if r := run(cfg); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("Plesk değil: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/yok","key":"K-123"}`); r.Up || r.Message != "Plesk yanıtı HTTP 404" {
		t.Fatalf("404: %+v", r)
	}
}

func TestPleskNormalize(t *testing.T) {
	raw, err := pleskChecker{}.Normalize(json.RawMessage(`{"url":"https://h.ornek.com:8443/enterprise/control/agent.php","key":" K1 ","services":" web , ,mail "}`))
	var c PleskConfig
	json.Unmarshal(raw, &c)
	if err != nil || c.URL != "https://h.ornek.com:8443" || c.Key != "K1" || c.Services != "web,mail" {
		t.Fatalf("%+v %v", c, err)
	}
	for _, bad := range []string{`{}`, `{"url":"https://h"}`, `{"url":"ftp://h","key":"x"}`, `{"url":"https://h?x=1","key":"x"}`, `{"url":"https://h","key":"a b"}`, `{"url":"https://u:p@h","key":"x"}`} {
		if _, err := (pleskChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
