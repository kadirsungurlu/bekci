package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestRedshiftCheck(t *testing.T) {
	var cl, body, lastQuery string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		lastQuery = r.URL.RawQuery
		auth := r.Header.Get("Authorization")
		if r.Method != http.MethodGet || !strings.Contains(auth, "/eu-central-1/redshift/aws4_request") {
			w.WriteHeader(403)
			w.Write([]byte(`<ErrorResponse><Error><Type>Sender</Type><Code>SignatureDoesNotMatch</Code></Error></ErrorResponse>`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`<DescribeClustersResponse xmlns="http://redshift.amazonaws.com/doc/2012-12-01/"><DescribeClustersResult><Clusters>` +
			cl + `</Clusters></DescribeClustersResult></DescribeClustersResponse>`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	mk := func(st, av, extra string) string {
		return `<Cluster><ClusterIdentifier>dwh-prod</ClusterIdentifier><ClusterStatus>` + st + `</ClusterStatus><ClusterAvailabilityStatus>` + av +
			`</ClusterAvailabilityStatus><NodeType>ra3.xlplus</NodeType><NumberOfNodes>2</NumberOfNodes>` + extra + `</Cluster>`
	}
	ch := redshiftChecker{}
	run := func(cfg string) Result {
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"cluster":"dwh-prod","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"`
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	cl = mk("available", "Available", "")
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "dwh-prod kümesi kullanılabilir, 2 x ra3.xlplus") ||
		!strings.Contains(lastQuery, "Action=DescribeClusters") || !strings.Contains(lastQuery, "ClusterIdentifier=dwh-prod") {
		t.Fatalf("available: %+v %s", r, lastQuery)
	}
	if !strings.Contains(en(r), "cluster dwh-prod is available, 2 x ra3.xlplus") {
		t.Fatalf("en: %s", en(r))
	}

	cl = mk("available", "Available", `<PendingModifiedValues><NumberOfNodes>4</NumberOfNodes></PendingModifiedValues>`)
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "bekleyen değişiklik: 4 düğüm") || !strings.Contains(en(r), "pending change: 4 düğüm") {
		t.Fatalf("pending: %+v", r)
	}

	cl = mk("hardware-failure", "Failed", "")
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "erişilemez (Failed), durum hardware-failure") {
		t.Fatalf("failed: %+v", r)
	}
	cl = mk("storage-full", "Available", "")
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "storage-full durumunda") {
		t.Fatalf("storage-full: %+v", r)
	}
	if !strings.Contains(en(r), "cluster dwh-prod is in state storage-full") {
		t.Fatalf("en: %s", en(r))
	}

	cl = mk("resizing", "Modifying", "")
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "boyutlandırılıyor (resizing), bekleniyor") {
		t.Fatalf("resizing: %+v", r)
	}
	cl = mk("available", "Maintenance", "")
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "bakımda (available), bekleniyor") {
		t.Fatalf("maintenance: %+v", r)
	}

	cl = mk("paused", "Unavailable", "")
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "duraklatılmış") {
		t.Fatalf("paused: %+v", r)
	}
	if r = run(base + `,"paused_ok":true}`); !r.Up {
		t.Fatalf("paused_ok: %+v", r)
	}

	code, body = 404, `<ErrorResponse><Error><Code>ClusterNotFound</Code></Error></ErrorResponse>`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("notfound: %+v", r)
	}
	code, body = 403, `<ErrorResponse><Error><Code>AccessDenied</Code></Error></ErrorResponse>`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "redshift:DescribeClusters") {
		t.Fatalf("denied: %+v", r)
	}
	code = 0

	// ARN ve konsol adresi.
	for _, ref := range []string{
		"arn:aws:redshift:eu-central-1:123456789012:cluster:dwh-prod",
		"https://eu-central-1.console.aws.amazon.com/redshiftv2/home?region=eu-central-1#cluster-details?cluster=dwh-prod",
	} {
		n, err := ch.Normalize(json.RawMessage(`{"cluster":"` + ref + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`))
		if err != nil || !strings.Contains(string(n), `"cluster":"dwh-prod"`) || !strings.Contains(string(n), `"region":"eu-central-1"`) {
			t.Fatalf("ref %s: %s %v", ref, n, err)
		}
	}
	for _, bad := range []string{`"cluster":"1abc"`, `"cluster":"a--b"`, `"cluster":"arn:aws:s3:::x"`} {
		if _, err := ch.Normalize(json.RawMessage(`{` + bad + `,"region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`)); err == nil {
			t.Fatalf("bad %s kabul edildi", bad)
		}
	}
}

func TestRedshiftTransientMax(t *testing.T) {
	c := RedshiftConfig{Cluster: "x", TransientMaxMin: 30}
	k := rsCluster{ClusterIdentifier: "x", ClusterStatus: "modifying", ClusterAvailabilityStatus: "Modifying"}
	now := time.Now()
	if up, _ := redshiftVerdict(k, c, now.Add(-10*time.Minute), now); !up {
		t.Fatal("10 dk beklenmeliydi")
	}
	up, m := redshiftVerdict(k, c, now.Add(-45*time.Minute), now)
	if up || !strings.Contains(m, "45 dakikadır modifying durumunda") {
		t.Fatalf("45 dk: %v %s", up, m)
	}
	if !strings.Contains(i18n.Message("en", m), "for 45 minutes") {
		t.Fatalf("en: %s", i18n.Message("en", m))
	}
}
