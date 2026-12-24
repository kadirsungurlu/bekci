package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPinotCheck(t *testing.T) {
	health, hcode := "OK", 200
	ideal := `{"OFFLINE":{"s1":{"srv1":"ONLINE","srv2":"ONLINE"},"s2":{"srv1":"ONLINE"}},"REALTIME":{"s3":{"srv1":"CONSUMING"}}}`
	brokers, cluster, kisitli := `["Broker_1"]`, true, false
	ev := `{"OFFLINE":{"s1":{"srv1":"ONLINE","srv2":"ONLINE"},"s2":{"srv1":"ONLINE"}},"REALTIME":{"s3":{"srv1":"CONSUMING"}}}`
	var gotAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && u == "admin" && p == "gizli" {
			gotAuth = true
		}
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(hcode)
			w.Write([]byte(health))
		case "/cluster/info":
			if kisitli {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if !cluster {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Write([]byte(`{"clusterName":"PinotCluster"}`))
		case "/tables/olay/idealstate":
			w.Write([]byte(ideal))
		case "/tables/olay/externalview":
			w.Write([]byte(ev))
		case "/brokers/tables/olay", "/brokers/tables/yeni":
			if r.URL.Query().Get("state") != "ONLINE" {
				t.Errorf("broker sorgusu: %s", r.URL)
			}
			w.Write([]byte(brokers))
		case "/tables/yeni/idealstate": // parça yüklenmemiş; externalview 404
			w.Write([]byte(`{"OFFLINE":{},"REALTIME":null}`))
		case "/tables/bos/idealstate":
			w.Write([]byte(`{"OFFLINE":null,"REALTIME":null}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := pinotChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return pinotChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	if r := run(base + `}`); !r.Up || r.Message != "Pinot controller sağlıklı" {
		t.Fatalf("yalnız sağlık: %+v", r)
	}
	if r := run(base + `,"tables":"olay","username":"admin","password":"gizli"}`); !r.Up || !strings.Contains(r.Message, "3/3") || !gotAuth {
		t.Fatalf("sağlıklı tablo: %+v auth=%v", r, gotAuth)
	}
	if r := run(base + `,"tables":"yeni"}`); !r.Up || !strings.Contains(r.Message, "0/0") {
		t.Fatalf("parçasız tablo: %+v", r)
	}
	// Gerçek Pinot: server düşünce parçaları externalview'den silinir.
	ev = `{"OFFLINE":{},"REALTIME":null}`
	if r := run(base + `,"tables":"olay"}`); r.Up || !strings.Contains(r.Message, "sorunlu parça 3/3") {
		t.Fatalf("server düştü: %+v", r)
	}
	ev = `{"OFFLINE":{"s1":{"srv1":"ONLINE"},"s2":{"srv1":"ONLINE"}},"REALTIME":{"s3":{"srv1":"CONSUMING"}}}`
	if r := run(base + `,"tables":"olay"}`); !r.Up || !strings.Contains(r.Message, "3/3") || !strings.Contains(r.Message, "1 parçada eksik kopya") {
		t.Fatalf("eksik kopya: %+v", r)
	}
	brokers = `[]`
	if r := run(base + `,"tables":"olay"}`); r.Up || !strings.Contains(r.Message, "çalışan broker yok: olay") {
		t.Fatalf("broker yok: %+v", r)
	}
	brokers = `["Broker_1"]`
	kisitli = true // yetkisi tabloyla sınırlı kullanıcı
	if r := run(base + `,"tables":"olay"}`); !r.Up {
		t.Fatalf("kısıtlı kullanıcı, tablolu: %+v", r)
	}
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "HTTP 403") {
		t.Fatalf("kısıtlı kullanıcı, tablosuz: %+v", r)
	}
	kisitli, cluster = false, false
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "controller değil") {
		t.Fatalf("broker adresi: %+v", r)
	}
	cluster = true
	ideal = `{"OFFLINE":{"s1":{"srv1":"ONLINE","srv2":"ONLINE"},"s2":{"srv1":"ONLINE"},"kapali":{"srv1":"OFFLINE"}},"REALTIME":null}`
	ev = `{"OFFLINE":{"s1":{"srv1":"ERROR","srv2":"ONLINE"},"s2":{"srv1":"OFFLINE"}},"REALTIME":null}`
	if r := run(base + `,"tables":"olay"}`); r.Up || !strings.Contains(r.Message, "sorunlu parça 2/2") || !strings.Contains(r.Message, "olay 2") {
		t.Fatalf("sorunlu parça: %+v", r)
	}
	if r := run(base + `,"tables":"olay","max_bad_segments":2}`); !r.Up {
		t.Fatalf("sınır 2: %+v", r)
	}
	if r := run(base + `,"tables":"yok"}`); r.Up || !strings.Contains(r.Message, "bulunamadı: yok") {
		t.Fatalf("404 tablo: %+v", r)
	}
	if r := run(base + `,"tables":"bos"}`); r.Up || !strings.Contains(r.Message, "bulunamadı: bos") {
		t.Fatalf("boş görünüm: %+v", r)
	}
	health, hcode = "Not ready", 503
	if r := run(base + `,"tables":"olay"}`); r.Up || !strings.Contains(r.Message, "HTTP 503") || !strings.Contains(r.Message, "Not ready") {
		t.Fatalf("503: %+v", r)
	}
}

func TestPinotNormalize(t *testing.T) {
	bad := []string{
		`{}`,
		`{"url":"ftp://x"}`,
		`{"url":"http://u:p@x"}`,
		`{"url":"http://x?a=1"}`,
		`{"url":"http://x","tables":"a/b"}`,
		`{"url":"http://x","max_bad_segments":-1}`,
		`{"url":"http://x","username":"a:b"}`,
	}
	for _, s := range bad {
		if _, err := (pinotChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", s)
		}
	}
	raw, err := pinotChecker{}.Normalize(json.RawMessage(`{"url":"http://x:9000/","tables":" a ,a,b_OFFLINE","max_bad_segments":3,"password":"p"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c PinotConfig
	json.Unmarshal(raw, &c)
	if c.URL != "http://x:9000" || c.Tables != "a,b_OFFLINE" || c.MaxBadSegments != 3 || c.Password != "" {
		t.Fatalf("normalize: %+v", c)
	}
	for _, u := range []string{"http://x:9000/#/tables", "http://x:9000/#/query?a=1", "http://x:9000/help#/Table", "http://x:9000/tables/olay/externalview?type=OFFLINE"} {
		b, err := pinotChecker{}.Normalize(json.RawMessage(`{"url":"` + u + `"}`))
		if err != nil {
			t.Fatalf("%s: %v", u, err)
		}
		json.Unmarshal(b, &c)
		if c.URL != "http://x:9000" {
			t.Fatalf("%s -> %s", u, c.URL)
		}
	}
	if got := (pinotChecker{}).Target(raw); got != "x:9000" {
		t.Fatalf("target: %s", got)
	}
}
