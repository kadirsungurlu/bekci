package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const frigateOK = `{"cameras":{"kapi":{"camera_fps":5.1,"process_fps":5.0},"bahce":{"camera_fps":10.0}},
"detectors":{"coral":{"inference_speed":9.5,"pid":12}},"service":{"version":"0.14.1-f4f3cfa","uptime":100}}`

var frigateConf string // /api/config yanıtı; boşsa 404

func frigateRun(t *testing.T, status int, body string, cfg map[string]any) Result {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/nvr/api/config" && frigateConf != "" {
			w.Write([]byte(frigateConf))
			return
		}
		if r.URL.Path != "/nvr/api/stats" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	cfg["url"] = srv.URL + "/nvr/"
	raw, _ := json.Marshal(cfg)
	n, err := frigateChecker{}.Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return frigateChecker{}.Check(context.Background(), n)
}

func TestFrigate(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		cfg    map[string]any
		up     bool
		want   string
	}{
		{"saglikli", 200, frigateOK, map[string]any{}, true, "Frigate 0.14.1-f4f3cfa sağlıklı: 2 kamera, 1 dedektör"},
		{"kamera dustu", 200, strings.Replace(frigateOK, "10.0", "0.0", 1), map[string]any{}, false, "görüntü vermiyor: bahce"},
		{"suzgec yok kamera", 200, frigateOK, map[string]any{"cameras": "kapi, garaj"}, false, "olmayan kamera: garaj"},
		{"suzgec dusen disinda", 200, strings.Replace(frigateOK, "10.0", "0.0", 1), map[string]any{"cameras": "kapi"}, true, "1 kamera"},
		{"yavas dedektor", 200, frigateOK, map[string]any{"max_inference_ms": 5}, false, "coral 9.5 ms"},
		{"dedektor sinir icinde", 200, frigateOK, map[string]any{"max_inference_ms": 50}, true, "sağlıklı"},
		{"kamera yok", 200, `{"cameras":{},"detectors":{}}`, map[string]any{}, false, "kamera bildirmiyor"},
		{"kimlik", 401, `{}`, map[string]any{}, false, "5000"},
		{"json degil", 200, `<html></html>`, map[string]any{}, false, "Frigate değil"},
		{"500", 500, `err`, map[string]any{}, false, "HTTP 500: web sunucusu ayakta"},
		{"tls portu", 400, `<center>The plain HTTP request was sent to HTTPS port</center>`, map[string]any{}, false, "yalnız HTTPS"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := frigateRun(t, tc.status, tc.body, tc.cfg)
			if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
				t.Fatalf("up=%v msg=%q", r.Up, r.Message)
			}
		})
	}
}

func TestFrigateNormalize(t *testing.T) {
	for _, raw := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","max_inference_ms":-1}`, `{"url":"http://x","cameras":"a b"}`} {
		if _, err := (frigateChecker{}).Normalize(json.RawMessage(raw)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", raw)
		}
	}
}

// Frigate'te kapatılan kamera istatistikte 0 kareyle (ya da son değerinde donmuş) kalır.
func TestFrigateKapaliKamera(t *testing.T) {
	frigateConf = `{"cameras":{"kapi":{"enabled":true},"bahce":{"enabled":false}}}`
	t.Cleanup(func() { frigateConf = "" })
	zero := strings.Replace(frigateOK, "10.0", "0", 1)
	if r := frigateRun(t, 200, zero, map[string]any{}); !r.Up || !strings.Contains(r.Message, "1 kamera (1 kapalı), 1 dedektör") {
		t.Fatalf("kapalı kamera sayılmamalı: %+v", r)
	}
	for _, body := range []string{zero, frigateOK} {
		if r := frigateRun(t, 200, body, map[string]any{"cameras": "bahce"}); r.Up || !strings.Contains(r.Message, "kapatılmış kamera: bahce") {
			t.Fatalf("süzgeçteki kapalı kamera: %+v", r)
		}
	}
	if r := frigateRun(t, 200, strings.Replace(zero, "5.1", "0", 1), map[string]any{}); r.Up || !strings.HasSuffix(r.Message, "vermiyor: kapi") {
		t.Fatalf("açık kamera düşünce: %+v", r)
	}
	frigateConf = `{"cameras":{"kapi":{},"bahce":{}}}`
	if r := frigateRun(t, 200, zero, map[string]any{}); r.Up {
		t.Fatalf("enabled yoksa kamera açık sayılır: %+v", r)
	}
}
