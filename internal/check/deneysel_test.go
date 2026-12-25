package check

import (
	"os"
	"strings"
	"testing"
)

// TestDeneyselListe: listedeki her ad kayıtlı bir tür olmalı ve
// docs/TUR-DENEME.md tablosundaki (gerçek serviste denenmiş) türler listede
// bulunmamalı; tabloda olmayan yeni tür eklenirse de deneysel sayılmalı
// (eski 16 temel tür ve http_steps hariç).
func TestDeneyselListe(t *testing.T) {
	for k := range deneysel {
		if _, ok := Get(k); !ok {
			t.Errorf("deneysel listede kayıtlı olmayan tür: %s", k)
		}
	}
	b, err := os.ReadFile("../../docs/TUR-DENEME.md")
	if err != nil {
		t.Fatal(err)
	}
	denenmis := map[string]bool{}
	for _, ln := range strings.Split(string(b), "\n") {
		// Öykünücü (moto) tablosu gerçek servis denemesi sayılmaz, deneysel işaret kalır.
		if strings.HasPrefix(ln, "## Öykünücü") {
			break
		}
		if !strings.HasPrefix(ln, "| `") {
			continue
		}
		ad := strings.Trim(strings.TrimSpace(strings.Split(ln, "|")[1]), "`")
		denenmis[ad] = true
		if deneysel[ad] {
			t.Errorf("%s TUR-DENEME.md'de denenmiş, deneysel listeden çıkarılmalı", ad)
		}
		if _, ok := Get(ad); !ok {
			t.Errorf("TUR-DENEME.md'de bilinmeyen tür: %s", ad)
		}
	}
	if len(denenmis) < 12 {
		t.Fatalf("TUR-DENEME.md tablosu okunamadı: %d satır", len(denenmis))
	}
	// v1.10.0 ile gelen temel türler, genel http_steps ve iç türler (group, incoming, manual, push) kararlı sayılır.
	kararli := strings.Fields("dns docker grpc http mongodb mqtt mssql mysql ping postgres redis smtp snmp tcp tlscert websocket http_steps group incoming manual push")
	for _, k := range kararli {
		denenmis[k] = true
	}
	// Belge 07 (TR+EN) listesi bu listeyle aynı olmalı.
	var want []string
	for _, k := range ExperimentalTypes() {
		want = append(want, "`"+k+"`")
	}
	for _, p := range []string{"../../site/docs-src/tr/07-ilk-adimlar.md", "../../site/docs-src/en/07-first-steps.md"} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		_, rest, ok := strings.Cut(string(b), "<!-- deneysel-liste -->")
		got, _, ok2 := strings.Cut(rest, "<!-- /deneysel-liste -->")
		if !ok || !ok2 || got != strings.Join(want, ", ") {
			t.Errorf("%s deneysel listesi check.ExperimentalTypes ile aynı değil", p)
		}
	}
	for _, k := range Types() {
		if !denenmis[k] && !deneysel[k] {
			t.Errorf("yeni tür %s ne deneysel listede ne TUR-DENEME.md'de", k)
		}
	}
}
