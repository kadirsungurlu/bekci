package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStormCheck(t *testing.T) {
	var cluster, nimbus, tops string
	var gotAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && u == "izle" && p == "gizli" {
			gotAuth = true
		}
		switch r.URL.Path {
		case "/api/v1/cluster/summary":
			w.Write([]byte(cluster))
		case "/api/v1/nimbus/summary":
			if nimbus == "401" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(nimbus))
		case "/api/v1/topology/summary":
			w.Write([]byte(tops))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := stormChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return stormChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	okc := `{"stormVersion":"2.6.4","supervisors":2,"slotsTotal":8,"slotsUsed":3,"slotsFree":5,"topologies":2}`
	okn := `{"nimbuses":[{"host":"n1","port":6627,"status":"Leader"},{"host":"n2","port":6627,"status":"Not a Leader"}]}`
	okt := `{"topologies":[{"id":"wc-1-1","name":"wordcount","status":"ACTIVE"},{"id":"etl-2-2","name":"etl","status":"INACTIVE"},{"id":"rb-3-3","name":"rb","status":"REBALANCING"}]}`
	cases := []struct {
		name, cfg, cluster, nimbus, tops string
		up                               bool
		msg                              string
	}{
		{"sağlıklı", base + `,"min_supervisors":1}`, okc, okn, okt, true, "Storm 2.6.4: supervisor 2, yuva 5/8 boş, topoloji 2"},
		{"az supervisor", base + `,"min_supervisors":3}`, okc, okn, okt, false, "supervisor 2 (en az 3)"},
		{"az yuva", base + `,"min_free_slots":6}`, okc, okn, okt, false, "boş yuva 5 (en az 6)"},
		{"offline port dizge", base + `}`, okc, `{"nimbuses":[{"host":"a","port":6627,"status":"Leader"},{"host":"nimbus","port":"6627","nimbusUpTimeSeconds":"Not applicable","status":"Offline"}]}`, okt, true, ""},
		{"lider yok", base + `}`, okc, `{"nimbuses":[{"host":"n1","status":"Offline"}]}`, okt, false, "lider Nimbus yok"},
		{"topoloji etkin", base + `,"topologies":"wordcount, rb-3-3"}`, okc, okn, okt, true, "topoloji 2"},
		{"topoloji pasif", base + `,"topologies":"wordcount,etl"}`, okc, okn, okt, false, "topoloji etl durumu INACTIVE"},
		{"topoloji yok", base + `,"topologies":"yok"}`, okc, okn, okt, false, "topoloji yok bulunamadı"},
		{"bozuk", base + `}`, `{}`, okn, okt, false, "okunamadı"},
		{"bozuk nimbus", base + `}`, okc, `{}`, okt, false, "okunamadı"},
		{"bozuk topoloji", base + `,"topologies":"wordcount"}`, okc, okn, `{}`, false, "okunamadı"},
		{"401", base + `}`, okc, "401", okt, false, "HTTP 401"},
		{"404", `{"url":"` + srv.URL + `/yok"}`, okc, okn, okt, false, "HTTP 404"},
	}
	for _, tc := range cases {
		cluster, nimbus, tops = tc.cluster, tc.nimbus, tc.tops
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	cluster, nimbus, tops = okc, okn, okt
	if r := run(base + `,"username":"izle","password":"gizli"}`); !r.Up || !gotAuth {
		t.Errorf("Basic kimlik: up=%v auth=%v msg=%q", r.Up, gotAuth, r.Message)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","min_supervisors":-1}`, `{"url":"http://x","username":"a:b"}`} {
		if _, err := (stormChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}

func TestStormUITakilma(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	r := stormChecker{}.Check(ctx, json.RawMessage(`{"url":"`+srv.URL+`"}`))
	if r.Up || !strings.Contains(r.Message, "Nimbus'a ulaşamıyor") {
		t.Fatalf("%v %q", r.Up, r.Message)
	}
}
