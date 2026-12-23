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

func TestAuthentikCheck(t *testing.T) {
	ready := 200
	workersPath := "/api/v3/tasks/workers/"
	workers := `[{"worker_id":"a"},{"worker_id":"b"}]`
	seen := map[string]string{
		"p1": time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano),
		"p2": time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano),
		"p3": "",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/-/health/live/":
			if auth != "" {
				t.Errorf("sağlık ucuna belirteç gitmemeli")
			}
			w.WriteHeader(204)
			return
		case "/-/health/ready/":
			w.WriteHeader(ready)
			return
		}
		if auth != "Bearer t1" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch {
		case r.URL.Path == "/api/v3/outposts/instances/":
			if r.URL.Query().Get("page") == "1" {
				w.Write([]byte(`{"pagination":{"next":2},"results":[{"pk":"p1","name":"authentik Embedded Outpost"},{"pk":"p2","name":"ldap-dis"}]}`))
			} else {
				w.Write([]byte(`{"pagination":{"next":0},"results":[{"pk":"p3","name":"proxy-ic"}]}`))
			}
		case strings.HasPrefix(r.URL.Path, "/api/v3/outposts/instances/") && strings.HasSuffix(r.URL.Path, "/health/"):
			pk := strings.Split(r.URL.Path, "/")[5]
			if seen[pk] == "" {
				w.Write([]byte(`[]`))
				return
			}
			b, _ := json.Marshal([]map[string]string{{"last_seen": seen[pk]}})
			w.Write(b)
		case r.URL.Path == workersPath:
			w.Write([]byte(workers))
		case r.URL.Path == "/api/v3/admin/version/":
			w.Write([]byte(`{"version_current":"2025.6.3","outdated":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := authentikChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return authentikChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/if/admin/"`
	if r := run(base + `}`); !r.Up || r.Message != "authentik çalışıyor" {
		t.Fatalf("kimliksiz: %+v", r)
	}
	ready = 503
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "hazır değil (HTTP 503)") {
		t.Fatalf("ready: %+v", r)
	}
	ready = 200
	tok := base + `,"token":"t1"`
	if r := run(tok + `}`); r.Up || r.Message != "authentik: 1 outpost bağlı değil: proxy-ic" {
		t.Fatalf("hiç görülmeyen: %+v", r)
	}
	if r := run(tok + `,"max_down":1}`); !r.Up || r.Message != "authentik çalışıyor: 3 outpost, 1 bağlı değil; authentik işçi sayısı 2; authentik sürümü 2025.6.3; authentik güncellemesi var" {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", "authentik çalışıyor: 3 outpost, 1 bağlı değil; authentik işçi sayısı 2; authentik sürümü 2025.6.3; authentik güncellemesi var"); en != "authentik running: 3 outpost(s), 1 not connected; authentik workers: 2; authentik version 2025.6.3; authentik update available" {
		t.Fatalf("çeviri: %q", en)
	}
	seen["p2"] = time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339Nano)
	if r := run(tok + `,"outposts":"ldap*"}`); r.Up || r.Message != "authentik: 1 outpost bağlı değil: ldap-dis" {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", "authentik: 1 outpost bağlı değil: ldap-dis"); en != "authentik: 1 outpost(s) not connected: ldap-dis" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(tok + `,"outposts":"ldap*","max_outpost_age_min":15}`); !r.Up {
		t.Fatalf("yaş sınırı: %+v", r)
	}
	if r := run(tok + `,"outposts":"authentik Embedded Outpost"}`); !r.Up || !strings.HasPrefix(r.Message, "authentik çalışıyor: 1 outpost, 0 bağlı değil") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(tok + `,"outposts":"yok"}`); r.Up || r.Message != "authentik: süzgece uyan outpost yok" {
		t.Fatalf("uymayan: %+v", r)
	}
	workersPath = "/api/v3/admin/workers/" // 2025.10 öncesi
	workers = `{"count":0}`
	if r := run(tok + `,"max_down":5}`); r.Up || r.Message != "authentik: çalışan işçi yok" {
		t.Fatalf("işçi: %+v", r)
	}
	if r := run(base + `,"token":"yanlis"}`); r.Up || strings.Contains(r.Message, "yanlis") || !strings.Contains(r.Message, "403") {
		t.Fatalf("belirteç: %+v", r)
	}
}

func TestAuthentikNormalize(t *testing.T) {
	for _, cfg := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","outposts":"a"}`, `{"url":"http://x","token":"a b"}`, `{"url":"http://x","max_down":-1}`, `{"url":"http://x","max_outpost_age_min":2000}`} {
		if _, err := (authentikChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Errorf("kabul edilmemeli: %s", cfg)
		}
	}
	raw, err := authentikChecker{}.Normalize(json.RawMessage(`{"url":" https://sso.ornek.com/-/health/ready/ "}`))
	if err != nil || !strings.Contains(string(raw), `"url":"https://sso.ornek.com"`) || !strings.Contains(string(raw), `"max_outpost_age_min":5`) {
		t.Fatalf("%s %v", raw, err)
	}
}
