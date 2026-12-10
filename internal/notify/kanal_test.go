package notify

import (
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/notify/kanal"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// kanal store'u içe alamaz; OptInEvents iki yerde tutulur, aynı olmalı.
func TestOptInEventsMatchStore(t *testing.T) {
	if !reflect.DeepEqual(kanal.OptInEvents, store.OptInEvents) {
		t.Fatalf("kanal.OptInEvents %v != store.OptInEvents %v", kanal.OptInEvents, store.OptInEvents)
	}
}

// 443: sağlayıcılar ajan tarafında da kullanılabilsin diye kanal paketi store'suz.
func TestKanalDoesNotImportStore(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "github.com/kadirsungurlu/bekci/internal/notify/kanal").Output()
	if err != nil {
		t.Skipf("go list çalışmadı: %v", err)
	}
	for _, l := range strings.Fields(string(out)) {
		if l == "github.com/kadirsungurlu/bekci/internal/store" {
			t.Fatal("internal/notify/kanal store'u içe alıyor")
		}
	}
}

// Eklenti türünün başlığı kanal paketine de kaydedilir (Event.Title oradan okur).
func TestRegisterKindTitle(t *testing.T) {
	RegisterKind("test_kanal_baslik", ExtKind{Title: func(Event) string { return "ozel" }})
	if got := (Event{Kind: "test_kanal_baslik"}).Title(); got != "ozel" {
		t.Fatalf("Title = %q", got)
	}
}
