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

// Dokploy 0.32.0'da ölçülen yanıtlar: yanlış türün ucu 200 ve boş liste döner,
// alanlar null gelir, olmayan imajda errorMessage boş kalır.
func TestDokployOlculenYanitlar(t *testing.T) {
	const (
		bos   = `[]`
		hata  = `[{"deploymentId":"a","title":"Manual deployment","description":"","status":"error","createdAt":"2026-12-25T02:03:43.927Z","startedAt":"2026-12-25T02:03:43.926Z","finishedAt":"2026-12-25T02:03:44.823Z","errorMessage":null,"isPreviewDeployment":null,"previewDeploymentId":null}]`
		duzel = `[{"title":"Manual deployment","status":"error","createdAt":"2026-12-25T02:03:43.927Z","finishedAt":"2026-12-25T02:03:44.823Z","errorMessage":null},{"title":"Rebuild deployment","status":"done","createdAt":"2026-12-25T02:06:23.707Z","finishedAt":"2026-12-25T02:06:24.102Z","errorMessage":null}]`
		iptal = `[{"title":"Manual deployment","status":"cancelled","createdAt":"2026-12-25T02:05:09.332Z","finishedAt":null,"errorMessage":null}]`
	)
	for _, tc := range []struct {
		ad, app, comp, ek string
		up                bool
		msg               string
		istek             int
	}{
		{"hata", hata, bos, "", false, "son dağıtımı başarısız", 1},
		{"düzeldi", duzel, bos, "", true, "dağıtımı başarılı", 1},
		{"tür yanlış, compose", bos, duzel, "", true, "dağıtımı başarılı", 2},
		{"tür yanlış, uygulama", hata, bos, `,"kind":"compose"`, false, "son dağıtımı başarısız", 2},
		{"hiç dağıtım yok", bos, bos, "", false, "biten dağıtım yok", 2},
		{"öbür uç hatalı", bos, "", "", false, "biten dağıtım yok", 2},
		{"iptal", iptal, bos, `,"canceled_down":true`, false, "iptal edildi", 1},
	} {
		n := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n++
			b := tc.app
			if strings.HasSuffix(r.URL.Path, "allByCompose") {
				b = tc.comp
			}
			if b == "" {
				w.WriteHeader(http.StatusInternalServerError)
			}
			w.Write([]byte(b))
		}))
		cfg, err := dokployDeployChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","service":"l5LuNjQE4xdg","token":"k"` + tc.ek + `}`))
		if err != nil {
			t.Fatal(err)
		}
		r := dokployDeployChecker{}.Check(context.Background(), cfg)
		srv.Close()
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) || strings.Contains(r.Message, "Manual") || n != tc.istek {
			t.Errorf("%s: %+v (%d istek)", tc.ad, r, n)
		}
	}
}

func TestDokployTLSBekliyor(t *testing.T) {
	srv := httptest.NewServer(http.RedirectHandler("https://dp.ornek.com/api", http.StatusMovedPermanently))
	defer srv.Close()
	cfg, _ := dokployDeployChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","service":"a1","token":"k"}`))
	r := dokployDeployChecker{}.Check(context.Background(), cfg)
	if r.Up || !strings.Contains(i18n.Message("en", r.Message), "use https://") {
		t.Fatalf("%+v", r)
	}
}

// Elle: BEKCI_TEST_GERCEK=dokploy_deploy DOKPLOY_CFG=<izleyici ayarı JSON> [BEKLE=up|down] [ILETI=...]
func TestDokployGercek(t *testing.T) {
	if os.Getenv("BEKCI_TEST_GERCEK") != "dokploy_deploy" {
		t.Skip("BEKCI_TEST_GERCEK=dokploy_deploy değil")
	}
	cfg, err := dokployDeployChecker{}.Normalize(json.RawMessage(os.Getenv("DOKPLOY_CFG")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r := dokployDeployChecker{}.Check(ctx, cfg)
	t.Logf("up=%v %d ms %s | %s", r.Up, r.PingMs, r.Message, i18n.Message("en", r.Message))
	if b := os.Getenv("BEKLE"); b != "" && r.Up != (b == "up") {
		t.Fatalf("beklenen %s", b)
	}
	if m := os.Getenv("ILETI"); !strings.Contains(r.Message, m) {
		t.Fatalf("iletide %q yok", m)
	}
}
