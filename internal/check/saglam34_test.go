package check

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func ceviri34(t *testing.T, msg, want string) {
	t.Helper()
	if en := i18n.Message("en", msg); en != want {
		t.Fatalf("çeviri: %q", en)
	}
}

// Coder v2.40 raporu 10 dk önbellekte tutar; pubsub ayrı bölümdür; veritabanı
// kopunca rapor yerine 500 + detail gelir.
func TestCoderV240Raporu(t *testing.T) {
	code, body := 200, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("force") != "true" {
			t.Errorf("force=true beklenirdi: %s", r.URL)
		}
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(ignore string) Result {
		return check29(t, "coder", map[string]any{"url": srv.URL, "token": "a", "ignore_sections": ignore})
	}
	for _, sec := range []string{"pubsub", "yeni_bolum"} {
		body = `{"time":"2026-12-24T08:00:00Z","healthy":false,"severity":"error","coder_version":"v2.40.4","database":{"healthy":true,"severity":"ok"},"` + sec + `":{"healthy":false,"severity":"error","error":"kopuk"}}`
		if r := run(""); r.Up || !strings.Contains(r.Message, sec+": kopuk") {
			t.Fatalf("%s: %+v", sec, r)
		}
	}
	body = strings.ReplaceAll(body, "yeni_bolum", "pubsub")
	if r := run("pubsub"); !r.Up {
		t.Fatalf("yok sayılan: %+v", r)
	}
	code, body = 500, `{"message":"An internal error occurred.","detail":"Internal error fetching API key by id."}`
	r := run("")
	if r.Up || r.Message != "Coder yanıtı HTTP 500: Internal error fetching API key by id." {
		t.Fatalf("500: %+v", r)
	}
	ceviri34(t, r.Message, "Coder responded with HTTP 500: Internal error fetching API key by id.")
}

// FlareSolverr 3.5.2 Chrome açılamasa da "ready" der; yalnız sessions.create görür.
func TestFlareSolverrTarayiciDenemesi(t *testing.T) {
	broken, create, destroy := false, 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write([]byte(`{"msg":"FlareSolverr is ready!","version":"3.5.2"}`))
			return
		}
		b, _ := io.ReadAll(r.Body)
		var q struct{ Cmd, Session string }
		json.Unmarshal(b, &q)
		switch q.Cmd {
		case "sessions.list":
			// Önceki denemeden kalan oturum sayılmaz.
			w.Write([]byte(`{"status":"ok","message":"","sessions":["a","bekci-test"],"version":"3.5.2"}`))
			return
		case "sessions.create":
			create++
			if broken {
				w.WriteHeader(500)
				json.NewEncoder(w).Encode(map[string]string{"status": "error", "message": "Error: Could not determine browser executable.\n-----\nikinci satır"})
				return
			}
		case "sessions.destroy":
			destroy++
		default:
			t.Errorf("beklenmeyen komut: %s", q.Cmd)
		}
		if q.Session != "bekci-test" {
			t.Errorf("oturum: %q", q.Session)
		}
		w.Write([]byte(`{"status":"ok","message":""}`))
	}))
	defer srv.Close()
	run := func(test bool) Result {
		return check29(t, "flaresolverr", map[string]any{"url": srv.URL, "max_sessions": 1, "browser_test": test})
	}
	if r := run(false); !r.Up || create != 0 || !strings.Contains(r.Message, "1 açık") {
		t.Fatalf("kapalı: %+v create=%d", r, create)
	}
	if r := run(true); !r.Up || create != 1 || destroy != 1 {
		t.Fatalf("açık: %+v %d/%d", r, create, destroy)
	}
	broken = true
	if r := run(false); !r.Up {
		t.Fatalf("bozuk, deneme kapalı: %+v", r)
	}
	r := run(true)
	if r.Up || !strings.HasPrefix(r.Message, "FlareSolverr tarayıcı denemesi başarısız: ") ||
		!strings.Contains(r.Message, "Could not determine browser executable. ikinci satır") || strings.Contains(r.Message, "\n") {
		t.Fatalf("bozuk: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "FlareSolverr browser test failed: ") {
		t.Fatalf("çeviri: %q", en)
	}
}

// LiteLLM /health/readiness anahtarı okumaz; yanlış anahtar /v1/models ile görülür.
func TestLiteLLMAnahtarDenemesi(t *testing.T) {
	modelsCode, calls := 200, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health/readiness":
			w.Write([]byte(`{"status":"connected","db":"connected"}`))
		case "/v1/models":
			calls++
			if r.Header.Get("Authorization") != "Bearer sk-1" {
				t.Errorf("kimlik: %q", r.Header.Get("Authorization"))
			}
			w.WriteHeader(modelsCode)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	if r := check29(t, "litellm", map[string]any{"url": srv.URL}); !r.Up || calls != 0 {
		t.Fatalf("anahtarsız: %+v calls=%d", r, calls)
	}
	for _, c := range []struct {
		code int
		up   bool
	}{{200, true}, {401, false}, {403, false}, {500, true}} {
		modelsCode = c.code
		if r := check29(t, "litellm", map[string]any{"url": srv.URL, "token": "sk-1"}); r.Up != c.up {
			t.Fatalf("%d: %+v", c.code, r)
		}
	}
}

// Rundeck 6.4.1 active alanını dize verir; yetkisiz belirteçte executions null,
// proje listesi boş gelir (ikisi de HTTP 200).
func TestRundeckGercekYanit(t *testing.T) {
	ex, projects := `{"active":"true","executionMode":"active"}`, `[]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/projects") {
			w.Write([]byte(projects))
			return
		}
		w.Write([]byte(`{"system":{"rundeck":{"version":"6.4.1"},"executions":` + ex + `}}`))
	}))
	defer srv.Close()
	run := func(extra map[string]any) Result {
		cfg := map[string]any{"url": srv.URL, "token": "a"}
		for k, v := range extra {
			cfg[k] = v
		}
		return check29(t, "rundeck", cfg)
	}
	if r := run(nil); !r.Up || !strings.Contains(r.Message, "6.4.1") {
		t.Fatalf("dize active: %+v", r)
	}
	r := run(map[string]any{"window_min": 30})
	if r.Up || r.Message != "Rundeck: belirteç hiçbir projeyi göremiyor, başarısız yürütmeler sayılamadı" {
		t.Fatalf("projesiz: %+v", r)
	}
	ceviri34(t, r.Message, "Rundeck: the token cannot see any project, failed executions could not be counted")
	ex = `{"active":"false","executionMode":"passive"}`
	if r := run(nil); r.Up || !strings.Contains(r.Message, "passive") {
		t.Fatalf("pasif: %+v", r)
	}
	ex = `null`
	r = run(nil)
	if r.Up || !strings.Contains(r.Message, "yürütme kipi okunamadı") {
		t.Fatalf("null: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "execution mode could not be read") {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(map[string]any{"passive_ok": true}); !r.Up {
		t.Fatalf("null + passive_ok: %+v", r)
	}
}
