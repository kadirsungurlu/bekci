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

func TestGitLabNormalize(t *testing.T) {
	n, err := (gitlabChecker{}).Normalize(json.RawMessage(`{"url":"https://git.example.com/gitlab/-/readiness","exclude":" Queues ,queues_check,"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c GitLabConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://git.example.com/gitlab" || c.Mode != "readiness" || c.Exclude != "queues_check" {
		t.Errorf("%+v", c)
	}
	n, _ = (gitlabChecker{}).Normalize(json.RawMessage(`{"url":"http://x/","mode":"liveness","exclude":"db"}`))
	c = GitLabConfig{}
	json.Unmarshal(n, &c)
	if c.Mode != "liveness" || c.URL != "http://x" || c.Exclude != "" {
		t.Errorf("liveness: %+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","mode":"health"}`}
	for _, s := range bad {
		if _, err := (gitlabChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestGitLabCheck(t *testing.T) {
	gitalyUp := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/g/-/readiness":
			if r.URL.Query().Get("all") != "1" {
				t.Errorf("all=1 yok: %s", r.URL.RawQuery)
			}
			if gitalyUp {
				w.Write([]byte(`{"status":"ok","master_check":[{"status":"ok"}],"db_check":[{"status":"ok"}],"gitaly_check":[{"status":"ok","labels":{"shard":"default"}}]}`))
				return
			}
			w.WriteHeader(503)
			w.Write([]byte(`{"status":"failed","master_check":[{"status":"ok"}],"db_check":[{"status":"ok"}],"gitaly_check":[{"status":"failed","message":"14:connections to all backends failing","labels":{"shard":"default"}}]}`))
		case "/g/-/liveness":
			w.Write([]byte(`{"status":"ok"}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		n, err := (gitlabChecker{}).Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return (gitlabChecker{}).Check(context.Background(), n)
	}
	base := `{"url":"` + srv.URL + `/g"`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "3 denetim") {
		t.Errorf("ready up: %+v", r)
	}
	if r := run(base + `,"mode":"liveness"}`); !r.Up {
		t.Errorf("liveness: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/yok"}`); r.Up || !strings.Contains(r.Message, "monitoring_whitelist") {
		t.Errorf("404: %+v", r)
	}
	gitalyUp = false
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "gitaly_check/default: 14:connections") || !strings.Contains(r.Message, "503") {
		t.Errorf("down: %+v", r)
	}
	if r := run(base + `,"exclude":"gitaly"}`); !r.Up || !strings.Contains(r.Message, "2 denetim") {
		t.Errorf("exclude: %+v", r)
	}
	if r := gitlabVerdict(200, []byte(`<html>`), nil, 1); r.Up || !strings.Contains(r.Message, "görünmüyor") {
		t.Errorf("html: %+v", r)
	}
	if r := gitlabVerdict(302, nil, nil, 1); r.Up || !strings.Contains(r.Message, "yönlendirdi") {
		t.Errorf("302: %+v", r)
	}
}

// Gerçek GitLab 19.7: Redis durunca onlarca alt denetim aynı hatayı verir,
// PostgreSQL hatası çok satırlıdır.
func TestGitLabHataToplama(t *testing.T) {
	r := gitlabVerdict(503, []byte(`{"status":"failed",
		"cache_check":[{"status":"failed","message":"unexpected Cache check result: No such file"}],
		"chat_check":[{"status":"failed","message":"unexpected Chat check result: No such file"}],
		"db_check":[{"status":"failed","message":"There is an issue.\nPlease check\n"}]}`), nil, 1)
	if r.Up || strings.Count(r.Message, "No such file") != 1 || !strings.Contains(r.Message, "cache_check, chat_check: No such file") ||
		!strings.Contains(r.Message, "db_check: There is an issue. Please check") {
		t.Errorf("%+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "GitLab unhealthy: ") {
		t.Errorf("en: %s", en)
	}
	if r := gitlabVerdict(502, []byte(`<html>`), nil, 1); r.Up || !strings.Contains(r.Message, "Puma") {
		t.Errorf("502: %+v", r)
	}
}
