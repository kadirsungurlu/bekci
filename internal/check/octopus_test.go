package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestOctopusCheck(t *testing.T) {
	old := octopusTake
	octopusTake = 2
	defer func() { octopusTake = old }()
	var machines []string
	ctype := "application/json"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Octopus-ApiKey") != "API-KEY1" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"ErrorMessage":"Unauthorized"}`))
			return
		}
		w.Header().Set("Content-Type", ctype)
		switch r.URL.Path {
		case "/api":
			w.Write([]byte(`{"Application":"Octopus Deploy","Version":"2025.3.1234"}`))
		case "/api/machines", "/api/Spaces-2/machines":
			skip, _ := strconv.Atoi(r.URL.Query().Get("skip"))
			take, _ := strconv.Atoi(r.URL.Query().Get("take"))
			end := min(skip+take, len(machines))
			items := []string{}
			if skip < len(machines) {
				items = machines[skip:end]
			}
			fmt.Fprintf(w, `{"ItemsPerPage":%d,"TotalResults":%d,"Items":[%s]}`, take, len(machines), strings.Join(items, ","))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := octopusChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return octopusChecker{}.Check(context.Background(), raw)
	}
	m := func(name, st string, dis bool) string {
		return fmt.Sprintf(`{"Id":"Machines-1","Name":%q,"HealthStatus":%q,"IsDisabled":%t}`, name, st, dis)
	}
	base := `{"url":"` + srv.URL + `/api/","token":"API-KEY1"`
	machines = []string{m("web-1", "Healthy", false), m("web-2", "Healthy", false), m("db-1", "HasWarnings", false)}
	want := "Octopus çalışıyor: 3 dağıtım hedefi, 1 uyarılı; Octopus sürümü 2025.3.1234"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı (sayfalı): %+v", r)
	}
	if en := i18n.Message("en", want); en != "Octopus is running: 3 deployment targets, 1 with warnings; Octopus version 2025.3.1234" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"warn_down":true}`); r.Up || r.Message != "Octopus: 1/3 dağıtım hedefi sorunlu: db-1 (HasWarnings)" {
		t.Fatalf("uyarı down: %+v", r)
	}
	machines = append(machines, m("web-3", "Unhealthy", false), m("eski", "Unavailable", true), m("app-1", "Unavailable", false))
	if r := run(base + `}`); r.Up || r.Message != "Octopus: 2/5 dağıtım hedefi sorunlu: web-3 (Unhealthy), app-1 (Unavailable)" {
		t.Fatalf("sorunlu: %+v", r)
	}
	if en := i18n.Message("en", "Octopus: 7/9 dağıtım hedefi sorunlu: a (Unhealthy), b (Unhealthy), c (Unhealthy), d (Unhealthy), e (Unhealthy) ve 2 hedef daha"); en != "Octopus: 7/9 deployment targets unhealthy: a (Unhealthy), b (Unhealthy), c (Unhealthy), d (Unhealthy), e (Unhealthy) and 2 more targets" {
		t.Fatalf("çeviri down: %q", en)
	}
	if r := run(base + `,"max_unhealthy":2}`); !r.Up || !strings.HasPrefix(r.Message, "Octopus çalışıyor: 5 dağıtım hedefi, sorunlu 2 (sınır 2), 1 uyarılı") || !strings.HasPrefix(i18n.Message("en", r.Message), "Octopus is running: 5 deployment targets, 2 unhealthy (limit 2), 1 with warnings") {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"names":"web-*"}`); r.Up || r.Message != "Octopus: 1/3 dağıtım hedefi sorunlu: web-3 (Unhealthy)" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"names":"yok*"}`); r.Up || !strings.Contains(r.Message, "süzgece uyan") {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	machines = []string{m("x", "Healthy", false)}
	if r := run(base + `,"space":"Spaces-2"}`); !r.Up {
		t.Fatalf("alan: %+v", r)
	}
	machines = []string{m("x", "Healthy", false), m("yeni", "Unknown", false), m("kapali", "Unknown", true)}
	want = "Octopus çalışıyor: 2 dağıtım hedefi; 1 hedefin sağlığı henüz bilinmiyor; Octopus sürümü 2025.3.1234"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("bilinmeyen: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Octopus is running: 2 deployment targets; health of 1 targets is not known yet; Octopus version 2025.3.1234" {
		t.Fatalf("çeviri bilinmeyen: %q", en)
	}
	machines = nil
	want = "Octopus çalışıyor: 0 dağıtım hedefi; bu alanda anahtarın gördüğü etkin hedef yok; Octopus sürümü 2025.3.1234"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("hedef yok: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Octopus is running: 0 deployment targets; the key sees no enabled targets in this space; Octopus version 2025.3.1234" {
		t.Fatalf("çeviri hedef yok: %q", en)
	}
	if r := run(base + `,"space":"Spaces-9"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("alan 404: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"API-YANLIS"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("anahtar: %+v", r)
	}
	ctype = "text/html"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}

func TestOctopusNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","token":"a"}`, `{"url":"https://x"}`, `{"url":"https://x","token":"a b"}`, `{"url":"https://u:p@x","token":"a"}`, `{"url":"https://x","token":"a","max_unhealthy":-1}`, `{"url":"https://x","token":"a","space":"../x"}`} {
		if _, err := (octopusChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := octopusChecker{}.Normalize(json.RawMessage(`{"url":" https://octo.ornek.com/api/ ","token":" API-1 ","space":" Spaces-3 ","names":" a , ,b* "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c OctopusConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://octo.ornek.com" || c.Token != "API-1" || c.Space != "Spaces-3" || c.Names != "a,b*" {
		t.Fatalf("%+v", c)
	}
	for in, want := range map[string]string{
		"https://o.ornek.com/app#/Spaces-1/infrastructure/machines?a=1": "https://o.ornek.com",
		"https://o.ornek.com/api/Spaces-1/machines?skip=0":              "https://o.ornek.com",
		"https://o.ornek.com/octopus/app#/Spaces-1":                     "https://o.ornek.com/octopus",
		"https://o.ornek.com/octopus/":                                  "https://o.ornek.com/octopus",
	} {
		b, _ := json.Marshal(map[string]string{"url": in, "token": "a"})
		out, err := octopusChecker{}.Normalize(b)
		var n OctopusConfig
		json.Unmarshal(out, &n)
		if err != nil || n.URL != want {
			t.Fatalf("%s -> %q (%v)", in, n.URL, err)
		}
	}
	if got := (octopusChecker{}).Target(raw); got != "octo.ornek.com" {
		t.Fatal(got)
	}
}
