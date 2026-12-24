package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func check29(t *testing.T, tur string, cfg map[string]any) Result {
	t.Helper()
	c, _ := Get(tur)
	raw, _ := json.Marshal(cfg)
	raw, err := c.Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return c.Check(context.Background(), raw)
}

// Kapacitor 1.8.9 başlatamadığı görevi "disabled" yapar, nedeni error'da kalır.
func TestKapacitorBaslatilamayanGorev(t *testing.T) {
	list := []kapacitorTask{
		{ID: "iyi", Status: "enabled", Executing: true},
		{ID: "kapali", Status: "disabled"},
		{ID: "bozuk", Status: "disabled", Error: "failed to get InfluxDB client: no such InfluxDB config "},
	}
	ok, total, failed, msg := kapacitorVerdict(KapacitorConfig{}, list)
	if ok || total != 2 || len(failed) != 1 || msg != "Kapacitor: 1 görev çalışmıyor: bozuk" {
		t.Fatalf("ok=%v total=%d failed=%v msg=%q", ok, total, failed, msg)
	}
}

// Kratos v26.2 503 gövdesinde "error.message" verir; genel portta gizler.
func TestKratosV26HataGovdesi(t *testing.T) {
	msg := "failed to connect to `user=postgres database=kratos`: hostname resolving error"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health/alive" {
			w.Write([]byte(`{"status":"ok"}`))
			return
		}
		w.WriteHeader(503)
		json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": 500, "message": msg}})
	}))
	defer srv.Close()
	r := check29(t, "kratos", map[string]any{"url": srv.URL})
	if r.Up || r.Message != "Kratos ayakta ama hazır değil (HTTP 503): "+msg {
		t.Fatalf("%+v", r)
	}
	msg = "error may contain sensitive information and was obfuscated"
	if r = check29(t, "kratos", map[string]any{"url": srv.URL}); r.Up || r.Message != "Kratos ayakta ama hazır değil (HTTP 503)" {
		t.Fatalf("%+v", r)
	}
}

// Unleash /health veritabanı durunca da GOOD döner; ikinci uç yanıtsız kalır.
func TestUnleashVeritabani(t *testing.T) {
	old := unleashDBWait
	unleashDBWait = 200 * time.Millisecond
	defer func() { unleashDBWait = old }()
	mode := 401
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Write([]byte(`{"health":"GOOD"}`))
			return
		}
		if r.URL.Path != "/auth/reset/validate" {
			t.Errorf("beklenmeyen yol %s", r.URL.Path)
		}
		if mode == 0 {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
			return
		}
		w.WriteHeader(mode)
	}))
	defer srv.Close()
	for _, c := range []struct {
		mode int
		up   bool
		msg  string
	}{
		{401, true, "Unleash sağlıklı"},
		{404, true, "Unleash sağlıklı"},
		{500, false, "Unleash ayakta ama veritabanı sorgusu başarısız (HTTP 500)"},
		{0, false, "Unleash ayakta ama veritabanı yanıt vermiyor"},
	} {
		mode = c.mode
		if r := check29(t, "unleash", map[string]any{"url": srv.URL}); r.Up != c.up || r.Message != c.msg {
			t.Errorf("%d: %+v", c.mode, r)
		}
	}
}

func TestRedpandaDiskUyarisi(t *testing.T) {
	no := false
	h := redpandaHealth{IsHealthy: &no, AllNodes: []int{0, 1, 2}, NodesDown: []int{2}, HighDiskNodes: []int{0, 1}}
	if r := redpandaVerdict(RedpandaConfig{MaxDown: 1}, h, 1); !r.Up || !strings.HasSuffix(r.Message, "; diski dolmak üzere olan düğüm: 0, 1") {
		t.Fatalf("%+v", r)
	}
	if r := redpandaVerdict(RedpandaConfig{}, h, 1); r.Up || !strings.HasSuffix(r.Message, "; diski dolmak üzere olan düğüm: 0, 1") {
		t.Fatalf("%+v", r)
	}
}

func TestKopiaDepoBagliDegil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(400)
		w.Write([]byte(`{"code":"NOT_CONNECTED","error":"not connected"}`))
	}))
	defer srv.Close()
	if r := check29(t, "kopia", map[string]any{"url": srv.URL, "password": "x"}); r.Up || !strings.Contains(r.Message, "depoya bağlı değil") {
		t.Fatalf("%+v", r)
	}
}
