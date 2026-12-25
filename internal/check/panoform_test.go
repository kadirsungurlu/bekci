package check

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Sunucu pano adresini köke indirse de web formu kendi deseniyle önce reddederse
// kullanıcı bundan yararlanamaz: "#" ve "?" taşıyan adresler formdan da geçmeli.
func TestPanoAdresiFormDeseni(t *testing.T) {
	b, err := os.ReadFile("../../web/src/lib/monitorTypes.ts")
	if err != nil {
		t.Skip("web kaynağı yok")
	}
	src := string(b)
	for tur, adres := range map[string]string{
		"gitlab":          "https://a/admin/runners?status=online#b",
		"gitlab_runners":  "https://a/groups/ekip/-/runners?status=online#b",
		"artifactory":     "https://a/ui/repos/tree/General/depo?projectKey=x#b",
		"unifi":           "https://u:8443/manage/default/dashboard?a=1#b",
		"wazuh":           "https://w/app/login?nextUrl=%2Fapp%2Fwz-home#a",
		"vllm":            "http://a:8000/v1/models?x=1",
		"tgi":             "http://a:8080/docs/#/x",
		"plesk":           "https://a:8443/admin/server/services?x=1",
		"doris":           "http://d:8030/System?path=/frontends#a",
		"truenas":         "https://a/ui/storage?x=1#t",
		"opnsense":        "https://a/ui/core/dashboard?x=1#t",
		"mailcow":         "https://a/admin/dashboard?x=1#t",
		"awx":             "https://a/#/jobs/playbook/12/output?job_event__type=x",
		"arr":             "http://s:8989/login?returnUrl=%2Fsystem",
		"bazarr":          "http://b:6767/settings/general#a",
		"beszel":          "https://b/_/#/collections?collection=x",
		"centrifugo":      "http://c:8000/#/status",
		"changedetection": "http://c:5000/edit/ab-cd#general",
		"couchbase":       "http://c:8091/ui/index.html#/overview/stats",
		"checkmk":         "http://c/cmk/check_mk/index.py?start_url=%2Fcmk%2Fcheck_mk%2Fdashboard.py",
		"librenms":        "http://n/devices/state=down#a",
		"graylog":         "http://g:9000/search?q=x&rangetype=relative#a",
		"immich":          "http://a:2283/admin/queues?x=1#a",
		"openwrt":         "http://192.168.1.1/cgi-bin/luci/admin/network?x=1#tab",
		"frigate":         "http://f:5000/review?severity=alert#onkapi",
		"jitsi":           "http://j:8080/colibri/stats?x=1",
		"plex":            "http://m:32400/web/index.html#!/settings/server/abc",
		"langfuse":        "http://a:3000/project/abc/traces?x=1",
		"airflow":         "http://a:8080/dags/ornek/runs?state=failed",
		"nifi":            "https://n:8443/nifi/#/process-groups/root",
		"plausible":       "https://p.ornek.com/ornek.com?period=day",
		"milvus":          "http://m:9091/webui/collections",
		"harbor":          "https://h.ornek.com/harbor/projects/1/repositories?page=2",
		"hdfs":            "http://n:9870/dfshealth.html#tab-overview",
		"yarn":            "http://r:8088/ui2/#/cluster-overview",
		"nexus":           "http://n:8081/#browse/browse:maven-releases",
		"patroni":         "http://p:8008/cluster",
		"couchdb":         "http://c:5984/_utils/#/_all_dbs",
		"deluge":          "http://d:8112/#",
		"duplicati":       "http://d:8200/ngax/index.html#/home",
		"emqx":            "http://e:18083/#/dashboard/overview",
		"gatus":           "https://x/gatus/suites/a_b?x=1",
		"glances":         "http://g:61208/#/",
		"gotify":          "https://x/g/#/messages/3",
		"healthchecks":    "https://h/projects/ab/checks/?tag=x",
		"headscale":       "https://h/web/devices.html?a=1#b",
		"jellyfin":        "https://m.ornek.com/web/#/home",
		"kuma_status":     "http://k:3001/dashboard/1#a",
		"openmediavault":  "http://nas.local/#/dashboard",
		"coolify":         "https://coolify.ornek.com/project/a/environment/b/application/c?x=1#d",
		"coolify_deploy":  "https://coolify.ornek.com/settings/advanced?x=1#d",
		"octopus":         "https://o/app#/Spaces-1/infrastructure/machines?a=1",
		"xenorchestra":    "https://x/v5/#/home?p=1",
		"omada":           "https://o:8043/a00a71b5f53e4b44a4629d533dfeadfa/login?a=1#b",
		"hestia":          "https://h.ornek.com:8083/list/server/?a=1#b",
		"rancher":         "https://r.ornek.com/dashboard/c/local/explorer?a=1#b",
		"supabase":        "http://10.0.0.5:8000/project/default/editor?schema=public",
		"zammad":          "https://destek.ornek.com/api/v1/monitoring/health_check?token=a#b",
		"dokploy_deploy":  "https://dp.ornek.com/project/a?environmentId=b&service=c#d",
		"netbird":         "https://nb.ornek.com/peers?tab=a#b",
		"netdata":         "http://n:19999/v3/#metrics",
		"npm":             "http://m:81/nginx/proxy#a",
		"nzbget":          "http://n:6789/index.html#history",
		"pocketbase":      "http://p:8090/_/#/collections?collection=x",
		"portainer":       "https://p:9443/#!/1/docker/dashboard",
		"prom_targets":    "http://p:9090/query?g0.expr=up&g0.tab=1",
		"qbittorrent":     "http://q:8080/#/transfers",
		"qdrant":          "http://q:6333/dashboard#/collections",
		"sabnzbd":         "http://s:8080/config/general/#a",
		"seaweedfs":       "http://s:9333/ui/index.html#a",
		"fluentd":         "http://f:24220/api/plugins.json?debug=1",
		"kopia":           "https://k:51515/snapshots/dir/abc?x=1#a",
		"cockroach":       "https://c:8080/#/overview/list",
		"directus":        "http://d:8055/admin/content/x?a=1#b",
		"hasura":          "http://h:8080/console/api/api-explorer?a=1",
		"manticore":       "http://m:9308/sql?mode=raw",
		"arangodb":        "http://a:8529/_db/_system/_admin/aardvark/index.html#login",
		"bookstack":       "https://w/search?term=a#b",
		"dgraph":          "http://d:8080/health?all",
		"quickwit":        "http://q:7280/ui/search?index_id=a",
		"tyk":             "http://t:8080/hello?a=1",
		"coder":           "https://c/workspaces?filter=a#b",
		"emby":            "http://e:8096/web/index.html#!/home",
		"flaresolverr":    "http://f:8191/v1?a=1",
		"litellm":         "http://l:4000/ui/?page=models",
		"rundeck":         "http://r:4440/menu/home?a=1#b",
		"paperless":       "http://p:8000/documents?a=1#b",
		"gotenberg":       "http://g:3000/health?a=1",
		"speedtest":       "http://s:8080/admin/results?page=2#a",
		"traccar":         "http://t:8082/login?a=1#b",
		"kratos":          "http://k:4434/admin/identities?page_size=1",
		"redpanda":        "http://r:9644/v1/cluster/health_overview?a=1",
		"unleash":         "http://u:4242/projects/default?tab=a#b",
		"synapse":         "https://m/_matrix/static/?a=1#b",
		"watchtower":      "http://w:8080/v1/update?image=a/b#c",
		"scrutiny":        "http://s:8080/web/device/0x5000c500?a=1#b",
		"tempo":           "http://t:3200/status/services#a",
		"weaviate":        "http://w:8080/v1/nodes?output=verbose",
		"nomad":           "http://n:4646/ui/jobs?status=running#x",
		"listmonk":        "http://l:9000/admin/lists?page=1",
		"openfga":         "http://o:3000/playground?a=1#b",
		"solr":            "http://s:8983/solr/#/~cores",
		"technitium":      "http://d:5380/#dashboard",
		"traefik":         "http://t:8080/dashboard/#/http/routers",
		"transmission":    "http://n:9091/transmission/web/#files",
		"wordpress":       "https://x/blog/wp-admin/options-general.php?page=a",
	} {
		i := strings.Index(src, `"monitorTypes.f.`+tur+`.urlMsg"`)
		if i < 0 {
			t.Errorf("%s: formda adres alanı yok", tur)
			continue
		}
		j := strings.LastIndex(src[:i], "pattern: /")
		if j < 0 || i-j > 300 {
			t.Errorf("%s: adres deseni bulunamadı", tur)
			continue
		}
		p, _, _ := strings.Cut(src[j+len("pattern: /"):], "/i,\n")
		re, err := regexp.Compile("(?i)" + p)
		if err != nil {
			t.Errorf("%s: %v", tur, err)
			continue
		}
		if !re.MatchString(adres) {
			t.Errorf("%s: form %q adresini reddediyor", tur, adres)
		}
		if re.MatchString("http://a:b@x/") {
			t.Errorf("%s: form adreste parola kabul ediyor", tur)
		}
	}
}
