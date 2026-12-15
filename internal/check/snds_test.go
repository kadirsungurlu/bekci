package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func sndsServer(t *testing.T, status, data string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "abcd-1234-efgh" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/ipStatus.aspx"):
			_, _ = w.Write([]byte(status))
		case strings.HasSuffix(r.URL.Path, "/data.aspx"):
			_, _ = w.Write([]byte(data))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	old := sndsBaseURL
	sndsBaseURL = srv.URL + "/snds/"
	t.Cleanup(func() { sndsBaseURL = old })
}

func sndsRun(t *testing.T, cfg string) Result {
	t.Helper()
	c := sndsChecker{}
	n, err := c.Normalize(json.RawMessage(cfg))
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	return c.Check(context.Background(), n)
}

const sndsData = `1.2.3.4,12/14/2026 0:00,12/14/2026 23:59,100,100,120,GREEN,< 0.1%,,,0,mail.example.com,,
1.2.3.5,12/14/2026 0:00,12/14/2026 23:59,100,100,120,YELLOW,0.4%,,,2,mail.example.com,,
`

func TestSNDS(t *testing.T) {
	sndsServer(t, "", sndsData)
	r := sndsRun(t, `{"key":"abcd-1234-efgh"}`)
	if !r.Up || !strings.Contains(r.Message, "1 yeşil, sarı: 1.2.3.5 [0.4% / 2]") {
		t.Fatalf("yeşil+sarı: %+v", r)
	}
	r = sndsRun(t, `{"key":"abcd-1234-efgh","yellow_down":true}`)
	if r.Up || !strings.Contains(r.Message, "sarı: 1.2.3.5") {
		t.Fatalf("sarı down: %+v", r)
	}
	// Süzgeç: yalnız 1.2.3.4 -> sarı görünmez.
	r = sndsRun(t, `{"key":"abcd-1234-efgh","ips":"1.2.3.4","yellow_down":true}`)
	if !r.Up || strings.Contains(r.Message, "1.2.3.5") {
		t.Fatalf("süzgeç: %+v", r)
	}
}

func TestSNDSBlockedAndRed(t *testing.T) {
	sndsServer(t, "10.0.0.1,10.0.0.8,Yes,Blocked due to user complaints\n9.9.9.9,9.9.9.9,No,\n",
		"1.2.3.4,a,b,1,1,1,RED,2.5%,,,7,h,,\n")
	r := sndsRun(t, `{"key":"abcd-1234-efgh"}`)
	if r.Up || !strings.Contains(r.Message, "SNDS engel: 10.0.0.1-10.0.0.8 (Blocked due to user complaints); kırmızı: 1.2.3.4 [2.5% / 7]; sarı: -") {
		t.Fatalf("engel+kırmızı: %+v", r)
	}
	// Aralıkla kesişen CIDR süzgeci engeli görür, dışındaki görmez.
	r = sndsRun(t, `{"key":"abcd-1234-efgh","ips":"10.0.0.4/30"}`)
	if r.Up || !strings.Contains(r.Message, "SNDS engel: 10.0.0.1") || !strings.Contains(r.Message, "kırmızı: -") {
		t.Fatalf("cidr: %+v", r)
	}
	r = sndsRun(t, `{"key":"abcd-1234-efgh","ips":"10.0.1.0/24"}`)
	if !r.Up || r.Message != "Engel yok; son günde trafik verisi yok" {
		t.Fatalf("dışarıda: %+v", r)
	}
}

func TestSNDSErrors(t *testing.T) {
	sndsServer(t, "", "")
	r := sndsRun(t, `{"key":"yanlis-anahtar"}`)
	if r.Up || !strings.Contains(r.Message, "reddetti (HTTP 403)") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("403: %+v", r)
	}
	for _, bad := range []string{`{"key":""}`, `{"key":"kısa"}`, `{"key":"abcd-1234-efgh","ips":"2001:db8::1"}`, `{"key":"abcd-1234-efgh","ips":"1.2.3"}`} {
		if _, err := (sndsChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
	n, _ := (sndsChecker{}).Normalize(json.RawMessage(`{"key":" abcd-1234-efgh ","ips":"1.2.3.4, 10.0.0.9/24 1.2.3.4"}`))
	if !strings.Contains(string(n), `"ips":"1.2.3.4\n10.0.0.0/24"`) {
		t.Fatalf("normalize: %s", n)
	}
	if got := (sndsChecker{}).Target(n); got != "SNDS: 1.2.3.4, 10.0.0.0/24" {
		t.Fatalf("target: %s", got)
	}
}
