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

// Resmi kurulumun ölçülen yanıtları (2026-12-25; GoTrue 2.200.0, PostgREST 14.18,
// Storage 1.112.8, geçit Envoy 1.39.6 ve Kong 3.9.5).
func TestSupabaseOlculenYanitlar(t *testing.T) {
	type y struct {
		kod int
		b   string
	}
	auth := y{200, `{"version":"v2.200.0","name":"GoTrue","description":"GoTrue is a user registration and authentication API"}`}
	rest := y{404, `{"code":"PGRST205","details":null,"hint":null,"message":"Could not find the table 'public.bekci_denetim_yok' in the schema cache"}`}
	depo := y{200, `[]`}
	envoy503 := y{503, "no healthy upstream"}
	red := y{401, "Unauthorized"}
	depoRed := y{400, `{"statusCode":"403","error":"Unauthorized","message":"Invalid Compact JWS","code":"AccessDenied"}`}
	html := y{200, "<!DOCTYPE html>\n<html></html>"}
	for _, tc := range []struct {
		ad               string
		auth, rest, depo y
		up               bool
		msg, en          string
	}{
		{"sağlıklı", auth, rest, depo, true, "Supabase sağlıklı: auth, rest, storage (auth sürüm v2.200.0)", "Supabase is healthy"},
		{"eski PostgREST", auth, y{404, `{"code":"42P01","message":"relation \"public.x\" does not exist"}`}, depo, true, "sağlıklı", "healthy"},
		{"yanlış anahtar", red, red, depoRed, false, "anahtarı reddedildi", "check ANON_KEY"},
		{"veritabanı durmuş", auth, rest, y{500, `{"statusCode":"500","error":"Internal","message":"Internal Server Error","code":"InternalError"}`}, false, "çalışmıyor: storage (HTTP 500)", "component down: storage (HTTP 500)"},
		{"rest ve storage durmuş", auth, envoy503, envoy503, false, "çalışmıyor: rest (HTTP 503), storage (HTTP 503)", "component down"},
		{"auth durmuş", envoy503, rest, depo, false, "çalışmıyor: auth (HTTP 503)", "component down"},
		{"Kong rest durmuş", auth, y{503, `{"message":"name resolution failed","request_id":"x"}`}, depo, false, "çalışmıyor: rest (HTTP 503)", "component down"},
		{"geçidin kendi 404'ü", auth, y{404, `{"message":"no Route matched with those values"}`}, depo, false, "rest (HTTP 404)", "component down"},
		{"başka site", html, html, html, false, "auth (JSON değil), rest (beklenmeyen yanıt), storage (beklenmeyen yanıt)", "auth (not JSON), rest (unexpected response), storage (unexpected response)"},
		{"https portuna http", y{400, "<center>The plain HTTP request was sent to HTTPS port</center>"}, rest, depo, false, "TLS bekliyor", "use https://"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			v := tc.auth
			if strings.HasPrefix(r.URL.Path, "/rest/v1/") {
				v = tc.rest
				if r.URL.Path == "/rest/v1/" {
					v = y{403, "RBAC: access denied"}
				}
			} else if strings.HasPrefix(r.URL.Path, "/storage/v1/") {
				v = tc.depo
			}
			w.WriteHeader(v.kod)
			w.Write([]byte(v.b))
		}))
		cfg, err := supabaseChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","anon_key":"k"}`))
		if err != nil {
			t.Fatal(err)
		}
		r := supabaseChecker{}.Check(context.Background(), cfg)
		srv.Close()
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) || !strings.Contains(i18n.Message("en", r.Message), tc.en) {
			t.Errorf("%s: %+v | %s", tc.ad, r, i18n.Message("en", r.Message))
		}
	}
}

func TestSupabaseYapistirilanAdres(t *testing.T) {
	for in, want := range map[string]string{
		"http://10.0.0.5:8000/project/default":                 "http://10.0.0.5:8000",
		"http://10.0.0.5:8000/project/default/editor?schema=x": "http://10.0.0.5:8000",
		"https://s.ornek.com/rest/v1/":                         "https://s.ornek.com",
		"https://ornek.com/supabase/auth/v1/health":            "https://ornek.com/supabase",
	} {
		got, err := supabaseChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `","anon_key":"k"}`))
		if err != nil || !strings.Contains(string(got), `"url":"`+want+`"`) {
			t.Errorf("%s -> %s %v", in, got, err)
		}
	}
}

func TestSupabaseGecitKapali(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	addr := srv.URL
	srv.Close()
	cfg, _ := supabaseChecker{}.Normalize(json.RawMessage(`{"url":"` + addr + `","anon_key":"k"}`))
	r := supabaseChecker{}.Check(context.Background(), cfg)
	if r.Up || strings.Contains(r.Message, "bileşeni") {
		t.Fatalf("bağlantı hatası bir kez yazılmalı: %+v", r)
	}
}

func TestSupabaseTLSYok(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	cfg, _ := supabaseChecker{}.Normalize(json.RawMessage(`{"url":"` + strings.Replace(srv.URL, "http://", "https://", 1) + `","anon_key":"k"}`))
	r := supabaseChecker{}.Check(context.Background(), cfg)
	if r.Up || !strings.Contains(i18n.Message("en", r.Message), "does not use TLS") {
		t.Fatalf("%+v", r)
	}
}

func TestSupabaseTLSBekliyor(t *testing.T) {
	srv := httptest.NewServer(http.RedirectHandler("https://s.ornek.com/", http.StatusMovedPermanently))
	defer srv.Close()
	cfg, _ := supabaseChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","anon_key":"k"}`))
	r := supabaseChecker{}.Check(context.Background(), cfg)
	if r.Up || !strings.Contains(i18n.Message("en", r.Message), "use https://") {
		t.Fatalf("%+v", r)
	}
}

// Elle: BEKCI_TEST_GERCEK=supabase SUPABASE_CFG=<izleyici ayarı JSON> [BEKLE=up|down] [ILETI=...]
func TestSupabaseGercek(t *testing.T) {
	if os.Getenv("BEKCI_TEST_GERCEK") != "supabase" {
		t.Skip("BEKCI_TEST_GERCEK=supabase değil")
	}
	cfg, err := supabaseChecker{}.Normalize(json.RawMessage(os.Getenv("SUPABASE_CFG")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r := supabaseChecker{}.Check(ctx, cfg)
	t.Logf("up=%v %d ms %s | %s", r.Up, r.PingMs, r.Message, i18n.Message("en", r.Message))
	if b := os.Getenv("BEKLE"); b != "" && r.Up != (b == "up") {
		t.Fatalf("beklenen %s", b)
	}
	if m := os.Getenv("ILETI"); !strings.Contains(r.Message, m) {
		t.Fatalf("iletide %q yok", m)
	}
}
