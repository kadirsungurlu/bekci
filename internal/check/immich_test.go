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

func TestImmichCheck(t *testing.T) {
	pingBody, pingCode := `{"res":"pong"}`, 200
	jobs, jobsCode := "", 200
	configCode, queues := 404, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/server/ping":
			if r.Header.Get("x-api-key") != "" {
				t.Errorf("ping ucuna anahtar gitmemeli")
			}
			w.WriteHeader(pingCode)
			w.Write([]byte(pingBody))
		case "/api/server/version":
			w.Write([]byte(`{"major":1,"minor":135,"patch":3}`))
		case "/api/server/config":
			w.WriteHeader(configCode)
		case "/api/queues":
			if queues == "" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Write([]byte(queues))
		case "/api/jobs":
			if r.Header.Get("x-api-key") != "k1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(jobsCode)
			w.Write([]byte(jobs))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := immichChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return immichChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api/"`
	if r := run(base + `}`); !r.Up || r.Message != "Immich çalışıyor; Immich sürümü 1.135.3" {
		t.Fatalf("kimliksiz: %+v", r)
	}
	pingBody = `<html>`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "Immich değil") {
		t.Fatalf("html: %+v", r)
	}
	pingBody, pingCode = `{"res":"pong"}`, 502
	if r := run(base + `}`); r.Up || r.Message != "Immich yanıtı HTTP 502" {
		t.Fatalf("502: %+v", r)
	}
	pingCode = 200
	q := func(a, f, w int) string {
		b, _ := json.Marshal(map[string]any{"jobCounts": map[string]int{"active": a, "failed": f, "waiting": w, "delayed": 0}, "queueStatus": map[string]bool{"isActive": a > 0}})
		return string(b)
	}
	jobs = `{"thumbnailGeneration":` + q(1, 0, 4) + `,"metadataExtraction":` + q(0, 0, 0) + `,"smartSearch":` + q(0, 0, 2) + `}`
	key := base + `,"api_key":"k1"`
	if r := run(key + `}`); !r.Up || r.Message != "Immich çalışıyor: 3 kuyruk, 1 çalışan, 6 bekleyen, 0 başarısız iş; Immich sürümü 1.135.3" {
		t.Fatalf("temiz: %+v", r)
	}
	if en := i18n.Message("en", "Immich çalışıyor: 3 kuyruk, 1 çalışan, 6 bekleyen, 0 başarısız iş; Immich sürümü 1.135.3"); en != "Immich running: 3 queues, 1 active, 6 waiting, 0 failed jobs; Immich version 1.135.3" {
		t.Fatalf("çeviri: %q", en)
	}
	jobs = `{"thumbnailGeneration":` + q(0, 2, 0) + `,"metadataExtraction":` + q(0, 5, 0) + `,"smartSearch":` + q(0, 0, 0) + `}`
	if r := run(key + `}`); r.Up || r.Message != "Immich: 7 başarısız iş: metadataExtraction (5), thumbnailGeneration (2)" {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", "Immich: 7 başarısız iş: metadataExtraction (5), thumbnailGeneration (2)"); en != "Immich: 7 failed jobs: metadataExtraction (5), thumbnailGeneration (2)" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(key + `,"max_failed":10}`); !r.Up {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(key + `,"queues":"thumb*"}`); r.Up || !strings.HasPrefix(r.Message, "Immich: 2 başarısız iş") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(key + `,"queues":"yok"}`); r.Up || r.Message != "Immich: süzgece uyan kuyruk yok" {
		t.Fatalf("uymayan: %+v", r)
	}
	if r := run(base + `,"api_key":"yanlis"}`); r.Up || strings.Contains(r.Message, "yanlis") || !strings.Contains(r.Message, "401") {
		t.Fatalf("anahtar: %+v", r)
	}
	jobsCode = 403
	if r := run(key + `}`); r.Up || !strings.Contains(r.Message, "job.read") {
		t.Fatalf("403: %+v", r)
	}
	// Yalnız queue.read izinli anahtar: aynı sayılar /api/queues ucundan (Immich 4.0.1 biçimi).
	queues = `[{"name":"thumbnailGeneration","isPaused":true,"statistics":{"active":0,"completed":0,"failed":0,"delayed":0,"waiting":1,"paused":2}},{"name":"ocr","isPaused":false,"statistics":{"active":1,"completed":0,"failed":0,"delayed":0,"waiting":0,"paused":0}}]`
	want := "Immich çalışıyor: 2 kuyruk, 1 çalışan, 3 bekleyen, 0 başarısız iş; duraklatılmış 1 kuyruk: thumbnailGeneration; Immich sürümü 1.135.3"
	if r := run(key + `}`); !r.Up || r.Message != want {
		t.Fatalf("queue.read: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Immich running: 2 queues, 1 active, 3 waiting, 0 failed jobs; 1 paused queues: thumbnailGeneration; Immich version 1.135.3" {
		t.Fatalf("çeviri: %q", en)
	}
	// PostgreSQL durunca ping 200 kalır, ayar ucu 500 verir.
	configCode = 500
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "PostgreSQL") {
		t.Fatalf("veritabanı: %+v", r)
	}
	if r := run(`{"url":"` + strings.Replace(srv.URL, "http:", "https:", 1) + `"}`); r.Up || !strings.Contains(r.Message, "düz HTTP") {
		t.Fatalf("https: %+v", r)
	}
}

func TestImmichNormalize(t *testing.T) {
	for _, cfg := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","queues":"a"}`, `{"url":"http://x","api_key":"a b"}`, `{"url":"http://x","max_failed":-1}`} {
		if _, err := (immichChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Errorf("kabul edilmemeli: %s", cfg)
		}
	}
	raw, err := immichChecker{}.Normalize(json.RawMessage(`{"url":" https://foto.ornek.com/api/server/ping "}`))
	if err != nil || !strings.Contains(string(raw), `"url":"https://foto.ornek.com"`) {
		t.Fatalf("%s %v", raw, err)
	}
}

func TestImmichPanoAdresi(t *testing.T) {
	for in, want := range map[string]string{
		"http://a:2283/photos":               "http://a:2283",
		"http://a:2283/admin/queues?x=1#a":   "http://a:2283",
		"https://a/alt/albums/1b2c":          "https://a/alt",
		"https://a/user-settings?isOpen=api": "https://a",
		"https://a/api/server/ping":          "https://a",
	} {
		raw, err := immichChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		if err != nil || !strings.Contains(string(raw), `"url":"`+want+`"`) {
			t.Errorf("%s: %s %v", in, raw, err)
		}
	}
}
