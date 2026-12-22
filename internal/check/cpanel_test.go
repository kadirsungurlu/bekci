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

func TestCPanelCheck(t *testing.T) {
	body := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json-api/servicestatus" || r.URL.Query().Get("api.version") != "1" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "whm root:ABC123" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte(body))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := cpanelChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return cpanelChecker{}.Check(context.Background(), raw)
	}
	svc := func(name string, inst, en, mon, run any) string {
		b, _ := json.Marshal(map[string]any{"name": name, "display_name": name, "installed": inst, "enabled": en, "monitored": mon, "running": run, "version": "1"})
		return string(b)
	}
	set := func(s ...string) {
		body = `{"metadata":{"result":1,"reason":"OK","version":1,"command":"servicestatus"},"data":{"service":[` + strings.Join(s, ",") + `]}}`
	}
	cfg := `{"url":"` + srv.URL + `/json-api/","token":"ABC123"}`
	set(svc("httpd", 1, 1, 1, 1), svc("exim", 1, 1, 1, 1), svc("named", 0, 0, 0, 0), svc("ftpd", 1, 0, 0, 0))
	ok := "WHM: 2 servis çalışıyor"
	if r := run(cfg); !r.Up || r.Message != ok {
		t.Fatalf("temiz: %+v", r)
	}
	if en := i18n.Message("en", ok); en != "WHM: 2 services running" {
		t.Fatalf("çeviri: %q", en)
	}
	set(svc("httpd", 1, 1, 1, 1), svc("exim", "1", "1", "1", "0"), svc("mysql", 1, 1, 1, 0))
	down := "WHM: 2 servis çalışmıyor: exim, mysql"
	if r := run(cfg); r.Up || r.Message != down {
		t.Fatalf("durmuş: %+v", r)
	}
	if en := i18n.Message("en", down); en != "WHM: 2 services not running: exim, mysql" {
		t.Fatalf("çeviri: %q", en)
	}
	// süzgeç: yalnız httpd; izlenmeyen ftpd de süzgeçte olursa bakılır
	set(svc("httpd", 1, 1, 1, 1), svc("exim", 1, 1, 1, 0), svc("ftpd", 1, 0, 0, 0))
	if r := run(`{"url":"` + srv.URL + `","token":"ABC123","services":" HTTPD "}`); !r.Up || r.Message != "WHM: 1 servis çalışıyor" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"ABC123","services":"httpd,ftpd"}`); r.Up || r.Message != "WHM: 1 servis çalışmıyor: ftpd" {
		t.Fatalf("süzgeç izlenmeyen: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"ABC123","services":"httpd,named"}`); r.Up || r.Message != "WHM: servis bulunamadı ya da kurulu değil: named" {
		t.Fatalf("süzgeç yok: %+v", r)
	}
	body = `{"metadata":{"result":0,"reason":"Access denied"}}`
	if r := run(cfg); r.Up || r.Message != "WHM API hata verdi: Access denied" {
		t.Fatalf("result 0: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "403") {
		t.Fatalf("403: %+v", r)
	}
	body = `<html>cPanel login</html>`
	if r := run(cfg); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("WHM değil: %+v", r)
	}
}

func TestCPanelNormalize(t *testing.T) {
	raw, err := cpanelChecker{}.Normalize(json.RawMessage(`{"url":"https://h.ornek.com:2087/json-api/","token":" T1 ","services":" httpd , ,exim "}`))
	var c CPanelConfig
	json.Unmarshal(raw, &c)
	if err != nil || c.URL != "https://h.ornek.com:2087" || c.User != "root" || c.Token != "T1" || c.Services != "httpd,exim" {
		t.Fatalf("%+v %v", c, err)
	}
	for _, bad := range []string{`{}`, `{"url":"https://h"}`, `{"url":"ftp://h","token":"x"}`, `{"url":"https://h?x=1","token":"x"}`, `{"url":"https://h","token":"a b"}`, `{"url":"https://h","user":"a:b","token":"x"}`} {
		if _, err := (cpanelChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
