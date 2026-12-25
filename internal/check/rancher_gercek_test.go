package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestRancherPanoAdresi(t *testing.T) {
	for in, want := range map[string]string{
		"https://r/":                                   "https://r",
		"https://r/dashboard/":                         "https://r",
		"https://r/dashboard/home":                     "https://r",
		"https://r/dashboard/c/local/explorer?a=1#b":   "https://r",
		"https://r/dashboard/auth/login?timed-out":     "https://r",
		"https://r/v3/clusters?limit=1":                "https://r",
		"https://ornek.com/rancher/dashboard/c/_/apps": "https://ornek.com/rancher",
		"https://ornek.com/rancher":                    "https://ornek.com/rancher",
	} {
		got, err := rancherChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `","token":"token-a:b"}`))
		if err != nil || !strings.Contains(string(got), `"url":"`+want+`"`) {
			t.Errorf("%s -> %s %v", in, got, err)
		}
	}
}

// Yanıtlar Rancher v2.16-head'den ölçüldü.
func TestRancherHataYanitlari(t *testing.T) {
	for _, d := range []struct {
		kod       int
		govde, en string
	}{
		{200, `{"type":"collection","data":[],"pagination":{"limit":1000,"total":0}}`, "returned no clusters"},
		{400, "Client sent an HTTP request to an HTTPS server.\n", "with https://"},
		{302, "", "write the address with https://"},
		{401, `{"type":"error","status":"401","message":"Unauthorized 401: must authenticate"}`, "may also have expired"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if d.kod == 302 {
				w.Header().Set("Location", "https://r/v3/clusters")
			}
			w.WriteHeader(d.kod)
			w.Write([]byte(d.govde))
		}))
		cfg, _ := rancherChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","token":"token-a:b"}`))
		r := rancherChecker{}.Check(context.Background(), cfg)
		srv.Close()
		if en := i18n.Message("en", r.Message); r.Up || !strings.Contains(en, d.en) {
			t.Errorf("%d %s: %+v %q", d.kod, d.govde, r, en)
		}
	}
}

// Vekil X-Forwarded-Proto göndermezse Rancher sonraki sayfayı http:// ve kendi
// gördüğü adla verir; ikinci sayfadaki sorunlu küme yine de görülmeli.
func TestRancherSayfalamaVekil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("marker") == "local" {
			w.Write([]byte(`{"type":"collection","data":[{"name":"uzak","state":"unavailable"}]}`))
			return
		}
		w.Write([]byte(`{"type":"collection","data":[{"name":"local","state":"active"}],"pagination":{"next":"http://ic-ad:8080/v3/clusters?limit=1&marker=local"}}`))
	}))
	defer srv.Close()
	cfg, _ := rancherChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","token":"token-a:b"}`))
	if r := (rancherChecker{}).Check(context.Background(), cfg); r.Up || !strings.Contains(r.Message, "1/2 küme sorunlu: uzak (unavailable)") {
		t.Fatalf("%+v", r)
	}
}

// Elle: BEKCI_TEST_GERCEK=rancher RANCHER_CFG=<izleyici ayarı JSON> [BEKLE=up|down] [ILETI=...]
func TestRancherGercek(t *testing.T) {
	if os.Getenv("BEKCI_TEST_GERCEK") != "rancher" {
		t.Skip("BEKCI_TEST_GERCEK=rancher değil")
	}
	cfg, err := rancherChecker{}.Normalize(json.RawMessage(os.Getenv("RANCHER_CFG")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	r := rancherChecker{}.Check(ctx, cfg)
	t.Logf("up=%v %d ms %s | %s", r.Up, r.PingMs, r.Message, i18n.Message("en", r.Message))
	if b := os.Getenv("BEKLE"); b != "" && r.Up != (b == "up") {
		t.Fatalf("beklenen %s", b)
	}
	if m := os.Getenv("ILETI"); !strings.Contains(r.Message, m) {
		t.Fatalf("iletide %q yok", m)
	}
}
