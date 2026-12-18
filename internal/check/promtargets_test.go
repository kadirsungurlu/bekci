package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPromTargetsNormalize(t *testing.T) {
	n, err := (promTargetsChecker{}).Normalize(json.RawMessage(`{"url":" https://x.example.com/prometheus/ ","jobs":" node ,,node,api"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c PromTargetsConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://x.example.com/prometheus" || c.Jobs != "node,api" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x/api/v1/targets"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x?a=1"}`, `{"url":"http://x","max_down":-1}`, `{"url":"http://x","username":"a:b"}`,
		`{"url":"http://x","username":"a","token":"t"}`, `{"url":"http://x","token":"a b"}`}
	for _, s := range bad {
		if _, err := (promTargetsChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

const promTargetsSample = `{"status":"success","data":{"activeTargets":[
{"labels":{"job":"node","instance":"a:9100"},"scrapePool":"node","health":"up"},
{"labels":{"job":"node","instance":"b:9100"},"scrapePool":"node","health":"down","lastError":"connection refused"},
{"labels":{"job":"api","instance":"c:8080"},"scrapePool":"api","health":"unknown"},
{"labels":{"instance":"d:1"},"scrapePool":"pool","health":"up"}]}}`

func TestPromTargetsVerdict(t *testing.T) {
	var pr promTargetsResp
	if err := json.Unmarshal([]byte(promTargetsSample), &pr); err != nil {
		t.Fatal(err)
	}
	ts := pr.Data.ActiveTargets
	cases := []struct {
		c    PromTargetsConfig
		up   bool
		want string
	}{
		{PromTargetsConfig{}, false, "1/4 hedef çalışmıyor (sınır 0): node/b:9100; hata: connection refused"},
		{PromTargetsConfig{MaxDown: 1}, true, "4 hedef, 3 iş; çalışmayan: node/b:9100"},
		{PromTargetsConfig{Jobs: "api,pool"}, true, "2 hedef, 2 iş"},
		{PromTargetsConfig{Jobs: "api,yok"}, false, "hedefi olmayan iş: yok"},
	}
	for i, k := range cases {
		r := promTargetsVerdict(k.c, ts, 1)
		if r.Up != k.up || !strings.Contains(r.Message, k.want) {
			t.Errorf("%d: %v %q", i, r.Up, r.Message)
		}
	}
	if r := promTargetsVerdict(PromTargetsConfig{}, nil, 1); r.Up {
		t.Error("boş hedef up olmamalı")
	}
}

func TestPromTargetsCheck(t *testing.T) {
	var gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.RequestURI()
		if gotAuth == "Bearer yanlis" {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(promTargetsSample))
	}))
	defer srv.Close()
	raw, _ := json.Marshal(PromTargetsConfig{URL: srv.URL + "/prom", MaxDown: 1, Token: "gizli"})
	r := (promTargetsChecker{}).Check(context.Background(), raw)
	if !r.Up || gotAuth != "Bearer gizli" || gotPath != "/prom/api/v1/targets?state=active" {
		t.Errorf("%+v %q %q", r, gotAuth, gotPath)
	}
	raw, _ = json.Marshal(PromTargetsConfig{URL: srv.URL, Token: "yanlis"})
	if r := (promTargetsChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "401") {
		t.Errorf("%+v", r)
	}
}
