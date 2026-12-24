package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBINDNormalize(t *testing.T) {
	n, err := (bindChecker{}).Normalize(json.RawMessage(`{"url":" http://ns1.example.com:8053/ ","max_servfail_pct":5}`))
	if err != nil {
		t.Fatal(err)
	}
	var c BINDConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://ns1.example.com:8053" || c.MaxServfailPct != 5 {
		t.Errorf("%+v", c)
	}
	for _, s := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x/json/v1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","max_servfail_pct":-1}`, `{"url":"http://x","max_servfail_pct":101}`} {
		if _, err := (bindChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestBINDVerdict(t *testing.T) {
	c := BINDConfig{MaxServfailPct: 10}
	cur := bindCounters{Boot: "b1", Queries: 1000, Servfail: 150}
	// açılıştan beri %15
	if r := bindVerdict(c, cur, nil, "9.18.28", 1); r.Up || !strings.Contains(r.Message, "açılıştan beri SERVFAIL %15.00") {
		t.Errorf("%+v", r)
	}
	// pencere: 100 sorgu, 5 SERVFAIL -> %5
	prev := bindCounters{Boot: "b1", Queries: 900, Servfail: 145}
	if r := bindVerdict(c, cur, &prev, "9.18.28", 1); !r.Up || !strings.Contains(r.Message, "son denetimden beri 100 sorgu; SERVFAIL %5.00") {
		t.Errorf("%+v", r)
	}
	// pencere aşımı
	prev = bindCounters{Boot: "b1", Queries: 900, Servfail: 100}
	if r := bindVerdict(c, cur, &prev, "9.18.28", 1); r.Up || !strings.Contains(r.Message, "son denetimden beri SERVFAIL %50.00") {
		t.Errorf("%+v", r)
	}
	// yeniden başlama: boot farklı -> toplam
	prev = bindCounters{Boot: "b0", Queries: 10, Servfail: 0}
	if r := bindVerdict(c, cur, &prev, "", 1); r.Up || !strings.Contains(r.Message, "BIND ?: açılıştan beri") {
		t.Errorf("%+v", r)
	}
	// sınır 0 kapalı, sorgu yok
	if r := bindVerdict(BINDConfig{}, bindCounters{}, nil, "9.20", 1); !r.Up || r.Message != "BIND 9.20: 0 sorgu" {
		t.Errorf("%+v", r)
	}
}

// İzinsiz adresi BIND HTTP yanıtı vermeden kapatır: ham EOF iletisi görünmez.
func TestBINDYanitsizKapanis(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	defer srv.Close()
	raw, err := bindChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	if r := (bindChecker{}).Check(context.Background(), raw); r.Up || !strings.HasPrefix(r.Message, "Sunucu yanıt vermeden bağlantıyı kapattı") {
		t.Errorf("%+v", r)
	}
}

func TestBINDCheck(t *testing.T) {
	body := `{"json-stats-version":"1.8","boot-time":"2026-12-19T01:00:00.000Z","version":"9.18.28","opcodes":{"QUERY":40},"rcodes":{"NOERROR":30,"SERVFAIL":10},"nsstats":{"Requestv4":40}}`
	cases := []struct {
		name, body string
		code       int
		want       bool
		msg        string
	}{
		{"aşım", body, 200, false, "açılıştan beri SERVFAIL %25.00 (sınır %10.00, 10/40 sorgu)"},
		{"nsstats", strings.Replace(body, `"Requestv4":40`, `"Requestv4":30,"Requestv6":10,"QrySERVFAIL":2`, 1), 200, true, "40 sorgu; SERVFAIL %5.00"},
		{"json yok", `not found`, 404, false, "json-c"},
		{"başka", `{"a":1}`, 200, false, "ucu gibi görünmüyor"},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/json/v1/server" {
				w.WriteHeader(404)
				return
			}
			w.WriteHeader(c.code)
			w.Write([]byte(c.body))
		}))
		cfg, _ := json.Marshal(BINDConfig{URL: srv.URL, MaxServfailPct: 10})
		raw, err := (bindChecker{}).Normalize(cfg)
		if err != nil {
			t.Fatal(err)
		}
		r := (bindChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.want || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
}
