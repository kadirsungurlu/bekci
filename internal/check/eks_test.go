package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestEKSFromRef(t *testing.T) {
	for _, tc := range []struct{ in, name, region string }{
		{"arn:aws:eks:eu-central-1:123456789012:cluster/uretim", "uretim", "eu-central-1"},
		{"https://eu-west-1.console.aws.amazon.com/eks/clusters/uretim?region=eu-west-1", "uretim", "eu-west-1"},
		{"https://console.aws.amazon.com/eks/home?region=us-east-1#/clusters/uretim/nodegroups/a", "uretim", "us-east-1"},
		{"https://us-east-2.console.aws.amazon.com/eks/clusters/uretim/nodegroups/a", "uretim", "us-east-2"},
	} {
		n, r, ok := eksFromRef(tc.in)
		if !ok || n != tc.name || r != tc.region {
			t.Fatalf("%s: %s %s %v", tc.in, n, r, ok)
		}
	}
	for _, bad := range []string{"arn:aws:ecs:eu-central-1:1:cluster/a", "https://example.com/eks/clusters/a", "arn:aws:eks:eu-central-1:1:nodegroup/a"} {
		if _, _, ok := eksFromRef(bad); ok {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}

func TestEKSNormalize(t *testing.T) {
	ch := eksChecker{}
	n, err := ch.Normalize(json.RawMessage(`{"cluster":"arn:aws:eks:eu-central-1:123456789012:cluster/uretim","nodegroups":" a, b ,a","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c EKSConfig
	json.Unmarshal(n, &c)
	if c.Cluster != "uretim" || c.Region != "eu-central-1" || c.Nodegroups != "a,b" {
		t.Fatalf("%+v", c)
	}
	for _, bad := range []string{
		`{"cluster":"uretim","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"cluster":"ure tim","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"cluster":"uretim","region":"eu-central-1","nodegroups":"a/b","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"cluster":"uretim","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("hata beklenirdi: %s", bad)
		}
	}
}

func TestEKSCheck(t *testing.T) {
	var cluster string
	groups := map[string]string{}
	list := `{"nodegroups":["a","b"]}`
	var paths []string
	h := func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/eks/aws4_request") {
			w.WriteHeader(400)
			return
		}
		switch p := r.URL.Path; {
		case p == "/clusters/uretim":
			if cluster == "" {
				w.Header().Set("X-Amzn-Errortype", "ResourceNotFoundException")
				w.WriteHeader(404)
				return
			}
			w.Write([]byte(cluster))
		case p == "/clusters/uretim/node-groups":
			if r.URL.Query().Get("maxResults") != "20" {
				w.WriteHeader(400)
				return
			}
			w.Write([]byte(list))
		case strings.HasPrefix(p, "/clusters/uretim/node-groups/"):
			g, ok := groups[strings.TrimPrefix(p, "/clusters/uretim/node-groups/")]
			if !ok {
				w.Header().Set("X-Amzn-Errortype", "ResourceNotFoundException")
				w.WriteHeader(404)
				return
			}
			w.Write([]byte(g))
		default:
			w.WriteHeader(404)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := eksChecker{}
	run := func(extra string) Result {
		paths = nil
		cfg := `{"cluster":"uretim","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	cl := func(st, health string) string {
		return `{"cluster":{"name":"uretim","status":"` + st + `","version":"1.31","health":` + health + `}}`
	}
	ng := func(name, st, health string) string {
		return `{"nodegroup":{"nodegroupName":"` + name + `","status":"` + st + `","health":` + health + `}}`
	}
	noIssue := `{"issues":[]}`

	cluster = cl("ACTIVE", noIssue)
	groups["a"] = ng("a", "ACTIVE", noIssue)
	groups["b"] = ng("b", "ACTIVE", noIssue)
	r := run("")
	if !r.Up || r.Message != "EKS: uretim kümesi etkin (Kubernetes 1.31), 2 düğüm grubu sağlıklı" {
		t.Fatalf("etkin: %+v", r)
	}
	if en(r) != "EKS: cluster uretim is active (Kubernetes 1.31), 2 node groups healthy" {
		t.Fatalf("en: %s", en(r))
	}

	groups["b"] = ng("b", "DEGRADED", `{"issues":[{"code":"AsgInstanceLaunchFailures","message":"Could not launch On-Demand Instances.\nmore","resourceIds":["asg"]},{"code":"Ec2LaunchTemplateNotFound","message":"x"}]}`)
	r = run("")
	if r.Up || r.Message != "EKS: b düğüm grubu DEGRADED durumunda (AsgInstanceLaunchFailures: Could not launch On-Demand Instances. (+1))" {
		t.Fatalf("bozuk: %+v", r)
	}
	if !strings.HasPrefix(en(r), "EKS: node group b is in state DEGRADED") {
		t.Fatalf("en: %s", en(r))
	}

	groups["b"] = ng("b", "DELETING", noIssue)
	if r = run(""); !r.Up || r.Message != "EKS: uretim kümesi etkin (Kubernetes 1.31), 1 düğüm grubu sağlıklı" {
		t.Fatalf("siliniyor (liste): %+v", r)
	}
	if r = run(`,"nodegroups":"b"`); r.Up || r.Message != "EKS: b düğüm grubu siliniyor" {
		t.Fatalf("siliniyor (adlı): %+v", r)
	}
	for _, p := range paths {
		if p == "/clusters/uretim/node-groups" {
			t.Fatalf("adlı grupta liste istenmemeli")
		}
	}
	if r = run(`,"nodegroups":"yok"`); r.Up || r.Message != "EKS: yok düğüm grubu bulunamadı" {
		t.Fatalf("bulunamadı: %+v", r)
	}

	groups["b"] = ng("b", "ACTIVE", `{"issues":[{"code":"NodeCreationFailure","message":"Instances failed to join"}]}`)
	if r = run(""); r.Up || r.Message != "EKS: b düğüm grubunda sağlık sorunu (NodeCreationFailure: Instances failed to join)" {
		t.Fatalf("etkin ama sorunlu: %+v", r)
	}

	list = `{"nodegroups":[]}`
	if r = run(""); !r.Up || r.Message != "EKS: uretim kümesi etkin (Kubernetes 1.31), yönetilen düğüm grubu yok" {
		t.Fatalf("grup yok: %+v", r)
	}
	list = `{"nodegroups":["a"],"nextToken":"t"}`
	if r = run(""); !r.Up || r.Message != "EKS: uretim kümesi etkin (Kubernetes 1.31), ilk 1 düğüm grubu sağlıklı" {
		t.Fatalf("sayfalı: %+v", r)
	}

	cluster = cl("ACTIVE", `{"issues":[{"code":"SubnetNotFound","message":"subnet-1 yok"}]}`)
	if r = run(""); r.Up || r.Message != "EKS: uretim kümesinde sağlık sorunu (SubnetNotFound: subnet-1 yok)" {
		t.Fatalf("küme sorunu: %+v", r)
	}
	cluster = cl("UPDATING", noIssue)
	if r = run(""); !r.Up || r.Message != "EKS: uretim kümesi güncelleniyor (UPDATING), bekleniyor" || len(paths) != 1 {
		t.Fatalf("güncelleniyor: %+v %v", r, paths)
	}
	cluster = cl("FAILED", noIssue)
	if r = run(""); r.Up || r.Message != "EKS: uretim kümesi FAILED durumunda" {
		t.Fatalf("başarısız: %+v", r)
	}
	cluster = ""
	if r = run(""); r.Up || r.Message != "EKS kümesi bulunamadı: adı ve bölgeyi denetleyin" {
		t.Fatalf("küme yok: %+v", r)
	}
	if en(r) != "EKS cluster not found: check the name and region" {
		t.Fatalf("en: %s", en(r))
	}
}
