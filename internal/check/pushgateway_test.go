package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func pgBody(now time.Time) string {
	g := func(labels string, ok bool, ageSec int) string {
		return fmt.Sprintf(`{"labels":%s,"last_push_successful":%v,"push_time_seconds":{"type":"GAUGE","metrics":[{"labels":%s,"value":"%v"}]}}`,
			labels, ok, labels, float64(now.Unix()-int64(ageSec)))
	}
	return `{"status":"success","data":[` + g(`{"job":"yedek","instance":"db1"}`, true, 600) + "," + g(`{"job":"cron","instance":""}`, true, 7200) + `]}`
}

func TestPushgatewayCheck(t *testing.T) {
	health, body := 200, pgBody(time.Now())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/-/healthy":
			w.WriteHeader(health)
		case "/api/v1/metrics":
			w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := pushgatewayChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return pushgatewayChecker{}.Check(context.Background(), raw)
	}
	u := srv.URL
	if r := run(`{"url":"` + u + `"}`); !r.Up || !strings.Contains(r.Message, "2 grup") || !strings.Contains(r.Message, "2h0m") || !strings.Contains(r.Message, "(cron)") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if r := run(`{"url":"` + u + `","max_age_min":60}`); r.Up || !strings.Contains(r.Message, "cron: son itme 2h0m önce") || strings.Contains(r.Message, "yedek") {
		t.Fatalf("bayat: %+v", r)
	}
	if r := run(`{"url":"` + u + `","max_age_min":60,"jobs":"yedek"}`); !r.Up || !strings.Contains(r.Message, "1 grup") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{"url":"` + u + `","jobs":"yedek, gece"}`); r.Up || !strings.Contains(r.Message, "gece: grup yok") {
		t.Fatalf("eksik iş: %+v", r)
	}
	body = strings.Replace(body, `"last_push_successful":true`, `"last_push_successful":false`, 1)
	if r := run(`{"url":"` + u + `"}`); r.Up || !strings.Contains(r.Message, "yedek{instance=db1}: son itme başarısız") {
		t.Fatalf("başarısız itme: %+v", r)
	}
	body = `{"status":"success","data":[]}`
	if r := run(`{"url":"` + u + `"}`); !r.Up || !strings.Contains(r.Message, "hiç grup yok") {
		t.Fatalf("boş: %+v", r)
	}
	health = 503
	if r := run(`{"url":"` + u + `"}`); r.Up || !strings.Contains(r.Message, "HTTP 503") {
		t.Fatalf("sağlıksız: %+v", r)
	}
	if r := run(`{"url":"` + u + `/yanlis"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://a:b@x"}`, `{"url":"http://x","max_age_min":-1}`} {
		if _, err := (pushgatewayChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, _ := pushgatewayChecker{}.Normalize(json.RawMessage(`{"url":"http://x/","jobs":" a, b ,a","password":"p"}`))
	if s := string(raw); !strings.Contains(s, `"jobs":"a,b"`) || strings.Contains(s, `"password"`) {
		t.Fatalf("normalize: %s", s)
	}
}

// Gerçek Pushgateway: BEKCI_TEST_PGW=http://127.0.0.1:9091
func TestPushgatewayReal(t *testing.T) {
	u := os.Getenv("BEKCI_TEST_PGW")
	if u == "" {
		t.Skip("BEKCI_TEST_PGW yok")
	}
	raw, _ := pushgatewayChecker{}.Normalize(json.RawMessage(`{"url":"` + u + `","max_age_min":60,"jobs":"yedek,cron,gece"}`))
	r := pushgatewayChecker{}.Check(context.Background(), raw)
	t.Logf("%+v", r)
	if r.Up || !strings.Contains(r.Message, "gece: grup yok") || strings.Contains(r.Message, "cron:") {
		t.Fatalf("beklenmeyen: %+v", r)
	}
}
