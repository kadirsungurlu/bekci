package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const hapCSV = `# pxname,svname,qcur,qmax,scur,smax,slim,stot,bin,bout,dreq,dresp,ereq,econ,eresp,wretr,wredis,status,weight
stats,FRONTEND,,,1,1,100,5,0,0,0,0,0,,,,,OPEN,
stats,BACKEND,0,0,0,0,10,0,0,0,0,0,,0,0,0,0,UP,0
web,FRONTEND,,,3,9,100,50,0,0,0,0,0,,,,,OPEN,
web,app1,0,0,1,3,,20,0,0,,0,,0,0,0,0,UP,1
web,app2,0,0,1,3,,20,0,0,,0,,0,0,0,0,DOWN,1
web,app3,0,0,1,3,,10,0,0,,0,,0,0,0,0,MAINT,1
web,BACKEND,0,0,2,6,10,50,0,0,0,0,,0,0,0,0,UP,2
api,api1,0,0,0,0,,0,0,0,,0,,0,0,0,0,DOWN 1/2,1
api,api2,0,0,0,0,,0,0,0,,0,,0,0,0,0,UP 1/3,1
api,BACKEND,0,0,0,0,10,0,0,0,0,0,,0,0,0,0,UP,1
db,db1,0,0,0,0,,0,0,0,,0,,0,0,0,0,DOWN,1
db,BACKEND,0,0,0,0,10,0,0,0,0,0,,0,0,0,0,DOWN,0
`

func hapRun(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "admin" || p != "gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/stats;csv") {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(hapCSV))
	}))
	defer srv.Close()
	m := map[string]any{"url": srv.URL + "/stats", "username": "admin", "password": "gizli"}
	for k, v := range cfg {
		m[k] = v
	}
	raw, _ := json.Marshal(m)
	n, err := haproxyChecker{}.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	return haproxyChecker{}.Check(context.Background(), n)
}

func TestHAProxy(t *testing.T) {
	cases := []struct {
		name string
		cfg  map[string]any
		up   bool
		msg  string
	}{
		{"tümü: db arka ucu DOWN", nil, false, "Arka uç db çalışmıyor"},
		{"web 1 DOWN sınır 0", map[string]any{"backends": "web"}, false, "Arka uç web: 1/3 sunucu çalışmıyor (app2)"},
		{"web 1 DOWN sınır 1", map[string]any{"backends": "web", "max_down": 1}, true, "1 arka uç, 3 sunucu; 1 sunucu"},
		{"api geçiş durumları", map[string]any{"backends": "api"}, false, "api: 1/2"},
		{"bulunamayan", map[string]any{"backends": "web, yok"}, false, "Arka uç bulunamadı: yok"},
		{"stats süzgeçle", map[string]any{"backends": "stats"}, true, "1 arka uç, 0 sunucu; tümü"},
		{"yanlış parola", map[string]any{"password": "x"}, false, "Kimlik doğrulama"},
	}
	for _, c := range cases {
		r := hapRun(t, c.cfg)
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v msg=%q", c.name, r.Up, r.Message)
		}
	}
}

func TestHAProxyCSVURL(t *testing.T) {
	for in, want := range map[string]string{
		"http://lb:8404":              "http://lb:8404/;csv",
		"http://lb:8404/":             "http://lb:8404/;csv",
		"http://lb:8404/;csv":         "http://lb:8404/;csv",
		"http://lb:8404/stats":        "http://lb:8404/stats;csv",
		"http://lb:8404/durum/":       "http://lb:8404/durum/;csv",
		"https://lb.example.com/a/b/": "https://lb.example.com/a/b/;csv",
	} {
		raw, _ := json.Marshal(map[string]string{"url": in})
		n, err := haproxyChecker{}.Normalize(raw)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c HAProxyConfig
		json.Unmarshal(n, &c)
		if got := hapCSVURL(c.URL); got != want {
			t.Errorf("%s: %s, beklenen %s", in, got, want)
		}
	}
	// Eski kayıtlarda adres eğik çizgisiz saklanmış olabilir.
	if got := hapCSVURL("http://lb:8404"); got != "http://lb:8404/;csv" {
		t.Error(got)
	}
}

func TestHAProxyNormalize(t *testing.T) {
	n, err := haproxyChecker{}.Normalize(json.RawMessage(`{"url":" http://lb:8404/stats;csv ","backends":"a, b,a,,"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c HAProxyConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://lb:8404/stats" || c.Backends != "a,b" || c.Password != "" {
		t.Fatalf("%+v", c)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x/stats"}`, `{"url":"http://x/stats?a=1"}`, `{"url":"http://u:p@x/stats"}`, `{"url":"http://x/s","max_down":-1}`, `{"url":"http://x/s","backends":"a b"}`} {
		if _, err := (haproxyChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçmeliydi değil: %s", bad)
		}
	}
	if _, ok := hapParse([]byte("<html>")); ok {
		t.Error("html ayrıştırılmamalı")
	}
}
