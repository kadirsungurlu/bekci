package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNomadNormalize(t *testing.T) {
	n, err := (nomadChecker{}).Normalize(json.RawMessage(`{"url":"http://n.example.com:4646/","datacenters":" dc1 , ,dc2 "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c NomadConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://n.example.com:4646" || c.Datacenters != "dc1,dc2" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x/yol"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","max_down":-1}`, `{"url":"http://x","token":"a\nb"}`}
	for _, s := range bad {
		if _, err := (nomadChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestNomadVerdict(t *testing.T) {
	nodes := []nomadNode{
		{Name: "a", Datacenter: "dc1", Status: "ready", SchedulingEligibility: "eligible"},
		{Name: "b", Datacenter: "dc1", Status: "down", SchedulingEligibility: "eligible"},
		{Name: "c", Datacenter: "dc2", Status: "ready", Drain: true, SchedulingEligibility: "ineligible"},
		{Name: "d", Datacenter: "dc2", Status: "ready", SchedulingEligibility: "ineligible"},
	}
	cases := []struct {
		name string
		c    NomadConfig
		in   []nomadNode
		up   bool
		msg  string
	}{
		{"düğüm yok", NomadConfig{}, nil, false, "istemci düğümü yok"},
		{"hepsi hazır", NomadConfig{}, nodes[:1], true, "1 düğüm hazır"},
		{"down", NomadConfig{}, nodes, false, "1/4 düğüm sağlıksız (sınır 0): b (down)"},
		{"sınır içinde", NomadConfig{MaxDown: 1}, nodes, true, "sınır içinde"},
		{"drain sayılır", NomadConfig{MaxDown: 1, CountIneligible: true}, nodes, false, "c (drain), d (ineligible)"},
		{"süzgeç dc2", NomadConfig{Datacenters: "dc2"}, nodes, true, "2 düğüm hazır"},
		{"süzgeç boş", NomadConfig{Datacenters: "dc9"}, nodes, false, "süzgece uyan"},
	}
	for _, c := range cases {
		r := nomadVerdict(c.c, "10.0.0.1:4647", c.in, 1)
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
}

func TestNomadCheck(t *testing.T) {
	cases := []struct {
		name, leader, nodes string
		code                int
		up                  bool
		msg                 string
	}{
		{"sağlıklı", `"10.0.0.1:4647"`, `[{"Name":"a","Status":"ready"}]`, 200, true, "lider 10.0.0.1:4647"},
		{"lider yok", `""`, `[]`, 200, false, "lider yok"},
		{"lider yok 500", `No cluster leader`, ``, 500, false, "lider yok"},
		{"down", `"10.0.0.1:4647"`, `[{"Name":"a","Status":"down"}]`, 200, false, "a (down)"},
		{"acl", ``, ``, 403, false, "belirteci reddetti"},
		{"başka yanıt", `<html>`, ``, 200, false, "Nomad API"},
	}
	for _, c := range cases {
		var token string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token = r.Header.Get("X-Nomad-Token")
			if c.code != 200 {
				w.WriteHeader(c.code)
				w.Write([]byte(c.leader))
				return
			}
			switch r.URL.Path {
			case "/v1/status/leader":
				w.Write([]byte(c.leader))
			case "/v1/nodes":
				w.Write([]byte(c.nodes))
			default:
				w.WriteHeader(404)
			}
		}))
		raw, err := (nomadChecker{}).Normalize(json.RawMessage(`{"url":"` + srv.URL + `","token":"gizli"}`))
		if err != nil {
			t.Fatal(err)
		}
		r := (nomadChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
		if token != "gizli" {
			t.Errorf("%s: belirteç gitmedi %q", c.name, token)
		}
	}
}
