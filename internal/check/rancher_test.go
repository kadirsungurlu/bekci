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

func TestRancherCheck(t *testing.T) {
	clusters := ""
	page2 := ""
	ctype := "application/json"
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token-abc:gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", ctype)
		switch r.URL.Path {
		case "/v3/settings/server-version":
			w.Write([]byte(`{"type":"setting","id":"server-version","value":"v2.9.3"}`))
		case "/v3/clusters":
			if r.URL.Query().Get("marker") == "m2" {
				fmt.Fprintf(w, `{"type":"collection","data":[%s],"pagination":{"limit":1000}}`, page2)
				return
			}
			next := ""
			if page2 != "" {
				next = srv.URL + "/v3/clusters?limit=1000&marker=m2"
			}
			fmt.Fprintf(w, `{"type":"collection","data":[%s],"pagination":{"limit":1000,"next":%q}}`, clusters, next)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := rancherChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return rancherChecker{}.Check(context.Background(), raw)
	}
	cl := func(name, st, ready string) string {
		return fmt.Sprintf(`{"name":%q,"state":%q,"conditions":[{"type":"Provisioned","status":"True"},{"type":"Ready","status":%q}]}`, name, st, ready)
	}
	list := func(xs ...string) string { return strings.Join(xs, ",") }
	base := `{"url":"` + srv.URL + `/v3/","token":"token-abc:gizli"`
	if r := run(base + `}`); !r.Up || r.Message != "Rancher çalışıyor: 0 küme; Rancher sürümü v2.9.3" {
		t.Fatalf("boş: %+v", r)
	}
	clusters = list(cl("local", "active", "True"), cl("prod", "updating", "True"))
	page2 = cl("dev", "active", "True")
	want := "Rancher çalışıyor: 3 küme; güncelleniyor 1; Rancher sürümü v2.9.3"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Rancher is running: 3 clusters; 1 updating; Rancher version v2.9.3" {
		t.Fatalf("çeviri: %q", en)
	}
	page2 = ""
	clusters = list(cl("local", "active", "True"), cl("prod", "unavailable", "Unknown"), cl("edge", "active", "False"))
	if r := run(base + `}`); r.Up || r.Message != "Rancher: 2/3 küme sorunlu: prod (unavailable), edge (not ready)" {
		t.Fatalf("sorunlu: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "Rancher: 2/3 clusters unhealthy: prod (unavailable), edge (not ready)" {
		t.Fatalf("çeviri down: %q", en)
	}
	if en := i18n.Message("en", "Rancher: 7/9 küme sorunlu: a (error), b (error), c (error), d (error), e (error) ve 2 küme daha"); en != "Rancher: 7/9 clusters unhealthy: a (error), b (error), c (error), d (error), e (error) and 2 more clusters" {
		t.Fatalf("çeviri 5+: %q", en)
	}
	r := run(base + `,"max_down":2}`)
	if !r.Up || r.Message != "Rancher çalışıyor: 3 küme; sorunlu 2 (sınır 2); Rancher sürümü v2.9.3" {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Rancher is running: 3 clusters; 2 unhealthy (limit 2); Rancher version v2.9.3" {
		t.Fatalf("çeviri sınır: %q", en)
	}
	if r := run(base + `,"clusters":"pro*,local"}`); r.Up || r.Message != "Rancher: 1/2 küme sorunlu: prod (unavailable)" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"clusters":"yok*"}`); r.Up || !strings.Contains(r.Message, "süzgece uyan") {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"token-abc:yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("kimlik: %+v", r)
	}
	ctype = "text/html"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}

func TestRancherNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","token":"a"}`, `{"url":"https://x"}`, `{"url":"https://x","token":"a b"}`, `{"url":"https://u:p@x","token":"a"}`, `{"url":"https://x","token":"a","max_down":-1}`, `{"url":"https://x","token":"a","clusters":"a*b"}`} {
		if _, err := (rancherChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := rancherChecker{}.Normalize(json.RawMessage(`{"url":" https://rancher.ornek.com/v3/ ","token":" token-a:b ","clusters":" a , ,b* "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c RancherConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://rancher.ornek.com" || c.Token != "token-a:b" || c.Clusters != "a,b*" {
		t.Fatalf("%+v", c)
	}
	if got := (rancherChecker{}).Target(raw); got != "rancher.ornek.com" {
		t.Fatal(got)
	}
}
