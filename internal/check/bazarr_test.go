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

func TestBazarrCheck(t *testing.T) {
	health := `{"data":[{"object":"Sonarr","issue":"Unable to connect to Sonarr"},{"object":"OpenSubtitles.com","issue":"Throttled"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-KEY") != "anahtar" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/b/api/system/health":
			w.Write([]byte(health))
		case "/b/api/system/status":
			w.Write([]byte(`{"data":{"bazarr_version":"v1.5.1","python_version":"3.12"}}`))
		default:
			w.Write([]byte(`<html>spa</html>`))
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		t.Helper()
		raw, err := bazarrChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return bazarrChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/b/","api_key":"anahtar"`
	want := "Bazarr: 2 sağlık sorunu (sınır 0): Sonarr: Unable to connect to Sonarr; OpenSubtitles.com: Throttled (Bazarr v1.5.1)"
	if r := run(base + `}`); r.Up || r.Message != want {
		t.Fatalf("varsayılan: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Bazarr: 2 health issues (limit 0): Sonarr: Unable to connect to Sonarr; OpenSubtitles.com: Throttled (Bazarr v1.5.1)" {
		t.Fatalf("en: %q", en)
	}
	if r := run(base + `,"max_issues":2}`); !r.Up || !strings.HasPrefix(r.Message, "Bazarr çalışıyor, 2 sağlık sorunu (sınır 2)") {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"ignore":"opensubtitles"}`); r.Up || r.Message != "Bazarr: 1 sağlık sorunu (sınır 0): Sonarr: Unable to connect to Sonarr (Bazarr v1.5.1)" {
		t.Fatalf("yok say: %+v", r)
	}
	health = `{"data":[]}`
	ok := run(base + `}`)
	if !ok.Up || ok.Message != "Bazarr sağlık denetimi temiz (Bazarr v1.5.1)" {
		t.Fatalf("temiz: %+v", ok)
	}
	if en := i18n.Message("en", ok.Message); en != "Bazarr health check is clean (Bazarr v1.5.1)" {
		t.Fatalf("en temiz: %q", en)
	}
	if r := run(`{"url":"` + srv.URL + `/b","api_key":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("401: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/x","api_key":"anahtar"}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("spa: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/b","api_key":"anahtar"}`); strings.Contains(r.Message, "anahtar") {
		t.Fatalf("anahtar sızdı: %+v", r)
	}
}

func TestBazarrNormalize(t *testing.T) {
	for _, bad := range []string{
		`{"url":"","api_key":"a"}`,
		`{"url":"ftp://x","api_key":"a"}`,
		`{"url":"http://u:p@x","api_key":"a"}`,
		`{"url":"http://x?a=1","api_key":"a"}`,
		`{"url":"http://x"}`,
		`{"url":"http://x","api_key":"a b"}`,
		`{"url":"http://x","api_key":"a","max_issues":-1}`,
		`{"url":"http://x","api_key":"a","max_issues":1001}`,
	} {
		if _, err := (bazarrChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
	n, err := bazarrChecker{}.Normalize(json.RawMessage(`{"url":" http://x:6767/ ","api_key":" k ","ignore":" a , b "}`))
	if err != nil || !strings.Contains(string(n), `"url":"http://x:6767"`) || !strings.Contains(string(n), `"ignore":"a,b"`) {
		t.Fatalf("%s %v", n, err)
	}
	if (bazarrChecker{}).Target(n) != "x:6767" {
		t.Fatal("hedef")
	}
}
