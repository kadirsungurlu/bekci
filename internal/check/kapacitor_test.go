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

func TestKapacitorCheck(t *testing.T) {
	mode, tasks := "ok", ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mode == "auth" {
			if u, p, ok := r.BasicAuth(); !ok || u != "kap" || p != "gizli1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		switch {
		case mode == "yok":
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/kapacitor/v1/ping":
			w.Header().Set("X-Kapacitor-Version", "1.7.6")
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/kapacitor/v1/tasks":
			if r.URL.Query().Get("limit") != "1000" {
				t.Errorf("limit: %q", r.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Write([]byte(tasks))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := kapacitorChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return kapacitorChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/kapacitor/v1/ping"`
	tasks = `{"tasks":[{"id":"cpu_alert","status":"enabled","executing":true,"error":""},{"id":"disk_alert","status":"enabled","executing":false,"error":""},{"id":"mem_alert","status":"enabled","executing":true,"error":"open: no such file"},{"id":"old","status":"disabled","executing":false}]}`
	if r := run(base + `}`); r.Up || r.Message != "Kapacitor: 2 görev çalışmıyor: disk_alert, mem_alert" {
		t.Fatalf("görev: %+v", r)
	}
	if en := i18n.Message("en", "Kapacitor: 2 görev çalışmıyor: disk_alert, mem_alert"); en != "Kapacitor: 2 tasks not running: disk_alert, mem_alert" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_failed":2}`); !r.Up || r.Message != "Kapacitor çalışıyor (sürüm 1.7.6): 3 görev, 2 çalışmıyor" {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", "Kapacitor çalışıyor (sürüm 1.7.6): 3 görev, 2 çalışmıyor"); en != "Kapacitor running (version 1.7.6): 3 tasks, 2 not running" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"tasks":"cpu*"}`); !r.Up || !strings.Contains(r.Message, "1 görev, 0 çalışmıyor") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"tasks":"yok"}`); r.Up || r.Message != "Kapacitor: süzgece uyan etkin görev yok" {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	tasks = `{"tasks":[]}`
	if r := run(base + `}`); !r.Up || r.Message != "Kapacitor çalışıyor (sürüm 1.7.6): 0 görev, 0 çalışmıyor" {
		t.Fatalf("boş: %+v", r)
	}
	mode = "auth"
	if r := run(base + `}`); r.Up || r.Message != "Kapacitor kimlik istiyor (HTTP 401): kullanıcı adı ve parola girin" {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if r := run(base + `,"username":"kap","password":"yanlis9"}`); r.Up || r.Message != "Kapacitor kimliği reddetti (HTTP 401)" || strings.Contains(r.Message, "yanlis9") {
		t.Fatalf("yanlış parola: %+v", r)
	}
	if r := run(base + `,"username":"kap","password":"gizli1"}`); !r.Up {
		t.Fatalf("kimlikli: %+v", r)
	}
	mode = "yok"
	if r := run(base + `}`); r.Up || r.Message != "Kapacitor yanıtı HTTP 404" {
		t.Fatalf("kapacitor değil: %+v", r)
	}
	raw, _ := kapacitorChecker{}.Normalize(json.RawMessage(`{"url":"http://kapacitor:9092/kapacitor/v1/"}`))
	var c KapacitorConfig
	json.Unmarshal(raw, &c)
	if c.URL != "http://kapacitor:9092" {
		t.Fatalf("adres: %q", c.URL)
	}
	for _, cfg := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","username":"a:b"}`, `{"url":"http://x","max_failed":-1}`} {
		if _, err := (kapacitorChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", cfg)
		}
	}
}
