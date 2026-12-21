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

func TestSpeedtestCheck(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	speedtestNow = func() time.Time { return now }
	defer func() { speedtestNow = time.Now }()
	latest := `{"data":{"id":42,"service":"ookla","ping":18.4,"download":11875000,"upload":2500000,"download_bits":95000000,"upload_bits":20000000,"status":"completed","created_at":"2026-12-21T11:00:00.000000Z"},"message":"ok"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/results/latest" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer tok123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(latest))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := speedtestChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return speedtestChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/admin","token":"tok123"`
	if r := run(base + `}`); !r.Up || r.Message != "Speedtest Tracker: indirme 95.0 Mbps, yükleme 20.0 Mbps, ping 18 ms" {
		t.Fatalf("sağlıklı: %+v", r)
	}
	want := "Speedtest Tracker sınır dışı: indirme 95.0 < 100 Mbps; ping 18 > 10 ms"
	if r := run(base + `,"min_download_mbps":100,"min_upload_mbps":20,"max_ping_ms":10}`); r.Up || r.Message != want {
		t.Fatalf("eşik: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Speedtest Tracker out of bounds: download 95.0 < 100 Mbps; ping 18 > 10 ms" {
		t.Fatalf("çeviri: %q", en)
	}
	latest = `{"data":{"ping":20,"download":11875000,"upload":2500000,"status":"completed","created_at":"2026-12-20 06:00:00"}}`
	want = "Speedtest Tracker: son ölçüm 30 saat önce"
	if r := run(base + `}`); r.Up || r.Message != want {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Speedtest Tracker: last test 30 hours ago" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_age_h":48,"min_upload_mbps":20}`); !r.Up || !strings.Contains(r.Message, "yükleme 20.0 Mbps") {
		t.Fatalf("bayt/sn: %+v", r)
	}
	latest = `{"data":{"ping":null,"download":null,"upload":null,"status":"failed","created_at":"2026-12-21T11:30:00Z"}}`
	if r := run(base + `}`); r.Up || r.Message != "Speedtest Tracker: son ölçüm başarısız" {
		t.Fatalf("başarısız: %+v", r)
	}
	latest = `{"data":{"status":"running","created_at":"2026-12-21T11:59:00Z"}}`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "sürüyor") {
		t.Fatalf("sürüyor: %+v", r)
	}
	r := run(`{"url":"` + srv.URL + `","token":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}
}

func TestSpeedtestNormalize(t *testing.T) {
	raw, err := speedtestChecker{}.Normalize(json.RawMessage(`{"url":"https://hiz.ornek.com/api/v1/results/latest","token":" t1 "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c SpeedtestConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://hiz.ornek.com" || c.MaxAgeH != 24 || c.Token != "t1" {
		t.Fatalf("%+v", c)
	}
	for _, bad := range []string{`{"url":"","token":"a"}`, `{"url":"http://x"}`, `{"url":"ftp://x","token":"a"}`, `{"url":"http://a:b@x","token":"a"}`, `{"url":"http://x","token":"a","max_ping_ms":-1}`} {
		if _, err := (speedtestChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}
