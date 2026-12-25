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

func TestRDSCheck(t *testing.T) {
	var insts, body string
	var queries []string
	code := 0
	page2 := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		auth := r.Header.Get("Authorization")
		if r.Method != http.MethodGet || !strings.Contains(auth, "/eu-central-1/rds/aws4_request") {
			w.WriteHeader(403)
			w.Write([]byte(`<ErrorResponse><Error><Code>SignatureDoesNotMatch</Code></Error></ErrorResponse>`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		m, marker := insts, ""
		if r.URL.Query().Get("Marker") == "p2" {
			m = page2
		} else if page2 != "" {
			marker = "<Marker>p2</Marker>"
		}
		w.Write([]byte(`<DescribeDBInstancesResponse xmlns="http://rds.amazonaws.com/doc/2014-10-31/"><DescribeDBInstancesResult><DBInstances>` +
			m + `</DBInstances>` + marker + `</DescribeDBInstancesResult></DescribeDBInstancesResponse>`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	inst := func(id, st string) string {
		return `<DBInstance><DBInstanceIdentifier>` + id + `</DBInstanceIdentifier><DBInstanceStatus>` + st + `</DBInstanceStatus><Engine>postgres</Engine></DBInstance>`
	}
	ch := rdsChecker{}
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

	insts = inst("prod-db", "available")
	r := run(`,"instances":"Prod-DB"`)
	if !r.Up || r.Message != "RDS: prod-db available (postgres)" || !strings.Contains(queries[0], "Action=DescribeDBInstances") ||
		!strings.Contains(queries[0], "Filters.Filter.1.Name=db-instance-id") || !strings.Contains(queries[0], "Filters.Filter.1.Values.Value.1=prod-db") {
		t.Fatalf("ok: %+v %v", r, queries)
	}
	if en(r) != "RDS: prod-db available (postgres)" {
		t.Fatalf("ok EN: %s", en(r))
	}

	insts = inst("prod-db", "storage-full") + inst("b", "available") + inst("c", "incompatible-parameters")
	r = run(`,"instances":"prod-db, b\nc"`)
	if r.Up || !strings.Contains(r.Message, "2/3 örnek sorunlu: prod-db (storage-full); c (incompatible-parameters)") {
		t.Fatalf("down: %+v", r)
	}
	if !strings.HasPrefix(en(r), "RDS: 2/3 instances have problems: prod-db") {
		t.Fatalf("down EN: %s", en(r))
	}

	// Bakım beklenir, durdurulmuş seçime bağlı.
	insts = inst("a", "available") + inst("b", "backing-up")
	r = run(`,"instances":"a,b"`)
	if !r.Up || !strings.Contains(r.Message, "1 örnek available, 1 örnek işlemde: b (backing-up)") {
		t.Fatalf("wait: %+v", r)
	}
	insts = inst("a", "stopped")
	if r = run(`,"instances":"a"`); r.Up {
		t.Fatalf("stopped: %+v", r)
	}
	if r = run(`,"instances":"a","stopped_ok":true`); !r.Up || r.Message != "RDS: 0 örnek available, 1 örnek durdurulmuş (izinli): a (stopped)" {
		t.Fatalf("stopped_ok: %+v", r)
	}

	// Bulunamayan.
	insts = inst("a", "available")
	if r = run(`,"instances":"a,zz"`); r.Up || !strings.Contains(r.Message, "bulunamadı: zz") {
		t.Fatalf("missing: %+v", r)
	}
	insts = ""
	if r = run(``); r.Up || r.Message != "RDS: eu-central-1 bölgesinde DB örneği yok" {
		t.Fatalf("empty: %+v", r)
	}

	// Tümü + sayfalama.
	insts, page2 = inst("a", "available"), inst("b", "failed")
	r = run(``)
	if r.Up || len(queries) != 2 || strings.Contains(queries[0], "Filters") || !strings.Contains(r.Message, "b (failed)") {
		t.Fatalf("page: %+v %v", r, queries)
	}
	page2 = ""

	code, body = 403, `<ErrorResponse><Error><Code>AccessDenied</Code></Error></ErrorResponse>`
	if r = run(``); r.Up || !strings.Contains(r.Message, "rds:DescribeDBInstances") {
		t.Fatalf("denied: %+v", r)
	}
	code, body = 200, `<html/>`
	if r = run(``); r.Up || !strings.Contains(r.Message, "RDS API") {
		t.Fatalf("html: %+v", r)
	}
}

func TestRDSNormalize(t *testing.T) {
	ch := rdsChecker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"`
	n, err := ch.Normalize(json.RawMessage(`{` + base + `,"instances":"arn:aws:rds:eu-west-1:123456789012:db:orders\nhttps://eu-west-1.console.aws.amazon.com/rds/home?region=eu-west-1#database:id=billing;is-cluster=false"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c RDSConfig
	json.Unmarshal(n, &c)
	if c.Instances != "orders\nbilling" || c.Region != "eu-west-1" {
		t.Fatalf("%+v", c)
	}
	if ch.Target(n) != "orders +1 (eu-west-1)" {
		t.Fatal(ch.Target(n))
	}
	for _, bad := range []string{`"instances":"1abc","region":"eu-west-1"`, `"instances":"a--b","region":"eu-west-1"`,
		`"instances":"arn:aws:ec2:eu-west-1:1:instance:i-1"`, `"region":"mars"`,
		`"region":"eu-west-1","api_url":"https://x/y"`} {
		if _, err := ch.Normalize(json.RawMessage(`{` + base + `,` + bad + `}`)); err == nil {
			t.Fatalf("reddedilmeliydi: %s", bad)
		}
	}
}
