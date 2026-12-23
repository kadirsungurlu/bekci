package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestN8nCheck(t *testing.T) {
	ready := http.StatusOK
	now := time.Now().UTC()
	ts := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339Nano) }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz/readiness":
			w.WriteHeader(ready)
			w.Write([]byte(`{"status":"ok"}`))
		case "/api/v1/workflows/a":
			w.Write([]byte(`{"id":"a"}`))
		case "/api/v1/workflows/b": // workflow:read kapsamı yok
			w.WriteHeader(http.StatusForbidden)
		case "/api/v1/executions":
			if r.Header.Get("X-N8N-API-KEY") == "dar" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if r.Header.Get("X-N8N-API-KEY") != "gizli" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.URL.Query().Get("status") != "error" {
				t.Errorf("status süzgeci yok: %s", r.URL.RawQuery)
			}
			switch wf := r.URL.Query().Get("workflowId"); {
			case wf == "yok" || wf == "b": // gerçek n8n olmayan kimlikte boş liste döndürür
				w.Write([]byte(`{"data":[],"nextCursor":null}`))
			case wf == "a":
				fmt.Fprintf(w, `{"data":[{"id":"9","workflowId":"a","stoppedAt":%q}],"nextCursor":null}`, ts(time.Minute))
			case r.URL.Query().Get("cursor") == "":
				fmt.Fprintf(w, `{"data":[{"id":"9","stoppedAt":%q},{"id":"8","stoppedAt":%q}],"nextCursor":"c2"}`, ts(time.Minute), ts(2*time.Minute))
			default:
				fmt.Fprintf(w, `{"data":[{"id":"7","stoppedAt":null,"startedAt":%q},{"id":"6","stoppedAt":%q}],"nextCursor":"c3"}`, ts(3*time.Minute), ts(3*time.Hour))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := n8nChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return n8nChecker{}.Check(context.Background(), raw)
	}
	u := srv.URL
	if r := run(`{"url":"` + u + `/"}`); !r.Up || r.Message != "n8n hazır (/healthz/readiness)" {
		t.Fatalf("anahtarsız: %+v", r)
	}
	if r := run(`{"url":"` + u + `","api_key":"yanlis"}`); r.Up || !strings.Contains(r.Message, "reddedildi") {
		t.Fatalf("yanlış anahtar: %+v", r)
	}
	if r := run(`{"url":"` + u + `","api_key":"gizli"}`); r.Up || !strings.Contains(r.Message, "başarısız yürütme 3 (en çok 0)") {
		t.Fatalf("üç hata: %+v", r)
	}
	if r := run(`{"url":"` + u + `","api_key":"gizli","max_failed":3}`); !r.Up || !strings.Contains(r.Message, "son 60 dk başarısız yürütme 3") {
		t.Fatalf("sınır içinde: %+v", r)
	}
	if r := run(`{"url":"` + u + `","api_key":"gizli","workflows":"a, a","max_failed":1}`); !r.Up || !strings.Contains(r.Message, "yürütme 1") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{"url":"` + u + `","api_key":"gizli","workflows":"yok"}`); r.Up || !strings.Contains(r.Message, "bulunamadı: yok") {
		t.Fatalf("olmayan iş akışı: %+v", r)
	}
	if r := run(`{"url":"` + u + `","api_key":"gizli","workflows":"b"}`); !r.Up {
		t.Fatalf("iş akışı okuma yetkisi yok: %+v", r)
	}
	if r := run(`{"url":"` + u + `","api_key":"dar"}`); r.Up || !strings.Contains(r.Message, "yetkisi yok (HTTP 403)") {
		t.Fatalf("dar anahtar: %+v", r)
	}
	ready = http.StatusServiceUnavailable
	if r := run(`{"url":"` + u + `","api_key":"gizli"}`); r.Up || !strings.Contains(r.Message, "hazır değil") {
		t.Fatalf("hazır değil: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","window_min":2}`, `{"url":"http://x","workflows":"a/b"}`, `{"url":"http://x","max_failed":-1}`} {
		if _, err := (n8nChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edilmemeliydi: %s", bad)
		}
	}
}

func TestN8nHealthzFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.Write([]byte(`{"status":"ok"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	raw, _ := n8nChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `"}`))
	if r := (n8nChecker{}).Check(context.Background(), raw); !r.Up || r.Message != "n8n hazır (/healthz)" {
		t.Fatalf("eski sürüm: %+v", r)
	}
}
