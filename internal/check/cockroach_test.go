package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCockroachNormalize(t *testing.T) {
	n, err := (cockroachChecker{}).Normalize(json.RawMessage(`{"url":"https://crdb.example.com:8080/","check_nodes":true,"username":" mon ","password":"p","max_dead":1}`))
	if err != nil {
		t.Fatal(err)
	}
	var c CockroachConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://crdb.example.com:8080" || c.Username != "mon" || c.Password != "p" || c.MaxDead != 1 {
		t.Errorf("%+v", c)
	}
	n, _ = (cockroachChecker{}).Normalize(json.RawMessage(`{"url":"http://x","username":"u","password":"p","max_dead":3}`))
	c = CockroachConfig{}
	json.Unmarshal(n, &c)
	if c.Username != "" || c.Password != "" || c.MaxDead != 0 {
		t.Errorf("check_nodes kapalıyken kimlik kalmamalı: %+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","check_nodes":true,"max_dead":-1}`, `{"url":"http://x","check_nodes":true,"username":"a\nb"}`}
	for _, s := range bad {
		if _, err := (cockroachChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestCockroachVerdict(t *testing.T) {
	nodes := func(st ...int) []crdbNode {
		var r []crdbNode
		for i, s := range st {
			r = append(r, crdbNode{NodeID: i + 1, Liveness: s})
		}
		return r
	}
	if r := cockroachVerdict(CockroachConfig{}, nodes(3, 3, 5), 1); !r.Up || r.Message != "CockroachDB hazır: 2/2 düğüm canlı" {
		t.Errorf("canlı: %+v", r)
	}
	if r := cockroachVerdict(CockroachConfig{}, nodes(3, 1, 2), 1); r.Up || !strings.Contains(r.Message, "2 düğüm sağlıksız") || !strings.Contains(r.Message, "n2 DEAD") {
		t.Errorf("ölü: %+v", r)
	}
	if r := cockroachVerdict(CockroachConfig{MaxDead: 1}, nodes(3, 1, 3), 1); !r.Up {
		t.Errorf("sınır: %+v", r)
	}
	if r := cockroachVerdict(CockroachConfig{}, nodes(3, 6), 1); !r.Up {
		t.Errorf("draining sayılmamalı: %+v", r)
	}
	if r := cockroachVerdict(CockroachConfig{CountDrain: true}, nodes(3, 6), 1); r.Up || !strings.Contains(r.Message, "DRAINING") {
		t.Errorf("draining: %+v", r)
	}
	if r := cockroachVerdict(CockroachConfig{}, nodes(5), 1); r.Up {
		t.Errorf("boş: %+v", r)
	}
	many := make([]int, 15)
	for i := range many {
		many[i] = 1
	}
	if r := cockroachVerdict(CockroachConfig{}, nodes(many...), 1); r.Up || !strings.Contains(r.Message, "15 düğüm") || !strings.HasSuffix(r.Message, "...") {
		t.Errorf("çok: %+v", r)
	}
}

func TestCockroachCheck(t *testing.T) {
	ready, nodesBody, loggedOut := 200, `{"nodes":[{"node_id":1,"liveness_status":3},{"node_id":2,"liveness_status":1,"address":{"address_field":"10.0.0.2:26257"}}]}`, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			if r.URL.Query().Get("ready") != "1" {
				w.WriteHeader(400)
				return
			}
			w.WriteHeader(ready)
			if ready == 503 {
				w.Write([]byte(`{"error":"node is shutting down","code":14}`))
			}
		case crdbLoginPath:
			r.ParseForm()
			if r.Method != "POST" || r.Form.Get("username") != "mon" || r.Form.Get("password") != "pw" {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte(`{"session":"s1"}`))
		case crdbLogoutPath:
			if r.Header.Get(crdbSession) == "s1" {
				loggedOut++
			}
		case crdbNodesPath:
			if r.Header.Get(crdbSession) != "s1" {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte(nodesBody))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		n, err := (cockroachChecker{}).Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return (cockroachChecker{}).Check(context.Background(), n)
	}
	base := `"url":"` + srv.URL + `"`
	if r := run(`{` + base + `}`); !r.Up || r.Message != "CockroachDB düğümü hazır" {
		t.Errorf("hazır: %+v", r)
	}
	ready = 503
	if r := run(`{` + base + `}`); r.Up || !strings.Contains(r.Message, "shutting down") {
		t.Errorf("503: %+v", r)
	}
	ready = 200
	if r := run(`{` + base + `,"check_nodes":true}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Errorf("kimliksiz 401: %+v", r)
	}
	if r := run(`{` + base + `,"check_nodes":true,"username":"mon","password":"x"}`); r.Up || !strings.Contains(r.Message, "girişi başarısız") {
		t.Errorf("yanlış parola: %+v", r)
	}
	r := run(`{` + base + `,"check_nodes":true,"username":"mon","password":"pw"}`)
	if r.Up || !strings.Contains(r.Message, "n2 (10.0.0.2:26257) DEAD") {
		t.Errorf("ölü düğüm: %+v", r)
	}
	if loggedOut != 1 {
		t.Errorf("oturum kapatılmadı: %d", loggedOut)
	}
	if r := run(`{` + base + `,"check_nodes":true,"username":"mon","password":"pw","max_dead":1}`); !r.Up || r.Message != "CockroachDB hazır: 1/2 düğüm canlı" {
		t.Errorf("sınır: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/x"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Errorf("404: %+v", r)
	}
}
