package check

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// availability kimliği denetlemez: yanlış parola ve bozuk JWT ayrı uçta yakalanır.
func TestSaglam31ArangoKimlik(t *testing.T) {
	kapali := false // kimlik doğrulaması kapalı sunucu
	kimlikKodu := 0
	jwt := "a." + base64.RawURLEncoding.EncodeToString([]byte(`{"preferred_username":"izle"}`)) + ".c"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, _ := r.BasicAuth()
		iyi := u == "izle" && p == "p1" || r.Header.Get("Authorization") == "bearer "+jwt
		sunucu := r.Header.Get("Authorization") == "bearer sunucu"
		switch {
		case r.URL.Path == "/_admin/server/availability":
			_, _ = w.Write([]byte(`{"error":false,"code":200,"mode":"default"}`))
		case kimlikKodu != 0:
			w.WriteHeader(kimlikKodu)
		case kapali && strings.HasPrefix(r.URL.Path, "/_api/user/"):
			w.WriteHeader(404)
		case r.URL.Path == "/_api/user/izle" && iyi, r.URL.Path == "/_api/version" && sunucu:
			_, _ = w.Write([]byte(`{}`))
		default: // _system erişimi olmayan kullanıcı /_api/version'da da 401 alır
			w.WriteHeader(401)
		}
	}))
	defer srv.Close()
	bak := func(ek map[string]any, up bool, parca string) {
		t.Helper()
		cfg := map[string]any{"url": srv.URL}
		for k, v := range ek {
			cfg[k] = v
		}
		if r := check29(t, "arangodb", cfg); r.Up != up || !strings.Contains(r.Message, parca) {
			t.Errorf("%v: up=%v %q, beklenen %v %q", ek, r.Up, r.Message, up, parca)
		}
	}
	dogru := map[string]any{"username": "izle", "password": "p1"}
	yanlis := map[string]any{"username": "izle", "password": "x"}
	bak(nil, true, "hizmet veriyor")
	bak(dogru, true, "hizmet veriyor")
	bak(yanlis, false, "401")
	bak(map[string]any{"token": jwt}, true, "hizmet veriyor")
	bak(map[string]any{"token": "sunucu"}, true, "hizmet veriyor")
	bak(map[string]any{"token": "x.y.z"}, false, "401")
	kapali = true
	bak(yanlis, true, "hizmet veriyor")
	kimlikKodu = 503
	bak(dogru, false, "503")
}

// Veritabanı kapalıyken BookStack durum ucu {"message":"Server Error"} döner.
func TestSaglam31BookstackVeritabani(t *testing.T) {
	code, body := 500, `{"message": "Server Error"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	bak := func(parca string) {
		t.Helper()
		if r := check29(t, "bookstack", map[string]any{"url": srv.URL}); r.Up || !strings.Contains(r.Message, parca) {
			t.Errorf("%d %s: up=%v %q, beklenen %q", code, body, r.Up, r.Message, parca)
		}
	}
	bak("veritabanına ulaşamıyor")
	body = "<html>500</html>"
	bak("veritabanına ulaşamıyor")
	body = `{"database":true,"cache":false,"session":true}`
	bak("cache")
	code, body = 200, `{"message":"ok"}`
	bak("BookStack değil")
}

// Yeniden başlayan düğümün eski kuşağı dead_nodes'ta kalır; hazır olan ölü sayılmaz.
func TestSaglam31QuickwitYenidenBaslama(t *testing.T) {
	var cl quickwitCluster
	if err := json.Unmarshal([]byte(`{"ready_nodes":[{"node_id":"qw1"},{"node_id":"qw2"}],"live_nodes":[],"dead_nodes":[{"node_id":"qw2"},{"node_id":"qw2"}]}`), &cl); err != nil {
		t.Fatal(err)
	}
	if r := quickwitClusterVerdict(QuickwitConfig{}, cl, 1); !r.Up {
		t.Errorf("yeniden başlayan düğüm ölü sayıldı: %q", r.Message)
	}
	if err := json.Unmarshal([]byte(`{"ready_nodes":["qw1"],"dead_nodes":["qw2","qw2"]}`), &cl); err != nil {
		t.Fatal(err)
	}
	cl.ReadyNodes = &quickwitNodes{"qw1"}
	if r := quickwitClusterVerdict(QuickwitConfig{MaxDeadNodes: 1}, cl, 1); !r.Up {
		t.Errorf("aynı düğüm iki kez sayıldı: %q", r.Message)
	}
	if r := quickwitClusterVerdict(QuickwitConfig{}, cl, 1); r.Up {
		t.Error("ölü düğüm görülmedi")
	}
}
