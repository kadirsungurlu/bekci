package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDorisCheck(t *testing.T) {
	health := `{"msg":"success","code":0,"data":{"online_backend_num":3,"total_backend_num":3},"count":0}`
	fes := `{"msg":"success","code":0,"data":{"columnNames":["Name","Host","EditLogPort","IsMaster","Alive"],"rows":[["fe1","10.0.0.1","9010","true","true"],["fe2","10.0.0.2","9010","false","true"]]}}`
	code := 200
	var gotAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && u == "root" && p == "gizli" {
			gotAuth = true
		}
		switch r.URL.Path {
		case "/api/health":
			w.WriteHeader(code)
			w.Write([]byte(health))
		case "/rest/v2/manager/node/frontends":
			if _, _, ok := r.BasicAuth(); !ok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(fes))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := dorisChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return dorisChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/","min_backends":1`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "3/3") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	health = `{"msg":"success","code":0,"data":{"online_backend_num":2,"total_backend_num":3}}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "kapalı BE 1/3") {
		t.Fatalf("kapalı BE: %+v", r)
	}
	if r := run(base + `,"max_offline":1}`); !r.Up {
		t.Fatalf("max_offline 1: %+v", r)
	}
	if r := run(base + `,"max_offline":1,"min_backends":3}`); r.Up || !strings.Contains(r.Message, "en az 3") {
		t.Fatalf("min_backends: %+v", r)
	}
	health = `{"msg":"success","code":0,"data":{"online_backend_num":0,"total_backend_num":0}}`
	if r := run(base + `}`); r.Up {
		t.Fatalf("BE yok: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","min_backends":0}`); !r.Up {
		t.Fatalf("min 0 BE yok: %+v", r)
	}
	health = `{"msg":"error","code":1,"data":null}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "hata") {
		t.Fatalf("code 1: %+v", r)
	}
	health = `{"bozuk"`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("bozuk: %+v", r)
	}
	health = `{"msg":"success","code":0,"data":{}}`
	if r := run(base + `}`); r.Up {
		t.Fatalf("alan yok: %+v", r)
	}
	health = `{"msg":"success","code":0,"data":{"online_backend_num":3,"total_backend_num":3}}`
	code = 503
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "503") {
		t.Fatalf("503: %+v", r)
	}
	code = 200
	// FE denetimi
	fe := base + `,"check_frontends":true,"username":"root","password":"gizli"}`
	if r := run(fe); !r.Up || !strings.Contains(r.Message, "FE 2/2") || !gotAuth {
		t.Fatalf("FE sağlıklı: %+v auth=%v", r, gotAuth)
	}
	fes = `{"msg":"success","code":0,"data":{"column_names":["Name","Host","Alive"],"rows":[["fe1","10.0.0.1","true"],["fe2","10.0.0.2","false"]]}}`
	if r := run(fe); r.Up || !strings.Contains(r.Message, "kapalı FE 1/2") || !strings.Contains(r.Message, "10.0.0.2") {
		t.Fatalf("FE kapalı: %+v", r)
	}
	if r := run(base + `,"check_frontends":true,"max_fe_down":1,"username":"root"}`); !r.Up {
		t.Fatalf("max_fe_down 1: %+v", r)
	}
	fes = `{"msg":"success","code":0,"data":{"columnNames":["Name"],"rows":[]}}`
	if r := run(fe); r.Up {
		t.Fatalf("Alive sütunu yok: %+v", r)
	}
	// FE denetimi kapalıyken FE ucu çağrılmaz
	if r := run(base + `}`); !r.Up {
		t.Fatalf("FE kapalı denetim: %+v", r)
	}
	// 404
	if r := run(`{"url":"` + srv.URL + `/yok"}`); r.Up || !strings.Contains(r.Message, "8030") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{
		`{}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","min_backends":-1}`, `{"url":"http://x","max_offline":10001}`,
		`{"url":"http://x","check_frontends":true}`, `{"url":"http://x","username":"a:b"}`,
	} {
		if _, err := (dorisChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
	raw, _ := dorisChecker{}.Normalize(json.RawMessage(`{"url":"http://10.0.0.5:8030","password":"x","max_fe_down":3}`))
	var c DorisConfig
	json.Unmarshal(raw, &c)
	if c.Password != "" || c.MaxFEDown != 0 || (dorisChecker{}).Target(raw) != "10.0.0.5:8030" {
		t.Fatalf("normalize: %+v", c)
	}
}
