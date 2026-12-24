package check

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// sahteClam komut başına tek bağlantılı clamd; version yanıtı, algila EICAR sonucu.
func sahteClam(t *testing.T, version string, algila bool) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				cmd, err := r.ReadString(0)
				if err != nil {
					return
				}
				switch strings.TrimRight(cmd, "\x00") {
				case "zVERSION":
					c.Write([]byte(version + "\x00"))
				case "zINSTREAM":
					var data []byte
					for {
						var n [4]byte
						if _, err := io.ReadFull(r, n[:]); err != nil {
							return
						}
						size := binary.BigEndian.Uint32(n[:])
						if size == 0 {
							break
						}
						buf := make([]byte, size)
						io.ReadFull(r, buf)
						data = append(data, buf...)
					}
					if algila && strings.Contains(string(data), "EICAR-STANDARD") {
						c.Write([]byte("stream: Win.Test.EICAR_HDB-1 FOUND\x00"))
					} else {
						c.Write([]byte("stream: OK\x00"))
					}
				case "zPING":
					c.Write([]byte("PONG\x00"))
				default:
					c.Write([]byte("UNKNOWN COMMAND\x00"))
				}
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func clamRun(t *testing.T, port int, extra string) Result {
	t.Helper()
	raw, err := clamavChecker{}.Normalize(json.RawMessage(`{"host":"127.0.0.1","port":` + itoa(port) + extra + `}`))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return clamavChecker{}.Check(ctx, raw)
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestClamAVNormalize(t *testing.T) {
	raw, err := clamavChecker{}.Normalize(json.RawMessage(`{"host":" av.local "}`))
	if err != nil || !strings.Contains(string(raw), `"port":3310`) || !strings.Contains(string(raw), `"host":"av.local"`) {
		t.Fatalf("%s %v", raw, err)
	}
	for _, bad := range []string{`{"host":""}`, `{"host":"a","port":70000}`, `{"host":"a","max_sig_age_h":-1}`, `{"host":"a","max_sig_age_h":9000}`} {
		if _, err := (clamavChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçmeliydi değil: %s", bad)
		}
	}
}

// clamd 1.5: EnableVersionCommand no
func TestClamAVVersionKapali(t *testing.T) {
	port := sahteClam(t, "COMMAND UNAVAILABLE", true)
	if r := clamRun(t, port, `,"max_sig_age_h":48`); r.Up || !strings.Contains(r.Message, "EnableVersionCommand") {
		t.Errorf("%+v", r)
	}
	if r := clamRun(t, port, `,"max_sig_age_h":0,"scan_test":true`); !r.Up || r.Message != "ClamAV ?, EICAR algılandı" {
		t.Errorf("%+v", r)
	}
}

func TestParseClamVersion(t *testing.T) {
	v, ok := parseClamVersion("ClamAV 1.4.1/27500/Thu Dec  4 09:21:01 2026")
	if !ok || v.engine != "1.4.1" || v.db != 27500 || v.dbTime.Day() != 4 || v.dbTime.Hour() != 9 {
		t.Fatalf("%+v", v)
	}
	v, ok = parseClamVersion("ClamAV 1.0.7")
	if !ok || v.db != 0 || !v.dbTime.IsZero() {
		t.Fatalf("%+v", v)
	}
	if _, ok := parseClamVersion("HTTP/1.1 400"); ok {
		t.Fatal("bozuk yanıt kabul edildi")
	}
}

func TestClamAVCheck(t *testing.T) {
	now := time.Now().UTC()
	taze := "ClamAV 1.4.1/27500/" + now.Add(-3*time.Hour).Format("Mon Jan _2 15:04:05 2006")
	eski := "ClamAV 1.4.1/27400/" + now.Add(-100*time.Hour).Format("Mon Jan _2 15:04:05 2006")

	r := clamRun(t, sahteClam(t, taze, true), `,"max_sig_age_h":48,"scan_test":true`)
	if !r.Up || !strings.Contains(r.Message, "EICAR algılandı") || !strings.Contains(r.Message, "imza 27500") {
		t.Fatalf("taze: %+v", r)
	}
	r = clamRun(t, sahteClam(t, eski, true), `,"max_sig_age_h":48`)
	if r.Up || !strings.Contains(r.Message, "freshclam") {
		t.Fatalf("eski: %+v", r)
	}
	r = clamRun(t, sahteClam(t, eski, true), `,"max_sig_age_h":0`)
	if !r.Up || r.Message != "ClamAV 1.4.1, imza 27400" {
		t.Fatalf("sınırsız: %+v", r)
	}
	r = clamRun(t, sahteClam(t, taze, false), `,"scan_test":true`)
	if r.Up || !strings.Contains(r.Message, "algılamadı: stream: OK") {
		t.Fatalf("algılamadı: %+v", r)
	}
	r = clamRun(t, sahteClam(t, "ClamAV 1.4.1", true), `,"max_sig_age_h":48`)
	if r.Up || !strings.Contains(r.Message, "tarihi okunamadı") {
		t.Fatalf("veritabanısız: %+v", r)
	}
	r = clamRun(t, sahteClam(t, "SSH-2.0-OpenSSH", true), ``)
	if r.Up || !strings.Contains(r.Message, "protokolüne uymuyor") {
		t.Fatalf("bozuk: %+v", r)
	}
}
