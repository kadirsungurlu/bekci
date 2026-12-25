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

// Kodlar Omada 5.15.24.19 OpenAPI belgesindeki DeviceInfo.status ve detailStatus.
func TestOmadaKategori(t *testing.T) {
	for kod, want := range map[int]int{0: 0, 1: 1, 2: 2, 3: 3, 4: 4, 14: 1, 20: 2, 30: 3, 40: 4, 7: -1, -3: -1, 99: -1} {
		if got := omadaCategory(omadaDevice{Status: &kod}); got != want {
			t.Errorf("status %d: %d, beklenen %d", kod, got, want)
		}
	}
	if got := omadaCategory(omadaDevice{}); got != -1 {
		t.Errorf("durumsuz: %d", got)
	}
}

func TestOmadaPanoAdresi(t *testing.T) {
	const id = "a00a71b5f53e4b44a4629d533dfeadfa"
	for in, want := range map[string]string{
		"https://o:8043/":                        "https://o:8043",
		"https://o:8043/" + id + "/login?a=1#b":  "https://o:8043",
		"https://o:8043/" + id + "/#dashboard":   "https://o:8043",
		"https://o:8043/login":                   "https://o:8043",
		"https://o:8043/api/info":                "https://o:8043",
		"https://o:8043/openapi/v1/x/sites?page": "https://o:8043",
		"https://ornek.com/omada/" + id:          "https://ornek.com/omada",
		"https://ornek.com/omada":                "https://ornek.com/omada",
	} {
		got, err := omadaChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `","client_id":"a","client_secret":"b"}`))
		if err != nil || !strings.Contains(string(got), `"url":"`+want+`"`) {
			t.Errorf("%s -> %s %v", in, got, err)
		}
	}
}

// Yanıtlar Omada 5.15.24.19'dan ölçüldü.
func TestOmadaHataYanitlari(t *testing.T) {
	for _, d := range []struct {
		kod       int
		govde, en string
	}{
		{400, "Bad Request\nThis combination of host and port requires TLS.\n", "with https://"},
		{200, `{"errorCode":-44106,"msg":"The Client Id Or Client Secret is Invalid."}`, "rejected the credentials"},
		{200, `{"errorCode":-1505,"msg":"The current user does not have permissions to access this site."}`, "may not view the site"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(d.kod)
			w.Write([]byte(d.govde))
		}))
		cfg, _ := omadaChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","client_id":"a","client_secret":"b","omadac_id":"x"}`))
		r := omadaChecker{}.Check(context.Background(), cfg)
		srv.Close()
		if en := i18n.Message("en", r.Message); r.Up || !strings.Contains(en, d.en) {
			t.Errorf("%s: %+v %q", d.govde, r, en)
		}
	}
}

func TestOmadaTLSYok(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	cfg, _ := omadaChecker{}.Normalize(json.RawMessage(`{"url":"` + strings.Replace(srv.URL, "http://", "https://", 1) + `","client_id":"a","client_secret":"b"}`))
	r := omadaChecker{}.Check(context.Background(), cfg)
	if r.Up || !strings.Contains(i18n.Message("en", r.Message), "does not use TLS") {
		t.Fatalf("%+v", r)
	}
}

// Elle: BEKCI_TEST_GERCEK=omada OMADA_CFG=<izleyici ayarı JSON> [BEKLE=up|down] [ILETI=...]
func TestOmadaGercek(t *testing.T) {
	if os.Getenv("BEKCI_TEST_GERCEK") != "omada" {
		t.Skip("BEKCI_TEST_GERCEK=omada değil")
	}
	cfg, err := omadaChecker{}.Normalize(json.RawMessage(os.Getenv("OMADA_CFG")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r := omadaChecker{}.Check(ctx, cfg)
	t.Logf("up=%v %d ms %s | %s", r.Up, r.PingMs, r.Message, i18n.Message("en", r.Message))
	if b := os.Getenv("BEKLE"); b != "" && r.Up != (b == "up") {
		t.Fatalf("beklenen %s", b)
	}
	if m := os.Getenv("ILETI"); !strings.Contains(r.Message, m) {
		t.Fatalf("iletide %q yok", m)
	}
}
