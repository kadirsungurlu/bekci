package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPatroniNormalize(t *testing.T) {
	n, err := (patroniChecker{}).Normalize(json.RawMessage(`{"url":" http://pg1.example.com:8008/ ","username":" u "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c PatroniConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://pg1.example.com:8008" || c.Username != "u" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","max_unhealthy":-1}`, `{"url":"http://x","max_unhealthy":101}`,
		`{"url":"http://x","max_lag_mb":-1}`, `{"url":"http://x","min_members":101}`, `{"url":"http://x","min_members":-1}`, `{"url":"http://x","username":"a:b"}`}
	for _, s := range bad {
		if _, err := (patroniChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func patroniParse(t *testing.T, s string) patroniCluster {
	var cl patroniCluster
	if err := json.Unmarshal([]byte(s), &cl); err != nil {
		t.Fatal(err)
	}
	return cl
}

func TestPatroniPanoAdresi(t *testing.T) {
	for _, in := range []string{"http://pg1:8008/cluster", "http://pg1:8008/patroni/", "http://pg1:8008/health?x=1"} {
		n, err := (patroniChecker{}).Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		if err != nil || !strings.Contains(string(n), `"url":"http://pg1:8008"`) {
			t.Errorf("%s: %v %s", in, err, n)
		}
	}
}

func TestPatroniVerdict(t *testing.T) {
	healthy := `{"scope":"demo","members":[{"name":"pg1","role":"leader","state":"running","timeline":2},
		{"name":"pg2","role":"replica","state":"streaming","lag":0},
		{"name":"pg3","role":"sync_standby","state":"streaming","lag":3145728}]}`
	oneDown := `{"scope":"demo","members":[{"name":"pg1","role":"leader","state":"running"},
		{"name":"pg2","role":"replica","state":"stopped","lag":"unknown"},
		{"name":"pg3","role":"replica","state":"streaming","lag":0}]}`
	noLeader := `{"scope":"demo","pause":true,"members":[{"name":"pg2","role":"replica","state":"streaming","lag":0}]}`
	unknownLag := `{"scope":"demo","members":[{"name":"pg1","role":"leader","state":"running"},
		{"name":"pg2","role":"replica","state":"running","lag":"unknown"}]}`
	standby := `{"members":[{"name":"s1","role":"standby_leader","state":"streaming"}]}`
	cases := []struct {
		name string
		c    PatroniConfig
		in   string
		up   bool
		msg  string
	}{
		{"sağlıklı", PatroniConfig{}, healthy, true, "demo lider pg1, 3 üye; en büyük gecikme 3.0 MB"},
		{"gecikme aşıldı", PatroniConfig{MaxLagMB: 2}, healthy, false, "pg3 replikası 3.0 MB geride (sınır 2 MB)"},
		{"gecikme içinde", PatroniConfig{MaxLagMB: 3}, healthy, true, "lider pg1"},
		{"üye düştü", PatroniConfig{}, oneDown, false, "1 sağlıksız üye (sınır 0): pg2 stopped"},
		{"üye düştü sınır içinde", PatroniConfig{MaxUnhealthy: 1}, oneDown, true, "sağlıksız üye: pg2 stopped"},
		{"lider yok", PatroniConfig{}, noLeader, false, "demo kümesinde çalışan lider yok; bakım kipi açık"},
		{"bilinmeyen gecikme", PatroniConfig{MaxLagMB: 10}, unknownLag, false, "pg2 replikasının gecikmesi bilinmiyor"},
		{"bilinmeyen gecikme kapalı", PatroniConfig{}, unknownLag, true, "lider pg1"},
		{"en az üye eksik", PatroniConfig{MinMembers: 4}, healthy, false, "demo: 3 sağlıklı üye, en az 4 bekleniyor"},
		{"en az üye tamam", PatroniConfig{MinMembers: 3}, healthy, true, "lider pg1"},
		{"en az üye sağlıksızı saymaz", PatroniConfig{MaxUnhealthy: 1, MinMembers: 3}, oneDown, false, "2 sağlıklı üye, en az 3"},
		{"bekleme kümesi", PatroniConfig{}, standby, true, "Patroni lider s1"},
	}
	for _, tc := range cases {
		r := patroniVerdict(tc.c, patroniParse(t, tc.in), 5)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v %q", tc.name, r.Up, r.Message)
		}
	}
}

func TestPatroniCheckHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cluster" {
			http.NotFound(w, r)
			return
		}
		if u, p, ok := r.BasicAuth(); !ok || u != "patroni" || p != "gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"scope":"x","members":[{"name":"a","role":"leader","state":"running"}]}`))
	}))
	defer srv.Close()
	cfg := func(p string) json.RawMessage {
		n, err := (patroniChecker{}).Normalize(json.RawMessage(`{"url":"` + srv.URL + `","username":"patroni","password":"` + p + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if r := (patroniChecker{}).Check(context.Background(), cfg("gizli")); !r.Up || !strings.Contains(r.Message, "x lider a") {
		t.Errorf("%+v", r)
	}
	if r := (patroniChecker{}).Check(context.Background(), cfg("yanlis")); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Errorf("%+v", r)
	}
	dcs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer dcs.Close()
	n, _ := (patroniChecker{}).Normalize(json.RawMessage(`{"url":"` + dcs.URL + `"}`))
	if r := (patroniChecker{}).Check(context.Background(), n); r.Up || !strings.Contains(r.Message, "DCS") {
		t.Errorf("503: %+v", r)
	}
}
