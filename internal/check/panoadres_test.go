package check

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPanoAdresi(t *testing.T) {
	for _, c := range []struct{ tur, in, want string }{
		{"prom_targets", "http://p:9090/targets", "http://p:9090"},
		{"prom_targets", "http://p:9090/query?g0.expr=up&g0.tab=1", "http://p:9090"},
		{"prom_targets", "https://x/prometheus/targets?search=", "https://x/prometheus"},
		{"prom_targets", "http://targets", "http://targets"},
		{"prom_targets", "http://p/mytargets", "http://p/mytargets"},
		{"qdrant", "http://q:6333/dashboard#/collections", "http://q:6333"},
		{"qdrant", "http://q:6333/dashboard/", "http://q:6333"},
		{"qdrant", "http://dashboard", "http://dashboard"},
		{"gotify", "https://x/g/#/messages/3", "https://x/g"},
		{"transmission", "http://n:9091/transmission/web/#files", "http://n:9091/transmission/rpc"},
		{"transmission", "http://n:9091/transmission/web/index.html", "http://n:9091/transmission/rpc"},
		{"portainer", "https://p:9443/#!/1/docker/dashboard", "https://p:9443"},
		{"portainer", "https://x/portainer/#!/home", "https://x/portainer"},
		{"netdata", "http://n:19999/v3/#metrics", "http://n:19999"},
		{"netdata", "http://n:19999/api/v3", "http://n:19999"},
		{"netdata", "https://x/host/a/api/v1/", "https://x/host/a"},
		{"qbittorrent", "http://q:8080/#/transfers", "http://q:8080"},
		{"npm", "http://m:81/nginx/proxy", "http://m:81"},
		{"npm", "http://m:81/nginx/certificates", "http://m:81"},
		{"npm", "http://m:81/api/", "http://m:81"},
		{"technitium", "http://d:5380/#dashboard", "http://d:5380"},
		{"technitium", "http://d:5380/index.html", "http://d:5380"},
	} {
		cfg := map[string]any{"url": c.in}
		if c.tur == "technitium" {
			cfg["token"] = "a"
		}
		if c.tur == "npm" {
			cfg["email"], cfg["password"] = "a@b.c", "p"
		}
		raw, _ := json.Marshal(cfg)
		ch, ok := Get(c.tur)
		if !ok {
			t.Fatalf("%s kayıtlı değil", c.tur)
		}
		out, err := ch.Normalize(raw)
		if err != nil {
			t.Errorf("%s %s: %v", c.tur, c.in, err)
			continue
		}
		var got struct {
			URL string `json:"url"`
		}
		json.Unmarshal(out, &got)
		if got.URL != c.want {
			t.Errorf("%s %s: %s, beklenen %s", c.tur, c.in, got.URL, c.want)
		}
	}
	if ok, m := transmissionVerdict(TransmissionConfig{}, "4.1.5 (004527f8d1)", nil); !ok || !strings.Contains(m, "(Transmission 4.1.5)") {
		t.Errorf("sürüm: %q", m)
	}
}
