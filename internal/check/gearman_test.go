package check

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"
)

// sahteGm gearmand yönetim protokolünü taklit eder; status yanıtı verilen satırlar.
func sahteGm(t *testing.T, status string, bozuk bool) int {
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
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					switch strings.TrimSpace(line) {
					case "version":
						if bozuk {
							c.Write([]byte("HTTP/1.1 400 Bad Request\r\n"))
							return
						}
						c.Write([]byte("OK 1.1.21\n"))
					case "status":
						c.Write([]byte(status + ".\n"))
					default:
						c.Write([]byte("ERR UNKNOWN_COMMAND Unknown+server+command\n"))
					}
				}
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func gmRun(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	n, err := gearmanChecker{}.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return gearmanChecker{}.Check(ctx, n)
}

func TestGearmanNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"host":"a","port":70000}`, `{"host":"a","queue_limit":-1}`, `{"host":"a","min_workers":-2}`, `{"host":"a","functions":"a b"}`, `{"host":"a","functions":"ş"}`} {
		if _, err := (gearmanChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("%s: hata bekleniyordu", bad)
		}
	}
	n, err := gearmanChecker{}.Normalize(json.RawMessage(`{"host":" g ","functions":" resize , mail,resize "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c GearmanConfig
	json.Unmarshal(n, &c)
	if c.Port != 4730 || c.Host != "g" || c.Functions != "resize,mail" {
		t.Fatalf("normalize: %+v", c)
	}
}

func TestGearmanCheck(t *testing.T) {
	port := sahteGm(t, "resize\t12\t2\t3\nmail\t5\t0\t0\nidle\t0\t0\t1\n", false)
	base := func(kv ...any) map[string]any {
		m := map[string]any{"host": "127.0.0.1", "port": port}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	cases := []struct {
		name string
		cfg  map[string]any
		up   bool
		msg  string
	}{
		{"genel", base(), true, "Gearman 1.1.21: 3 işlev, 15 bekleyen, 2 çalışan iş, 4 işçi"},
		{"genel işçisiz", base("min_workers", 1), false, "Gearman mail: işçi yok, 5 iş bekliyor"},
		{"genel sınır", base("queue_limit", 15), false, "Gearman 15 iş bekliyor (sınır 15)"},
		{"işlevler", base("functions", "resize,idle", "min_workers", 1, "queue_limit", 11), true, "Gearman 1.1.21, 2 işlev: 10 bekleyen, 2 çalışan iş, 4 işçi"},
		{"işlev sınır", base("functions", "resize", "queue_limit", 10), false, "Gearman resize: 10 iş bekliyor (sınır 10)"},
		{"işlev işçi", base("functions", "resize", "min_workers", 4), false, "Gearman resize: 3 işçi (en az 4), 10 iş bekliyor"},
		{"işlev yok", base("functions", "resize,yok"), false, "Gearman işlevi bulunamadı: yok"},
	}
	for _, c := range cases {
		r := gmRun(t, c.cfg)
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v msg=%q", c.name, r.Up, r.Message)
		}
	}
}

func TestGearmanEmptyAndBad(t *testing.T) {
	r := gmRun(t, map[string]any{"host": "127.0.0.1", "port": sahteGm(t, "", false), "min_workers": 1})
	if !r.Up || !strings.Contains(r.Message, "0 işlev") {
		t.Fatalf("boş: up=%v msg=%q", r.Up, r.Message)
	}
	r = gmRun(t, map[string]any{"host": "127.0.0.1", "port": sahteGm(t, "", true)})
	if r.Up || r.Message != "Yanıt Gearman yönetim protokolüne uymuyor" {
		t.Fatalf("bozuk: up=%v msg=%q", r.Up, r.Message)
	}
	r = gmRun(t, map[string]any{"host": "127.0.0.1", "port": sahteGm(t, "x\t1\n", false)})
	if r.Up || r.Message != "Yanıt Gearman yönetim protokolüne uymuyor" {
		t.Fatalf("bozuk satır: up=%v msg=%q", r.Up, r.Message)
	}
}
