package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHarborNormalize(t *testing.T) {
	n, err := (harborChecker{}).Normalize(json.RawMessage(`{"url":"https://hb.example.com/","components":" Core , database,core,","exclude":"trivy"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c HarborConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://hb.example.com" || c.Components != "core,database" || c.Exclude != "trivy" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","components":"a b"}`, `{"url":"http://x","exclude":"x/y"}`}
	for _, s := range bad {
		if _, err := (harborChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

const harborOK = `{"status":"healthy","components":[{"name":"core","status":"healthy"},{"name":"database","status":"healthy"},{"name":"redis","status":"healthy"},{"name":"trivy","status":"healthy"}]}`
const harborBad = `{"status":"unhealthy","components":[{"name":"core","status":"healthy"},{"name":"database","status":"healthy"},{"name":"redis","status":"healthy"},{"name":"trivy","status":"unhealthy","error":"failed to ping trivy: connection refused"}]}`

func TestHarborCheck(t *testing.T) {
	body := harborOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sub/api/v2.0/health" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(extra string) Result {
		raw, err := (harborChecker{}).Normalize(json.RawMessage(`{"url":"` + srv.URL + `/sub"` + extra + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return (harborChecker{}).Check(context.Background(), raw)
	}
	if r := run(""); !r.Up || !strings.Contains(r.Message, "4 bileşen") {
		t.Errorf("sağlıklı: %+v", r)
	}
	body = harborBad
	if r := run(""); r.Up || !strings.Contains(r.Message, "trivy (unhealthy: failed to ping trivy") {
		t.Errorf("sağlıksız: %+v", r)
	}
	if r := run(`,"exclude":"trivy"`); !r.Up || !strings.Contains(r.Message, "3 bileşen") {
		t.Errorf("exclude: %+v", r)
	}
	if r := run(`,"components":"core,database"`); !r.Up {
		t.Errorf("süzgeç: %+v", r)
	}
	if r := run(`,"components":"core,jobservice"`); r.Up || !strings.Contains(r.Message, "jobservice (bulunamadı)") {
		t.Errorf("bulunamayan: %+v", r)
	}
	body = `{"ok":true}`
	if r := run(""); r.Up || !strings.Contains(r.Message, "Harbor sağlık ucu gibi") {
		t.Errorf("yabancı: %+v", r)
	}
}
