package probe

import (
	"os/exec"
	"strings"
	"testing"
)

// Ajan yolu panel veritabanı katmanını içe almaz (Mesh-2 443): ajan ikilisinde
// store (ve sürücüleri) bulunmasın, yedek kanal gönderimi store'suz kalsın.
func TestProbeDoesNotImportStore(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go yok")
	}
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	for _, p := range strings.Fields(string(out)) {
		if strings.HasSuffix(p, "/internal/store") {
			t.Fatalf("internal/probe store'u içe alıyor (%s)", p)
		}
	}
}
