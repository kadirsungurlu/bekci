package check

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

// sahteBs komut başına yanıt veren basit beanstalkd; tüpler ad -> (ready, buried).
func sahteBs(t *testing.T, glob [2]int, tubes map[string][2]int, bozuk bool) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	yaml := func(name string, v [2]int) string {
		s := "---\n"
		if name == "" {
			s += "current-jobs-urgent: 0\nversion: \"1.13\"\n"
		} else {
			s += "name: \"" + name + "\"\n"
		}
		return s + fmt.Sprintf("current-jobs-ready: %d\ncurrent-jobs-reserved: 1\ncurrent-jobs-buried: %d\n", v[0], v[1])
	}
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
					cmd := strings.TrimSpace(line)
					var body string
					switch {
					case bozuk:
						c.Write([]byte("HTTP/1.1 400 Bad Request\r\n"))
						return
					case cmd == "stats":
						body = yaml("", glob)
					case strings.HasPrefix(cmd, "stats-tube "):
						v, ok := tubes[strings.TrimPrefix(cmd, "stats-tube ")]
						if !ok {
							c.Write([]byte("NOT_FOUND\r\n"))
							continue
						}
						body = yaml(strings.TrimPrefix(cmd, "stats-tube "), v)
					case cmd == "quit":
						return
					default:
						c.Write([]byte("UNKNOWN_COMMAND\r\n"))
						continue
					}
					fmt.Fprintf(c, "OK %d\r\n%s\r\n", len(body), body)
				}
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func bsRun(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	n, err := beanstalkdChecker{}.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return beanstalkdChecker{}.Check(ctx, n)
}

func TestBeanstalkdNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"host":"a","port":70000}`, `{"host":"a","ready_limit":-1}`, `{"host":"a","buried_limit":-2}`, `{"host":"a","tubes":"-x"}`, `{"host":"a","tubes":"a b"}`} {
		if _, err := (beanstalkdChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("%s: hata bekleniyordu", bad)
		}
	}
	n, err := beanstalkdChecker{}.Normalize(json.RawMessage(`{"host":" q ","tubes":" mail , default,mail "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c BeanstalkdConfig
	json.Unmarshal(n, &c)
	if c.Port != 11300 || c.Host != "q" || c.Tubes != "mail,default" {
		t.Fatalf("normalize: %+v", c)
	}
}

func TestBeanstalkdCheck(t *testing.T) {
	port := sahteBs(t, [2]int{7, 2}, map[string][2]int{"default": {1, 0}, "mail": {40, 3}}, false)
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
		{"genel", base(), true, "Beanstalkd 1.13: 7 hazır, 1 işlemde, 2 gömülü iş"},
		{"genel gömülü", base("buried_limit", 2), false, "Beanstalkd 2 gömülü iş (sınır 2)"},
		{"genel hazır", base("ready_limit", 5), false, "Beanstalkd 7 hazır iş bekliyor (sınır 5)"},
		{"tüpler", base("tubes", "default,mail", "ready_limit", 100), true, "Beanstalkd 1.13, 2 tüp: 41 hazır, 2 işlemde, 3 gömülü iş"},
		{"tüp hazır", base("tubes", "default,mail", "ready_limit", 40), false, "Beanstalkd mail: 40 hazır iş bekliyor (sınır 40)"},
		{"tüp gömülü", base("tubes", "mail", "buried_limit", 1), false, "Beanstalkd mail: 3 gömülü iş (sınır 1)"},
		{"tüp sınırda değil", base("tubes", "default", "buried_limit", 1, "ready_limit", 2), true, "1 tüp"},
		{"tüp yok", base("tubes", "default,yok"), false, "Beanstalkd tüpü bulunamadı: yok"},
	}
	for _, c := range cases {
		r := bsRun(t, c.cfg)
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v msg=%q", c.name, r.Up, r.Message)
		}
	}
}

func TestBeanstalkdDraining(t *testing.T) {
	st, ok := parseBsStats("---\ncurrent-jobs-ready: 1\ndraining: true\n", "")
	if !ok || !st.drain {
		t.Fatalf("%+v ok=%v", st, ok)
	}
	if st, _ := parseBsStats("---\ncurrent-jobs-ready: 1\ndraining: false\n", ""); st.drain {
		t.Fatalf("%+v", st)
	}
}

func TestBeanstalkdBadProtocol(t *testing.T) {
	port := sahteBs(t, [2]int{}, nil, true)
	r := bsRun(t, map[string]any{"host": "127.0.0.1", "port": port})
	if r.Up || r.Message != "Yanıt Beanstalkd protokolüne uymuyor" {
		t.Fatalf("up=%v msg=%q", r.Up, r.Message)
	}
}
