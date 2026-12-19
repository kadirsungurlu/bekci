package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMaxScaleCheck(t *testing.T) {
	srvJSON := func(states ...string) string {
		var b []string
		for i, s := range states {
			b = append(b, `{"id":"db`+string(rune('1'+i))+`","type":"servers","attributes":{"state":"`+s+`"}}`)
		}
		return `{"data":[` + strings.Join(b, ",") + `]}`
	}
	servers := srvJSON("Master, Running", "Slave, Running")
	monitors := `{"data":[{"id":"mon","type":"monitors","attributes":{"module":"mariadbmon","state":"Running"}}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "admin" || p != "mariadb" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/servers":
			w.Write([]byte(servers))
		case "/v1/monitors":
			w.Write([]byte(monitors))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := maxscaleChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return maxscaleChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `","username":"admin","password":"mariadb"`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "2 sunucu, 2 çalışıyor, 1 master") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"admin","password":"x"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("kötü parola: %+v", r)
	}
	servers = srvJSON("Master, Running", "Down")
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "kapalı sunucu 1 (en çok 0): db2 (Down)") {
		t.Fatalf("kapalı: %+v", r)
	}
	if r := run(base + `,"max_down":1}`); !r.Up {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"servers":"db1"}`); !r.Up {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"servers":"db1, yok"}`); r.Up || !strings.Contains(r.Message, "sunucu bulunamadı: yok") {
		t.Fatalf("bulunamayan: %+v", r)
	}
	servers = srvJSON("Slave, Running", "Maintenance, Slave, Running")
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "Master durumunda sunucu yok") {
		t.Fatalf("master yok: %+v", r)
	}
	if r := run(base + `,"master_optional":true}`); !r.Up || !strings.Contains(r.Message, "1 bakımda") {
		t.Fatalf("master isteğe bağlı: %+v", r)
	}
	servers = srvJSON("Master, Running")
	monitors = `{"data":[{"id":"mon","attributes":{"state":"Stopped"}}]}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "izleme modülü mon Stopped") {
		t.Fatalf("izleme durdu: %+v", r)
	}
	servers = `{"data":[]}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "tanımlı sunucu yok") {
		t.Fatalf("boş: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/x","username":"admin","password":"mariadb"}`); r.Up || !strings.Contains(r.Message, "MaxScale REST API gibi") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://a"}`, `{"url":"http://a?x=1"}`, `{"url":"http://a","max_down":-1}`} {
		if _, err := (maxscaleChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		}
	}
}
