package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-97: genel JSON gövdesi alan eşlemesiyle olay açar/kapar; geçersiz yol 400.
func TestIncomingMapping(t *testing.T) {
	var st *store.Store
	e := newEnv(t, func(s *Server) { st = s.store })
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Zabbix", "type": "incoming", "interval": 60000,
		"config": map[string]any{"map_title": "a b"}}, nil, 400)
	var mon monitorView
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Zabbix", "type": "incoming", "interval": 60000,
		"config": map[string]any{"down_severities": []string{"high"}, "map_status": "event.value", "map_resolved": []string{"0"},
			"map_title": "trigger.name", "map_fingerprint": "event.id", "map_severity": "event.severity"}}, &mon, 201)
	token, err := st.RotateIncomingToken(context.Background(), mon.ID, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	post := func(body string) (int, string) {
		t.Helper()
		resp, err := http.Post(e.srv.URL+"/api/incoming/"+token, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if c, b := post(`{"event":{"id":"9","value":"1","severity":"High"},"trigger":{"name":"CPU"}}`); c != 200 || !strings.Contains(b, `"opened":1`) {
		t.Fatalf("firing: %d %s", c, b)
	}
	if c, b := post(`{"event":{"id":"9","value":"0"},"trigger":{"name":"CPU"}}`); c != 200 || !strings.Contains(b, `"resolved":1`) {
		t.Fatalf("resolved: %d %s", c, b)
	}
	// Bozuk JSON 400.
	if c, _ := post(`{"event":`); c != 400 {
		t.Fatalf("bozuk: %d", c)
	}
}
