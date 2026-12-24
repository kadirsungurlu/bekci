package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Gerçek serviste (SAĞLAM-21) görülen yanıtlar.
func gercekDene(t *testing.T, tur string, cfg map[string]any, up bool, want string) {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	c, _ := Get(tur)
	n, err := c.Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Check(context.Background(), n)
	if r.Up != up || !strings.Contains(r.Message, want) {
		t.Errorf("%s: up=%v %q, beklenen %v %q", tur, r.Up, r.Message, up, want)
	}
	if !up {
		assertEnglish(t, r.Message)
	}
}

// qBittorrent 5.3: başarılı giriş boş 204, yanlış parola 401, IP yasağı 403.
func TestQBittorrentYeniGiris(t *testing.T) {
	login := http.StatusNoContent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/auth/login" {
			if login == http.StatusNoContent {
				http.SetCookie(w, &http.Cookie{Name: "QBT_SID_8080", Value: "s", Path: "/"})
			}
			w.WriteHeader(login)
			return
		}
		if _, err := r.Cookie("QBT_SID_8080"); err != nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/version") {
			w.Write([]byte("v5.3.1"))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/categories") {
			w.Write([]byte(`{"film":{"name":"film"}}`))
			return
		}
		w.Write([]byte("[]"))
	}))
	defer srv.Close()
	cfg := map[string]any{"url": srv.URL, "username": "a", "password": "b"}
	gercekDene(t, "qbittorrent", cfg, true, "0 torrent")
	cfg["category"] = "film"
	gercekDene(t, "qbittorrent", cfg, true, "0 torrent")
	cfg["category"] = "flim"
	gercekDene(t, "qbittorrent", cfg, false, "kategorisi bulunamadı: flim")
	delete(cfg, "category")
	login = http.StatusUnauthorized
	gercekDene(t, "qbittorrent", cfg, false, "HTTP 401")
	login = http.StatusForbidden
	gercekDene(t, "qbittorrent", cfg, false, "yasaklanmış")
}

// NPM: görünürlüğü "user" olan kullanıcı boş liste görür; yönetici ve "all" için boş liste sağlıklıdır.
func TestNPMYalnizKendiKayitlari(t *testing.T) {
	me := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tokens":
			w.Write([]byte(`{"token":"t"}`))
		case "/api/nginx/proxy-hosts":
			w.Write([]byte("[]"))
		case "/api/users/me":
			w.Write([]byte(me))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	cfg := map[string]any{"url": srv.URL, "email": "a@b.c", "password": "b"}
	me = `{"roles":[],"permissions":{"visibility":"user"}}`
	gercekDene(t, "npm", cfg, false, "hiç vekil görmüyor")
	me = `{"roles":["admin"],"permissions":{"visibility":"user"}}`
	gercekDene(t, "npm", cfg, true, "0 vekil")
	me = `{"roles":[],"permissions":{"visibility":"all"}}`
	gercekDene(t, "npm", cfg, true, "0 vekil")
}

func TestPortainerHTTPSKapisi(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	gercekDene(t, "portainer", map[string]any{"url": strings.Replace(srv.URL, "https:", "http:", 1)}, false, "HTTPS bekliyor")
}

// Kova listesi olmayan geçerli XML "Kovada nesne yok" sayılmaz.
func TestS3BaskaXML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`<html><body>merhaba</body></html>`))
	}))
	defer srv.Close()
	gercekDene(t, "s3", map[string]any{"endpoint": srv.URL, "bucket": "yedek", "path_style": true, "max_age_h": 24}, false, "S3 nesne listesi gibi görünmüyor")
}
