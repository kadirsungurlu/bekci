package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestAutoScalingCheck(t *testing.T) {
	var grp, acts, lastGroups, lastActs string
	notFound := false
	h := func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if r.Method != http.MethodGet || !strings.Contains(auth, "/eu-central-1/autoscaling/aws4_request") {
			w.WriteHeader(403)
			w.Write([]byte(`<ErrorResponse><Error><Type>Sender</Type><Code>SignatureDoesNotMatch</Code></Error></ErrorResponse>`))
			return
		}
		switch r.URL.Query().Get("Action") {
		case "DescribeAutoScalingGroups":
			lastGroups = r.URL.RawQuery
			g := grp
			if notFound {
				g = ""
			}
			w.Write([]byte(`<DescribeAutoScalingGroupsResponse xmlns="http://autoscaling.amazonaws.com/doc/2011-01-01/"><DescribeAutoScalingGroupsResult><AutoScalingGroups>` +
				g + `</AutoScalingGroups></DescribeAutoScalingGroupsResult></DescribeAutoScalingGroupsResponse>`))
		case "DescribeScalingActivities":
			lastActs = r.URL.RawQuery
			w.Write([]byte(`<DescribeScalingActivitiesResponse><DescribeScalingActivitiesResult><Activities>` +
				acts + `</Activities></DescribeScalingActivitiesResult></DescribeScalingActivitiesResponse>`))
		default:
			w.WriteHeader(400)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	inst := func(id, st, hs string) string {
		return `<member><InstanceId>` + id + `</InstanceId><LifecycleState>` + st + `</LifecycleState><HealthStatus>` + hs + `</HealthStatus></member>`
	}
	mk := func(desired int, status, ins, extra string) string {
		s := ""
		if status != "" {
			s = `<Status>` + status + `</Status>`
		}
		return `<member><AutoScalingGroupName>web asg</AutoScalingGroupName><MinSize>1</MinSize><MaxSize>4</MaxSize><DesiredCapacity>` +
			itoa(desired) + `</DesiredCapacity>` + s + `<Instances>` + ins + `</Instances>` + extra + `</member>`
	}
	act := func(code, msg string, at time.Time) string {
		return `<member><StatusCode>` + code + `</StatusCode><StatusMessage>` + msg + `</StatusMessage><Description>Launching a new EC2 instance</Description><StartTime>` +
			at.UTC().Format(time.RFC3339) + `</StartTime></member>`
	}
	ch := autoScalingChecker{}
	run := func(cfg string) Result {
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"group":"web asg","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"`
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	now := time.Now()

	grp = mk(2, "", inst("i-1", "InService", "Healthy")+inst("i-2", "InService", "Healthy"), "")
	acts = act("Successful", "", now.Add(-time.Hour))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "web asg grubu sağlıklı, 2/2 örnek (en az 1, en çok 4)") ||
		!strings.Contains(lastGroups, "AutoScalingGroupNames.member.1=web%20asg") || !strings.Contains(lastActs, "MaxRecords=10") {
		t.Fatalf("healthy: %+v %s %s", r, lastGroups, lastActs)
	}
	if !strings.Contains(en(r), "group web asg is healthy, 2/2 instances (min 1, max 4)") {
		t.Fatalf("en: %s", en(r))
	}

	// Sağlıksız örnek, süreç yok: düşer.
	grp = mk(2, "", inst("i-1", "InService", "Healthy")+inst("i-2", "InService", "Unhealthy"), "<SuspendedProcesses><member><ProcessName>ReplaceUnhealthy</ProcessName></member></SuspendedProcesses>")
	r = run(base + `}`)
	if r.Up || !strings.Contains(r.Message, "sağlıklı örnek 1/2 (i-2 InService/Unhealthy)") || !strings.Contains(r.Message, "askıya alınan süreçler: ReplaceUnhealthy") {
		t.Fatalf("unhealthy: %+v", r)
	}
	if !strings.Contains(en(r), "healthy instances 1/2 (i-2 InService/Unhealthy); suspended processes: ReplaceUnhealthy") {
		t.Fatalf("en: %s", en(r))
	}
	// min_healthy 1 ile geçer.
	if r = run(base + `,"min_healthy":1}`); !r.Up {
		t.Fatalf("min_healthy: %+v", r)
	}

	// Örnek başlatılıyor: beklenir; sınır aşılınca düşer.
	grp = mk(2, "", inst("i-1", "InService", "Healthy")+inst("i-3", "Pending", "Healthy"), "")
	r = run(base + `,"transient_max_min":5}`)
	if !r.Up || !strings.Contains(r.Message, "ölçekleniyor, sağlıklı örnek 1/2, bekleniyor") {
		t.Fatalf("pending: %+v", r)
	}
	asgSince.m["eu-central-1/web asg"] = mskSeen{"wait", now.Add(-10 * time.Minute)}
	if r = run(base + `,"transient_max_min":5}`); r.Up || !strings.Contains(r.Message, "dakikadır sağlıklı örnek 1/2") {
		t.Fatalf("pending long: %+v", r)
	}
	if !strings.Contains(en(r), "minutes with healthy instances 1/2") {
		t.Fatalf("en: %s", en(r))
	}

	// Son biten etkinlik başarısız: düşer; failed_ok ya da eski ise geçer.
	grp = mk(2, "", inst("i-1", "InService", "Healthy")+inst("i-2", "InService", "Healthy"), "")
	acts = act("InProgress", "", now) + act("Failed", "We currently do not have sufficient t3.large capacity.", now.Add(-2*time.Hour)) + act("Successful", "", now.Add(-3*time.Hour))
	r = run(base + `}`)
	if r.Up || !strings.Contains(r.Message, "son ölçekleme etkinliği başarısız: We currently do not have sufficient t3.large capacity.") {
		t.Fatalf("failed: %+v", r)
	}
	if !strings.Contains(en(r), "latest scaling activity failed") {
		t.Fatalf("en: %s", en(r))
	}
	if r = run(base + `,"failed_ok":true}`); !r.Up {
		t.Fatalf("failed_ok: %+v", r)
	}
	if r = run(base + `,"max_age_h":1}`); !r.Up {
		t.Fatalf("old failed: %+v", r)
	}
	acts = act("Successful", "", now) + act("Failed", "x", now.Add(-time.Hour))
	if r = run(base + `}`); !r.Up {
		t.Fatalf("recovered: %+v", r)
	}

	// Siliniyor ve bulunamadı.
	grp = mk(0, "Delete in progress", "", "")
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "web asg grubu Delete in progress durumunda") {
		t.Fatalf("deleting: %+v", r)
	}
	grp = mk(0, "", "", "")
	acts = ""
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "istenen kapasitesi 0") {
		t.Fatalf("zero: %+v", r)
	}
	notFound = true
	if r = run(base + `}`); r.Up || !strings.Contains(en(r), "group web asg not found in region eu-central-1") {
		t.Fatalf("notfound: %+v %s", r, en(r))
	}
	notFound = false

	// Yanlış imza.
	bad := strings.Replace(base, "eu-central-1", "eu-west-1", 1)
	if r = run(bad + `}`); r.Up || !strings.Contains(r.Message, "SignatureDoesNotMatch") {
		t.Fatalf("sig: %+v", r)
	}
}

func TestAutoScalingNormalize(t *testing.T) {
	ch := autoScalingChecker{}
	n, err := ch.Normalize(json.RawMessage(`{"group":"arn:aws:autoscaling:eu-west-1:123456789012:autoScalingGroup:6d3c1b2a-1111-2222-3333-444455556666:autoScalingGroupName/my-asg","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c AutoScalingConfig
	json.Unmarshal(n, &c)
	if c.Group != "my-asg" || c.Region != "eu-west-1" || c.MaxAgeH != 24 {
		t.Fatalf("arn: %+v", c)
	}
	n, err = ch.Normalize(json.RawMessage(`{"group":"https://eu-central-1.console.aws.amazon.com/ec2/home?region=eu-central-1#AutoScalingGroupDetails:id=web-asg;view=details","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`))
	if err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(n, &c)
	if c.Group != "web-asg" || c.Region != "eu-central-1" {
		t.Fatalf("console: %+v", c)
	}
	for _, bad := range []string{
		`{"group":"","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`,
		`{"group":"a:b","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`,
		`{"group":"arn:aws:ec2:eu-west-1:1:instance/i-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`,
		`{"group":"g","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s","max_age_h":1000}`,
		`{"group":"g","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s","min_healthy":-1}`,
		`{"group":"g","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s","api_url":"https://x/y"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
