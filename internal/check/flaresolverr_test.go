package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestFlareSolverrCheck(t *testing.T) {
	ready := true
	sessions := `["a","b","c"]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/" && r.Method == http.MethodGet:
			if ready {
				w.Write([]byte(`{"msg":"FlareSolverr is ready!","version":"3.3.21","userAgent":"Mozilla/5.0"}`))
			} else {
				w.Write([]byte(`{"msg":"FlareSolverr is starting","version":"3.3.21"}`))
			}
		case r.URL.Path == "/v1" && r.Method == http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), `"sessions.list"`) {
				w.WriteHeader(http.StatusInternalServerError)
				w.Write([]byte(`{"status":"error","message":"Request parameter 'cmd' is mandatory."}`))
				return
			}
			w.Write([]byte(`{"status":"ok","message":"","sessions":` + sessions + `,"version":"3.3.21"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := flareSolverrChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return flareSolverrChecker{}.Check(context.Background(), raw)
	}
	ok := "FlareSolverr hazır: 3 açık tarayıcı oturumu (FlareSolverr 3.3.21)"
	if r := run(`{"url":"` + srv.URL + `/v1"}`); !r.Up || r.Message != ok {
		t.Fatalf("hazır: %+v", r)
	}
	if en := i18n.Message("en", ok); en != "FlareSolverr ready: 3 open browser sessions (FlareSolverr 3.3.21)" {
		t.Fatalf("çeviri: %q", en)
	}
	down := "FlareSolverr: 3 açık tarayıcı oturumu, sınır 2 (FlareSolverr 3.3.21)"
	if r := run(`{"url":"` + srv.URL + `","max_sessions":2}`); r.Up || r.Message != down {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", down); en != "FlareSolverr: 3 open browser sessions, limit 2 (FlareSolverr 3.3.21)" {
		t.Fatalf("çeviri: %q", en)
	}
	sessions = `[]`
	if r := run(`{"url":"` + srv.URL + `","max_sessions":2}`); !r.Up || !strings.Contains(r.Message, "0 açık") {
		t.Fatalf("boş: %+v", r)
	}
	ready = false
	r := run(`{"url":"` + srv.URL + `"}`)
	if r.Up || r.Message != "FlareSolverr hazır değil: FlareSolverr is starting" {
		t.Fatalf("hazır değil: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "FlareSolverr not ready: FlareSolverr is starting" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(`{"url":"` + srv.URL + `/baska"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404: %+v", r)
	}
}

func TestFlareSolverrNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"http://10.0.0.5:8191":    "http://10.0.0.5:8191",
		"http://10.0.0.5:8191/":   "http://10.0.0.5:8191",
		"http://10.0.0.5:8191/v1": "http://10.0.0.5:8191",
		"https://ev.lan/fs/v1/":   "https://ev.lan/fs",
	} {
		raw, err := flareSolverrChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		var c FlareSolverrConfig
		json.Unmarshal(raw, &c)
		if err != nil || c.URL != want {
			t.Fatalf("%s: %+v %v", in, c, err)
		}
	}
	for _, bad := range []string{
		`{}`,
		`{"url":"ftp://x"}`,
		`{"url":"http://u:p@x"}`,
		`{"url":"http://x?a=1"}`,
		`{"url":"http://x","max_sessions":-1}`,
		`{"url":"http://x","max_sessions":5000}`,
	} {
		if _, err := (flareSolverrChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}
