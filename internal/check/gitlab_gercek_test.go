package check

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

// Elle: BEKCI_TEST_GERCEK=gitlab GL_CFG=<izleyici ayarı JSON> [GL_TUR=gitlab_runners] [BEKLE=up|down] [ILETI=...]
func TestGitLabGercek(t *testing.T) {
	if os.Getenv("BEKCI_TEST_GERCEK") != "gitlab" {
		t.Skip("BEKCI_TEST_GERCEK=gitlab değil")
	}
	var ch Checker = gitlabChecker{}
	if os.Getenv("GL_TUR") == "gitlab_runners" {
		ch = gitlabRunnersChecker{}
	}
	cfg, err := ch.Normalize(json.RawMessage(os.Getenv("GL_CFG")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r := ch.Check(ctx, cfg)
	t.Logf("up=%v %d ms %s | %s", r.Up, r.PingMs, r.Message, i18n.Message("en", r.Message))
	if b := os.Getenv("BEKLE"); b != "" && r.Up != (b == "up") {
		t.Fatalf("beklenen %s", b)
	}
	if m := os.Getenv("ILETI"); !strings.Contains(r.Message, m) {
		t.Fatalf("iletide %q yok", m)
	}
}
