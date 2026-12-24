package check

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Gerçek serviste (SAĞLAM-25) görülen davranışlar.

// Anahtarsız Centrifugo'da düğüm ve istemci sınırı sınanamaz: kaydedilmez,
// eski kayıt da yeşil kalmaz. Form varsayılanı min_nodes 1 serbesttir.
func TestCentrifugoSinirAnahtarIster(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("{}"))
	}))
	defer srv.Close()
	ch, _ := Get("centrifugo")
	for _, k := range []string{"min_nodes", "max_clients"} {
		raw, _ := json.Marshal(map[string]any{"url": srv.URL, k: 2})
		if _, err := ch.Normalize(raw); err == nil || err.Error() != centrifugoNoKey {
			t.Errorf("%s: %v", k, err)
		}
		if r := ch.Check(t.Context(), raw); r.Up || r.Message != centrifugoNoKey {
			t.Errorf("%s: %+v", k, r)
		}
	}
	assertEnglish(t, centrifugoNoKey)
	gercekDene(t, "centrifugo", map[string]any{"url": srv.URL, "min_nodes": 1}, true, "sağlıklı")
}

// SeaweedFS 4.59: çoğunluk kaybolunca birkaç saniye eski lider yazar, sonra
// Leader alanı hiç dönmez.
func TestSeaweedCogunlukYok(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cluster/status" {
			w.Write([]byte(`{"Peers":["sw2:9333.19333","sw3:9333.19333"]}`))
			return
		}
		w.Write([]byte(`{"Topology":{"Max":0,"Free":0,"DataCenters":null,"Layouts":null},"Version":"30GB 4.59"}`))
	}))
	defer srv.Close()
	gercekDene(t, "seaweedfs", map[string]any{"url": srv.URL}, false, "lider seçilmemiş")
}
