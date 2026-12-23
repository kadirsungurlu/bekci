package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConsulNormalize(t *testing.T) {
	n, err := (consulChecker{}).Normalize(json.RawMessage(`{"url":"http://c.example.com:8500/","services":" web , ,api "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c ConsulConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://c.example.com:8500" || c.Services != "web,api" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x/v1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","max_critical":-1}`, `{"url":"http://x","token":"a\nb"}`}
	for _, s := range bad {
		if _, err := (consulChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestConsulVerdict(t *testing.T) {
	checks := []consulHealthCheck{
		{Node: "n1", Name: "Service 'web' check", ServiceName: "web"},
		{Node: "n2", Name: "Service 'web' check", ServiceName: "web"},
		{Node: "n1", Name: "Serf Health Status", CheckID: "serfHealth"},
	}
	cases := []struct {
		name string
		c    ConsulConfig
		in   []consulHealthCheck
		up   bool
		msg  string
	}{
		{"temiz", ConsulConfig{}, nil, true, "kritik denetim yok"},
		{"sınır aşıldı", ConsulConfig{}, checks, false, "3 kritik"},
		{"sınır içinde", ConsulConfig{MaxCritical: 3}, checks, true, "sınır içinde"},
		{"süzgeç web", ConsulConfig{Services: "web", MaxCritical: 1}, checks, false, "2 kritik"},
		{"süzgeç başka", ConsulConfig{Services: "api"}, checks, true, "kritik denetim yok"},
		{"düğüm denetimi adı", ConsulConfig{}, checks[2:], false, "Serf Health Status@n1"},
	}
	for _, c := range cases {
		r := consulVerdict(c.c, "10.0.0.1:8300", c.in, 1)
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
}

func TestConsulCheck(t *testing.T) {
	cases := []struct {
		name, leader, crit string
		nodes, svcs, filt  string
		code               int
		up                 bool
		msg                string
	}{
		{"sağlıklı", `"10.0.0.1:8300"`, `[]`, ``, ``, ``, 200, true, "lider 10.0.0.1:8300"},
		{"lider yok", `""`, `[]`, ``, ``, ``, 200, false, "lider yok"},
		{"kritik", `"10.0.0.1:8300"`, `[{"Node":"n1","ServiceName":"db"}]`, ``, ``, ``, 200, false, "db@n1"},
		{"acl", ``, ``, ``, ``, ``, 403, false, "belirteci reddetti"},
		{"başka yanıt", `<html>`, ``, ``, ``, ``, 200, false, "Consul API"},
		// ACL deny + yetkisiz belirteç: Consul 200 [] verir (2.1.1 ölçümü).
		{"acl süzmesi", `"10.0.0.1:8300"`, `[]`, `[]`, ``, ``, 200, false, "node:read"},
		{"düğüm görünür", `"10.0.0.1:8300"`, `[]`, `[{"Node":"n1"}]`, `{"db":[]}`, `db`, 200, true, "kritik denetim yok"},
		{"servis yetkisi yok", `"10.0.0.1:8300"`, `[]`, `[{"Node":"n1"}]`, `{}`, ``, 200, false, "service:read"},
		{"servis görünmez", `"10.0.0.1:8300"`, `[]`, `[{"Node":"n1"}]`, `{"consul":[]}`, `db,web`, 200, false, "görünmüyor: db, web"},
	}
	for _, c := range cases {
		var token string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token = r.Header.Get("X-Consul-Token")
			if c.code != 200 {
				w.WriteHeader(c.code)
				return
			}
			switch r.URL.Path {
			case "/v1/status/leader":
				w.Write([]byte(c.leader))
			case "/v1/health/state/critical":
				w.Write([]byte(c.crit))
			case "/v1/catalog/nodes", "/v1/catalog/services":
				v := c.nodes
				if r.URL.Path == "/v1/catalog/services" {
					v = c.svcs
				}
				if v == "" {
					w.WriteHeader(404)
				}
				w.Write([]byte(v))
			default:
				w.WriteHeader(404)
			}
		}))
		raw, err := (consulChecker{}).Normalize(json.RawMessage(`{"url":"` + srv.URL + `","token":"gizli","services":"` + c.filt + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		r := (consulChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
		if token != "gizli" {
			t.Errorf("%s: belirteç gitmedi %q", c.name, token)
		}
	}
}
