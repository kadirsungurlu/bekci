package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHDFSCheck(t *testing.T) {
	ha, fsState, dead, missing := "active", "Operational", 0, 0
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		if r.URL.Path != hdfsJMXPath {
			http.NotFound(w, r)
			return
		}
		switch r.URL.Query().Get("qry") {
		case "Hadoop:service=NameNode,name=NameNodeStatus":
			fmt.Fprintf(w, `{"beans":[{"name":"Hadoop:service=NameNode,name=NameNodeStatus","State":%q}]}`, ha)
		case "Hadoop:service=NameNode,name=FSNamesystemState":
			fmt.Fprintf(w, `{"beans":[{"FSState":%q,"CapacityTotal":1000,"CapacityUsed":925,"NumLiveDataNodes":3,"NumDeadDataNodes":%d,"NumDecomDeadDataNodes":1,"NumStaleDataNodes":1}]}`, fsState, dead)
		case "Hadoop:service=NameNode,name=FSNamesystem":
			fmt.Fprintf(w, `{"beans":[{"MissingBlocks":%d,"tag.HAState":%q}]}`, missing, ha)
		default:
			w.Write([]byte(`{"beans":[]}`))
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := hdfsChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return hdfsChecker{}.Check(context.Background(), raw)
	}
	u := `"url":"` + srv.URL + `/"`
	if r := run(`{` + u + `}`); !r.Up || r.Message != "HDFS sağlıklı: 3 canlı DataNode, DFS doluluğu %92.5, 1 bayat DataNode" {
		t.Fatalf("varsayılan: %+v", r)
	}
	if r := run(`{` + u + `,"max_used_pct":90,"min_live":4}`); r.Up || !strings.Contains(r.Message, "3 canlı DataNode (en az 4), DFS doluluğu %92.5 (sınır %90)") {
		t.Fatalf("sınırlar: %+v", r)
	}
	dead = 1 // yalnız devreden çıkarılmış ölü: sayılmaz
	if r := run(`{` + u + `}`); !r.Up {
		t.Fatalf("decom: %+v", r)
	}
	dead, missing = 3, 7
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "2 ölü DataNode (sınır 0), 7 kayıp blok (sınır 0)") {
		t.Fatalf("ölü/kayıp: %+v", r)
	}
	if r := run(`{` + u + `,"max_dead":2,"max_missing":10,"username":"u","password":"p"}`); !r.Up || !strings.HasPrefix(auth, "Basic ") {
		t.Fatalf("sınır içinde: %+v %q", r, auth)
	}
	dead, missing, fsState = 0, 0, "safeMode"
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "güvenli kipte") {
		t.Fatalf("güvenli kip: %+v", r)
	}
	ha = "standby"
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "yedekte (standby)") {
		t.Fatalf("yedek: %+v", r)
	}
	if r := run(`{` + u + `,"allow_standby":true}`); !r.Up {
		t.Fatalf("yedek kabul: %+v", r)
	}
	ha = "initializing"
	if r := run(`{` + u + `,"allow_standby":true}`); r.Up || r.Message != "HDFS NameNode durumu initializing" {
		t.Fatalf("açılış: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","min_live":-1}`, `{"url":"http://x","max_used_pct":101}`} {
		if _, err := (hdfsChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}

func TestHDFSNotNameNode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"beans":[]}`))
	}))
	defer srv.Close()
	raw, _ := hdfsChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `"}`))
	if r := (hdfsChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "FSNamesystemState") {
		t.Fatalf("%+v", r)
	}
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`<html>`)) }))
	defer srv2.Close()
	raw, _ = hdfsChecker{}.Normalize(json.RawMessage(`{"url":"` + srv2.URL + `"}`))
	if r := (hdfsChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "/jmx") {
		t.Fatalf("%+v", r)
	}
}
