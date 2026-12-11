package apns

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLooseKeyPerm(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	p := filepath.Join(t.TempDir(), "AuthKey.p8")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if looseKeyPerm(p) {
		t.Fatal("600 gevşek sayılmamalı")
	}
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	if !looseKeyPerm(p) {
		t.Fatal("644 uyarı vermeli")
	}
}
