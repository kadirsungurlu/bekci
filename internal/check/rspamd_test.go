package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRspamdNormalize(t *testing.T) {
	n, err := (rspamdChecker{}).Normalize(json.RawMessage(`{"url":" http://mail.example.com:11334/ ","max_reject_pct":30,"min_scanned":20}`))
	if err != nil {
		t.Fatal(err)
	}
	var c RspamdConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://mail.example.com:11334" || c.MaxRejectPct != 30 || c.MinScanned != 20 {
		t.Errorf("%+v", c)
	}
	for _, s := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","max_reject_pct":-1}`, `{"url":"http://x","max_reject_pct":101}`,
		`{"url":"http://x","min_scanned":-1}`, `{"url":"http://x","password":"a\nb"}`} {
		if _, err := (rspamdChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestRspamdVerdict(t *testing.T) {
	c := RspamdConfig{MaxRejectPct: 30, MinScanned: 10}
	cur := rspamdCounters{Scanned: 200, Reject: 80}
	// ilk denetim: toplam bütün geçmiştir, sınırla karşılaştırılmaz
	if r := rspamdVerdict(c, cur, nil, "3.11.1", 1); !r.Up || r.Message != "Rspamd 3.11.1: toplam 200 ileti tarandı; reddedilen %40.0" {
		t.Errorf("%+v", r)
	}
	prev := rspamdCounters{Scanned: 100, Reject: 70}
	if r := rspamdVerdict(c, cur, &prev, "3.11.1", 1); !r.Up || r.Message != "Rspamd 3.11.1: son denetimden beri 100 ileti tarandı; reddedilen %10.0" {
		t.Errorf("%+v", r)
	}
	prev = rspamdCounters{Scanned: 100, Reject: 20}
	if r := rspamdVerdict(c, cur, &prev, "3.11.1", 1); r.Up || !strings.Contains(r.Message, "son denetimden beri reddedilen %60.0") {
		t.Errorf("%+v", r)
	}
	// az örnek: değerlendirilmez
	prev = rspamdCounters{Scanned: 195, Reject: 75}
	if r := rspamdVerdict(c, cur, &prev, "3.11.1", 1); !r.Up {
		t.Errorf("%+v", r)
	}
	// yeniden başlama: sayaçlar korunur, pencere sürer (yanlış alarm yok)
	prev = cur
	if r := rspamdVerdict(c, cur, &prev, "4", 1); !r.Up || r.Message != "Rspamd 4: son denetimden beri 0 ileti tarandı" {
		t.Errorf("%+v", r)
	}
	// sayaçlar geriledi (sıfırlandı) -> yeni değerlerin kendisi
	prev = rspamdCounters{Scanned: 5000, Reject: 10}
	if r := rspamdVerdict(c, cur, &prev, "", 1); r.Up || !strings.Contains(r.Message, "Rspamd ?: sayaçlar sıfırlandığından beri reddedilen %40.0") {
		t.Errorf("%+v", r)
	}
	if r := rspamdVerdict(RspamdConfig{}, rspamdCounters{}, nil, "3.11", 1); !r.Up || r.Message != "Rspamd 3.11: toplam 0 ileti tarandı" {
		t.Errorf("%+v", r)
	}
}

func TestRspamdCheck(t *testing.T) {
	body := `{"read_only":false,"scanned":40,"learned":0,"actions":{"reject":20,"soft reject":0,"rewrite subject":0,"add header":2,"greylist":1,"no action":17},"spam_count":22,"ham_count":18,"connections":5,"uptime":120,"version":"3.11.1"}`
	cases := []struct {
		name, body, pass, want string
		code                   int
		up                     bool
	}{
		{"ilk denetim", body, "", "toplam 40 ileti tarandı; reddedilen %50.0", 200, true},
		{"tamam", strings.Replace(body, `"reject":20`, `"reject":2`, 1), "", "40 ileti tarandı; reddedilen %5.0", 200, true},
		{"parolasız", `{"error":"Unauthorized"}`, "", "secure_ip", 403, false},
		{"yanlış parola", `{"error":"Unauthorized"}`, "x", "kabul etmedi", 403, false},
		{"başka", `{"a":1}`, "", "ucu gibi görünmüyor", 200, false},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/stat" || r.Header.Get("Password") != c.pass {
				w.WriteHeader(404)
				return
			}
			w.WriteHeader(c.code)
			w.Write([]byte(c.body))
		}))
		cfg, _ := json.Marshal(RspamdConfig{URL: srv.URL, Password: c.pass, MaxRejectPct: 30})
		raw, err := (rspamdChecker{}).Normalize(cfg)
		if err != nil {
			t.Fatal(err)
		}
		r := (rspamdChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.up || !strings.Contains(r.Message, c.want) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
}
