package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCouchbaseNormalize(t *testing.T) {
	n, err := (couchbaseChecker{}).Normalize(json.RawMessage(`{"url":"http://cb.example.com:8091/","username":" ro ","password":"x","max_unhealthy":1}`))
	if err != nil {
		t.Fatal(err)
	}
	var c CouchbaseConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://cb.example.com:8091" || c.Username != "ro" || c.MaxUnhealthy != 1 {
		t.Errorf("%+v", c)
	}
	for _, in := range []string{"http://cb:8091/ui/index.html#/overview/stats", "http://cb:8091/pools/default"} {
		n, err := (couchbaseChecker{}).Normalize(json.RawMessage(`{"url":"` + in + `","username":"a"}`))
		if err != nil || !strings.Contains(string(n), `"url":"http://cb:8091"`) {
			t.Errorf("%s: %s %v", in, n, err)
		}
	}
	bad := []string{`{"url":"","username":"a"}`, `{"url":"ftp://x","username":"a"}`, `{"url":"http://x/foo","username":"a"}`,
		`{"url":"http://u:p@x","username":"a"}`, `{"url":"http://x"}`, `{"url":"http://x","username":"a:b"}`,
		`{"url":"http://x","username":"a","max_unhealthy":-1}`}
	for _, s := range bad {
		if _, err := (couchbaseChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestCouchbaseCheck(t *testing.T) {
	node := func(h, st, m string) string {
		return `{"hostname":"` + h + `","status":"` + st + `","clusterMembership":"` + m + `","services":["kv"]}`
	}
	ok3 := `{"nodes":[` + node("a:8091", "healthy", "active") + `,` + node("b:8091", "healthy", "active") + `,` + node("c:8091", "healthy", "active") + `],"balanced":true,"rebalanceStatus":"none"}`
	cases := []struct {
		name, body string
		code       int
		max        int
		unbal      bool
		want       bool
		msg        string
	}{
		{"sağlıklı", ok3, 200, 0, false, true, "3/3 düğüm sağlıklı"},
		{"sağlıksız", `{"nodes":[` + node("a:8091", "healthy", "active") + `,` + node("b:8091", "unhealthy", "active") + `]}`, 200, 0, false, false, "1/2 düğüm sağlıksız (sınır 0): b:8091 (unhealthy)"},
		{"yük devri", `{"nodes":[` + node("a:8091", "healthy", "active") + `,` + node("b:8091", "healthy", "inactiveFailed") + `]}`, 200, 0, false, false, "b:8091 (failed over)"},
		{"sınır içinde", `{"nodes":[` + node("a:8091", "healthy", "active") + `,` + node("b:8091", "warmup", "active") + `]}`, 200, 1, false, true, "sınır içinde: b:8091 (warmup)"},
		{"eklenmiş", `{"nodes":[` + node("a:8091", "healthy", "active") + `,` + node("d:8091", "healthy", "inactiveAdded") + `],"balanced":false,"rebalanceStatus":"none"}`, 200, 0, false, true, "yeniden dengeleme bekleyen düğüm: d:8091"},
		{"dengesiz", `{"nodes":[` + node("a:8091", "healthy", "active") + `],"balanced":false,"rebalanceStatus":"none"}`, 200, 0, true, false, "dengeli değil"},
		{"yük devri sonrası dengesiz", `{"nodes":[` + node("a:8091", "healthy", "active") + `],"balanced":false,"rebalanceStatus":"none"}`, 200, 0, false, true, "1/1 düğüm sağlıklı; küme dengeli değil"},
		{"dengeleme sürüyor", `{"nodes":[` + node("a:8091", "healthy", "active") + `],"balanced":false,"rebalanceStatus":"running"}`, 200, 0, true, true, "yeniden dengeleme sürüyor"},
		{"kimlik", `{}`, 401, 0, false, false, "kimliği reddetti"},
		{"izin", `{"message":"Forbidden"}`, 403, 0, false, false, "Read-Only Admin"},
		{"küme yok", `"unknown pool"`, 404, 0, false, false, "kümeye katılmamış"},
		{"başka yanıt", `<html>`, 200, 0, false, false, "/pools/default ucu"},
		{"boş küme", `{"nodes":[]}`, 200, 0, false, false, "düğüm yok"},
	}
	for _, c := range cases {
		var user, path string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, _, _ = r.BasicAuth()
			path = r.URL.Path
			w.WriteHeader(c.code)
			w.Write([]byte(c.body))
		}))
		cfg, _ := json.Marshal(CouchbaseConfig{URL: srv.URL, Username: "ro", Password: "gizli", MaxUnhealthy: c.max, FailUnbalanced: c.unbal})
		raw, err := (couchbaseChecker{}).Normalize(cfg)
		if err != nil {
			t.Fatal(err)
		}
		r := (couchbaseChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.want || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
		if user != "ro" || path != "/pools/default" {
			t.Errorf("%s: istek %q %q", c.name, user, path)
		}
	}
}
