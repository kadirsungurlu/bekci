package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestQuickwitCheck(t *testing.T) {
	rcode, cbody := 200, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("Authorization"); a != "" && a != "Bearer tk" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/health/readyz":
			w.WriteHeader(rcode)
			w.Write([]byte("true"))
		case "/api/v1/cluster":
			w.Write([]byte(cbody))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := quickwitChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return quickwitChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	strs := `{"cluster_id":"c","self_node_id":"n1","ready_nodes":["n1","n2"],"live_nodes":[],"dead_nodes":[]}`
	objs := `{"cluster_id":"c","ready_nodes":[{"node_id":"n1","generation_id":1}],"live_nodes":[{"node_id":"n1"}],"dead_nodes":[{"node_id":"n3"},{"node_id":"n4"}]}`
	cases := []struct {
		name, cfg, cb string
		rc            int
		up            bool
		want          string
	}{
		{"hazir", base + `}`, "", 200, true, "Quickwit hazır"},
		{"hazir degil", base + `}`, "", 503, false, "hazır değil"},
		{"kume temiz", base + `,"check_cluster":true,"min_ready_nodes":2}`, strs, 200, true, "2 düğüm hazır, 0 ölü"},
		{"kume az", base + `,"check_cluster":true,"min_ready_nodes":3}`, strs, 200, false, "hazır düğüm 2 < 3"},
		{"olu dugum", base + `,"check_cluster":true}`, objs, 200, false, "ölü düğüm 2 > 0: n3, n4"},
		{"olu sinir ici", base + `,"check_cluster":true,"max_dead_nodes":2}`, objs, 200, true, "1 düğüm hazır, 2 ölü"},
		{"kume bozuk", base + `,"check_cluster":true}`, `{"x":1}`, 200, false, "okunamadı"},
		{"belirtec ok", base + `,"token":"tk"}`, "", 200, true, "hazır"},
		{"belirtec yanlis", base + `,"token":"zz"}`, "", 200, false, "HTTP 401"},
	}
	for _, tc := range cases {
		rcode, cbody = tc.rc, tc.cb
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	srv404 := httptest.NewServer(http.NotFoundHandler())
	defer srv404.Close()
	if r := run(`{"url":"` + srv404.URL + `"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %+v", r)
	}
}

func TestQuickwitNormalize(t *testing.T) {
	bad := []string{
		`{"url":""}`,
		`{"url":"ftp://x"}`,
		`{"url":"http://u:p@x"}`,
		`{"url":"http://x?a=1"}`,
		`{"url":"http://x","check_cluster":true,"min_ready_nodes":-1}`,
		`{"url":"http://x","check_cluster":true,"max_dead_nodes":-1}`,
		`{"url":"http://x","token":"a\nb"}`,
	}
	for _, b := range bad {
		if _, err := (quickwitChecker{}).Normalize(json.RawMessage(b)); err == nil {
			t.Errorf("geçmemeliydi: %s", b)
		}
	}
	raw, err := quickwitChecker{}.Normalize(json.RawMessage(`{"url":" http://x:7280/ ","min_ready_nodes":3,"max_dead_nodes":1}`))
	if err != nil {
		t.Fatal(err)
	}
	var c QuickwitConfig
	json.Unmarshal(raw, &c)
	if c.URL != "http://x:7280" || c.MinReadyNodes != 0 || c.MaxDeadNodes != 0 {
		t.Errorf("normalize: %+v", c)
	}
	if got := (quickwitChecker{}).Target(raw); got != "x:7280" {
		t.Errorf("target %q", got)
	}
}
