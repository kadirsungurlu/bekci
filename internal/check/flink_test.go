package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const flinkOverviewSample = `{"taskmanagers":2,"slots-total":4,"slots-available":1,"jobs-running":2,"jobs-finished":0,"jobs-cancelled":1,"jobs-failed":2,"flink-version":"1.20.0"}`

const flinkJobsSample = `{"jobs":[
{"jid":"a1","name":"siparis","state":"RUNNING","start-time":2000},
{"jid":"a0","name":"siparis","state":"FAILED","start-time":1000},
{"jid":"b1","name":"tiklama","state":"RUNNING","start-time":1500},
{"jid":"c1","name":"rapor","state":"FAILED","start-time":1700},
{"jid":"d1","name":"eski","state":"CANCELED","start-time":900}]}`

func TestFlinkCheck(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case flinkOverviewPath:
			w.Write([]byte(flinkOverviewSample))
		case flinkJobsPath:
			w.Write([]byte(flinkJobsSample))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := flinkChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return flinkChecker{}.Check(context.Background(), raw)
	}
	u := `"url":"` + srv.URL + `/"`
	// Yeniden gönderilen siparis sayılmaz; yalnız rapor başarısız.
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "1 başarısız iş (sınır 0): rapor (FAILED)") || strings.Contains(r.Message, "siparis") {
		t.Fatalf("varsayılan: %+v", r)
	}
	if r := run(`{` + u + `,"max_failed":1}`); !r.Up || !strings.Contains(r.Message, "2 çalışan iş, 2 görev yöneticisi, 1/4 boş yuva, 1 başarısız iş (1.20.0)") {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(`{` + u + `,"max_failed":1,"min_taskmanagers":3}`); r.Up || !strings.Contains(r.Message, "2 görev yöneticisi (en az 3)") {
		t.Fatalf("tm: %+v", r)
	}
	if r := run(`{` + u + `,"jobs":"siparis, tiklama"}`); !r.Up {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{` + u + `,"jobs":"rapor,yok,d1"}`); r.Up || !strings.Contains(r.Message, "rapor (FAILED), yok (bulunamadı), d1 (CANCELED)") {
		t.Fatalf("süzgeç kötü: %+v", r)
	}
	if r := run(`{` + u + `,"max_failed":5,"username":"u","password":"p"}`); !r.Up || !strings.HasPrefix(auth, "Basic ") {
		t.Fatalf("kimlik: %+v %q", r, auth)
	}
	// Gerçek Flink 2.1: görev yöneticisi yokken işler RUNNING görünür (SAĞLAM-38).
	if r := (flinkVerdict(FlinkConfig{}, flinkOverview{TaskManagers: new(int)}, []flinkJob{{ID: "a", Name: "is", State: "RUNNING"}}, 1)); r.Up || !strings.Contains(r.Message, "görev yöneticisi yok, 1 iş kaynak bekliyor") {
		t.Fatalf("tm yok: %+v", r)
	}
	if r := (flinkVerdict(FlinkConfig{}, flinkOverview{TaskManagers: new(int)}, nil, 1)); !r.Up {
		t.Fatalf("iş yok, tm yok: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","max_failed":-1}`, `{"url":"http://x","min_taskmanagers":-2}`} {
		if _, err := (flinkChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}

func TestFlinkNotFlink(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == flinkOverviewPath {
			w.Write([]byte(`{"status":"ok"}`))
			return
		}
		w.WriteHeader(401)
	}))
	defer srv.Close()
	raw, _ := flinkChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `"}`))
	if r := (flinkChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "REST API") {
		t.Fatalf("%+v", r)
	}
}
