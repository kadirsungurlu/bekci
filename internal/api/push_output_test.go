package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-57: POST gövdesi son çıktı olarak saklanır (temizlenmiş, 10 KB sınırı),
// down sinyalinde olay kaydına girer; GET ve boş gövde önceki çıktıyı silmez.
func TestPushOutput(t *testing.T) {
	e := newEnv(t)
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	var mon monitorView
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Yedek", "type": "push", "interval": 5000, "config": map[string]any{}}, &mon, 201)
	base := e.srv.URL + "/api/push/" + mon.PushToken

	type detail struct {
		Monitor        monitorView
		OpenIncidentID int64             `json:"open_incident_id"`
		PushOutput     *store.PushOutput `json:"push_output"`
	}
	get := func() detail {
		var d detail
		e.mustDo("GET", fmt.Sprintf("/api/monitors/%d", mon.ID), nil, &d, 200)
		return d
	}

	resp, err := http.Post(base+"?status=up", "text/plain", strings.NewReader("yedek tamam\r\n12 dosya\x01\x1b[0m\xff\tson\n"))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("push: %v %v", resp, err)
	}
	d := get()
	if d.PushOutput == nil || d.PushOutput.Body != "yedek tamam\n12 dosya[0m�\tson\n" || !d.PushOutput.Up || d.PushOutput.Truncated {
		t.Fatalf("çıktı: %+v", d.PushOutput)
	}
	// GET ve boş gövde önceki çıktıyı korur.
	if resp, _ := http.Get(base); resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	if resp, _ := http.Post(base, "text/plain", strings.NewReader("  \n")); resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	if d := get(); d.PushOutput == nil || !strings.HasPrefix(d.PushOutput.Body, "yedek tamam") {
		t.Fatalf("çıktı korunmalı: %+v", d.PushOutput)
	}

	long := strings.Repeat("x", store.PushOutputMax) + "FAZLA"
	if resp, _ := http.Post(base+"/fail", "text/plain", strings.NewReader("HATA "+long)); resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	var inc int64
	waitFor(t, "push DOWN olayı", func() bool {
		d := get()
		inc = d.OpenIncidentID
		return d.Monitor.Status == store.StatusDown && inc > 0
	})
	d = get()
	o := d.PushOutput
	if o == nil || o.Up || !o.Truncated || len(o.Body) != store.PushOutputMax || !strings.HasPrefix(o.Body, "HATA ") || o.Size <= store.PushOutputMax {
		t.Fatalf("kırpılmış çıktı: up=%v tr=%v len=%d size=%d", o.Up, o.Truncated, len(o.Body), o.Size)
	}
	var id struct {
		Capture *struct {
			Detail struct {
				Kind          string `json:"kind"`
				Body          string `json:"body"`
				BodyTruncated bool   `json:"body_truncated"`
			} `json:"detail"`
		} `json:"capture"`
	}
	e.mustDo("GET", fmt.Sprintf("/api/incidents/%d", inc), nil, &id, 200)
	if id.Capture == nil || id.Capture.Detail.Kind != "push" || !strings.HasPrefix(id.Capture.Detail.Body, "HATA ") || !id.Capture.Detail.BodyTruncated {
		t.Fatalf("olay kaydı: %+v", id.Capture)
	}
}
