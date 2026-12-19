package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRundeckCheck(t *testing.T) {
	mode := "active"
	failedOps := `{"paging":{"total":0},"executions":[]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Rundeck-Auth-Token") != "iyi" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/api/41/system/info":
			w.Write([]byte(`{"system":{"rundeck":{"version":"5.8.0","node":"rd1"},"executions":{"active":` + map[string]string{"active": "true", "passive": "false"}[mode] + `,"executionMode":"` + mode + `"}}}`))
		case "/api/41/projects":
			w.Write([]byte(`[{"name":"ops"},{"name":"web"}]`))
		case "/api/41/project/ops/executions":
			if r.URL.Query().Get("statusFilter") != "failed" || r.URL.Query().Get("recentFilter") != "30n" {
				t.Errorf("sorgu: %s", r.URL.RawQuery)
			}
			w.Write([]byte(failedOps))
		case "/api/41/project/web/executions":
			w.Write([]byte(`{"paging":{"total":0},"executions":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":true,"errorCode":"api.error.item.doesnotexist"}`))
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := rundeckChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return rundeckChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `","token":"iyi"`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "5.8.0") {
		t.Fatalf("yalın: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"kotu"}`); r.Up || !strings.Contains(r.Message, "403") {
		t.Fatalf("belirteç: %+v", r)
	}
	if r := run(base + `,"window_min":30}`); !r.Up || !strings.Contains(r.Message, "2 proje") {
		t.Fatalf("pencere: %+v", r)
	}
	failedOps = `{"paging":{"total":4},"executions":[{"job":{"name":"yedek"}},{"job":{"name":"temizlik"}},{}]}`
	if r := run(base + `,"window_min":30}`); r.Up || !strings.Contains(r.Message, "ops 4 (yedek, temizlik)") {
		t.Fatalf("başarısız: %+v", r)
	}
	if r := run(base + `,"window_min":30,"max_failed":4}`); !r.Up {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"window_min":30,"projects":"web,yok"}`); r.Up || !strings.Contains(r.Message, "proje bulunamadı: yok") {
		t.Fatalf("süzgeç: %+v", r)
	}
	mode = "passive"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "passive") {
		t.Fatalf("pasif: %+v", r)
	}
	if r := run(base + `,"passive_ok":true}`); !r.Up {
		t.Fatalf("pasif izinli: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/x","token":"iyi"}`); r.Up || !strings.Contains(r.Message, "Rundeck gibi") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{"url":"` + srv.URL + `"}`, `{"url":"ftp://a","token":"x"}`, `{"url":"http://a","token":"x","api_version":5}`, `{"url":"http://a","token":"x","window_min":10,"projects":"a/b"}`} {
		if _, err := (rundeckChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		}
	}
}
