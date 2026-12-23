package check

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// SAĞLAM-1: her uca `{}` dönen sahte sunucu "çalışıyor" sayılmamalı.
func TestBosNesneCalisiyorDegil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	u := srv.URL
	cases := []struct {
		kind, cfg string
	}{
		{"argocd", `{"url":"` + u + `","token":"x"}`},
		{"authentik", `{"url":"` + u + `","token":"x"}`},
		{"ovirt", `{"url":"` + u + `","username":"admin@internal","password":"x"}`},
		{"n8n", `{"url":"` + u + `"}`},
		{"n8n", `{"url":"` + u + `","api_key":"x"}`},
		{"rabbitmq", `{"url":"` + u + `","username":"g","password":"g"}`},
		{"vmalert", `{"url":"` + u + `"}`},
	}
	for _, c := range cases {
		ch, ok := Get(c.kind)
		if !ok {
			t.Fatalf("%s kayıtlı değil", c.kind)
		}
		raw, err := ch.Normalize([]byte(c.cfg))
		if err != nil {
			t.Fatalf("%s normalize: %v", c.kind, err)
		}
		r := ch.Check(context.Background(), raw)
		if r.Up {
			t.Errorf("%s: {} yanıtı çalışıyor sayıldı: %s", c.kind, r.Message)
		} else if !strings.Contains(r.Message, "beklenmeyen") && !strings.Contains(r.Message, "okunamadı") {
			t.Errorf("%s: ileti beklenmeyen yanıtı anlatmıyor: %s", c.kind, r.Message)
		}
	}
}
