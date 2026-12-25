package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestArtifactoryPanoAdresi(t *testing.T) {
	for in, want := range map[string]string{
		"https://a":               "https://a/artifactory",
		"https://a/ui/":           "https://a/artifactory",
		"https://a/ui/login/?x=1": "https://a/artifactory",
		"https://a/ui/repos/tree/General/depo?p=x#b":     "https://a/artifactory",
		"https://a:8443/artifactory/webapp/#/home":       "https://a:8443/artifactory",
		"https://a/artifactory/api/system/ping":          "https://a/artifactory",
		"https://a/artifactory/api":                      "https://a/artifactory",
		"https://ornek.com/depo/":                        "https://ornek.com/depo",
		"https://ornek.com/jfrog/artifactory/webapp/a/b": "https://ornek.com/jfrog/artifactory",
	} {
		got, err := artifactoryChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		if err != nil || !strings.Contains(string(got), `"url":"`+want+`"`) {
			t.Errorf("%s -> %s %v", in, got, err)
		}
	}
}

// Yanıtlar Artifactory OSS 7.161.26'dan ölçüldü.
func TestArtifactoryHataYanitlari(t *testing.T) {
	for _, d := range []struct {
		kod       int
		govde, en string
	}{
		{401, `{"errors":[{"status":401,"message":"Unauthorized"}]}`, "contain no repository path"},
		{403, "<!doctype html><title>HTTP Status 403 – Forbidden</title>", "may still be starting"},
		{404, "404 page not found", "usually /artifactory"},
		{503, "<!DOCTYPE html><title>JFrog Platform</title>", "responded with HTTP 503"},
		{200, "<!DOCTYPE html><title>JFrog</title>", "may not be Artifactory"},
	} {
		ok, msg := artifactoryPing(d.kod, []byte(d.govde))
		if en := i18n.Message("en", msg); ok || !strings.Contains(en, d.en) {
			t.Errorf("%d: %v %q %q", d.kod, ok, msg, en)
		}
	}
}

// http portuna https ile gidilince Artifactory yönlendiricisi (8082) TLS uyarısıyla kesti (unrecognized name).
func TestDescribeErrTLSUyarisi(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.TLS = &tls.Config{ClientAuth: tls.RequireAnyClientCert}
	srv.StartTLS()
	defer srv.Close()
	cfg, _ := artifactoryChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","ignore_tls":true}`))
	r := artifactoryChecker{}.Check(context.Background(), cfg)
	if en := i18n.Message("en", r.Message); r.Up || !strings.HasPrefix(r.Message, "Sunucu TLS bağlantısını reddetti: ") || !strings.HasPrefix(en, "The server rejected the TLS connection: ") {
		t.Errorf("%+v %q", r, en)
	}
}

// Elle: BEKCI_TEST_GERCEK=artifactory ART_CFG=<izleyici ayarı JSON> [BEKLE=up|down] [ILETI=...]
func TestArtifactoryGercek(t *testing.T) {
	if os.Getenv("BEKCI_TEST_GERCEK") != "artifactory" {
		t.Skip("BEKCI_TEST_GERCEK=artifactory değil")
	}
	cfg, err := artifactoryChecker{}.Normalize(json.RawMessage(os.Getenv("ART_CFG")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	r := artifactoryChecker{}.Check(ctx, cfg)
	t.Logf("up=%v %d ms %s | %s", r.Up, r.PingMs, r.Message, i18n.Message("en", r.Message))
	if b := os.Getenv("BEKLE"); b != "" && r.Up != (b == "up") {
		t.Fatalf("beklenen %s", b)
	}
	if m := os.Getenv("ILETI"); !strings.Contains(r.Message, m) {
		t.Fatalf("iletide %q yok", m)
	}
}
