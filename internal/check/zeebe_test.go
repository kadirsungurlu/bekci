package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestZeebeCheck(t *testing.T) {
	healthy := `{"gatewayVersion":"8.8.3","clusterSize":2,"partitionsCount":2,"replicationFactor":2,"brokers":[
{"nodeId":0,"host":"z0","port":26501,"version":"8.8.3","partitions":[{"partitionId":1,"role":"leader","health":"healthy"},{"partitionId":2,"role":"follower","health":"healthy"}]},
{"nodeId":1,"host":"z1","port":26501,"version":"8.8.3","partitions":[{"partitionId":1,"role":"follower","health":"healthy"},{"partitionId":2,"role":"leader","health":"healthy"}]}]}`
	topo := healthy
	v1 := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("Authorization"); a != "" && a != "Bearer iyi" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if (r.URL.Path == "/v2/topology" && !v1) || (r.URL.Path == "/v1/topology" && v1) {
			w.Write([]byte(topo))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := zeebeChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return zeebeChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `"`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "8.8.3") || !strings.Contains(r.Message, "2 broker, 2 bölüm") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if r := run(base + `,"token":"iyi"}`); !r.Up {
		t.Fatalf("belirteç: %+v", r)
	}
	if r := run(base + `,"token":"kotu"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("kötü belirteç: %+v", r)
	}
	if r := run(base + `,"min_brokers":3}`); r.Up || !strings.Contains(r.Message, "broker 2/3") {
		t.Fatalf("beklenen broker: %+v", r)
	}
	topo = strings.Replace(healthy, `"partitionId":2,"role":"follower","health":"healthy"`, `"partitionId":2,"role":"follower","health":"unhealthy"`, 1)
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "bölüm 2 broker 0 unhealthy") {
		t.Fatalf("sağlıksız: %+v", r)
	}
	if r := run(base + `,"max_unhealthy":1}`); !r.Up {
		t.Fatalf("sınır: %+v", r)
	}
	// broker 1 düştü: bölüm 2 lidersiz, broker 1/2
	topo = `{"gatewayVersion":"8.8.3","clusterSize":2,"partitionsCount":2,"brokers":[{"nodeId":0,"partitions":[{"partitionId":1,"role":"leader","health":"healthy"},{"partitionId":2,"role":"follower","health":"healthy"}]}]}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "broker 1/2") || !strings.Contains(r.Message, "lideri olmayan bölüm 1: 2") {
		t.Fatalf("düşen broker: %+v", r)
	}
	topo = `{"gatewayVersion":"8.8.3","clusterSize":1,"partitionsCount":1,"brokers":[]}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "hiçbir broker") {
		t.Fatalf("broker yok: %+v", r)
	}
	topo, v1 = healthy, true
	if r := run(base + `}`); !r.Up {
		t.Fatalf("v1: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/x"}`); r.Up || !strings.Contains(r.Message, "Zeebe ağ geçidi gibi") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://a"}`, `{"url":"http://a?x=1"}`, `{"url":"http://a","token":"t","username":"u"}`, `{"url":"http://a","min_brokers":-1}`} {
		if _, err := (zeebeChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		}
	}
}
