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

const spBody = `{"page":{"name":"Example"},"status":{"indicator":"%IND%","description":"Desc here"},
"components":[{"name":"API","status":"%API%"},{"name":"Web","status":"operational"}],
"incidents":[%INC%]}`

func spServer(t *testing.T, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/summary.json" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func spRun(t *testing.T, cfg map[string]string) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	c := statuspageChecker{}
	n, err := c.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	return c.Check(context.Background(), n)
}

func spMake(ind, api, inc string) string {
	return strings.NewReplacer("%IND%", ind, "%API%", api, "%INC%", inc).Replace(spBody)
}

func TestStatuspageNormalize(t *testing.T) {
	c := statuspageChecker{}
	n, err := c.Normalize(json.RawMessage(`{"url":" https://www.githubstatus.com/ "}`))
	if err != nil {
		t.Fatal(err)
	}
	var got StatuspageConfig
	_ = json.Unmarshal(n, &got)
	if got.URL != "https://www.githubstatus.com/api/v2/summary.json" || got.DownOn != "major" {
		t.Fatalf("got %+v", got)
	}
	n, _ = c.Normalize(json.RawMessage(`{"url":"https://x.example/durum/a/api/v2/summary.json","down_on":"minor"}`))
	_ = json.Unmarshal(n, &got)
	if got.URL != "https://x.example/durum/a/api/v2/summary.json" {
		t.Fatalf("tam adres değişmemeli: %s", got.URL)
	}
	for _, bad := range []string{`{"url":"ftp://a"}`, `{"url":"https://u:p@a.example"}`, `{"url":"https://a.example","down_on":"none"}`, `{"url":""}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edilmemeli: %s", bad)
		} else if en := i18n.Error(i18n.EN, err.Error()); trLetters.MatchString(en) {
			t.Errorf("EN yok: %s", en)
		}
	}
	if tg := c.Target(n); tg != "x.example" {
		t.Errorf("target %q", tg)
	}
}

func TestStatuspageCheck(t *testing.T) {
	cases := []struct {
		name, ind, api, inc, comp, downOn string
		up                                bool
		want                              string
	}{
		{"hepsi yolunda", "none", "operational", "", "", "", true, "Durum none: Desc here"},
		{"minor eşik altı", "minor", "degraded_performance", `{"name":"Slow API","impact":"minor"}`, "", "", true, "eşiğin altında"},
		{"minor eşik minor", "minor", "operational", `{"name":"Slow API"}`, "", "minor", false, "olaylar: Slow API"},
		{"major", "major", "partial_outage", "", "", "", false, "Durum major"},
		{"bileşen sağlam, sayfa major", "major", "operational", "", "web", "", true, "Bileşen Web: operational"},
		{"bileşen kesinti", "none", "major_outage", "", "api", "critical", false, "Bileşen API: major_outage"},
		{"bileşen bakımda", "maintenance", "under_maintenance", "", "API", "", true, "under_maintenance"},
		{"bileşen yok", "none", "operational", "", "Yok", "", false, "Bileşen bulunamadı: Yok"},
		{"bakım göstergesi", "maintenance", "operational", "", "", "minor", true, "Durum maintenance"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u := spServer(t, spMake(tc.ind, tc.api, tc.inc))
			r := spRun(t, map[string]string{"url": u, "component": tc.comp, "down_on": tc.downOn})
			if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
				t.Fatalf("up=%v msg=%q", r.Up, r.Message)
			}
			assertEnglish(t, r.Message)
		})
	}
}

func TestStatuspageErrors(t *testing.T) {
	big := `{"status":{"indicator":"none","description":"` + strings.Repeat("a", statuspageMaxBody) + `"}}`
	for name, body := range map[string]string{"html": "<html>", "biçimsiz": `{"foo":1}`, "büyük": big} {
		t.Run(name, func(t *testing.T) {
			r := spRun(t, map[string]string{"url": spServer(t, body)})
			if r.Up {
				t.Fatal("çalışmıyor olmalı")
			}
			assertEnglish(t, r.Message)
		})
	}
	r := spRun(t, map[string]string{"url": spServer(t, "{}") + "/yok.json"})
	if r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("%+v", r)
	}
	assertEnglish(t, r.Message)
}
