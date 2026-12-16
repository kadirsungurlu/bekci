package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestIncomingHostPart(t *testing.T) {
	for in, want := range map[string]string{
		"web1:9100": "web1", "https://Web1.Example.com:9100/metrics": "web1.example.com",
		"[::1]:80": "::1", "db01.": "db01", "  host  ": "host", "": "", "u:p@h1:22": "h1",
	} {
		if got := check.IncomingHostPart(in); got != want {
			t.Errorf("%q: %q, beklenen %q", in, got, want)
		}
	}
}

// ÜRÜN-19e-3: server_label olayı sunucuya bağlar; sunucu silinince olay kalır.
func TestIncomingServerLabel(t *testing.T) {
	var st *store.Store
	e := newEnv(t, func(s *Server) { st = s.store })
	ctx := context.Background()
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	var web, db serverSetup
	e.mustDo("POST", "/api/servers", map[string]any{"name": "web1"}, &web, 201)
	e.mustDo("POST", "/api/servers", map[string]any{"name": "Veritabanı"}, &db, 201)
	if _, err := st.SaveServerSample(ctx, store.ServerSample{ProbeID: db.Probe.ID, Time: 600, At: 650,
		Data: []byte(`{"cpu":1}`), HostInfo: `{"hostname":"db01.example.com"}`}); err != nil {
		t.Fatal(err)
	}
	var mon monitorView
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Prometheus", "type": "incoming", "interval": 60000,
		"config": map[string]any{}}, &mon, 201)
	token, err := st.RotateIncomingToken(ctx, mon.ID, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	alert := func(fp, instance string) string {
		return fmt.Sprintf(`{"status":"firing","fingerprint":%q,"labels":{"alertname":"A%s","instance":%q},"startsAt":"2026-12-15T10:00:00Z"}`, fp, fp, instance)
	}
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/incoming/"+token, strings.NewReader(amBody("firing",
		alert("w", "web1:9100"), alert("d", "https://DB01.example.com:9104/metrics"), alert("x", "baska:1"))))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("gönderim: %d %s", resp.StatusCode, b)
	}
	list := func(id int64) []store.Incident {
		var out []store.Incident
		e.mustDo("GET", fmt.Sprintf("/api/servers/%d/incidents", id), nil, &out, 200)
		return out
	}
	w, d := list(web.Probe.ID), list(db.Probe.ID)
	if len(w) != 1 || w[0].Cause == "" || w[0].MonitorID != mon.ID || w[0].ServerID != 0 {
		t.Fatalf("web1 olayları: %+v", w)
	}
	if len(d) != 1 || d[0].ID == w[0].ID {
		t.Fatalf("db olayları (host adıyla): %+v", d)
	}
	// Sunucu silinince monitör olayı silinmez, bağ boşalır.
	if _, err := st.DeleteProbe(ctx, web.Probe.ID); err != nil {
		t.Fatal(err)
	}
	e.mustDo("GET", fmt.Sprintf("/api/incidents/%d", w[0].ID), nil, nil, 200)
}
