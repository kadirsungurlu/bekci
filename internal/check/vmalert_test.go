package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const vmalertRulesOK = `{"status":"success","data":{"groups":[
{"id":"g1","name":"node","rules":[{"name":"HostDown","health":"ok"},{"name":"DiskFull","health":"ok"}]},
{"id":"g2","name":"app","rules":[{"name":"rec:rate","health":"ok"}]}]}}`

func TestVmalertCheck(t *testing.T) {
	rules := vmalertRulesOK
	alerts := `{"status":"success","data":{"alerts":[]}}`
	code := 200
	var gotAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && u == "izle" && p == "gizli" {
			gotAuth = true
		}
		switch r.URL.Path {
		case "/api/v1/rules":
			w.WriteHeader(code)
			w.Write([]byte(rules))
		case "/api/v1/alerts":
			w.Write([]byte(alerts))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := vmalertChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return vmalertChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "2 grup, 3 kural") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if r := run(base + `,"username":"izle","password":"gizli"}`); !r.Up || !gotAuth {
		t.Fatalf("basic: %+v %v", r, gotAuth)
	}
	rules = strings.Replace(vmalertRulesOK, `"name":"DiskFull","health":"ok"`, `"name":"DiskFull","health":"err","lastError":"cannot parse expr"`, 1)
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "node/DiskFull: cannot parse expr") {
		t.Fatalf("hatalı kural: %+v", r)
	}
	if r := run(base + `,"max_errors":1}`); !r.Up {
		t.Fatalf("max_errors 1: %+v", r)
	}
	if r := run(base + `,"groups":"app"}`); !r.Up || !strings.Contains(r.Message, "1 grup") {
		t.Fatalf("grup süzgeci: %+v", r)
	}
	if r := run(base + `,"groups":"app, yok"}`); r.Up || !strings.Contains(r.Message, "grup yok bulunamadı") {
		t.Fatalf("olmayan grup: %+v", r)
	}
	rules = vmalertRulesOK
	alerts = `{"status":"success","data":{"alerts":[{"state":"firing","group_id":"g1"},{"state":"firing","group_id":"g1"},{"state":"pending","group_id":"g2"},{"state":"firing","group_id":"g2"}]}}`
	if r := run(base + `,"max_firing":2}`); r.Up || !strings.Contains(r.Message, "tetiklenen uyarı 3, en çok 2") {
		t.Fatalf("firing: %+v", r)
	}
	if r := run(base + `,"max_firing":1,"groups":"app"}`); !r.Up || !strings.Contains(r.Message, "1 uyarı tetiklendi") {
		t.Fatalf("firing grup: %+v", r)
	}
	code = 401
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("401: %+v", r)
	}
	code, rules = 200, "<html>"
	if r := run(base + `}`); r.Up || r.Message != "vmalert yanıtı okunamadı" {
		t.Fatalf("bozuk: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/yok"}`); r.Up || !strings.Contains(r.Message, "8880") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","max_errors":-1}`, `{"url":"http://x","max_firing":-1}`} {
		if _, err := (vmalertChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
}
