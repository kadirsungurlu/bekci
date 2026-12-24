package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// SAĞLAM-37: gerçek serviste bulunanlar (docs/TUR-DENEME.md).
func TestSaglam37MattermostBelirtec(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v4/system/ping": // gerçek sunucu ping'de belirteci denetlemez
			w.Write([]byte(`{"status":"OK","database_status":"OK","filestore_status":"OK"}`))
		case "/api/v4/users/me":
			if r.Header.Get("Authorization") != "Bearer dogru" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"id":"x"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(tok string) Result {
		raw, err := mattermostChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `/takim/channels/town-square","token":"` + tok + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return mattermostChecker{}.Check(context.Background(), raw)
	}
	if r := run("dogru"); !r.Up {
		t.Fatalf("doğru belirteç: %+v", r)
	}
	if r := run("yanlis"); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("yanlış belirteç yeşil kaldı: %+v", r)
	}
	if r := run(""); !r.Up {
		t.Fatalf("belirteçsiz: %+v", r)
	}
}

func TestSaglam37PanoAdresleri(t *testing.T) {
	for in, want := range map[string]string{
		"https://chat.ornek.com/takim/channels/town-square":  "https://chat.ornek.com",
		"https://ornek.com/chat/takim/messages/@ali":         "https://ornek.com/chat",
		"https://chat.ornek.com/admin_console/about/license": "https://chat.ornek.com",
		"https://chat.ornek.com/login?redirect_to=x":         "https://chat.ornek.com",
		"https://chat.ornek.com/":                            "https://chat.ornek.com",
		"https://ornek.com/chat":                             "https://ornek.com/chat",
	} {
		if got := mattermostPano(in); got != want {
			t.Errorf("mattermostPano(%q) = %q, beklenen %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"https://git.ornek.com/ali/uygulama/actions?workflow=ci.yml": "https://git.ornek.com",
		"https://ornek.com/git/Ali/uygulama.git":                     "https://ornek.com/git",
		"https://ornek.com/git":                                      "https://ornek.com/git",
	} {
		if got := giteaPano(in, "ali", "uygulama"); got != want {
			t.Errorf("giteaPano(%q) = %q, beklenen %q", in, got, want)
		}
	}
	raw, err := zeebeChecker{}.Normalize(json.RawMessage(`{"url":"http://zeebe:8080/v2/topology"}`))
	if err != nil || !strings.Contains(string(raw), `"url":"http://zeebe:8080"`) {
		t.Fatalf("zeebe: %s %v", raw, err)
	}
}

func TestSaglam37GiteaBelirtecsiz(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"message":"token is required"}`))
	}))
	defer srv.Close()
	raw, err := giteaActionsChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","owner":"ali","repo":"uygulama"}`))
	if err != nil {
		t.Fatal(err)
	}
	if r := (giteaActionsChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "belirteç istiyor") {
		t.Fatalf("%+v", r)
	}
}
