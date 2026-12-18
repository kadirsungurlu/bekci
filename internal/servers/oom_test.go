package servers

import (
	"encoding/json"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestOOMCount(t *testing.T) {
	ev := func(subj string, n int) store.TimelineEvent {
		d, _ := json.Marshal(map[string]int{"count": n})
		return store.TimelineEvent{Kind: EventOOM, Subject: subj, Data: d}
	}
	list := []store.TimelineEvent{ev("java", 1), ev("java", 2), ev("mysqld", 1), ev("", 4), {Kind: EventContainerRestarted, Subject: "java"}}
	if n, top := oomCount(list, ""); n != 8 || top != "java" {
		t.Fatalf("süzgeçsiz: %d %q", n, top)
	}
	if n, top := oomCount(list, "MySQLd"); n != 1 || top != "MySQLd" && top != "mysqld" {
		t.Fatalf("süzgeçli: %d %q", n, top)
	}
	if n, _ := oomCount(list, "nginx"); n != 0 {
		t.Fatalf("eşleşmeyen: %d", n)
	}
}

func TestOOMFilterValid(t *testing.T) {
	for in, want := range map[string]bool{"": true, "java": true, "php-fpm8.2": true, "a b": false, "x\n": false, string(make([]byte, 65)): false} {
		if got := OOMFilterValid(in); got != want {
			t.Errorf("%q: %v", in, got)
		}
	}
}
