package check

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

func TestSolrCanli(t *testing.T) {
	u := os.Getenv("BEKCI_SOLR")
	if u == "" {
		t.Skip()
	}
	for _, c := range []SolrConfig{{URL: u}, {URL: u, Cores: "urunler", Ping: true}, {URL: u, Cores: "yok"}} {
		raw, err := (solrChecker{}).Normalize(solrJSON(c))
		if err != nil {
			t.Fatal(err)
		}
		r := (solrChecker{}).Check(context.Background(), raw)
		t.Logf("%+v -> up=%v %s", c, r.Up, r.Message)
	}
}

func solrJSON(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
