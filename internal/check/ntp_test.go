package check

import (
	"context"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

// fakeNTP yerel UDP sunucusu: istek damgasını origin'e kopyalar, saatini
// skew kadar kaydırır. stratum 0 ise KoD (RATE) döner; li 3 ise alarm.
func fakeNTP(t *testing.T, skew time.Duration, stratum byte, li byte) int {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 128)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < 48 {
				continue
			}
			resp := make([]byte, 48)
			resp[0] = li<<6 | 4<<3 | 4
			resp[1] = stratum
			copy(resp[12:16], "RATE")
			copy(resp[24:32], buf[40:48])
			now := time.Now().Add(skew)
			putNTPTime(resp[32:40], now)
			putNTPTime(resp[40:48], now)
			// önce ilgisiz bir paket: istemci bunu yok saymalı
			junk := make([]byte, 48)
			junk[0] = 0x24
			pc.WriteTo(junk, from)
			pc.WriteTo(resp, from)
		}
	}()
	return pc.LocalAddr().(*net.UDPAddr).Port
}

func runNTP(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	n, err := ntpChecker{}.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return ntpChecker{}.Check(ctx, n)
}

func TestNTPCheck(t *testing.T) {
	ok := fakeNTP(t, 40*time.Millisecond, 2, 0)
	r := runNTP(t, map[string]any{"host": "127.0.0.1", "port": ok})
	if !r.Up || !strings.Contains(r.Message, "stratum 2") {
		t.Fatalf("up beklendi: %+v", r)
	}
	assertEnglish(t, r.Message)

	skew := fakeNTP(t, 2*time.Second, 2, 0)
	r = runNTP(t, map[string]any{"host": "127.0.0.1", "port": skew, "max_offset_ms": 500})
	if r.Up || !strings.Contains(r.Message, "sınır 500 ms") {
		t.Fatalf("saat farkı down beklendi: %+v", r)
	}
	assertEnglish(t, r.Message)
	if d := strings.Fields(r.Message)[2]; d < "1900" {
		t.Fatalf("fark ~2000 ms olmalı: %q", r.Message)
	}

	neg := fakeNTP(t, -3*time.Second, 2, 0)
	r = runNTP(t, map[string]any{"host": "127.0.0.1", "port": neg, "max_offset_ms": 5000})
	if !r.Up || !strings.Contains(r.Message, "Saat farkı -") {
		t.Fatalf("negatif fark sınır içinde up: %+v", r)
	}

	st := fakeNTP(t, 0, 5, 0)
	r = runNTP(t, map[string]any{"host": "127.0.0.1", "port": st, "max_stratum": 3})
	if r.Up || !strings.HasPrefix(r.Message, "Stratum 5") {
		t.Fatalf("stratum down beklendi: %+v", r)
	}
	assertEnglish(t, r.Message)

	kod := fakeNTP(t, 0, 0, 0)
	r = runNTP(t, map[string]any{"host": "127.0.0.1", "port": kod})
	if r.Up || !strings.Contains(r.Message, "Kiss-o'-Death: RATE") {
		t.Fatalf("KoD down beklendi: %+v", r)
	}
	assertEnglish(t, r.Message)

	al := fakeNTP(t, 0, 2, 3)
	r = runNTP(t, map[string]any{"host": "127.0.0.1", "port": al})
	if r.Up || !strings.Contains(r.Message, "eşitlenmemiş") {
		t.Fatalf("alarm down beklendi: %+v", r)
	}
	assertEnglish(t, r.Message)
}

func TestNTPTimeout(t *testing.T) {
	pc, _ := net.ListenPacket("udp", "127.0.0.1:0") // yanıt vermez
	defer pc.Close()
	raw, _ := ntpChecker{}.Normalize(json.RawMessage(`{"host":"127.0.0.1","port":` + strconv.Itoa(pc.LocalAddr().(*net.UDPAddr).Port) + `}`))
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	r := ntpChecker{}.Check(ctx, raw)
	if r.Up {
		t.Fatalf("down beklendi: %+v", r)
	}
	assertEnglish(t, r.Message)
}

func TestNTPNormalize(t *testing.T) {
	n, err := ntpChecker{}.Normalize(json.RawMessage(`{"host":" pool.ntp.org "}`))
	if err != nil || !strings.Contains(string(n), `"port":123`) || !strings.Contains(string(n), `"max_offset_ms":500`) {
		t.Fatalf("varsayılanlar: %s %v", n, err)
	}
	if (ntpChecker{}).Target(n) != "pool.ntp.org" {
		t.Fatalf("hedef: %s", ntpChecker{}.Target(n))
	}
	for _, bad := range []string{`{}`, `{"host":"a","port":70000}`, `{"host":"a","max_stratum":16}`, `{"host":"a","max_offset_ms":-1}`} {
		if _, err := (ntpChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("hata beklendi: %s", bad)
		} else if en := i18n.Error(i18n.EN, err.Error()); trLetters.MatchString(en) {
			t.Errorf("çevrilemedi: %q", en)
		}
	}
}

// Stratum 0 her zaman ret değildir: eşitlenmemiş sunucu kodu boş, INIT ya da STEP yollar.
func TestNTPUnsyncKiss(t *testing.T) {
	for code, want := range map[string]bool{"": true, "INIT": true, "STEP": true, "\x7f\x01\x01\x01": true, "RATE": false, "DENY": false, "RSTR": false} {
		if ntpUnsyncKiss(code) != want {
			t.Errorf("%q: %v beklendi", code, want)
		}
	}
}
