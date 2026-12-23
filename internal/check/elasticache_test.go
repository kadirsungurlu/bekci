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

func TestElastiCacheCheck(t *testing.T) {
	groups := map[string]string{}
	var all, page2, body string
	var queries []string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/elasticache/aws4_request") {
			w.WriteHeader(403)
			w.Write([]byte(`<ErrorResponse><Error><Code>SignatureDoesNotMatch</Code></Error></ErrorResponse>`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		q := r.URL.Query()
		m, marker := all, ""
		if id := q.Get("ReplicationGroupId"); id != "" {
			g, ok := groups[id]
			if !ok {
				w.WriteHeader(404)
				w.Write([]byte(`<ErrorResponse><Error><Code>ReplicationGroupNotFoundFault</Code></Error></ErrorResponse>`))
				return
			}
			m = g
		} else if q.Get("Marker") == "p2" {
			m = page2
		} else if page2 != "" {
			marker = "<Marker>p2</Marker>"
		}
		w.Write([]byte(`<DescribeReplicationGroupsResponse xmlns="http://elasticache.amazonaws.com/doc/2015-02-02/"><DescribeReplicationGroupsResult><ReplicationGroups>` +
			m + `</ReplicationGroups>` + marker + `</DescribeReplicationGroupsResult></DescribeReplicationGroupsResponse>`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	grp := func(id, st string, nodes ...string) string {
		s := `<ReplicationGroup><ReplicationGroupId>` + id + `</ReplicationGroupId><Status>` + st + `</Status><Engine>valkey</Engine><NodeGroups>`
		for i, n := range nodes {
			s += `<NodeGroup><NodeGroupId>000` + string(rune('1'+i)) + `</NodeGroupId><Status>` + n + `</Status></NodeGroup>`
		}
		return s + `</NodeGroups></ReplicationGroup>`
	}
	ch := ecacheChecker{}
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

	groups["cache-prod"] = grp("cache-prod", "available", "available", "available")
	r := run(`,"groups":"Cache-Prod"`)
	if !r.Up || r.Message != "ElastiCache: cache-prod available (valkey, 2 parça)" || !strings.Contains(queries[0], "Action=DescribeReplicationGroups") ||
		!strings.Contains(queries[0], "ReplicationGroupId=cache-prod") {
		t.Fatalf("ok: %+v %v", r, queries)
	}
	if en(r) != "ElastiCache: cache-prod available (valkey, 2 shards)" {
		t.Fatalf("ok EN: %s", en(r))
	}

	// Parça işlemdeyse grup beklenir.
	groups["b"] = grp("b", "available", "available", "modifying")
	r = run(`,"groups":"cache-prod\nb"`)
	if !r.Up || !strings.Contains(r.Message, "1 grup available, 1 grup işlemde: b (available, 0002: modifying)") {
		t.Fatalf("wait: %+v", r)
	}

	groups["c"] = grp("c", "create-failed")
	r = run(`,"groups":"cache-prod,c,yok"`)
	if r.Up || !strings.Contains(r.Message, "1/2 grup sorunlu: c (create-failed)") {
		t.Fatalf("down: %+v", r)
	}
	if !strings.HasPrefix(en(r), "ElastiCache: 1/2 groups have problems: c") {
		t.Fatalf("down EN: %s", en(r))
	}

	r = run(`,"groups":"cache-prod,yok"`)
	if r.Up || !strings.Contains(r.Message, "grup eu-central-1 bölgesinde bulunamadı: yok") {
		t.Fatalf("missing: %+v", r)
	}
	r = run(`,"groups":"yok"`)
	if r.Up || !strings.Contains(r.Message, "bulunamadı: yok") {
		t.Fatalf("missing only: %+v", r)
	}

	// Bölgedeki tümü, sayfalı.
	all = grp("a1", "available", "available")
	page2 = grp("a2", "snapshotting", "available")
	r = run(``)
	if !r.Up || len(queries) != 2 || !strings.Contains(r.Message, "1 grup available, 1 grup işlemde: a2 (snapshotting)") || !strings.Contains(queries[0], "MaxRecords=100") {
		t.Fatalf("all: %+v %v", r, queries)
	}
	page2 = grp("a2", "available")
	r = run(``)
	if !r.Up || r.Message != "ElastiCache: 2 grubun tümü available" || en(r) != "ElastiCache: all 2 groups available" {
		t.Fatalf("all ok: %+v", r)
	}
	all, page2 = "", ""
	r = run(``)
	if r.Up || !strings.Contains(r.Message, "çoğaltma grubu yok") {
		t.Fatalf("empty: %+v", r)
	}

	// Hata kodları.
	for _, tc := range []struct {
		code int
		body string
		want string
	}{
		{403, `<ErrorResponse><Error><Code>AccessDenied</Code></Error></ErrorResponse>`, "elasticache:DescribeReplicationGroups izni"},
		{403, `<ErrorResponse><Error><Code>InvalidClientTokenId</Code></Error></ErrorResponse>`, "kimlik bilgisi reddedildi (InvalidClientTokenId)"},
		{400, `<ErrorResponse><Error><Code>Throttling</Code></Error></ErrorResponse>`, "istek sınırı"},
		{302, ``, "yönlendirme"},
		{500, `oops`, "ElastiCache API'si gibi görünmüyor (HTTP 500)"},
	} {
		code, body = tc.code, tc.body
		r = run(`,"groups":"cache-prod"`)
		if r.Up || !strings.Contains(r.Message, tc.want) {
			t.Fatalf("%d %s: %+v", tc.code, tc.body, r)
		}
		if en(r) == r.Message && !strings.Contains(tc.want, "API") {
			t.Fatalf("EN eksik: %s", r.Message)
		}
	}
	code = 0
}

func TestElastiCacheNormalize(t *testing.T) {
	ch := ecacheChecker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli"`
	n, err := ch.Normalize(json.RawMessage(`{` + base + `,"groups":"arn:aws:elasticache:eu-west-1:123456789012:replicationgroup:my-cache\nhttps://eu-west-1.console.aws.amazon.com/elasticache/home?region=eu-west-1#/valkey/other-one"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c ElastiCacheConfig
	json.Unmarshal(n, &c)
	if c.Region != "eu-west-1" || c.Groups != "my-cache\nother-one" {
		t.Fatalf("ref: %+v", c)
	}
	if got := ch.Target(n); got != "my-cache +1 (eu-west-1)" {
		t.Fatalf("target: %s", got)
	}
	for _, bad := range []string{
		`,"region":"eu-west-1","groups":"1abc"`,
		`,"region":"eu-west-1","groups":"a--b"`,
		`,"region":"eu-west-1","groups":"arn:aws:rds:eu-west-1:1:db:x"`,
		`,"region":"eu-west-1","groups":"https://x.console.aws.amazon.com/elasticache/home#/memcached/x"`,
		`,"region":"yok"`,
		`,"region":"eu-west-1","api_url":"ftp://x"`,
	} {
		if _, err := ch.Normalize(json.RawMessage(`{` + base + bad + `}`)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		} else if i18n.Message("en", err.Error()) == err.Error() {
			t.Fatalf("EN eksik: %s", err.Error())
		}
	}
}
