package check

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPanoAdresi(t *testing.T) {
	for _, c := range []struct{ tur, in, want string }{
		{"prom_targets", "http://p:9090/targets", "http://p:9090"},
		{"beszel", "https://b/system/ab12cd", "https://b"},
		{"beszel", "https://x/beszel/_/#/collections?collection=x", "https://x/beszel"},
		{"beszel", "https://b/settings/general?a=1", "https://b"},
		{"sabnzbd", "http://s:8080/config/general/", "http://s:8080"},
		{"sabnzbd", "http://s:8080/sabnzbd/#queue", "http://s:8080/sabnzbd"},
		{"sabnzbd", "http://s:8080/sabnzbd/api?mode=queue", "http://s:8080/sabnzbd"},
		{"nzbget", "http://n:6789/index.html#history", "http://n:6789/jsonrpc"},
		{"nzbget", "https://x/nzb/#settings", "https://x/nzb/jsonrpc"},
		{"deluge", "http://d:8112/#", "http://d:8112/json"},
		{"deluge", "https://x/deluge/json", "https://x/deluge/json"},
		{"pocketbase", "http://p:8090/_/#/collections?collection=x&filter=", "http://p:8090"},
		{"pocketbase", "https://x/pb/_/", "https://x/pb"},
		{"centrifugo", "http://c:8000/#/status", "http://c:8000"},
		{"headscale", "https://h/web/devices.html", "https://h"},
		{"headscale", "https://h/admin/machines?a=1", "https://h"},
		{"headscale", "https://h/hs/api/v1/node", "https://h/hs"},
		{"seaweedfs", "http://s:9333/ui/index.html", "http://s:9333"},
		{"seaweedfs", "http://s:9333/#a", "http://s:9333"},
		{"fluentd", "http://f:24220/api/plugins.json?debug=1", "http://f:24220"},
		{"synapse", "https://m/_matrix/static/", "https://m"},
		{"synapse", "https://x/s/_synapse/admin/v1/federation/destinations?limit=5#a", "https://x/s"},
		{"synapse", "http://m:8008/health", "http://m:8008"},
		{"kopia", "https://k:51515/snapshots/dir/abc?x=1", "https://k:51515"},
		{"kopia", "https://k:51515/api/v1/sources", "https://k:51515"},
		{"cockroach", "https://c:8080/#/overview/list", "https://c:8080"},
		{"cockroach", "https://x/crdb/health?ready=1", "https://x/crdb"},
		{"hasura", "http://h:8080/console/data/default?a=1", "http://h:8080"},
		{"hasura", "https://x/hasura/v1/graphql", "https://x/hasura"},
		{"directus", "http://d:8055/admin/content/x?a=1", "http://d:8055"},
		{"directus", "https://x/cms/server/health", "https://x/cms"},
		{"manticore", "http://m:9308/sql?mode=raw", "http://m:9308"},
		{"traccar", "http://t:8082/settings/devices", "http://t:8082"},
		{"traccar", "https://x/gps/api/server", "https://x/gps"},
		{"arangodb", "http://a:8529/_db/_system/_admin/aardvark/index.html#login", "http://a:8529"},
		{"arangodb", "https://x/arango/_admin/server/availability", "https://x/arango"},
		{"bookstack", "https://w/books/el-kitabi/page/giris?a=1#b", "https://w"},
		{"bookstack", "https://x/wiki/login", "https://x/wiki"},
		{"dgraph", "http://d:8080/health?all", "http://d:8080"},
		{"quickwit", "http://q:7280/ui/search?index_id=a", "http://q:7280"},
		{"quickwit", "https://x/qw/api/v1/cluster", "https://x/qw"},
		{"tyk", "http://t:8080/hello", "http://t:8080"},
		{"coder", "https://c/workspaces?filter=owner:me#a", "https://c"},
		{"coder", "https://x/kod/api/v2/debug/health", "https://x/kod"},
		{"emby", "http://e:8096/web/index.html#!/home", "http://e:8096"},
		{"emby", "https://x/medya/emby/web/index.html?a=1", "https://x/medya"},
		{"flaresolverr", "http://f:8191/v1?a=1#b", "http://f:8191"},
		{"litellm", "http://l:4000/ui/?page=models#a", "http://l:4000"},
		{"litellm", "https://x/ai/health/readiness", "https://x/ai"},
		{"rundeck", "http://r:4440/project/a/jobs?x=1", "http://r:4440"},
		{"rundeck", "https://x/rd/menu/home", "https://x/rd"},
		{"paperless", "http://p:8000/documents/12/details?a=1#b", "http://p:8000"},
		{"paperless", "https://x/belge/api/status/", "https://x/belge"},
		{"gotenberg", "https://x/pdf/version?a=1#b", "https://x/pdf"},
		{"speedtest", "http://s:8080/admin/results?page=2", "http://s:8080"},
		{"speedtest", "https://x/hiz/api/v1/results/latest", "https://x/hiz"},
		{"kratos", "http://k:4434/admin/health/ready", "http://k:4434/admin"},
		{"kratos", "https://x/kimlik/version", "https://x/kimlik"},
		{"redpanda", "http://r:9644/v1/cluster/health_overview", "http://r:9644"},
		{"unleash", "http://u:4242/projects/default?tab=a#b", "http://u:4242"},
		{"unleash", "https://x/unleash/login", "https://x/unleash"},
		{"watchtower", "http://w:8080/v1/update?image=a/b", "http://w:8080/v1/metrics"},
		{"watchtower", "https://x/wt/v1/metrics#a", "https://x/wt/v1/metrics"},
		{"watchtower", "http://w:8080/#a", "http://w:8080/v1/metrics"},
		{"fluentd", "https://x/fl/api/config.json", "https://x/fl"},
		{"scrutiny", "http://s:8080/web/dashboard", "http://s:8080"},
		{"scrutiny", "https://x/disk/web/device/0x5000c500?a=1#b", "https://x/disk"},
		{"scrutiny", "http://s:8080/api/summary", "http://s:8080"},
		{"tempo", "http://t:3200/status/services", "http://t:3200"},
		{"tempo", "https://x/tempo/ready", "https://x/tempo"},
		{"weaviate", "http://w:8080/v1/nodes?output=verbose", "http://w:8080"},
		{"nomad", "http://n:4646/ui/jobs?status=running#x", "http://n:4646"},
		{"nomad", "http://n:4646/v1/nodes", "http://n:4646"},
		{"listmonk", "http://l:9000/admin/lists?page=1", "http://l:9000"},
		{"listmonk", "https://x/lm/subscription/form", "https://x/lm"},
		{"openfga", "http://o:3000/playground", "http://o:3000"},
		{"openfga", "https://x/fga/healthz", "https://x/fga"},
		{"bazarr", "http://b:6767/system/status", "http://b:6767"},
		{"bazarr", "https://x/bazarr/settings/general?a=1", "https://x/bazarr"},
		{"glances", "http://g:61208/#/", "http://g:61208"},
		{"glances", "https://x/glances/api/5/", "https://x/glances"},
		{"glances", "http://g:61208/api/4", "http://g:61208"},
		{"changedetection", "http://c:5000/edit/ab-cd#general", "http://c:5000"},
		{"changedetection", "https://x/cd/api/v1/watch", "https://x/cd"},
		{"changedetection", "http://settings", "http://settings"},
		{"healthchecks", "https://h/projects/ab/checks/?tag=x", "https://h"},
		{"healthchecks", "https://x/hc/api/v3/checks/", "https://x/hc"},
		{"healthchecks", "https://x/hc/checks/ab/details/", "https://x/hc"},
		{"emqx", "http://e:18083/#/dashboard/overview", "http://e:18083"},
		{"emqx", "http://e:18083/api-docs/index.html", "http://e:18083"},
		{"emqx", "https://x/emqx/api/v5/nodes", "https://x/emqx"},
		{"duplicati", "http://d:8200/ngclient/backup/1", "http://d:8200"},
		{"duplicati", "http://d:8200/ngax/index.html#/home", "http://d:8200"},
		{"duplicati", "https://x/dup/login.html", "https://x/dup"},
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
		{"gatus", "http://g:8080/endpoints/web_iyi", "http://g:8080"},
		{"gatus", "https://x/gatus/suites/a_b?x=1", "https://x/gatus"},
		{"gatus", "http://endpoints/", "http://endpoints"},
		{"wordpress", "https://x/blog/wp-admin/options-general.php?page=a", "https://x/blog"},
		{"wordpress", "https://x/wp-login.php", "https://x"},
		{"wordpress", "https://x/blog/wp-json/", "https://x/blog"},
		{"wordpress", "https://x/my-wp-admin", "https://x/my-wp-admin"},
		{"arr", "http://s:8989/system/status", "http://s:8989"},
		{"arr", "https://x/sonarr/settings/general", "https://x/sonarr"},
		{"arr", "http://s:8989/login?returnUrl=%2Fsystem", "http://s:8989"},
		{"kuma_status", "http://k:3001/dashboard/1", "http://k:3001"},
		{"kuma_status", "http://k:3001/manage-status-page", "http://k:3001"},
	} {
		cfg := map[string]any{"url": c.in}
		if c.tur == "technitium" {
			cfg["token"] = "a"
		}
		if c.tur == "arr" {
			cfg["app"], cfg["api_key"] = "sonarr", "k"
		}
		if c.tur == "kuma_status" {
			cfg["slug"] = "a"
		}
		if c.tur == "npm" {
			cfg["email"], cfg["password"] = "a@b.c", "p"
		}
		if c.tur == "watchtower" || c.tur == "traccar" || c.tur == "paperless" || c.tur == "speedtest" || c.tur == "coder" || c.tur == "rundeck" {
			cfg["token"] = "a"
		}
		switch c.tur {
		case "changedetection", "healthchecks", "sabnzbd", "bazarr", "headscale":
			cfg["api_key"] = "k"
		case "beszel", "nzbget", "deluge":
			cfg["password"] = "p"
			if c.tur != "deluge" {
				cfg["username"] = "a"
			}
		case "emqx":
			cfg["api_key"], cfg["secret_key"] = "k", "s"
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
