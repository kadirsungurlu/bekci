package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNATSNormalize(t *testing.T) {
	n, err := (natsChecker{}).Normalize(json.RawMessage(`{"url":" http://n.example.com:8222/ ","max_conn_pct":80}`))
	if err != nil {
		t.Fatal(err)
	}
	var c NATSConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://n.example.com:8222" || c.MaxConnPct != 80 {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"nats://x:4222"}`, `{"url":"http://x/varz"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","max_conn_pct":-1}`, `{"url":"http://x","max_conn_pct":101}`}
	for _, s := range bad {
		if _, err := (natsChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestNATSVerdict(t *testing.T) {
	v := natsVarz{ServerName: "n1", Version: "2.11.0", Connections: 90, MaxConnections: 100, SlowConsumers: 5}
	cases := []struct {
		name    string
		c       NATSConfig
		prev    int64
		hasPrev bool
		up      bool
		msg     string
	}{
		{"temiz", NATSConfig{}, 0, false, true, "90 bağlantı"},
		{"doluluk aşıldı", NATSConfig{MaxConnPct: 90}, 0, false, false, "%90 (90/100"},
		{"doluluk içinde", NATSConfig{MaxConnPct: 95}, 0, false, true, "sağlıklı"},
		{"yavaş tüketici ilk tur", NATSConfig{SlowCheck: true}, 0, false, true, "sağlıklı"},
		{"yavaş tüketici arttı", NATSConfig{SlowCheck: true}, 3, true, false, "2 yavaş tüketici (toplam 5)"},
		{"yavaş tüketici aynı", NATSConfig{SlowCheck: true}, 5, true, true, "sağlıklı"},
		{"yavaş tüketici kapalı", NATSConfig{}, 3, true, true, "sağlıklı"},
	}
	for _, c := range cases {
		r := natsVerdict(c.c, v, c.prev, c.hasPrev, 1)
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
	if r := natsVerdict(NATSConfig{MaxConnPct: 1}, natsVarz{Version: "2", Connections: 5}, 0, false, 1); !r.Up {
		t.Errorf("max_connections 0 iken doluluk denetlenmemeli: %q", r.Message)
	}
}

func TestNATSCheck(t *testing.T) {
	varz := `{"server_name":"n1","version":"2.11.0","connections":3,"max_connections":65536,"slow_consumers":0}`
	cases := []struct {
		name, health string
		hcode        int
		varz         string
		up           bool
		msg          string
	}{
		{"sağlıklı", `{"status":"ok"}`, 200, varz, true, "NATS n1 2.11.0 sağlıklı; 3 bağlantı"},
		{"js hazır değil", `{"status":"unavailable","error":"JetStream has not established contact with a meta leader"}`, 503, varz, false, "meta leader"},
		{"eski sürüm healthz yok", ``, 404, varz, true, "sağlıklı"},
		{"başka yanıt", `<html>`, 200, varz, false, "izleme ucu"},
		{"varz bozuk", `{"status":"ok"}`, 200, `{}`, false, "/varz"},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/healthz":
				w.WriteHeader(c.hcode)
				w.Write([]byte(c.health))
			case "/varz":
				w.Write([]byte(c.varz))
			default:
				w.WriteHeader(404)
			}
		}))
		raw, err := (natsChecker{}).Normalize(json.RawMessage(`{"url":"` + srv.URL + `","slow_consumers":true}`))
		if err != nil {
			t.Fatal(err)
		}
		r := (natsChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
}
