package kanal

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Kanal ayarlarındaki her adres alanı ya destinationKeys'te ya da kendisi gizli
// olmalıdır; yoksa adres değişirken maskeli gizli alan korunur.
func TestChannelAddressFieldsAreDestinations(t *testing.T) {
	notDestination := []string{"icon_url"} // yalnız iletide gösterilir, istek gitmez
	var secrets []string
	for _, typ := range Types() {
		p, _ := Get(typ)
		secrets = append(secrets, p.Secrets()...)
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	decl := regexp.MustCompile("(?s)type \\w+Config struct \\{(.*?)\n\\}")
	addr := regexp.MustCompile("json:\"((?:\\w+_)?(?:url|host|server|endpoint))[\",]")
	seen := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range decl.FindAllStringSubmatch(string(src), -1) {
			for _, m := range addr.FindAllStringSubmatch(d[1], -1) {
				seen++
				if k := m[1]; !slices.Contains(destinationKeys, k) && !slices.Contains(secrets, k) && !slices.Contains(notDestination, k) {
					t.Errorf("%s: %q destinationKeys'te yok", f, k)
				}
			}
		}
	}
	if seen < 10 {
		t.Fatalf("adres alanları kaynaktan okunamadı: %d", seen)
	}
}

func TestNextcloudTalkServerChange(t *testing.T) {
	old := json.RawMessage(`{"server_url":"https://bulut.example.com","room":"a","secret":"gizli"}`)
	got, err := MergeSecrets("nextcloudtalk", json.RawMessage(`{"server_url":"https://bulut.example.com","room":"b","secret":"`+Mask+`"}`), old)
	if err != nil || !strings.Contains(string(got), "gizli") {
		t.Fatalf("sunucu aynıyken gizli korunmalı: %s %v", got, err)
	}
	if _, err := MergeSecrets("nextcloudtalk", json.RawMessage(`{"server_url":"https://baska.example.com","room":"a","secret":"`+Mask+`"}`), old); !errors.Is(err, ErrSecretRebind) {
		t.Fatalf("sunucu değişince gizli yeniden istenmeli: %v", err)
	}
}
