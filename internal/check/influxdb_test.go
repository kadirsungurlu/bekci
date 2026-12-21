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

func TestInfluxDBCheck(t *testing.T) {
	mode, health, tasks := "v2", "", ""
	healthCode := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth != "" && auth != "Token tok1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case mode == "v1" && r.URL.Path == "/ping":
			w.Header().Set("X-Influxdb-Version", "1.7.11")
			w.WriteHeader(http.StatusNoContent)
		case mode == "v3" && r.URL.Path == "/health":
			if auth == "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("X-Influxdb-Version", "3.1.0")
			w.Write([]byte("OK"))
		case mode == "v2" && r.URL.Path == "/health":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(healthCode)
			w.Write([]byte(health))
		case mode == "v2" && r.URL.Path == "/api/v2/tasks":
			if r.URL.Query().Get("org") != "" && r.URL.Query().Get("org") != "acme" {
				t.Errorf("org: %q", r.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(tasks))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := influxDBChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return influxDBChecker{}.Check(context.Background(), raw)
	}
	plain := `{"url":"` + srv.URL + `/health"}`
	health = `{"name":"influxdb","message":"ready for queries and writes","status":"pass","version":"v2.7.11"}`
	if r := run(plain); !r.Up || r.Message != "InfluxDB çalışıyor (sürüm v2.7.11)" {
		t.Fatalf("v2 sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", "InfluxDB çalışıyor (sürüm v2.7.11)"); en != "InfluxDB running (version v2.7.11)" {
		t.Fatalf("çeviri: %q", en)
	}
	healthCode = 503
	health = `{"name":"influxdb","message":"database is not ready","status":"fail"}`
	if r := run(plain); r.Up || r.Message != "InfluxDB sağlıklı değil: database is not ready" {
		t.Fatalf("v2 hasta: %+v", r)
	}
	healthCode = 200
	health = `{"name":"influxdb","status":"pass","version":"v2.7.11"}`
	tok := `{"url":"` + srv.URL + `","token":"Token tok1","org":"acme"`
	tasks = `{"tasks":[{"name":"downsample","status":"active","lastRunStatus":"success"},{"name":"rollup-1","status":"active","lastRunStatus":"failed"},{"name":"old","status":"inactive","lastRunStatus":"failed"}]}`
	if r := run(tok + `}`); r.Up || r.Message != "InfluxDB: 1 görev başarısız: rollup-1" {
		t.Fatalf("görev: %+v", r)
	}
	if en := i18n.Message("en", "InfluxDB: 1 görev başarısız: rollup-1"); en != "InfluxDB: 1 tasks failed: rollup-1" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(tok + `,"max_failed":1}`); !r.Up || r.Message != "InfluxDB çalışıyor (sürüm v2.7.11): 2 görev, 1 başarısız" {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", "InfluxDB çalışıyor (sürüm v2.7.11): 2 görev, 1 başarısız"); en != "InfluxDB running (version v2.7.11): 2 tasks, 1 failed" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(tok + `,"tasks":"down*"}`); !r.Up || !strings.Contains(r.Message, "1 görev, 0 başarısız") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(tok + `,"tasks":"yok"}`); r.Up || r.Message != "InfluxDB: süzgece uyan etkin görev yok" {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"baska"}`); r.Up || r.Message != "InfluxDB belirteci reddedildi (HTTP 401)" || strings.Contains(r.Message, "baska") {
		t.Fatalf("belirteç: %+v", r)
	}
	mode = "v1"
	if r := run(plain); !r.Up || r.Message != "InfluxDB çalışıyor (sürüm 1.7.11)" {
		t.Fatalf("v1: %+v", r)
	}
	mode = "v3"
	if r := run(plain); r.Up || r.Message != "InfluxDB belirteç istiyor (HTTP 401): belirteç girin" {
		t.Fatalf("v3 kimliksiz: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"tok1"}`); !r.Up || r.Message != "InfluxDB çalışıyor (sürüm 3.1.0)" {
		t.Fatalf("v3: %+v", r)
	}
	mode = "yok"
	if r := run(plain); r.Up || r.Message != "InfluxDB yanıtı HTTP 404" {
		t.Fatalf("influx değil: %+v", r)
	}
	for _, cfg := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","token":"a b"}`, `{"url":"http://x","max_failed":-1}`} {
		if _, err := (influxDBChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", cfg)
		}
	}
}
