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

// Tarayıcıdan kopyalanan sayfa adresi köke iner, alt yol korunur.
func TestWoodpeckerRoot(t *testing.T) {
	for in, want := range map[string]string{
		"https://ci.example.com":                       "https://ci.example.com",
		"https://ci.example.com/repos/1/pipeline/3/12": "https://ci.example.com",
		"https://ci.example.com/repos":                 "https://ci.example.com",
		"https://ci.example.com/repos/add":             "https://ci.example.com",
		"https://ci.example.com/admin/queue":           "https://ci.example.com",
		"https://example.com/ci/repos/7":               "https://example.com/ci",
		"https://example.com/ci":                       "https://example.com/ci",
		"https://example.com/admin":                    "https://example.com/admin",
	} {
		if got := woodpeckerRoot(in); got != want {
			t.Errorf("%s: %s, beklenen %s", in, got, want)
		}
	}
}

func TestWoodpeckerCheck(t *testing.T) {
	health := http.StatusNoContent
	body := `{"pending":null,"waiting_on_deps":null,"running":[{"id":"1"}],"stats":{"worker_count":2,"pending_count":5,"waiting_on_deps_count":0,"running_count":1,"completed_count":0},"paused":false}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			w.WriteHeader(health)
		case "/api/queue/info":
			if r.Header.Get("Authorization") != "Bearer gizli" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := woodpeckerChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return woodpeckerChecker{}.Check(context.Background(), raw)
	}
	u := srv.URL
	if r := run(`{"url":"` + u + `/"}`); !r.Up || r.Message != "Woodpecker ayakta (/healthz)" {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if r := run(`{"url":"` + u + `","token":"gizli"}`); !r.Up || !strings.Contains(r.Message, "işçi 2, bekleyen 5, çalışan 1") {
		t.Fatalf("kuyruk: %+v", r)
	}
	if r := run(`{"url":"` + u + `","token":"gizli","max_pending":4,"min_workers":3}`); r.Up || !strings.Contains(r.Message, "bekleyen iş 5 (en çok 4)") || !strings.Contains(r.Message, "bağlı işçi 2 (en az 3)") {
		t.Fatalf("sınırlar: %+v", r)
	}
	if r := run(`{"url":"` + u + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("belirteç: %+v", r)
	}
	body = strings.Replace(body, `"paused":false`, `"paused":true`, 1)
	if r := run(`{"url":"` + u + `","token":"gizli"}`); r.Up || !strings.Contains(r.Message, "kuyruk duraklatılmış") {
		t.Fatalf("duraklatılmış: %+v", r)
	}
	if r := run(`{"url":"` + u + `","token":"gizli","paused_ok":true}`); !r.Up || i18n.Message("en", r.Message) != "Woodpecker healthy: workers 2, pending 5, running 1, queue is paused" {
		t.Fatalf("duraklatma serbest: %+v", r)
	}
	body = `<html></html>`
	if r := run(`{"url":"` + u + `","token":"gizli"}`); r.Up || r.Message != "Woodpecker kuyruk yanıtı okunamadı" {
		t.Fatalf("bozuk: %+v", r)
	}
	health = http.StatusServiceUnavailable
	if r := run(`{"url":"` + u + `"}`); r.Up || !strings.Contains(r.Message, "HTTP 503") {
		t.Fatalf("sağlıksız: %+v", r)
	}
	if r := run(`{"url":"` + u + `/yok"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://a:b@x"}`, `{"url":"http://x","max_pending":-1}`, `{"url":"http://x","min_workers":20000}`} {
		if _, err := (woodpeckerChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
}
