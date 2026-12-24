package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJitsiCheck(t *testing.T) {
	health, stats := 200, `{"stress_level":0.11,"conferences":2,"participants":7,"muc_clients_connected":1,"muc_clients_configured":1,"drain":false,"shutting_down":false}`
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/about/health":
			w.WriteHeader(health)
			if health != 200 {
				w.Write([]byte(`{"error":"ice failed"}`))
			}
		case "/colibri/stats":
			if stats == "" {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(stats))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := jitsiChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return jitsiChecker{}.Check(context.Background(), raw)
	}
	u := `"url":"` + srv.URL + `/"`
	if r := run(`{` + u + `,"max_stress":0.8}`); !r.Up || r.Message != "Jitsi Videobridge sağlıklı: yük düzeyi 0.11, 2 konferans, 7 katılımcı" {
		t.Fatalf("varsayılan: %+v", r)
	}
	if r := run(`{` + u + `,"max_stress":0.1,"username":"u","password":"p"}`); r.Up || !strings.Contains(r.Message, "yük düzeyi 0.11 (en çok 0.1)") || !strings.HasPrefix(auth, "Basic ") {
		t.Fatalf("yük: %+v", r)
	}
	stats = `{"stress_level":0.2,"muc_clients_connected":0,"muc_clients_configured":1,"drain":true}`
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "XMPP bağlantısı 0/1") {
		t.Fatalf("muc: %+v", r)
	}
	stats = `{"stress_level":0.2,"muc_clients_connected":1,"muc_clients_configured":1,"mucs_configured":1,"mucs_joined":0}`
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "odasına girilemedi 0/1") {
		t.Fatalf("oda: %+v", r)
	}
	stats = strings.Replace(stats, `"mucs_joined":0`, `"mucs_joined":1`, 1)
	if r := run(`{` + u + `}`); !r.Up {
		t.Fatalf("odada: %+v", r)
	}
	stats = `{"stress_level":0.2,"drain":true}`
	if r := run(`{` + u + `}`); !r.Up || !strings.HasSuffix(r.Message, ", boşaltma kipinde") {
		t.Fatalf("drain bilgi: %+v", r)
	}
	if r := run(`{` + u + `,"drain_down":true}`); r.Up || !strings.Contains(r.Message, "sağlıksız: boşaltma kipinde") {
		t.Fatalf("drain down: %+v", r)
	}
	stats = ""
	if r := run(`{` + u + `}`); !r.Up || !strings.Contains(r.Message, "istatistik ucu kapalı") {
		t.Fatalf("stats yok: %+v", r)
	}
	health = 500
	if r := run(`{` + u + `}`); r.Up || r.Message != `Jitsi Videobridge sağlıksız (HTTP 500): {"error":"ice failed"}` {
		t.Fatalf("sağlık: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/yok"}`); r.Up || !strings.Contains(r.Message, "(HTTP 404)") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://a/?q=1"}`, `{"url":"http://a","max_stress":-1}`, `{"url":"http://a","max_stress":101}`} {
		if _, err := (jitsiChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
}
