package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestFlyioMachinesCheck(t *testing.T) {
	mach := func(name, state, region, group, check string) string {
		checks := "[]"
		if check != "" {
			checks = fmt.Sprintf(`[{"name":"servicecheck-00-http-8080","status":%q,"output":"x"}]`, check)
		}
		return fmt.Sprintf(`{"id":"id-%s","name":%q,"state":%q,"region":%q,"config":{"metadata":{"fly_process_group":%q}},"checks":%s}`,
			name, name, state, region, group, checks)
	}
	var list, lastPath, lastAuth string
	h := func(w http.ResponseWriter, r *http.Request) {
		lastPath, lastAuth = r.URL.Path, r.Header.Get("Authorization")
		if lastAuth != "Bearer fo_ok" && lastAuth != "FlyV1 fm2_a,fm2_b" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		switch r.URL.Path {
		case "/v1/apps/yok/machines":
			w.WriteHeader(http.StatusNotFound)
			return
		case "/v1/apps/html/machines":
			w.Write([]byte(`<html></html>`))
			return
		case "/v1/apps/yonlen/machines":
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		case "/v1/apps/sinir/machines":
			w.WriteHeader(http.StatusTooManyRequests)
			return
		case "/v1/apps/yasak/machines":
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte(`[` + list + `]`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	old := flyioAPI
	flyioAPI = srv.URL
	defer func() { flyioAPI = old }()

	ch := flyioMachinesChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	base := `{"app":"benim-app","token":"fo_ok"`

	// Hepsi çalışıyor, silinmiş ve geçiş durumundaki sayılmaz/sorun değil.
	list = mach("a", "started", "ams", "app", "passing") + "," + mach("b", "started", "fra", "app", "") + "," +
		mach("c", "destroyed", "ams", "app", "") + "," + mach("d", "starting", "ams", "app", "")
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "2/3") || lastPath != "/v1/apps/benim-app/machines" || lastAuth != "Bearer fo_ok" {
		t.Fatalf("çalışıyor: %+v %s %s", r, lastPath, lastAuth)
	}
	if !strings.Contains(en(r), "2/3 machines running") {
		t.Fatalf("çalışıyor EN: %s", en(r))
	}
	// FlyV1 belirteci olduğu gibi gönderilir.
	if r = run(`{"app":"benim-app","token":"FlyV1 fm2_a,fm2_b"}`); !r.Up || lastAuth != "FlyV1 fm2_a,fm2_b" {
		t.Fatalf("FlyV1: %+v %s", r, lastAuth)
	}
	// Durmuş makine: varsayılan sorun, allow_stopped ile değil.
	list = mach("a", "started", "ams", "app", "") + "," + mach("b", "stopped", "ams", "app", "") + "," + mach("c", "suspended", "ams", "app", "")
	if r = run(base + `}`); r.Up || !strings.Contains(en(r), "2/3 machines with problems: b (stopped), c (suspended)") {
		t.Fatalf("durmuş: %+v %s", r, en(r))
	}
	if r = run(base + `,"allow_stopped":true}`); !r.Up || !strings.Contains(r.Message, "1/3") {
		t.Fatalf("allow_stopped: %+v", r)
	}
	// min_started.
	if r = run(base + `,"allow_stopped":true,"min_started":2}`); r.Up || !strings.Contains(en(r), "at least 2") {
		t.Fatalf("min_started: %+v %s", r, en(r))
	}
	// failed her zaman sorun; critical sağlık denetimi sorun.
	list = mach("a", "failed", "ams", "app", "") + "," + mach("b", "started", "ams", "app", "critical")
	if r = run(base + `,"allow_stopped":true}`); r.Up || !strings.Contains(r.Message, "a (failed)") || !strings.Contains(r.Message, "b (servicecheck-00-http-8080 critical)") {
		t.Fatalf("failed/critical: %+v", r)
	}
	// Süreç grubu ve bölge süzgeci.
	list = mach("a", "started", "ams", "app", "") + "," + mach("w", "stopped", "ams", "worker", "") + "," + mach("f", "stopped", "fra", "app", "")
	if r = run(base + `,"process_group":"app","region":"AMS"}`); !r.Up || !strings.Contains(r.Message, "1/1") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r = run(base + `,"process_group":"yok"}`); r.Up || !strings.Contains(en(r), "no machines") {
		t.Fatalf("eşleşen yok: %+v %s", r, en(r))
	}
	// İlk 5 sorunlu yazılır.
	var ms []string
	for i := 0; i < 7; i++ {
		ms = append(ms, mach(fmt.Sprintf("m%d", i), "stopped", "ams", "app", ""))
	}
	list = strings.Join(ms, ",")
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "7/7") || strings.Contains(r.Message, "m5") {
		t.Fatalf("ilk 5: %+v", r)
	}
	// Boş liste.
	list = ""
	if r = run(base + `}`); r.Up || !strings.Contains(en(r), "no machines") {
		t.Fatalf("boş: %+v", r)
	}
	// HTTP hataları.
	for app, want := range map[string]string{
		"yok":    "app not found",
		"html":   "does not look like",
		"yonlen": "redirect",
		"sinir":  "rate limit",
		"yasak":  "no access to this app",
	} {
		if r = run(`{"app":"` + app + `","token":"fo_ok"}`); r.Up || !strings.Contains(en(r), want) {
			t.Fatalf("%s: %+v %s", app, r, en(r))
		}
	}
	if r = run(`{"app":"benim-app","token":"yanlis"}`); r.Up || !strings.Contains(en(r), "check the API token") {
		t.Fatalf("401: %+v", r)
	}
}

func TestFlyioMachinesNormalize(t *testing.T) {
	ch := flyioMachinesChecker{}
	ok := map[string]string{
		`{"app":" Benim-App ","token":" k "}`:                          "benim-app",
		`{"app":"https://fly.io/apps/benim-app/machines","token":"k"}`: "benim-app",
		`{"app":"a","token":"k"}`:                                      "a",
	}
	for in, want := range ok {
		n, err := ch.Normalize(json.RawMessage(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c FlyioMachinesConfig
		json.Unmarshal(n, &c)
		if c.App != want || c.Token != "k" || ch.Target(n) != "flyio:"+want {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	if n, err := ch.Normalize(json.RawMessage(`{"app":"x1","token":"FlyV1 fm2_a","region":" AMS "}`)); err != nil || !strings.Contains(string(n), `"region":"ams"`) {
		t.Fatalf("FlyV1/bölge: %s %v", n, err)
	}
	for _, in := range []string{
		`{"app":"","token":"k"}`,
		`{"app":"benim_app","token":"k"}`,
		`{"app":"benim-app-","token":"k"}`,
		`{"app":"https://example.com/apps/x","token":"k"}`,
		`{"app":"https://fly.io/dashboard","token":"k"}`,
		`{"app":"x1","token":""}`,
		`{"app":"x1","token":"a b"}`,
		`{"app":"x1","token":"FlyV1 "}`,
		`{"app":"x1","token":"k","region":"amsx"}`,
		`{"app":"x1","token":"k","process_group":"a b"}`,
		`{"app":"x1","token":"k","min_started":-1}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
}
