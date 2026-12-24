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

func TestPlexCheck(t *testing.T) {
	ident, identCode := `{"MediaContainer":{"size":0,"claimed":true,"version":"1.41.3.9314-a0bfb8370"}}`, 200
	sessions := `{"MediaContainer":{"size":0}}`
	updater, updCode := `{"MediaContainer":{"size":0,"canInstall":false}}`, 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/json" {
			t.Errorf("Accept JSON beklenirdi")
		}
		tok := r.Header.Get("X-Plex-Token")
		if r.URL.Path == "/identity" {
			if tok != "" {
				t.Errorf("kimlik ucuna belirteç gitmemeli")
			}
			w.WriteHeader(identCode)
			w.Write([]byte(ident))
			return
		}
		if tok != "p1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/status/sessions":
			w.Write([]byte(sessions))
		case "/updater/status":
			w.WriteHeader(updCode)
			w.Write([]byte(updater))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := plexChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return plexChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/web/index.html"`
	if r := run(base + `}`); !r.Up || r.Message != "Plex çalışıyor; Plex sürümü 1.41.3.9314-a0bfb8370" {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if en := i18n.Message("en", "Plex çalışıyor; Plex sürümü 1.4"); en != "Plex running; Plex version 1.4" {
		t.Fatalf("çeviri: %q", en)
	}
	ident = "<html>"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "Plex değil") {
		t.Fatalf("Plex değil: %+v", r)
	}
	ident, identCode = `{"MediaContainer":{"version":"1.41.3"}}`, 404
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404: %+v", r)
	}
	// gerçek Plex 1.43 açılışta veritabanını güncellerken
	ident, identCode = `{"Response":{"code":503,"elapsed":1,"phase":"migrating","progress":17,"state":"databaseMigration","status":"Plex Media Server is currently running database migrations.","step":26,"title":"Maintenance","totalSteps":146}}`, 503
	r := run(base + `}`)
	if r.Up || r.Message != "Plex açılıyor: veritabanı güncelleniyor (%17)" {
		t.Fatalf("bakım: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Plex is starting: updating its database (17%)" {
		t.Fatalf("çeviri: %q", en)
	}
	ident = "<html>"
	if r := run(base + `}`); r.Up || r.Message != "Plex yanıtı HTTP 503" {
		t.Fatalf("düz 503: %+v", r)
	}
	ident, identCode = `{"MediaContainer":{"version":"1.41.3"}}`, 200
	if r := run(base + `,"token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}
	tok := base + `,"token":"p1"`
	if r := run(tok + `}`); !r.Up || r.Message != "Plex çalışıyor: 0 akış, 0 dönüştürme; Plex sürümü 1.41.3" {
		t.Fatalf("boş: %+v", r)
	}
	sessions = `{"MediaContainer":{"size":3,"Metadata":[{"TranscodeSession":{"videoDecision":"transcode"}},{"TranscodeSession":{"videoDecision":"copy","audioDecision":"copy"}},{}]}}`
	updater = `{"MediaContainer":{"Release":[{"version":"1.42.0.1"}]}}`
	if r := run(tok + `}`); !r.Up || r.Message != "Plex çalışıyor: 3 akış, 1 dönüştürme; Plex güncellemesi var: 1.42.0.1; Plex sürümü 1.41.3" {
		t.Fatalf("akış + güncelleme: %+v", r)
	}
	if en := i18n.Message("en", "Plex çalışıyor: 3 akış, 1 dönüştürme; Plex güncellemesi var: 1.42.0.1"); en != "Plex running: 3 streams, 1 transcoding; Plex update available: 1.42.0.1" {
		t.Fatalf("çeviri: %q", en)
	}
	updCode = 401
	if r := run(tok + `,"max_sessions":2}`); r.Up || r.Message != "Plex: 3 akış, sınır 2 (1 dönüştürme)" {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(tok + `,"max_sessions":3}`); !r.Up || strings.Contains(r.Message, "güncellemesi") {
		t.Fatalf("sınırda, güncelleme ucu yetkisiz: %+v", r)
	}
	sessions = "x"
	if r := run(tok + `}`); r.Up || r.Message != "Plex akış yanıtı okunamadı" {
		t.Fatalf("bozuk akış: %+v", r)
	}
}

func TestPlexNormalize(t *testing.T) {
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","token":"a b"}`, `{"url":"http://x","max_sessions":2}`, `{"url":"http://x","token":"t","max_sessions":-1}`} {
		if _, err := (plexChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçmeliydi değil: %s", bad)
		}
	}
	for in, want := range map[string]string{
		"http://m:32400/web/index.html#!/settings/server/abc/settings/general": "http://m:32400",
		"http://m:32400/web/index.html?x=1#!/":                                 "http://m:32400",
		"https://ornek.com/plex/web/":                                          "https://ornek.com/plex",
		"http://m:32400/identity":                                              "http://m:32400",
	} {
		raw, err := plexChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		var c PlexConfig
		json.Unmarshal(raw, &c)
		if err != nil || c.URL != want {
			t.Errorf("%s -> %q %v", in, c.URL, err)
		}
	}
	raw, err := plexChecker{}.Normalize(json.RawMessage(`{"url":"https://plex.ornek.com:32400/web/"}`))
	if err != nil || !strings.Contains(string(raw), `"url":"https://plex.ornek.com:32400"`) || (plexChecker{}).Target(raw) != "plex.ornek.com:32400" {
		t.Fatalf("%s %v", raw, err)
	}
}
