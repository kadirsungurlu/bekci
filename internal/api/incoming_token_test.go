package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestIncomingTokenEndpoint(t *testing.T) {
	e := newEnv(t)
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	var mon, httpMon monitorView
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "AM", "type": "incoming", "interval": 60000,
		"config": map[string]any{}}, &mon, 201)
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Web", "type": "http", "interval": 60000,
		"config": map[string]any{"url": "https://example.com"}}, &httpMon, 201)

	path := fmt.Sprintf("/api/monitors/%d/incoming-token", mon.ID)
	var st incomingTokenView
	e.mustDo("GET", path, nil, &st, 200)
	if st.Exists || st.Token != "" {
		t.Fatalf("başta belirteç olmamalı: %+v", st)
	}
	var a, b incomingTokenView
	e.mustDo("POST", path, nil, &a, 200)
	if !strings.HasPrefix(a.Token, "bki_") || !a.Exists {
		t.Fatalf("oluşturma: %+v", a)
	}
	e.mustDo("GET", path, nil, &st, 200)
	if !st.Exists || st.Token != "" || st.CreatedAt == 0 {
		t.Fatalf("durum düz belirteç sızdırmamalı: %+v", st)
	}
	post := func(tok string) int {
		req, _ := http.NewRequest("POST", e.srv.URL+"/api/incoming/"+tok, strings.NewReader(amBody("firing", amAlert("firing", "f1", "Yuk", "warning"))))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := post(a.Token); c != 200 {
		t.Fatalf("ilk belirteç: %d", c)
	}
	e.mustDo("POST", path, nil, &b, 200)
	if b.Token == a.Token {
		t.Fatal("yenileme aynı belirteci verdi")
	}
	if c := post(a.Token); c != 404 {
		t.Fatalf("eski belirteç 404 olmalı: %d", c)
	}
	if c := post(b.Token); c != 200 {
		t.Fatalf("yeni belirteç: %d", c)
	}
	e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/incoming-token", httpMon.ID), nil, nil, 400)
	e.mustDo("GET", "/api/monitors/99999/incoming-token", nil, nil, 404)

	// Açık uyarılar (ÜRÜN-19d-2): f1 açık, başlığı olaydan gelir.
	var open []store.IncomingAlert
	for i := 0; i < 50; i++ {
		e.mustDo("GET", fmt.Sprintf("/api/monitors/%d/incoming-alerts", mon.ID), nil, &open, 200)
		if len(open) == 1 {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if len(open) != 1 || open[0].Fingerprint != "f1" || open[0].Title != "Yuk yüksek" || open[0].Severity != "warning" || open[0].IncidentID == 0 {
		t.Fatalf("açık uyarılar: %+v", open)
	}
	e.mustDo("GET", fmt.Sprintf("/api/monitors/%d/incoming-alerts", httpMon.ID), nil, nil, 400)
}
