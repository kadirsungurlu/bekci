package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const tempoSvcOK = `service name        status   failure case
------------        ------   ------------
compactor           Running
distributor         Running
ingester            Running
server              Running
`

func TestTempoCheck(t *testing.T) {
	var ready, svcs string
	readyCode, svcCode := 200, 200
	var gotAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && u == "izle" && p == "gizli" {
			gotAuth = true
		}
		switch r.URL.Path {
		case "/ready":
			w.WriteHeader(readyCode)
			w.Write([]byte(ready))
		case "/status/services":
			w.WriteHeader(svcCode)
			w.Write([]byte(svcs))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := tempoChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return tempoChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	ready, svcs = "ready", tempoSvcOK
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "4 servis") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if r := run(base + `,"username":"izle","password":"gizli"}`); !r.Up || !gotAuth {
		t.Fatalf("basic: %+v %v", r, gotAuth)
	}
	readyCode, ready = 503, "Ingester not ready: waiting for 15s after being ready\nmore"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "Ingester not ready") || strings.Contains(r.Message, "more") {
		t.Fatalf("503: %+v", r)
	}
	readyCode, ready = 200, "ready"
	svcs = strings.Replace(tempoSvcOK, "compactor           Running", "compactor           Failed   ring: context canceled", 1)
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "compactor durumu Failed: ring: context canceled") {
		t.Fatalf("failed: %+v", r)
	}
	// Süzgeç: compactor dışarıda kalınca up; olmayan servis down.
	if r := run(base + `,"services":"ingester, distributor"}`); !r.Up || !strings.Contains(r.Message, "2 servis") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"services":"ingester,querier"}`); r.Up || !strings.Contains(r.Message, "querier bulunamadı") {
		t.Fatalf("olmayan: %+v", r)
	}
	svcCode = 404
	if r := run(base + `}`); !r.Up || r.Message != "Tempo hazır" {
		t.Fatalf("eski sürüm: %+v", r)
	}
	svcCode, svcs = 200, "<html>"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("bozuk: %+v", r)
	}
	readyCode = 401
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "reddetti") {
		t.Fatalf("401: %+v", r)
	}
}

func TestTempoNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","services":"a b"}`, `{"url":"http://x","username":"a:b"}`} {
		if _, err := (tempoChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		}
	}
	raw, err := tempoChecker{}.Normalize(json.RawMessage(`{"url":" http://x:3200/ ","services":"a, a ,b","password":"p"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c TempoConfig
	json.Unmarshal(raw, &c)
	if c.URL != "http://x:3200" || c.Services != "a,b" || c.Password != "" {
		t.Fatalf("%+v", c)
	}
}

// Tempo 3 servis tablosunu çerçeveli verir.
func TestTempoServices3(t *testing.T) {
	body := "+-------------+---------+------------------------+\n" +
		"| SERVICE NAME| STATUS  | FAILURE CASE           |\n" +
		"+-------------+---------+------------------------+\n" +
		"| distributor | Running |                        |\n" +
		"| live-store  | Failed  | kafka: no | broker     |\n" +
		"+-------------+---------+------------------------+\n"
	got := parseTempoServices(body)
	if len(got) != 2 || got[0] != (tempoService{Name: "distributor", State: "Running"}) ||
		got[1] != (tempoService{Name: "live-store", State: "Failed", Failure: "kafka: no | broker"}) {
		t.Fatalf("%+v", got)
	}
}
