package check

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// SAĞLAM-2: kayıtlı her türe sahte sunucudan anlamsız yanıtlar verilir; hiçbiri
// "çalışıyor" dememeli. Yeni tür kayda girince kendiliğinden kapsanır.
var anlamsizGovdeler = []struct{ ad, ctype, body string }{
	{"bos-nesne", "application/json", `{}`},
	{"bos-dizi", "application/json", `[]`},
	{"bos-govde", "application/json", ``},
	{"html-giris", "text/html; charset=utf-8", `<!doctype html><html><head><title>Giriş</title></head><body><form action="/login"><input name="password" type="password"></form></body></html>`},
	{"hata-nesnesi", "application/json", `{"error":"x"}`},
}

func turDenemeAyari(u, host, port string) map[string]any {
	return map[string]any{
		"url": u, "api_url": u, "endpoint": u, "base_url": u, "server": u,
		"host": host, "hostname": host, "port": port, "address": host + ":" + port,
		"token": "x", "api_key": "x", "api_token": "x", "key": "x", "secret": "x",
		"username": "x", "user": "x", "password": "x",
		"access_key": "AKIAIOSFODNN7EXAMPLE", "secret_key": "gizli", "region": "eu-west-1",
	}
}

func TestTumTurlerAnlamsizYanit(t *testing.T) {
	var mu sync.Mutex
	cur := anlamsizGovdeler[0]
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		b := cur
		mu.Unlock()
		w.Header().Set("Content-Type", b.ctype)
		w.Write([]byte(b.body))
	}))
	defer srv.Close()
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	var normHata []string
	sonuc := map[string][]string{}
	for _, b := range anlamsizGovdeler {
		mu.Lock()
		cur = b
		mu.Unlock()
		for _, ty := range Types() {
			if _, ok := tumTurIstisna[ty]; ok {
				continue
			}
			c, _ := Get(ty)
			n, err := turNormalize(c, turDenemeAyari(srv.URL, host, port))
			if err != nil {
				if b.ad == "bos-nesne" {
					normHata = append(normHata, ty+": "+err.Error())
					if !tumTurKapsamDisi[ty] {
						t.Errorf("%s ortak ayarla kurulamadı, test kapsamı dışında kaldı (tumTurKapsamDisi ya da turDenemeAyari): %v", ty, err)
					}
				}
				continue
			}
			if b.ad == "bos-nesne" && tumTurKapsamDisi[ty] {
				t.Errorf("%s artık ortak ayarla kuruluyor: tumTurKapsamDisi listesinden çıkarın", ty)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			r := c.Check(ctx, n)
			cancel()
			if r.Up {
				sonuc[ty] = append(sonuc[ty], b.ad+" -> "+r.Message)
			}
		}
	}
	turler := make([]string, 0, len(sonuc))
	for k := range sonuc {
		turler = append(turler, k)
	}
	sort.Strings(turler)
	if os.Getenv("BEKCI_TUR_RAPOR") != "" {
		f, _ := os.Create(os.Getenv("BEKCI_TUR_RAPOR"))
		for _, k := range turler {
			f.WriteString("UP " + k + " | " + strings.Join(sonuc[k], " ; ") + "\n")
		}
		for _, s := range normHata {
			f.WriteString("NORM " + s + "\n")
		}
		f.Close()
	}
	for _, k := range turler {
		t.Errorf("%s anlamsız yanıtı çalışıyor saydı: %s", k, strings.Join(sonuc[k], " ; "))
	}
}

// turNormalize bilinmeyen alanları ayıklayarak ayarı türe uydurur.
func turNormalize(c Checker, cfg map[string]any) (json.RawMessage, error) {
	for {
		raw, _ := json.Marshal(cfg)
		n, err := c.Normalize(raw)
		if err == nil {
			return n, nil
		}
		msg := err.Error()
		i := strings.Index(msg, `unknown field "`)
		if i < 0 {
			return nil, err
		}
		f := msg[i+len(`unknown field "`):]
		f = f[:strings.IndexByte(f, '"')]
		if _, ok := cfg[f]; !ok {
			return nil, err
		}
		delete(cfg, f)
	}
}

// Gövdeye bakması gerekmeyen türler (bağlantı ya da durum kodu yeterli).
// Yalnız durum koduna bakan sağlık uçlarının HTML sayfa koruması
// TestHealthHTMLPageIsDown'da ayrıca denenir.
var tumTurIstisna = map[string]string{
	"http":         "durum kodu ve isteğe bağlı anahtar sözcük; gövde kuralı kullanıcının",
	"incoming":     "gelen uyarı; kendisi istek atmaz",
	"ping":         "ICMP; HTTP gövdesi yok",
	"apisix":       "control API boş listeyi {} ya da [] döner (Lua cjson); gerçek yanıt",
	"arr":          "/api/v3/health [] = sorun yok; gerçek yanıt",
	"glances":      "/api/4/alert [] = süren uyarı yok; gerçek yanıt",
	"netbird":      "eş listesi []; 0 eş gerçek durum",
	"truenas":      "havuz listesi []; 0 havuz gerçek durum",
	"xenorchestra": "ana makine listesi []; gerçek durum",
	"coolify":      "uygulama listesi []; 0 uygulama gerçek durum",
	"cockroach":    "/health?ready=1 yalnız durum kodu (gövde boş)",
	"jitsi":        "/about/health yalnız durum kodu (gövde boş)",
	"minio":        "/minio/health/cluster yalnız durum kodu ve başlık",
	"pinot":        "/health yalnız durum kodu",
	"quickwit":     "/health/readyz yalnız durum kodu",
	"tgi":          "/health yalnız durum kodu (gövde boş)",
	"triton":       "/v2/health/ready yalnız durum kodu (gövde boş)",
	"vllm":         "/health yalnız durum kodu (gövde boş)",
}

// Ortak deneme ayarıyla kurulamayan türler (kaynak kimliği, özel biçim vb.):
// SAĞLAM-2b her birine tür ayarı ekleyip listeden çıkaracak. Yeni tür buraya
// EKLENMEZ: ortak ayarla kurulmalı ya da tür ayarı verilmeli.
var tumTurKapsamDisi = map[string]bool{
	"amplify_job":          true,
	"appveyor_build":       true,
	"arangodb":             true,
	"argo_workflows":       true,
	"aws_acm":              true,
	"aws_apprunner":        true,
	"aws_autoscaling":      true,
	"aws_batch":            true,
	"aws_beanstalk":        true,
	"aws_cloudformation":   true,
	"aws_cloudwatch":       true,
	"aws_codebuild":        true,
	"aws_codedeploy":       true,
	"aws_codepipeline":     true,
	"aws_datasync":         true,
	"aws_dms":              true,
	"aws_dynamodb":         true,
	"aws_ecs":              true,
	"aws_efs":              true,
	"aws_eks":              true,
	"aws_elb_targets":      true,
	"aws_emr":              true,
	"aws_firehose":         true,
	"aws_fsx":              true,
	"aws_glue":             true,
	"aws_kms":              true,
	"aws_lambda":           true,
	"aws_mq":               true,
	"aws_msk":              true,
	"aws_mwaa":             true,
	"aws_network_firewall": true,
	"aws_redshift":         true,
	"aws_route53_health":   true,
	"aws_sagemaker":        true,
	"aws_secrets":          true,
	"aws_sqs":              true,
	"aws_stepfunctions":    true,
	"aws_storage_gateway":  true,
	"aws_transfer":         true,
	"aws_workspaces":       true,
	"azure_agents":         true,
	"azure_pipeline":       true,
	"bamboo_build":         true,
	"beanstalkd":           true,
	"bitbucket_pipeline":   true,
	"bitrise_build":        true,
	"buddy_pipeline":       true,
	"buildkite_agents":     true,
	"buildkite_build":      true,
	"cfpages_deploy":       true,
	"checkmk":              true,
	"circleci_pipeline":    true,
	"clamav":               true,
	"codemagic_build":      true,
	"concourse_job":        true,
	"coolify_deploy":       true,
	"ct":                   true,
	"dns":                  true,
	"doapp_deploy":         true,
	"docker":               true,
	"dokploy_deploy":       true,
	"drone_build":          true,
	"elasticsearch":        true,
	"flyio_machines":       true,
	"ftp":                  true,
	"gameserver":           true,
	"gcp_cloudbuild":       true,
	"gcp_cloudrun":         true,
	"gearman":              true,
	"gitea_actions":        true,
	"github_queue":         true,
	"github_runners":       true,
	"github_workflow":      true,
	"gitlab_pipeline":      true,
	"gitlab_runners":       true,
	"gocd_pipeline":        true,
	"group":                true,
	"grpc":                 true,
	"harness_pipeline":     true,
	"heroku_release":       true,
	"http_steps":           true,
	"imap":                 true,
	"jenkins_job":          true,
	"kafka":                true,
	"koyeb_deploy":         true,
	"kuma_status":          true,
	"ldap":                 true,
	"listmonk":             true,
	"mailauth":             true,
	"mailrt":               true,
	"memcached":            true,
	"mongodb":              true,
	"mosquitto":            true,
	"mqtt":                 true,
	"mssql":                true,
	"mysql":                true,
	"netlify_deploy":       true,
	"nifi":                 true,
	"northflank_build":     true,
	"npm":                  true,
	"ntp":                  true,
	"omada":                true,
	"openvpn":              true,
	"pbs":                  true,
	"pgbouncer":            true,
	"pgpool":               true,
	"pop3":                 true,
	"postgres":             true,
	"prom_targets":         true,
	"proxmox":              true,
	"proxysql":             true,
	"radius":               true,
	"railway_deploy":       true,
	"rbl":                  true,
	"redis":                true,
	"render_deploy":        true,
	"s3":                   true,
	"scalingo_deploy":      true,
	"semaphore_pipeline":   true,
	"sftp":                 true,
	"sip":                  true,
	"smtp":                 true,
	"snds":                 true,
	"snmp":                 true,
	"spinnaker_pipeline":   true,
	"ssh":                  true,
	"supabase":             true,
	"tcp":                  true,
	"teamcity_build":       true,
	"tlscert":              true,
	"travis_build":         true,
	"udp":                  true,
	"unbound":              true,
	"upsun_activity":       true,
	"vercel_deployment":    true,
	"websocket":            true,
	"woodpecker_pipeline":  true,
	"zeebe":                true,
	"zookeeper":            true,
}
