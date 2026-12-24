package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const arrHealth = `[
{"source":"IndexerStatusCheck","type":"warning","message":"Indexers unavailable due to failures: Nyaa","wikiUrl":"x"},
{"source":"DownloadClientCheck","type":"error","message":"Unable to communicate with qBittorrent","wikiUrl":"x"},
{"source":"UpdateCheck","type":"error","message":"Cannot install update","wikiUrl":"x"}
]`

func arrRun(t *testing.T, status int, body string, cfg map[string]any) Result {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "anahtar" {
			w.WriteHeader(401)
			return
		}
		ver, name := "v3", "Sonarr"
		if cfg["app"] == "prowlarr" {
			ver, name = "v1", "Prowlarr"
		}
		switch r.URL.Path {
		case "/a/api/" + ver + "/health":
			w.WriteHeader(status)
			w.Write([]byte(body))
		case "/a/api/" + ver + "/system/status":
			w.Write([]byte(`{"appName":"` + name + `","version":"4.0.11.2680"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	cfg["url"] = srv.URL + "/a/"
	if cfg["api_key"] == nil {
		cfg["api_key"] = "anahtar"
	}
	raw, _ := json.Marshal(cfg)
	n, err := arrChecker{}.Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return arrChecker{}.Check(context.Background(), n)
}

func TestArr(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		cfg    map[string]any
		up     bool
		msg    string
	}{
		{"temiz", 200, `[]`, map[string]any{}, true, "Sonarr 4.0.11.2680 sağlık denetimi temiz"},
		{"hata", 200, arrHealth, map[string]any{"app": "radarr"}, false, "2 sağlık hatası: DownloadClientCheck: Unable"},
		{"yoksay", 200, arrHealth, map[string]any{"ignore_sources": "UpdateCheck, downloadclientcheck"}, true, "çalışıyor, 1 sağlık uyarısı: IndexerStatusCheck"},
		{"uyari-down", 200, arrHealth, map[string]any{"ignore_sources": "UpdateCheck,DownloadClientCheck", "warn_down": true}, false, "1 sağlık uyarısı"},
		{"prowlarr-v1", 200, `[]`, map[string]any{"app": "prowlarr"}, true, "Prowlarr 4.0.11.2680"},
		{"anahtar", 200, `[]`, map[string]any{"api_key": "yanlis"}, false, "API anahtarını reddetti (HTTP 401)"},
		{"bozuk", 200, `<html>`, map[string]any{}, false, "sağlık yanıtı okunamadı"},
		{"500", 500, ``, map[string]any{}, false, "Sonarr yanıtı HTTP 500"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := arrRun(t, c.status, c.body, c.cfg)
			if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
				t.Fatalf("up=%v msg=%q", r.Up, r.Message)
			}
		})
	}
}

func TestArrNormalize(t *testing.T) {
	for _, raw := range []string{
		`{"url":"","api_key":"a"}`,
		`{"url":"ftp://x","api_key":"a"}`,
		`{"url":"http://x","api_key":""}`,
		`{"url":"http://x","api_key":"a","app":"jellyfin"}`,
		`{"url":"http://x?a=1","api_key":"a"}`,
	} {
		if _, err := (arrChecker{}).Normalize(json.RawMessage(raw)); err == nil {
			t.Fatalf("kabul edildi: %s", raw)
		}
	}
	n, err := arrChecker{}.Normalize(json.RawMessage(`{"url":"http://x/","api_key":" a ","app":"Lidarr"}`))
	if err != nil || !strings.Contains(string(n), `"app":"lidarr"`) || !strings.Contains(string(n), `"url":"http://x"`) {
		t.Fatalf("%s %v", n, err)
	}
}
