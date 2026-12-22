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

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestNetlifyDeployCheck(t *testing.T) {
	now := time.Now().UTC()
	ts := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	dep := func(state, ctx, branch, title, errMsg string, ago time.Duration) string {
		return fmt.Sprintf(`{"id":"d1","state":%q,"context":%q,"branch":%q,"title":%q,"error_message":%q,"created_at":%q,"updated_at":%q}`,
			state, ctx, branch, title, errMsg, ts(ago+time.Minute), ts(ago))
	}
	var list, lastQuery, lastPath string
	h := func(w http.ResponseWriter, r *http.Request) {
		lastPath, lastQuery = r.URL.Path, r.URL.RawQuery
		if r.Header.Get("Authorization") != "Bearer ntok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/sites/yok.netlify.app/deploys":
			w.WriteHeader(http.StatusNotFound)
			return
		case "/api/v1/sites/html.netlify.app/deploys":
			w.Write([]byte(`<html></html>`))
			return
		case "/api/v1/sites/yonlen.netlify.app/deploys":
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		case "/api/v1/sites/sinir.netlify.app/deploys":
			w.WriteHeader(http.StatusTooManyRequests)
			return
		case "/api/v1/sites/yasak.netlify.app/deploys":
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte(`[` + list + `]`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	old := netlifyAPI
	netlifyAPI = srv.URL
	defer func() { netlifyAPI = old }()

	ch := netlifyDeployChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"site":"site","token":"ntok"`

	// Süren geçilir, en yeni biten üretim dağıtımı ready.
	list = dep("building", "production", "main", "", "", 0) + "," + dep("ready", "production", "main", "ilk", "", 2*time.Hour)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "site.netlify.app yayında") {
		t.Fatalf("hazır: %+v", r)
	}
	if lastPath != "/api/v1/sites/site.netlify.app/deploys" || !strings.Contains(lastQuery, "production=true") || !strings.Contains(lastQuery, "per_page=20") {
		t.Fatalf("istek: %s ? %s", lastPath, lastQuery)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "is live") {
		t.Fatalf("en: %s", en)
	}
	// error down + hata iletisi + commit başlığı.
	list = dep("error", "production", "main", "Derleme bozuk\nayrinti", "Build script returned non-zero exit code: 2", 0) + "," + dep("ready", "production", "main", "", "", 2*time.Hour)
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "non-zero exit code") || !strings.Contains(r.Message, "Derleme bozuk") || strings.Contains(r.Message, "ayrinti") {
		t.Fatalf("hata: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "deployment failed") {
		t.Fatalf("en hata: %s", en)
	}
	// İptal: kapalıyken geçilir, açıkken hata.
	list = dep("error", "production", "main", "", "Canceled build", 0) + "," + dep("ready", "production", "main", "", "", 2*time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("iptal geçilmeli: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "canceled") {
		t.Fatalf("iptal hata: %+v", r)
	}
	// Önizleme: kapalıyken sayılmaz, açıkken sayılır ve production sorgusu yok.
	list = dep("error", "deploy-preview", "ozellik", "", "x", 0) + "," + dep("ready", "production", "main", "", "", 2*time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("önizleme geçilmeli: %+v", r)
	}
	if r = run(base + `,"preview":true}`); r.Up || strings.Contains(lastQuery, "production=") {
		t.Fatalf("önizleme sayılmalı: %+v %s", r, lastQuery)
	}
	// Dal süzgeci.
	if r = run(base + `,"preview":true,"branch":"main"}`); !r.Up || !strings.Contains(r.Message, "(main)") || !strings.Contains(lastQuery, "branch=main") {
		t.Fatalf("dal: %+v %s", r, lastQuery)
	}
	if r = run(base + `,"branch":"yok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "no finished deployment") {
		t.Fatalf("dal yok: %+v", r)
	}
	// Bayat.
	if r = run(base + `,"max_age_h":1}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "at most 1 h") {
		t.Fatalf("bayat: %+v", r)
	}
	// Hatalar.
	for site, want := range map[string]string{
		"yok": "not found", "html": "does not look like", "yonlen": "redirect", "sinir": "rate limit", "yasak": "HTTP 403",
	} {
		if r = run(`{"site":"` + site + `","token":"ntok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), want) {
			t.Fatalf("%s: %+v", site, r)
		}
	}
	if r = run(`{"site":"site","token":"yanlis"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "check the access token") {
		t.Fatalf("401: %+v", r)
	}
	list = ""
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten dağıtım yok") {
		t.Fatalf("boş: %+v", r)
	}
}

func TestNetlifyDeployNormalize(t *testing.T) {
	ch := netlifyDeployChecker{}
	for in, want := range map[string]string{
		"https://app.netlify.com/sites/sitem/deploys":     "sitem.netlify.app",
		"https://app.netlify.com/projects/sitem/overview": "sitem.netlify.app",
		"https://Sitem.netlify.app/":                      "sitem.netlify.app",
		"www.ornek.com":                                   "www.ornek.com",
		"3f2a1b4c-1234-4abc-9def-0123456789ab":            "3f2a1b4c-1234-4abc-9def-0123456789ab",
	} {
		n, err := ch.Normalize(json.RawMessage(`{"site":"` + in + `","token":" t "}`))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c NetlifyDeployConfig
		json.Unmarshal(n, &c)
		if c.Site != want || c.Token != "t" {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, bad := range []string{
		`{"site":"","token":"t"}`,
		`{"site":"site","token":""}`,
		`{"site":"a/b","token":"t"}`,
		`{"site":"a..b","token":"t"}`,
		`{"site":"https://app.netlify.com/teams/x","token":"t"}`,
		`{"site":"site","token":"t","max_age_h":-1}`,
		`{"site":"site","token":"t","branch":"a b"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
}
