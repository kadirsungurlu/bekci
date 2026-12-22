package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestDirectAdminCheck(t *testing.T) {
	body := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/CMD_API_SHOW_SERVICES" || r.URL.Query().Get("json") != "yes" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if u, p, _ := r.BasicAuth(); u != "admin" || p != "LK_1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(body))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := directAdminChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return directAdminChecker{}.Check(context.Background(), raw)
	}
	cfg := `{"url":"` + srv.URL + `/CMD_API_SHOW_SERVICES","username":"admin","password":"LK_1"}`
	// URL kodlu biçim
	body = "directadmin=ON&exim=ON&httpd=ON&named=ON"
	ok := "DirectAdmin: 4 servis çalışıyor"
	if r := run(cfg); !r.Up || r.Message != ok {
		t.Fatalf("temiz: %+v", r)
	}
	if en := i18n.Message("en", ok); en != "DirectAdmin: 4 services running" {
		t.Fatalf("çeviri: %q", en)
	}
	body = "exim=ON&mysqld=OFF&named=stopped&httpd=ON"
	down := "DirectAdmin: 2 servis çalışmıyor: mysqld, named"
	if r := run(cfg); r.Up || r.Message != down {
		t.Fatalf("durmuş: %+v", r)
	}
	if en := i18n.Message("en", down); en != "DirectAdmin: 2 services not running: mysqld, named" {
		t.Fatalf("çeviri: %q", en)
	}
	// JSON biçimi (düz ve iç içe)
	body = `{"httpd":"ON","exim":{"status":"running"},"dovecot":"OFF"}`
	if r := run(cfg); r.Up || r.Message != "DirectAdmin: 1 servis çalışmıyor: dovecot" {
		t.Fatalf("json: %+v", r)
	}
	// süzgeç: büyük/küçük harf, bulunamayan down
	if r := run(`{"url":"` + srv.URL + `","username":"admin","password":"LK_1","services":" HTTPD , exim"}`); !r.Up || r.Message != "DirectAdmin: 2 servis çalışıyor" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"admin","password":"LK_1","services":"httpd,pureftpd"}`); r.Up || r.Message != "DirectAdmin: servis bulunamadı: pureftpd" {
		t.Fatalf("süzgeç yok: %+v", r)
	}
	body = `{}`
	if r := run(cfg); r.Up || r.Message != "DirectAdmin servis listesi boş" {
		t.Fatalf("boş: %+v", r)
	}
	body = "error=1&text=You+cannot+execute+that+command&details=admin+level+required"
	msg := "DirectAdmin API hata verdi: You cannot execute that command admin level required"
	if r := run(cfg); r.Up || r.Message != msg {
		t.Fatalf("hata: %+v", r)
	} else if en := i18n.Message("en", msg); en != "DirectAdmin API returned an error: You cannot execute that command admin level required" {
		t.Fatalf("çeviri: %q", en)
	}
	body = `{"error":"1","text":"Login key not allowed","result":"CMD_API_SHOW_SERVICES"}`
	if r := run(cfg); r.Up || r.Message != "DirectAdmin API hata verdi: Login key not allowed CMD_API_SHOW_SERVICES" {
		t.Fatalf("json hata: %+v", r)
	}
	body = "<html>login</html>"
	if r := run(cfg); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("DA değil: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"admin","password":"yanlis"}`); r.Up || !strings.HasPrefix(r.Message, "DirectAdmin kimliği reddedildi (HTTP 401)") {
		t.Fatalf("401: %+v", r)
	} else if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "DirectAdmin credentials rejected (HTTP 401)") {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(`{"url":"` + srv.URL + `/yok","username":"admin","password":"LK_1"}`); r.Up || r.Message != "DirectAdmin yanıtı HTTP 404" {
		t.Fatalf("404: %+v", r)
	}
	red := httptest.NewServer(http.RedirectHandler("/login", http.StatusFound))
	defer red.Close()
	if r := run(`{"url":"` + red.URL + `","username":"admin","password":"LK_1"}`); r.Up || !strings.Contains(r.Message, "yönlendirdi (HTTP 302 -> /login)") {
		t.Fatalf("yönlendirme: %+v", r)
	} else if en := i18n.Message("en", r.Message); !strings.Contains(en, "redirected (HTTP 302 -> /login)") {
		t.Fatalf("çeviri: %q", en)
	}
}

func TestDirectAdminNormalize(t *testing.T) {
	raw, err := directAdminChecker{}.Normalize(json.RawMessage(`{"url":"https://d.ornek.com:2222/CMD_API_SHOW_SERVICES/","username":" admin ","password":"k","services":" httpd , ,exim "}`))
	var c DirectAdminConfig
	json.Unmarshal(raw, &c)
	if err != nil || c.URL != "https://d.ornek.com:2222" || c.Username != "admin" || c.Services != "httpd,exim" {
		t.Fatalf("%+v %v", c, err)
	}
	for _, bad := range []string{`{}`, `{"url":"https://h","username":"a"}`, `{"url":"ftp://h","username":"a","password":"b"}`, `{"url":"https://h?x=1","username":"a","password":"b"}`, `{"url":"https://h","username":"a:b","password":"c"}`, `{"url":"https://u:p@h","username":"a","password":"b"}`, `{"url":"https://h","username":"a","password":"b\nc"}`} {
		if _, err := (directAdminChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
