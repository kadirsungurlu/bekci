package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sparkSample = `{"url":"spark://m:7077","workers":[
{"id":"w1","host":"10.0.0.11","port":40000,"state":"ALIVE","cores":4,"coresused":2},
{"id":"w2","host":"10.0.0.12","port":40000,"state":"ALIVE","cores":4,"coresused":0},
{"id":"w0","host":"10.0.0.13","port":40000,"state":"DEAD","cores":4,"coresused":0}],
"aliveworkers":2,"cores":8,"coresused":2,"memory":4096,"memoryused":1024,
"activeapps":[{"id":"app-1","name":"etl","state":"RUNNING"},{"id":"app-2","name":"rapor","state":"WAITING"}],
"completedapps":[],"activedrivers":[],"completeddrivers":[],"status":"%s"}`

func TestSparkCheck(t *testing.T) {
	status := "ALIVE"
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		if r.URL.Path != sparkJSONPath {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(strings.Replace(sparkSample, "%s", status, 1)))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := sparkChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return sparkChecker{}.Check(context.Background(), raw)
	}
	u := `"url":"` + srv.URL + `/"`
	if r := run(`{` + u + `}`); !r.Up || r.Message != "Spark sağlıklı: 2 çalışan işçi, 2/8 çekirdek kullanımda, 2 etkin uygulama, 1 ölü işçi" {
		t.Fatalf("varsayılan: %+v", r)
	}
	if r := run(`{` + u + `,"min_workers":3}`); r.Up || !strings.Contains(r.Message, "2 çalışan işçi (en az 3)") {
		t.Fatalf("min: %+v", r)
	}
	if r := run(`{` + u + `,"check_dead":true}`); r.Up || !strings.Contains(r.Message, "1 ölü işçi (sınır 0): 10.0.0.13") {
		t.Fatalf("ölü: %+v", r)
	}
	if r := run(`{` + u + `,"check_dead":true,"max_dead":1}`); !r.Up {
		t.Fatalf("ölü sınır: %+v", r)
	}
	if r := run(`{` + u + `,"apps":"etl, app-1"}`); !r.Up {
		t.Fatalf("uygulama: %+v", r)
	}
	if r := run(`{` + u + `,"apps":"rapor,yok"}`); r.Up || !strings.Contains(r.Message, "rapor (WAITING), yok (çalışmıyor)") {
		t.Fatalf("uygulama kötü: %+v", r)
	}
	if r := run(`{` + u + `,"username":"u","password":"p"}`); !r.Up || !strings.HasPrefix(auth, "Basic ") {
		t.Fatalf("kimlik: %+v %q", r, auth)
	}
	status = "STANDBY"
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "STANDBY") {
		t.Fatalf("yedek: %+v", r)
	}
	if r := run(`{` + u + `,"allow_standby":true}`); !r.Up {
		t.Fatalf("yedek kabul: %+v", r)
	}
	status = "RECOVERING"
	if r := run(`{` + u + `,"allow_standby":true}`); r.Up || r.Message != "Spark master durumu RECOVERING" {
		t.Fatalf("kurtarma: %+v", r)
	}
	// Gerçek Spark 4.0: işçi yokken uygulama WAITING kalır (SAĞLAM-38).
	alive, st := "ALIVE", 0
	m := sparkMaster{Status: &alive, AliveWorkers: &st, ActiveApps: []sparkApp{{ID: "app-1", Name: "Spark Pi", State: "WAITING"}}}
	if r := sparkVerdict(SparkConfig{}, m, 1); r.Up || !strings.Contains(r.Message, "çalışan işçi yok, 1 uygulama bekliyor") {
		t.Fatalf("işçi yok: %+v", r)
	}
	one := 1
	m2 := sparkMaster{Status: &alive, AliveWorkers: &one, Workers: []sparkWorker{{ID: "w1", Host: "10.0.0.3", State: "DEAD"}, {ID: "w2", Host: "10.0.0.3", State: "ALIVE"}, {ID: "w3", Host: "10.0.0.4", State: "DEAD"}}}
	if r := sparkVerdict(SparkConfig{CheckDead: true, MaxDead: 1}, m2, 1); !r.Up {
		t.Fatalf("yeniden başlayan işçi sayılmamalı: %+v", r)
	}
	if r := sparkVerdict(SparkConfig{CheckDead: true}, m2, 1); r.Up || !strings.Contains(r.Message, "1 ölü işçi (sınır 0): 10.0.0.4") {
		t.Fatalf("ölü işçi: %+v", r)
	}
	m.ActiveApps = nil
	if r := sparkVerdict(SparkConfig{}, m, 1); !r.Up {
		t.Fatalf("işçi yok, uygulama yok: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","min_workers":-1}`, `{"url":"http://x","max_dead":-2}`} {
		if _, err := (sparkChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}

func TestSparkNotSpark(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()
	raw, _ := sparkChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `"}`))
	if r := (sparkChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "/json/") {
		t.Fatalf("%+v", r)
	}
}
