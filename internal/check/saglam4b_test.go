package check

import (
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

// Gerçek servis yanıtlarından çıkan iletiler (SAĞLAM-4b).
func TestSaglam4bIletileri(t *testing.T) {
	uzun := `failed to execute query "up == 0": error getting response from http://vm:8428/api/v1/query?` + strings.Repeat("x", 200) +
		`: dial tcp4: lookup vm on 127.0.0.11:53: no such host; try -enableTCP6 command-line flag for dialing ipv6 addresses`
	if got := vmalertErrTail(uzun); !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "no such host") || len([]rune(got)) != 121 {
		t.Errorf("vmalertErrTail = %q", got)
	}
	if got := vmalertErrTail("cannot parse expr"); got != "cannot parse expr" {
		t.Errorf("kısa hata değişti: %q", got)
	}
	body := []byte(`{"data":{"groups":[{"rules":[{"name":"a","state":"inactive","health":"nodata"},{"name":"b","state":"firing","health":"ok"}]}]}}`)
	if ok, msg := grafanaRulesVerdict(GrafanaConfig{ErrorDown: true}, 200, "application/json", body); ok || msg != "Grafana: 2/2 kural sorunlu: a (nodata), b" {
		t.Errorf("grafana: %v %q", ok, msg)
	}
	for tr, en := range map[string]string{
		"Argo CD çalışıyor: 2 uygulama; 1 sağlığı bilinmiyor; 2 eşitlemesi belirsiz": "Argo CD is running: 2 applications; 1 with unknown health; 2 with unknown sync status",
		"Grafana: 2/2 kural sorunlu: a (nodata), b":                                         "Grafana: 2/2 rules in trouble: a (nodata), b",
	} {
		if got := i18n.Message("en", tr); got != en {
			t.Errorf("EN %q = %q", tr, got)
		}
	}
}

// authentik 2026.11.1 geçersiz belirtece 403 döndürür; yetkisizlikten ayrılmalı.
func TestAuthentikGecersizBelirtec(t *testing.T) {
	if got := authentikAuthErr(403, []byte(`{"detail":"Token invalid/expired"}`)); !strings.Contains(got, "geçersiz") {
		t.Errorf("geçersiz belirteç: %q", got)
	}
	if got := authentikAuthErr(403, []byte(`{"detail":"You do not have permission to perform this action."}`)); !strings.Contains(got, "yetkisi yok") {
		t.Errorf("yetkisiz: %q", got)
	}
}
