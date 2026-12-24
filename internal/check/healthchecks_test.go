package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthchecksCheck(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "hc_1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/hc/api/v3/checks/" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := healthchecksChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return healthchecksChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/hc/api/v3/","api_key":"hc_1"`
	ok := `{"checks":[{"name":"Yedek","slug":"yedek","tags":"prod db","status":"up"},{"name":"Cron","slug":"cron","tags":"prod","status":"new"}]}`
	mixed := `{"checks":[{"name":"Yedek","slug":"yedek","tags":"prod db","status":"down"},` +
		`{"name":"","slug":"rapor","tags":"prod","status":"down"},` +
		`{"name":"db-temizlik","slug":"dbt","tags":"db","status":"grace"},` +
		`{"name":"db-eski","slug":"dbe","tags":"db","status":"paused"},` +
		`{"name":"db-sayim","slug":"dbs","tags":"DB prod","status":"started"}]}`
	cases := []struct {
		name, cfg, body string
		up              bool
		want            string
	}{
		{"hepsi calisiyor", base + `}`, ok, true, "Healthchecks çalışıyor: 2 denetim"},
		{"calismayan", base + `}`, mixed, false, "Healthchecks: 2/4 denetim çalışmıyor: Yedek, rapor"},
		{"sinir icinde", base + `,"max_down":2}`, mixed, true, "4 denetim, 2 çalışmıyor, 1 süre aşımında, 1 duraklatılmış"},
		{"grace down", base + `,"max_down":2,"grace_down":true}`, mixed, false, "3/4 denetim çalışmıyor: Yedek, rapor, db-temizlik (grace)"},
		{"onek", base + `,"names":"DB-*"}`, mixed, true, "2 denetim, 1 süre aşımında, 1 duraklatılmış"},
		{"slug", base + `,"names":"rapor"}`, mixed, false, "1/1 denetim çalışmıyor: rapor"},
		{"etiket", base + `,"tags":"prod db"}`, mixed, false, "1/2 denetim çalışmıyor: Yedek"},
		{"suzgec bos", base + `,"tags":"yok"}`, ok, false, "süzgece uyan denetim yok"},
		{"bos liste", base + `}`, `{"checks":[]}`, false, "projede denetim yok"},
		{"bozuk", base + `}`, `<html>`, false, "okunamadı"},
		{"baska json", base + `}`, `{"checks":[{"name":"x"}]}`, false, "okunamadı"},
		{"anahtar yanlis", `{"url":"` + srv.URL + `/hc","api_key":"zz"}`, ok, false, "HTTP 401"},
		{"yol yanlis", `{"url":"` + srv.URL + `","api_key":"hc_1"}`, ok, false, "HTTP 404"},
		{"kapali", `{"url":"http://127.0.0.1:1","api_key":"hc_1"}`, ok, false, ""},
	}
	for _, tc := range cases {
		body = tc.body
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x","api_key":"k"}`, `{"url":"http://x"}`, `{"url":"http://x","api_key":"k","max_down":-1}`, `{"url":"http://u:p@x","api_key":"k"}`, `{"url":"http://x","api_key":"a b"}`} {
		if _, err := (healthchecksChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}
