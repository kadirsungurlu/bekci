package check

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPGraphQL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		b, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" || json.Unmarshal(b, &req) != nil {
			w.WriteHeader(400)
			return
		}
		switch {
		case strings.Contains(req.Query, "hata"):
			fmt.Fprint(w, `{"data":null,"errors":[{"message":"Cannot query field \"hata\""},{"message":"ikinci"}]}`)
		case strings.Contains(req.Query, "bos"):
			fmt.Fprint(w, `{"data":null}`)
		case strings.Contains(req.Query, "duz"):
			fmt.Fprint(w, `<html>ok</html>`)
		default:
			id, _ := json.Marshal(req.Variables["id"])
			fmt.Fprintf(w, `{"data":{"health":{"status":"ok","id":%s}}}`, id)
		}
	}))
	defer srv.Close()
	u := srv.URL
	cases := []struct {
		name   string
		cfg    map[string]any
		up     bool
		msgHas string
	}{
		{"başarılı, değişkenli", map[string]any{"url": u, "graphql_query": "query($id:Int){health{status}}", "graphql_variables": `{"id": 7}`}, true, ""},
		{"GET seçilse de POST gider, gövde yok sayılır", map[string]any{"url": u, "method": "GET", "body": "x", "graphql_query": "{health{status}}"}, true, ""},
		{"200 + errors[] kapalı", map[string]any{"url": u, "graphql_query": "{hata}"}, false, "GraphQL hatası (2): Cannot query"},
		{"data yok", map[string]any{"url": u, "graphql_query": "{bos}"}, false, "data yok"},
		{"JSON değil", map[string]any{"url": u, "graphql_query": "{duz}"}, false, "JSON değil"},
		{"json yolu ile birlikte", map[string]any{"url": u, "graphql_query": "{health{status}}", "graphql_variables": `{"id": 3}`, "json_path": "data.health.id", "json_op": "==", "json_expected": "3"}, true, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := run(t, "http", tc.cfg)
			if r.Up != tc.up || !strings.Contains(r.Message, tc.msgHas) {
				t.Errorf("up=%v msg=%q; beklenen up=%v, mesajda %q", r.Up, r.Message, tc.up, tc.msgHas)
			}
		})
	}
}

func TestHTTPGraphQLNormalize(t *testing.T) {
	bad := []map[string]any{
		{"url": "https://x.test", "graphql_query": "{a}", "graphql_variables": "[1]"},
		{"url": "https://x.test", "graphql_query": "{a}", "graphql_variables": "{bozuk"},
		{"url": "https://x.test", "graphql_query": strings.Repeat("a", GraphQLQueryMax+1)},
	}
	for i, c := range bad {
		raw, _ := json.Marshal(c)
		if _, err := (httpChecker{}).Normalize(raw); err == nil {
			t.Errorf("%d: hata bekleniyordu", i)
		}
	}
	raw, _ := json.Marshal(map[string]any{"url": "https://x.test", "graphql_variables": `{"a":1}`, "method": "PUT"})
	out, err := (httpChecker{}).Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	c := HTTPConfigOf(out)
	if c.GraphQLVariables != "" || c.Method != "PUT" {
		t.Errorf("sorgusuz değişken silinmeli, metot korunmalı: %+v", c)
	}
}
