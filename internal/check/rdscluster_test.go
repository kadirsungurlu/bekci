package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestRDSClusterCheck(t *testing.T) {
	var clusters, body string
	var queries []string
	code := 0
	page2 := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/rds/aws4_request") {
			w.WriteHeader(403)
			w.Write([]byte(`<ErrorResponse><Error><Code>SignatureDoesNotMatch</Code></Error></ErrorResponse>`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		m, marker := clusters, ""
		if r.URL.Query().Get("Marker") == "p2" {
			m = page2
		} else if page2 != "" {
			marker = "<Marker>p2</Marker>"
		}
		w.Write([]byte(`<DescribeDBClustersResponse xmlns="http://rds.amazonaws.com/doc/2014-10-31/"><DescribeDBClustersResult><DBClusters>` +
			m + `</DBClusters>` + marker + `</DescribeDBClustersResult></DescribeDBClustersResponse>`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	writer := `<DBClusterMember><DBInstanceIdentifier>w1</DBInstanceIdentifier><IsClusterWriter>true</IsClusterWriter></DBClusterMember>`
	reader := `<DBClusterMember><DBInstanceIdentifier>r1</DBInstanceIdentifier><IsClusterWriter>false</IsClusterWriter></DBClusterMember>`
	cl := func(id, st, members string) string {
		return `<DBCluster><DBClusterIdentifier>` + id + `</DBClusterIdentifier><Status>` + st + `</Status><Engine>aurora-postgresql</Engine><EngineMode>provisioned</EngineMode><DBClusterMembers>` +
			members + `</DBClusterMembers></DBCluster>`
	}
	ch := rdsClusterChecker{}
	run := func(extra string) Result {
		cfg := `{"region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		queries = nil
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	clusters = cl("prod", "available", writer+reader)
	r := run(`,"clusters":"Prod"`)
	if !r.Up || r.Message != "RDS: prod kümesi available (aurora-postgresql, 2 örnek)" || !strings.Contains(queries[0], "Action=DescribeDBClusters") ||
		!strings.Contains(queries[0], "Filters.Filter.1.Name=db-cluster-id") || !strings.Contains(queries[0], "Filters.Filter.1.Values.Value.1=prod") {
		t.Fatalf("ok: %+v %v", r, queries)
	}
	if en(r) != "RDS: cluster prod available (aurora-postgresql, 2 instances)" {
		t.Fatalf("ok EN: %s", en(r))
	}

	// Yazıcısız available küme düşer; sunucusuz v1 düşmez.
	clusters = cl("a", "available", reader) + cl("b", "failed", writer) + cl("c", "available", writer)
	r = run(`,"clusters":"a,b\nc"`)
	if r.Up || !strings.Contains(r.Message, "2/3 küme sorunlu: a (no-writer); b (failed)") {
		t.Fatalf("down: %+v", r)
	}
	if en(r) != "RDS: 2/3 clusters have problems: a (no-writer); b (failed)" {
		t.Fatalf("down EN: %s", en(r))
	}
	clusters = strings.Replace(cl("s", "available", ""), "provisioned", "serverless", 1)
	if r = run(`,"clusters":"s"`); !r.Up {
		t.Fatalf("serverless: %+v", r)
	}

	// Geçici beklenir, durdurulmuş seçime bağlı.
	clusters = cl("a", "available", writer) + cl("b", "backing-up", writer)
	r = run(`,"clusters":"a,b"`)
	if !r.Up || !strings.Contains(r.Message, "1 küme available, 1 küme işlemde: b (backing-up)") {
		t.Fatalf("wait: %+v", r)
	}
	clusters = cl("a", "stopped", writer)
	if r = run(`,"clusters":"a"`); r.Up {
		t.Fatalf("stopped: %+v", r)
	}
	if r = run(`,"clusters":"a","stopped_ok":true`); !r.Up || !strings.Contains(r.Message, "0 küme available, 1 küme durdurulmuş (izinli): a (stopped)") {
		t.Fatalf("stopped_ok: %+v", r)
	}
	if en(r) != "RDS: 0 clusters available, 1 clusters stopped (allowed): a (stopped)" {
		t.Fatalf("stopped_ok EN: %s", en(r))
	}

	// Bulunamayan.
	clusters = cl("a", "available", writer)
	if r = run(`,"clusters":"a,zz"`); r.Up || !strings.Contains(r.Message, "bulunamadı: zz") {
		t.Fatalf("missing: %+v", r)
	}
	clusters = ""
	if r = run(``); r.Up || r.Message != "RDS: eu-central-1 bölgesinde DB kümesi yok" {
		t.Fatalf("empty: %+v", r)
	}

	// Tümü + sayfalama.
	clusters, page2 = cl("a", "available", writer), cl("b", "inaccessible-encryption-credentials", writer)
	r = run(``)
	if r.Up || len(queries) != 2 || strings.Contains(queries[0], "Filters") || !strings.Contains(r.Message, "b (inaccessible-encryption-credentials)") {
		t.Fatalf("page: %+v %v", r, queries)
	}
	page2 = ""

	code, body = 404, `<ErrorResponse><Error><Code>DBClusterNotFoundFault</Code></Error></ErrorResponse>`
	if r = run(`,"clusters":"yok"`); r.Up || !strings.Contains(r.Message, "bulunamadı: yok") {
		t.Fatalf("notfound: %+v", r)
	}
	code, body = 403, `<ErrorResponse><Error><Code>AccessDenied</Code></Error></ErrorResponse>`
	if r = run(``); r.Up || !strings.Contains(r.Message, "rds:DescribeDBClusters") || !strings.Contains(en(r), "permission") {
		t.Fatalf("denied: %+v", r)
	}
	code, body = 200, `<html/>`
	if r = run(``); r.Up || !strings.Contains(r.Message, "RDS API") {
		t.Fatalf("html: %+v", r)
	}
}

func TestRDSClusterNormalize(t *testing.T) {
	ch := rdsClusterChecker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"`
	n, err := ch.Normalize(json.RawMessage(`{` + base + `,"clusters":"arn:aws:rds:eu-west-1:123456789012:cluster:orders\nhttps://eu-west-1.console.aws.amazon.com/rds/home?region=eu-west-1#database:id=billing;is-cluster=true"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c RDSClusterConfig
	json.Unmarshal(n, &c)
	if c.Clusters != "orders\nbilling" || c.Region != "eu-west-1" {
		t.Fatalf("%+v", c)
	}
	if ch.Target(n) != "orders +1 (eu-west-1)" {
		t.Fatal(ch.Target(n))
	}
	for _, bad := range []string{`"clusters":"1abc","region":"eu-west-1"`, `"clusters":"a--b","region":"eu-west-1"`,
		`"clusters":"arn:aws:rds:eu-west-1:1:db:x"`, `"region":"mars"`,
		`"region":"eu-west-1","api_url":"https://x/y"`} {
		if _, err := ch.Normalize(json.RawMessage(`{` + base + `,` + bad + `}`)); err == nil {
			t.Fatalf("reddedilmeliydi: %s", bad)
		}
	}
}
