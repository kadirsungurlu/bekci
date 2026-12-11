package api

import "testing"

func TestShortVersion(t *testing.T) {
	for in, want := range map[string]string{
		"1.10.2": "1.10", "v1.9.0": "v1.9", "1.11.0-rc1": "1.11", "1.11-dev": "1.11",
		"dev": "dev", "": "", "2.0": "2.0",
	} {
		if got := shortVersion(in); got != want {
			t.Errorf("shortVersion(%q) = %q, istenen %q", in, got, want)
		}
	}
}

// Genel SSE havuzu: aynı IPv6 /64 içindeki farklı adresler tek kaynak sayılır.
func TestPublicLivePer64(t *testing.T) {
	l := newPublicLive()
	for i := 0; i < publicLiveMaxPerIP; i++ {
		ip := limitKey("2001:db8:1:2::" + string(rune('a'+i)))
		if _, ok := l.add("s", ip); !ok {
			t.Fatalf("%d. bağlantı reddedildi", i+1)
		}
	}
	if _, ok := l.add("s", limitKey("2001:db8:1:2::ffff")); ok {
		t.Fatal("aynı /64'ten sınır üstü bağlantı kabul edildi")
	}
	if _, ok := l.add("s", limitKey("2001:db8:1:3::1")); !ok {
		t.Fatal("başka /64 reddedildi")
	}
}
