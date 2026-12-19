package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestGarageCheck(t *testing.T) {
	health := 200
	body := `{"status":"healthy","knownNodes":3,"connectedNodes":3,"storageNodes":3,"storageNodesUp":3,"partitions":256,"partitionsQuorum":256,"partitionsAllOk":256}`
	v2 := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch {
		case r.URL.Path == "/health":
			w.WriteHeader(health)
			w.Write([]byte("Quorum is not available\nmore"))
		case (r.URL.Path == "/v2/GetClusterHealth" && v2) || (r.URL.Path == "/v1/health" && !v2):
			if auth != "Bearer tok" {
				w.WriteHeader(403)
				return
			}
			w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := garageChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return garageChecker{}.Check(context.Background(), raw)
	}
	u := srv.URL
	if r := run(`{"url":"` + u + `","token":"tok"}`); !r.Up || !strings.Contains(r.Message, "bağlı düğüm 3/3") || !strings.Contains(r.Message, "256/256") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if r := run(`{"url":"` + u + `","token":"tok","min_connected":4}`); r.Up || !strings.Contains(r.Message, "bağlı düğüm 3 (en az 4)") {
		t.Fatalf("alt sınır: %+v", r)
	}
	if r := run(`{"url":"` + u + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "yetki reddi") {
		t.Fatalf("yetki: %+v", r)
	}
	body = `{"status":"degraded","knownNodes":3,"connectedNodes":2,"storageNodes":3,"storageNodesOk":2,"partitions":256,"partitionsQuorum":256,"partitionsAllOk":0}`
	v2 = false // eski sürüm: /v1/health, storageNodesOk
	if r := run(`{"url":"` + u + `","token":"tok"}`); r.Up || !strings.Contains(r.Message, "degraded") || !strings.Contains(r.Message, "depolama düğümü 2/3") {
		t.Fatalf("bozulmuş: %+v", r)
	}
	if r := run(`{"url":"` + u + `","token":"tok","degraded_ok":true}`); !r.Up || !strings.Contains(r.Message, "bozulmuş ama çalışıyor") {
		t.Fatalf("bozulmuş izinli: %+v", r)
	}
	body = `{"status":"unavailable","knownNodes":3,"connectedNodes":1,"storageNodes":3,"storageNodesOk":1,"partitions":256,"partitionsQuorum":0,"partitionsAllOk":0}`
	if r := run(`{"url":"` + u + `","token":"tok","degraded_ok":true}`); r.Up || !strings.Contains(r.Message, "unavailable") {
		t.Fatalf("kullanılamıyor: %+v", r)
	}
	if r := run(`{"url":"` + u + `"}`); !r.Up || !strings.Contains(r.Message, "/health") {
		t.Fatalf("kimliksiz: %+v", r)
	}
	health = 503
	if r := run(`{"url":"` + u + `"}`); r.Up || !strings.Contains(r.Message, "HTTP 503): Quorum is not available") {
		t.Fatalf("kimliksiz 503: %+v", r)
	}
	if r := run(`{"url":"` + u + `/yanlis"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://a:b@x"}`, `{"url":"http://x","min_connected":-1}`} {
		if _, err := (garageChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
}

// Gerçek Garage: BEKCI_TEST_GARAGE=http://127.0.0.1:3903 BEKCI_TEST_GARAGE_TOKEN=<admin_token>
// BEKCI_TEST_GARAGE_DURUM=healthy|unavailable beklenen durum.
func TestGarageReal(t *testing.T) {
	u := os.Getenv("BEKCI_TEST_GARAGE")
	if u == "" {
		t.Skip("BEKCI_TEST_GARAGE yok")
	}
	want := os.Getenv("BEKCI_TEST_GARAGE_DURUM")
	for _, tok := range []string{os.Getenv("BEKCI_TEST_GARAGE_TOKEN"), ""} {
		raw, _ := garageChecker{}.Normalize(json.RawMessage(`{"url":"` + u + `","token":"` + tok + `"}`))
		r := garageChecker{}.Check(context.Background(), raw)
		t.Logf("token=%v %+v", tok != "", r)
		if r.Up != (want == "healthy") {
			t.Fatalf("beklenmeyen: %+v", r)
		}
	}
}
