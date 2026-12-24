package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestWatchtowerCheck(t *testing.T) {
	failed, scans, extra := "0", "4", ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/metrics" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer gizli-belirtec" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte("# HELP watchtower_containers_scanned Number of containers scanned for changes by watchtower during the last scan\n" +
			"# TYPE watchtower_containers_scanned gauge\nwatchtower_containers_scanned 7\n" +
			"watchtower_containers_updated 2\nwatchtower_containers_failed " + failed + "\n" +
			"# TYPE watchtower_scans_total counter\nwatchtower_scans_total " + scans + "\nwatchtower_scans_skipped 0\n" + extra))
	}))
	defer srv.Close()
	now := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	watchtowerNow = func() time.Time { return now }
	defer func() { watchtowerNow = time.Now }()

	norm := func(cfg string) json.RawMessage {
		t.Helper()
		raw, err := watchtowerChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	run := func(raw json.RawMessage) Result { return watchtowerChecker{}.Check(context.Background(), raw) }

	raw := norm(`{"url":"` + srv.URL + `","token":"gizli-belirtec","max_age_h":25}`)
	r := run(raw)
	if !r.Up || !strings.Contains(r.Message, "7 konteyner tarandı, 2 güncellendi, 0 başarısız (toplam 4 tarama)") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	// nickfedor çatalı kayıt defterine ulaşamadığı konteyneri "atlandı" sayar.
	extra = "watchtower_containers_skipped 1\nwatchtower_containers_skipped_total 9\n"
	if r = run(raw); !r.Up || !strings.Contains(r.Message, "0 başarısız, 1 atlandı (toplam 4 tarama)") {
		t.Fatalf("atlanan: %+v", r)
	}
	assertEnglish(t, r.Message)
	extra = ""
	failed = "1"
	if r = run(raw); r.Up || !strings.Contains(r.Message, "1 konteyner güncellenemedi") {
		t.Fatalf("başarısız: %+v", r)
	}
	if r = run(norm(`{"url":"` + srv.URL + `","token":"gizli-belirtec","max_failed":1}`)); !r.Up {
		t.Fatalf("sınır 1: %+v", r)
	}
	failed = "0"
	// Sayaç 24 sa değişmedi: hâlâ sınır içinde; 26 sa sonra bayat.
	now = now.Add(24 * time.Hour)
	if r = run(raw); !r.Up {
		t.Fatalf("24 sa: %+v", r)
	}
	now = now.Add(2 * time.Hour)
	if r = run(raw); r.Up || !strings.Contains(r.Message, "26 saattir yeni tarama yok") {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "no new scan for 26 hours") {
		t.Fatalf("EN: %q", en)
	}
	scans = "5"
	if r = run(raw); !r.Up {
		t.Fatalf("yeni tarama: %+v", r)
	}
	// Yanlış belirteç; belirteç iletiye sızmaz.
	r = run(norm(`{"url":"` + srv.URL + `","token":"yanlis"}`))
	if r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("401: %+v", r)
	}
	// Metrik ucu değil.
	r = run(norm(`{"url":"` + srv.URL + `/baska","token":"gizli-belirtec"}`))
	if r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
}

func TestWatchtowerNormalize(t *testing.T) {
	ok := map[string]string{
		`{"url":"http://10.0.0.5:8080","token":"a"}`:     "http://10.0.0.5:8080/v1/metrics",
		`{"url":"https://wt.ornek.com/v1/","token":"a"}`: "https://wt.ornek.com/v1/metrics",
		`{"url":"http://h:8080/wt/metrics","token":"a"}`: "http://h:8080/wt/metrics",
	}
	for in, want := range ok {
		raw, err := watchtowerChecker{}.Normalize(json.RawMessage(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c WatchtowerConfig
		json.Unmarshal(raw, &c)
		if c.URL != want {
			t.Fatalf("%s: %s", in, c.URL)
		}
	}
	for _, in := range []string{
		`{"url":"","token":"a"}`,
		`{"url":"ftp://h","token":"a"}`,
		`{"url":"http://h?x=1","token":"a"}`,
		`{"url":"http://h"}`,
		`{"url":"http://h","token":"a","max_failed":-1}`,
		`{"url":"http://h","token":"a","max_age_h":9000}`,
	} {
		if _, err := (watchtowerChecker{}).Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edildi: %s", in)
		}
	}
}
