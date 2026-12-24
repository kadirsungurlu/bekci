package check

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Gerçek serviste (SAĞLAM-24) görülen yanıtlar.

// SABnzbd 5: yanlış anahtar ve tanınmayan alan adı düz metinli 403.
func TestSabnzbdDuzMetin403(t *testing.T) {
	body := "API Key Incorrect"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	cfg := map[string]any{"url": srv.URL, "api_key": "k"}
	gercekDene(t, "sabnzbd", cfg, false, "anahtarı reddedildi: API Key Incorrect")
	body = "Access denied - Hostname verification failed: https://sabnzbd.org/hostname-check"
	gercekDene(t, "sabnzbd", cfg, false, "host_whitelist")
	body = "Access denied"
	gercekDene(t, "sabnzbd", cfg, false, "yerel ağ erişim")
}

// NZBGet 26: indirme klasörü yoksa boş ve toplam disk 0 döner.
func TestNZBGetDiskBilinmiyor(t *testing.T) {
	sifir, var1 := int64(0), int64(1000)
	c := NZBGetConfig{WindowH: 24, MinFreeMB: 10}
	up, m := nzbgetVerdict(c, "26.3", nzbStatus{TotalDiskSpaceMB: &sifir}, nil, time.Now())
	if up || !strings.Contains(m, "DestDir") {
		t.Errorf("%v %q", up, m)
	}
	assertEnglish(t, m)
	if up, m = nzbgetVerdict(c, "26.3", nzbStatus{TotalDiskSpaceMB: &var1}, nil, time.Now()); up || !strings.Contains(m, "boş disk 0 MB") {
		t.Errorf("dolu disk: %v %q", up, m)
	}
	c.MinFreeMB = 0
	if up, m = nzbgetVerdict(c, "26.3", nzbStatus{TotalDiskSpaceMB: &sifir}, nil, time.Now()); !up {
		t.Errorf("sınırsız: %q", m)
	}
}

// Deluge 2: sürüm daemon.get_version'da; bağlantı kopukluğunun iki sebebi ayrılır.
func TestDelugeSurumVeBaglanti(t *testing.T) {
	connected, host := true, "Online"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Method string }
		json.NewDecoder(r.Body).Decode(&q)
		out := map[string]any{"id": 1, "error": nil}
		switch q.Method {
		case "auth.login":
			out["result"] = true
		case "web.connected":
			out["result"] = connected
		case "web.get_hosts":
			out["result"] = [][]any{{"h1", "127.0.0.1", 58846, "localclient"}}
		case "web.get_host_status":
			out["result"] = []any{"h1", host, "2.2.0"}
		case "daemon.get_version":
			out["result"] = "2.2.0"
		case "core.get_torrents_status":
			out["result"] = map[string]any{}
		case "core.get_free_space":
			out["result"] = -1
		default:
			out["error"] = map[string]any{"message": "Unknown method", "code": 2}
		}
		json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	cfg := map[string]any{"url": srv.URL, "password": "p"}
	gercekDene(t, "deluge", cfg, true, "(Deluge 2.2.0)")
	cfg["min_free_mb"] = 1
	gercekDene(t, "deluge", cfg, false, "boş alan bilgisi vermedi")
	connected = false
	gercekDene(t, "deluge", cfg, false, "Connection Manager")
	host = "Offline"
	gercekDene(t, "deluge", cfg, false, "daemon'u çalışmıyor")
}

// Beszel: kullanıcıyla paylaşılmış sistem yoksa liste boş 200 döner.
func TestBeszelBosListe(t *testing.T) {
	up, m := beszelVerdict(BeszelConfig{}, 200, []byte(`{"items":[],"page":1,"totalItems":0}`))
	if up || !strings.Contains(m, "gördüğü sistem yok") {
		t.Errorf("%v %q", up, m)
	}
	assertEnglish(t, m)
}
