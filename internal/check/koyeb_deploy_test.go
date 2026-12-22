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

const kySrv = "11111111-2222-3333-4444-555555555555"

func TestKoyebDeployCheck(t *testing.T) {
	now := time.Now().UTC()
	dep := func(status, msg, commit string, ago time.Duration) string {
		msgs := "[]"
		if msg != "" {
			msgs = fmt.Sprintf(`["ilk",%q]`, msg)
		}
		return fmt.Sprintf(`{"id":"d","status":%q,"created_at":%q,"updated_at":%q,"messages":%s,"metadata":{"trigger":{"git":{"message":%q}}}}`,
			status, now.Add(-ago).Format(time.RFC3339), now.Add(-ago+time.Minute).Format(time.RFC3339), msgs, commit)
	}
	var list, lastQuery, lastAuth string
	body := ""
	code := http.StatusOK
	h := func(w http.ResponseWriter, r *http.Request) {
		lastQuery, lastAuth = r.URL.RequestURI(), r.Header.Get("Authorization")
		if lastAuth != "Bearer ky_ok" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		if body != "" {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`{"deployments":[` + list + `],"limit":20,"offset":0}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	old := koyebAPI
	koyebAPI = srv.URL
	defer func() { koyebAPI = old }()

	ch := koyebDeployChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"service":"` + kySrv + `","token":"ky_ok"`
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	// Süren ve STASHED geçilir, HEALTHY başarılı; sorgu.
	list = dep("STARTING", "", "", time.Minute) + "," + dep("STASHED", "", "", 2*time.Minute) + "," + dep("HEALTHY", "", "Fix", time.Hour)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "yayında") || lastQuery != "/v1/deployments?service_id="+kySrv+"&limit=20" {
		t.Fatalf("healthy: %+v %s", r, lastQuery)
	}
	if !strings.Contains(en(r), "deployment is live") {
		t.Fatalf("healthy EN: %s", en(r))
	}
	// Sıra yanlış gelse de en yeni esas alınır; ERROR + son Koyeb iletisi.
	list = dep("HEALTHY", "", "", 2*time.Hour) + "," + dep("ERROR", "Build failed\nayrıntı", "commit", time.Minute)
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "Build failed") || strings.Contains(r.Message, "ayrıntı") ||
		!strings.Contains(en(r), "deployment failed") {
		t.Fatalf("error: %+v %s", r, en(r))
	}
	// İleti yoksa commit iletisi; UNHEALTHY.
	list = dep("UNHEALTHY", "", "Kır\nx", time.Minute)
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, ": Kır") || !strings.Contains(en(r), "is unhealthy") {
		t.Fatalf("unhealthy: %+v %s", r, en(r))
	}
	// DEGRADED ve STOPPED iletisiz.
	for st, want := range map[string]string{"DEGRADED": "some instances are unhealthy", "STOPPED": "service is stopped", "ERRORING": "deployment failed"} {
		list = dep(st, "", "", time.Minute)
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), want) {
			t.Fatalf("%s: %+v %s", st, r, en(r))
		}
	}
	// CANCELED kapalıyken geçilir, açıkken düşer; SLEEPING başarılı.
	list = dep("CANCELED", "", "", time.Minute) + "," + dep("SLEEPING", "", "", time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("canceled geçilmeli: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(en(r), "was canceled") {
		t.Fatalf("canceled_down: %+v %s", r, en(r))
	}
	// Bayat.
	list = dep("HEALTHY", "", "", 3*time.Hour)
	if r = run(base + `,"max_age_h":1}`); r.Up || !strings.Contains(en(r), "at most 1 h") {
		t.Fatalf("bayat: %+v %s", r, en(r))
	}
	// Biten yok / boş.
	for _, l := range []string{dep("PENDING", "", "", time.Minute), ""} {
		list = l
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), "no finished deployment") {
			t.Fatalf("biten yok %q: %+v", l, r)
		}
	}
	// Yanlış belirteç.
	if r = run(`{"service":"` + kySrv + `","token":"yanlis"}`); r.Up || !strings.Contains(en(r), "access denied (HTTP 401)") {
		t.Fatalf("yetki: %+v %s", r, en(r))
	}
	// HTTP ve gövde hataları.
	for _, tc := range []struct {
		code int
		body string
		want string
	}{
		{404, `{}`, "service not found"},
		{403, `{}`, "access denied (HTTP 403)"},
		{429, `{}`, "rate limit"},
		{302, ``, "redirect"},
		{200, `<html></html>`, "does not look like"},
		{200, `{}`, "does not look like"},
		{500, `{"deployments":[]}`, "does not look like"},
	} {
		body, code = tc.body, tc.code
		if tc.body == "" {
			body = " "
		}
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), tc.want) {
			t.Fatalf("%d %s: %+v %s", tc.code, tc.body, r, en(r))
		}
	}
}

func TestKoyebDeployNormalize(t *testing.T) {
	ch := koyebDeployChecker{}
	for _, in := range []string{
		`{"service":" ` + strings.ToUpper(kySrv) + ` ","token":" k "}`,
		`{"service":"https://app.koyeb.com/services/` + kySrv + `","token":"k"}`,
		`{"service":"https://app.koyeb.com/apps/99999999-2222-3333-4444-555555555555/services/` + kySrv + `/settings","token":"k","canceled_down":true}`,
	} {
		n, err := ch.Normalize(json.RawMessage(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c KoyebDeployConfig
		json.Unmarshal(n, &c)
		if c.Service != kySrv || c.Token != "k" || ch.Target(n) != "koyeb:"+kySrv {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, in := range []string{
		`{"service":"","token":"k"}`,
		`{"service":"abc","token":"k"}`,
		`{"service":"https://example.com/services/` + kySrv + `","token":"k"}`,
		`{"service":"https://app.koyeb.com/apps/x","token":"k"}`,
		`{"service":"` + kySrv + `","token":""}`,
		`{"service":"` + kySrv + `","token":"a b"}`,
		`{"service":"` + kySrv + `","token":"k","max_age_h":9000}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
}
