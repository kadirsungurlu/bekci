package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAlertmanagerNormalize(t *testing.T) {
	n, err := (alertmanagerChecker{}).Normalize(json.RawMessage(`{"url":" http://am.example.com:9093/alertmanager/ ","password":"x","min_peers":3}`))
	if err != nil {
		t.Fatal(err)
	}
	var c AlertmanagerConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://am.example.com:9093/alertmanager" || c.Password != "" || c.MinPeers != 3 {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","username":"a:b"}`, `{"url":"http://x","min_peers":-1}`, `{"url":"http://x","min_peers":101}`}
	for _, s := range bad {
		if _, err := (alertmanagerChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestAlertmanagerCheck(t *testing.T) {
	peers := func(n int) string {
		s := []string{}
		for i := 0; i < n; i++ {
			s = append(s, `{"name":"p`+string(rune('a'+i))+`","address":"10.0.0.`+string(rune('1'+i))+`:9094"}`)
		}
		return strings.Join(s, ",")
	}
	status := func(st string, n int) string {
		return `{"cluster":{"name":"x","status":"` + st + `","peers":[` + peers(n) + `]},"versionInfo":{"version":"0.28.1"},"uptime":"2026-12-19T10:00:00Z"}`
	}
	cases := []struct {
		name, body  string
		ready, code int
		min         int
		user        string
		up          bool
		msg         string
	}{
		{"hazır 3 eş", status("ready", 3), 200, 200, 3, "", true, "küme hazır, 3 eş"},
		{"eş eksik", status("ready", 2), 200, 200, 3, "", false, "2 eş görülüyor (en az 3): 10.0.0.1:9094, 10.0.0.2:9094"},
		{"settling", status("settling", 3), 200, 200, 0, "", false, "uzlaşmadı"},
		{"kapalı sınırsız", `{"cluster":{"status":"disabled"},"versionInfo":{"version":"0.28.1"}}`, 200, 200, 0, "", true, "küme kapalı"},
		{"kapalı sınırlı", `{"cluster":{"status":"disabled"}}`, 200, 200, 2, "", false, "en az 2 eş"},
		{"hazır değil", "", 503, 200, 0, "", false, "hazır değil (HTTP 503)"},
		{"401", "", 401, 200, 0, "", false, "HTTP 401"},
		{"404", "", 404, 200, 0, "", false, "route-prefix"},
		{"başka uç", `{"foo":1}`, 200, 200, 0, "", false, "gibi görünmüyor"},
		{"kimlik", status("ready", 1), 200, 200, 0, "u", true, "1 eş"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.user != "" {
					if u, p, ok := r.BasicAuth(); !ok || u != tc.user || p != "s" {
						w.WriteHeader(401)
						return
					}
				}
				switch r.URL.Path {
				case "/pre/-/ready":
					w.WriteHeader(tc.ready)
				case "/pre/api/v2/status":
					w.WriteHeader(tc.code)
					w.Write([]byte(tc.body))
				default:
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			raw, _ := json.Marshal(AlertmanagerConfig{URL: srv.URL + "/pre", MinPeers: tc.min, Username: tc.user, Password: "s"})
			r := (alertmanagerChecker{}).Check(context.Background(), raw)
			if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
				t.Errorf("up=%v msg=%q", r.Up, r.Message)
			}
		})
	}
}
