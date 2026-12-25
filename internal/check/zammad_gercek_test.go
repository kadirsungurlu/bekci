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

// Zammad 7.3.1'in ölçülen yanıtları (2026-12-25).
func TestZammadOlculenYanitlar(t *testing.T) {
	for _, tc := range []struct {
		ad  string
		kod int
		b   string
		up  bool
		msg string
	}{
		{"sağlıklı", 200, `{"healthy":true,"message":"success","issues":[],"actions":[]}`, true, "sağlıklı"},
		{"kurulum bitmemiş", 200, `{"healthy":false,"message":"The system setup is not completed.","issues":["The system setup is not completed."],"actions":[]}`, false, "setup is not completed"},
		{"zamanlayıcı durmuş", 200, `{"healthy":false,"message":"scheduler may not run (last execution of DataPrivacyTaskJob.perform_now 20 minutes ago, next execution imminent) - please contact your system administrator","issues":["scheduler may not run (last execution of DataPrivacyTaskJob.perform_now 20 minutes ago, next execution imminent) - please contact your system administrator"],"actions":[]}`, false, "scheduler may not run"},
		{"belirteç yanlış", 403, `{"error":"Not authorized","error_human":"Not authorized"}`, false, "reddedildi (HTTP 403)"},
		{"veritabanı yok", 500, "<!DOCTYPE html>\n<title>500: An unknown error occurred</title>", false, "HTTP 500"},
		{"arayüz sayfası", 200, "<!DOCTYPE html>\n<html></html>", false, "HTML sayfa"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.kod)
			w.Write([]byte(tc.b))
		}))
		cfg, err := zammadChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","token":"t"}`))
		if err != nil {
			t.Fatal(err)
		}
		r := zammadChecker{}.Check(context.Background(), cfg)
		srv.Close()
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: %+v", tc.ad, r)
		}
	}
}

func TestZammadYapistirilanAdres(t *testing.T) {
	for in, want := range map[string]string{
		`{"url":"https://z.ornek.com//api/v1/monitoring/health_check?token=abc"}`:            `{"url":"https://z.ornek.com","token":"abc","ignore_tls":false}`,
		`{"url":"https://z.ornek.com/api/v1/monitoring/health_check?token=abc","token":"k"}`: `{"url":"https://z.ornek.com","token":"k","ignore_tls":false}`,
		`{"url":"https://z.ornek.com/#system/monitoring","token":"k"}`:                       `{"url":"https://z.ornek.com","token":"k","ignore_tls":false}`,
		`{"url":"https://ornek.com/destek/desktop/tickets/1","token":"k"}`:                   `{"url":"https://ornek.com/destek","token":"k","ignore_tls":false}`,
	} {
		got, err := zammadChecker{}.Normalize(json.RawMessage(in))
		if err != nil || string(got) != want {
			t.Errorf("%s -> %s %v", in, got, err)
		}
	}
}

func TestZammadTLSBekliyor(t *testing.T) {
	srv := httptest.NewServer(http.RedirectHandler("https://z.ornek.com/", http.StatusMovedPermanently))
	defer srv.Close()
	cfg, _ := zammadChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","token":"k"}`))
	r := zammadChecker{}.Check(context.Background(), cfg)
	if r.Up || !strings.Contains(i18n.Message("en", r.Message), "use https://") {
		t.Fatalf("%+v", r)
	}
}

// Elle: BEKCI_TEST_GERCEK=zammad ZAMMAD_CFG=<izleyici ayarı JSON> [BEKLE=up|down] [ILETI=...]
func TestZammadGercek(t *testing.T) {
	if os.Getenv("BEKCI_TEST_GERCEK") != "zammad" {
		t.Skip("BEKCI_TEST_GERCEK=zammad değil")
	}
	cfg, err := zammadChecker{}.Normalize(json.RawMessage(os.Getenv("ZAMMAD_CFG")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r := zammadChecker{}.Check(ctx, cfg)
	t.Logf("up=%v %d ms %s | %s", r.Up, r.PingMs, r.Message, i18n.Message("en", r.Message))
	if b := os.Getenv("BEKLE"); b != "" && r.Up != (b == "up") {
		t.Fatalf("beklenen %s", b)
	}
	if m := os.Getenv("ILETI"); !strings.Contains(r.Message, m) {
		t.Fatalf("iletide %q yok", m)
	}
}
