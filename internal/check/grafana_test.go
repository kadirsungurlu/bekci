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

func TestGrafanaCheck(t *testing.T) {
	health, healthCode := `{"commit":"abc","database":"ok","version":"11.3.0"}`, 200
	rules := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/health":
			if r.Header.Get("Authorization") != "" {
				t.Errorf("sağlık ucuna belirteç gitmemeli")
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(healthCode)
			w.Write([]byte(health))
		case "/api/prometheus/grafana/api/v1/rules":
			if r.Header.Get("Authorization") != "Bearer glsa_x" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(rules))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := grafanaChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return grafanaChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api/health"`
	if r := run(base + `}`); !r.Up || r.Message != "Grafana çalışıyor: veritabanı ok; Grafana sürümü 11.3.0" {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if en := i18n.Message("en", "Grafana çalışıyor: veritabanı ok; Grafana sürümü 11.3.0"); en != "Grafana running: database ok; Grafana version 11.3.0" {
		t.Fatalf("çeviri: %q", en)
	}
	health, healthCode = `{"database":"failing","version":"11.3.0"}`, 503
	if r := run(base + `}`); r.Up || r.Message != "Grafana veritabanı sorunlu: failing" {
		t.Fatalf("veritabanı: %+v", r)
	}
	health, healthCode = `<html>`, 200
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "Grafana değil") {
		t.Fatalf("html: %+v", r)
	}
	health, healthCode = `{"database":"ok","version":"11.3.0"}`, 200

	rule := func(name, state, health string) string {
		return `{"name":"` + name + `","state":"` + state + `","health":"` + health + `","type":"alerting"}`
	}
	tok := base + `,"token":"Bearer glsa_x"`
	rules = `{"status":"success","data":{"groups":[{"name":"g","file":"f","rules":[` + rule("disk", "inactive", "ok") + `,` + rule("cpu", "pending", "ok") + `]}]}}`
	if r := run(tok + `}`); !r.Up || r.Message != "Grafana çalışıyor: 2 kural, 0 tetiklenen, 1 bekleyen, 0 hatalı; Grafana sürümü 11.3.0" {
		t.Fatalf("bekleyen: %+v", r)
	}
	rules = `{"status":"success","data":{"groups":[{"rules":[` + rule("disk", "firing", "ok") + `,` + rule("cpu", "firing", "ok") + `,` + rule("db", "inactive", "nodata") + `]}]}}`
	if r := run(tok + `}`); r.Up || r.Message != "Grafana: 2/3 kural tetiklendi: disk, cpu" {
		t.Fatalf("tetiklenen: %+v", r)
	}
	if en := i18n.Message("en", "Grafana: 2/3 kural tetiklendi: disk, cpu"); en != "Grafana: 2/3 rules firing: disk, cpu" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(tok + `,"max_firing":2}`); !r.Up || !strings.Contains(r.Message, "2 tetiklenen") || !strings.Contains(r.Message, "1 hatalı") {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(tok + `,"max_firing":2,"error_down":true}`); r.Up || !strings.Contains(r.Message, "db (nodata)") {
		t.Fatalf("error_down: %+v", r)
	}
	if r := run(tok + `,"rules":"d*"}`); r.Up || r.Message != "Grafana: 1/2 kural tetiklendi: disk" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(tok + `,"rules":"yok"}`); r.Up || r.Message != "Grafana: süzgece uyan kural yok" {
		t.Fatalf("uyan yok: %+v", r)
	}
	rules = `{"status":"success","data":{"groups":[]}}`
	if r := run(tok + `}`); !r.Up || !strings.HasPrefix(r.Message, "Grafana çalışıyor: 0 kural") {
		t.Fatalf("boş: %+v", r)
	}
	if r := run(base + `,"token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("yetki: %+v", r)
	}
}

func TestGrafanaNormalize(t *testing.T) {
	for _, cfg := range []string{
		`{"url":""}`,
		`{"url":"ftp://g"}`,
		`{"url":"https://u:p@g"}`,
		`{"url":"https://g","token":"a b"}`,
		`{"url":"https://g","rules":"x"}`,
		`{"url":"https://g","token":"t","max_firing":-1}`,
	} {
		if _, err := (grafanaChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Errorf("kabul edilmemeli: %s", cfg)
		}
	}
}
