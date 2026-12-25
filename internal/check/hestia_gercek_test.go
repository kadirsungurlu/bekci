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

func TestHestiaPanoAdresi(t *testing.T) {
	for in, want := range map[string]string{
		"https://h:8083/":                         "https://h:8083",
		"https://h:8083/login/":                   "https://h:8083",
		"https://h:8083/list/server/":             "https://h:8083",
		"https://h:8083/list/log/?user=a#b":       "https://h:8083",
		"https://h:8083/edit/server/":             "https://h:8083",
		"https://h:8083/add/access-key/?user=a":   "https://h:8083",
		"https://h:8083/api/":                     "https://h:8083",
		"https://ornek.com/hestia/list/user/?a=1": "https://ornek.com/hestia",
		"https://ornek.com/hestia":                "https://ornek.com/hestia",
	} {
		got, err := hestiaChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `","access_key":"a","secret_key":"b"}`))
		if err != nil || !strings.Contains(string(got), `"url":"`+want+`"`) {
			t.Errorf("%s -> %s %v", in, got, err)
		}
	}
}

// Hestia'nın ürettiği gizli anahtar |_.+/^~=%- içerebilir; ":" iki parçayı ayırır, yasak kalır.
func TestHestiaAnahtarBicimi(t *testing.T) {
	for _, d := range []struct {
		erisim, gizli string
		gecerli       bool
	}{
		{"ORNEKORNEK0123456789", `aB3|_.+/^~=%-xyz`, true},
		{"ORNEK=ORNEK", "abc", false},
		{"ORNEK", "abc:def", false},
		{"ORNEK", "abc def", false},
	} {
		raw, _ := json.Marshal(map[string]string{"url": "https://h:8083", "access_key": d.erisim, "secret_key": d.gizli})
		if _, err := (hestiaChecker{}).Normalize(raw); (err == nil) != d.gecerli {
			t.Errorf("%s / %s: %v", d.erisim, d.gizli, err)
		}
	}
}

// Yanıtlar HestiaCP 1.10.11'den ölçüldü.
func TestHestiaHataYanitlari(t *testing.T) {
	const kimlik = "ORNEKORNEKORNEKORNEK"
	for _, d := range []struct {
		kod       int
		govde, en string
	}{
		{401, "Error: IP is not allowed to connect with API", "add Bekci's IP to the API allow list"},
		{401, "Error: Key " + kimlik + " don't have permission to run the command v-list-sys-services", "no permission for v-list-sys-services"},
		{401, "Error: Key " + kimlik + " - the command v-list-sys-services does not declare a user argument", "must belong to the admin user"},
		{401, "Error: key " + kimlik + " doesn't exist", "key rejected: key *** doesn't exist"},
		{401, "Error: Invalid secret key for key " + kimlik, "key rejected: Invalid secret key for key ***"},
		{401, "Error: API has been disabled", "reports the API as disabled"},
		{400, "Error: API has been disabledError: API Disabled", "copied incompletely"},
		{302, "", "write the address with https://"},
		{502, "<html>502</html>", "responded with HTTP 502"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if d.kod == 302 {
				w.Header().Set("Location", "https://h:8083/api/")
			}
			w.WriteHeader(d.kod)
			w.Write([]byte(d.govde))
		}))
		cfg, _ := hestiaChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","access_key":"` + kimlik + `","secret_key":"b"}`))
		r := hestiaChecker{}.Check(context.Background(), cfg)
		srv.Close()
		if en := i18n.Message("en", r.Message); r.Up || !strings.Contains(en, d.en) || strings.Contains(r.Message, kimlik) {
			t.Errorf("%d %s: %+v %q", d.kod, d.govde, r, en)
		}
	}
}

// Elle: BEKCI_TEST_GERCEK=hestia HESTIA_CFG=<izleyici ayarı JSON> [BEKLE=up|down] [ILETI=...]
func TestHestiaGercek(t *testing.T) {
	if os.Getenv("BEKCI_TEST_GERCEK") != "hestia" {
		t.Skip("BEKCI_TEST_GERCEK=hestia değil")
	}
	cfg, err := hestiaChecker{}.Normalize(json.RawMessage(os.Getenv("HESTIA_CFG")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	r := hestiaChecker{}.Check(ctx, cfg)
	t.Logf("up=%v %d ms %s | %s", r.Up, r.PingMs, r.Message, i18n.Message("en", r.Message))
	if b := os.Getenv("BEKLE"); b != "" && r.Up != (b == "up") {
		t.Fatalf("beklenen %s", b)
	}
	if m := os.Getenv("ILETI"); !strings.Contains(r.Message, m) {
		t.Fatalf("iletide %q yok", m)
	}
}
