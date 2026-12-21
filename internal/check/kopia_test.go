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

func TestKopiaCheck(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	kopiaNow = func() time.Time { return now }
	defer func() { kopiaNow = time.Now }()
	mode := "control"
	sources := `{"sources":[
{"source":{"host":"web1","userName":"root","path":"/etc"},"status":"IDLE","lastSnapshot":{"startTime":"2026-12-21T02:00:00.123Z","stats":{"errorCount":0},"rootEntry":{"summ":{"numFailed":0}}}},
{"source":{"host":"web1","userName":"root","path":"/var/www"},"status":"IDLE","lastSnapshot":{"startTime":"2026-12-19T02:00:00Z","stats":{"errorCount":0}}},
{"source":{"host":"db1","userName":"root","path":"/srv/db"},"status":"IDLE","lastSnapshot":{"startTime":"2026-12-21T03:00:00Z","stats":{"errorCount":0},"rootEntry":{"summ":{"numFailed":3}}}},
{"source":{"host":"db1","userName":"root","path":"/home"},"status":"PENDING"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "server-control" || p != "gizli1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if (mode == "control" && r.URL.Path == "/api/v1/control/sources") || (mode == "ui" && r.URL.Path == "/api/v1/sources") {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(sources))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := kopiaChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return kopiaChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api/v1/control/sources","password":"gizli1"`
	want := "Kopia: 2 kaynak bayat, 1 kaynak hatalı: root@web1:/var/www, root@db1:/srv/db, root@db1:/home"
	if r := run(base + `}`); r.Up || r.Message != want {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Kopia: 2 sources stale, 1 sources with errors: root@web1:/var/www, root@db1:/srv/db, root@db1:/home" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_age_h":72,"max_stale":1}`); r.Up || r.Message != "Kopia: 1 kaynak bayat, 1 kaynak hatalı: root@db1:/srv/db, root@db1:/home" {
		t.Fatalf("yaş: %+v", r)
	}
	if r := run(base + `,"sources":"/etc, root@web1:*"}`); r.Up || !strings.Contains(r.Message, "1 kaynak bayat, 0 kaynak hatalı") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"sources":"/etc"}`); !r.Up || r.Message != "Kopia: 1 kaynak, 0 bayat, 0 hatalı" {
		t.Fatalf("tek: %+v", r)
	}
	if en := i18n.Message("en", "Kopia: 1 kaynak, 0 bayat, 0 hatalı"); en != "Kopia: 1 sources, 0 stale, 0 with errors" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"sources":"/yok"}`); r.Up || r.Message != "Kopia: süzgece uyan kaynak yok" {
		t.Fatalf("yok: %+v", r)
	}
	mode = "ui"
	if r := run(base + `,"max_stale":3}`); !r.Up {
		t.Fatalf("arayüz ucu: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("kimlik: %+v", r)
	}
	mode = "hic"
	if r := run(base + `}`); r.Up || r.Message != "Kopia yanıtı HTTP 404" {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x","max_age_h":9000}`, `{"url":"http://x","max_stale":-1}`, `{"url":"http://x","username":"a:b"}`} {
		if _, err := (kopiaChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		}
	}
	raw, _ := kopiaChecker{}.Normalize(json.RawMessage(`{"url":"https://k.ornek:51515/api/v1/sources"}`))
	var c KopiaConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://k.ornek:51515" || c.Username != "server-control" || c.MaxAgeH != 26 {
		t.Fatalf("normalize: %+v", c)
	}
}
