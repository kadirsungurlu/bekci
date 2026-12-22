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

func TestVercelDeploymentCheck(t *testing.T) {
	now := time.Now().UnixMilli()
	h2 := int64(2 * time.Hour / time.Millisecond)
	dep := func(state, target, ref, msg string, ready int64) string {
		tg := "null"
		if target != "" {
			tg = `"` + target + `"`
		}
		return fmt.Sprintf(`{"uid":"dpl_1","state":%q,"target":%s,"created":%d,"ready":%d,"meta":{"githubCommitRef":%q,"githubCommitMessage":%q}}`, state, tg, ready-1000, ready, ref, msg)
	}
	var list string
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v6/deployments" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		lastQuery = r.URL.RawQuery
		if r.Header.Get("Authorization") != "Bearer vtok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Query().Get("projectId") {
		case "yok":
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":{"code":"not_found"}}`))
			return
		case "html":
			w.Write([]byte(`<html></html>`))
			return
		case "yonlen":
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		case "sinir":
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if r.URL.Query().Get("slug") == "baska" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte(`{"deployments":[` + list + `],"pagination":{}}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	old := vercelAPI
	vercelAPI = srv.URL
	defer func() { vercelAPI = old }()

	ch := vercelDeploymentChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"project":"site","token":"vtok"`

	// Süren geçilir, en yeni biten üretim dağıtımı READY.
	list = dep("BUILDING", "production", "main", "", 0) + "," + dep("READY", "production", "main", "ilk", now-h2)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "site hazır") {
		t.Fatalf("hazır: %+v", r)
	}
	if !strings.Contains(lastQuery, "target=production") || !strings.Contains(lastQuery, "limit=20") {
		t.Fatalf("sorgu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "site is ready") {
		t.Fatalf("en: %s", en)
	}
	// ERROR down + commit ilk satırı.
	list = dep("ERROR", "production", "main", "Derleme bozuk\nayrinti", now) + "," + dep("READY", "production", "main", "", now-h2)
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "ERROR") || !strings.Contains(r.Message, "Derleme bozuk") || strings.Contains(r.Message, "ayrinti") {
		t.Fatalf("hata: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "deployment failed: ERROR") {
		t.Fatalf("en hata: %s", en)
	}
	// İptal: kapalıyken geçilir, açıkken hata.
	list = dep("CANCELED", "production", "main", "", now) + "," + dep("READY", "production", "main", "", now-h2)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("iptal geçilmeli: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(r.Message, "CANCELED") {
		t.Fatalf("iptal hata: %+v", r)
	}
	// Önizleme: kapalıyken sayılmaz, açıkken sayılır ve target sorgusu yok.
	list = dep("ERROR", "", "ozellik", "", now) + "," + dep("READY", "production", "main", "", now-h2)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("önizleme geçilmeli: %+v", r)
	}
	if r = run(base + `,"preview":true}`); r.Up || strings.Contains(lastQuery, "target=") {
		t.Fatalf("önizleme sayılmalı: %+v %s", r, lastQuery)
	}
	// Dal süzgeci.
	if r = run(base + `,"preview":true,"branch":"main"}`); !r.Up || !strings.Contains(r.Message, "site (main)") {
		t.Fatalf("dal: %+v", r)
	}
	if r = run(base + `,"branch":"yok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "no finished deployment") {
		t.Fatalf("dal yok: %+v", r)
	}
	// Bayat.
	if r = run(base + `,"max_age_h":1}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "at most 1 h") {
		t.Fatalf("bayat: %+v", r)
	}
	// Ekip: team_ -> teamId, değilse slug.
	run(base + `,"team":"team_abc"}`)
	if !strings.Contains(lastQuery, "teamId=team_abc") {
		t.Fatalf("teamId: %s", lastQuery)
	}
	if r = run(base + `,"team":"baska"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "HTTP 403") {
		t.Fatalf("403: %+v", r)
	}
	// Hatalar.
	if r = run(`{"project":"site","token":"yanlis"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "check the access token") {
		t.Fatalf("401: %+v", r)
	}
	if r = run(`{"project":"yok","token":"vtok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "not found") {
		t.Fatalf("404: %+v", r)
	}
	if r = run(`{"project":"html","token":"vtok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "does not look like") {
		t.Fatalf("html: %+v", r)
	}
	if r = run(`{"project":"yonlen","token":"vtok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "redirect") {
		t.Fatalf("302: %+v", r)
	}
	if r = run(`{"project":"sinir","token":"vtok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "rate limit") {
		t.Fatalf("429: %+v", r)
	}
	list = ""
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten dağıtım yok") {
		t.Fatalf("boş: %+v", r)
	}
}

func TestVercelDeploymentNormalize(t *testing.T) {
	ch := vercelDeploymentChecker{}
	n, err := ch.Normalize(json.RawMessage(`{"project":"https://vercel.com/ekibim/sitem/deployments","token":" t "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c VercelDeploymentConfig
	json.Unmarshal(n, &c)
	if c.Project != "sitem" || c.Team != "ekibim" || c.Token != "t" {
		t.Fatalf("adres: %+v", c)
	}
	if got := ch.Target(n); got != "vercel.com/ekibim/sitem" {
		t.Fatalf("hedef: %s", got)
	}
	for _, bad := range []string{
		`{"project":"","token":"t"}`,
		`{"project":"site","token":""}`,
		`{"project":"a/b","token":"t"}`,
		`{"project":"https://example.com/a/b","token":"t"}`,
		`{"project":"https://vercel.com/yalniz","token":"t"}`,
		`{"project":"site","team":"a b","token":"t"}`,
		`{"project":"site","token":"t","max_age_h":-1}`,
		`{"project":"site","token":"t","branch":"a b"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
}
