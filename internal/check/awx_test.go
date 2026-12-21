package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestAWXCheck(t *testing.T) {
	instances := `{"node":"awx-task-1","node_type":"control","capacity":136},{"node":"hop1","node_type":"hop","capacity":0}`
	jobs := ""
	count := 0
	gateway := false
	var lastQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, basic := r.BasicAuth()
		if r.Header.Get("Authorization") != "Bearer gizli" && !(basic && u == "admin" && p == "parola") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		prefix := "/api/v2"
		if gateway {
			prefix = "/api/controller/v2"
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case prefix + "/ping/":
			fmt.Fprintf(w, `{"ha":false,"version":"24.6.1","active_node":"awx-task-1","instances":[%s]}`, instances)
		case prefix + "/jobs/":
			lastQuery = r.URL.RawQuery
			fmt.Fprintf(w, `{"count":%d,"results":[%s]}`, count, jobs)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := awxChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return awxChecker{}.Check(context.Background(), raw)
	}
	j := func(id int, name string) string {
		return fmt.Sprintf(`{"id":%d,"name":%q,"status":"failed"}`, id, name)
	}
	base := `{"url":"` + srv.URL + `/api/v2/","token":"gizli"`
	want := "AWX çalışıyor: 1 örnek; AWX sürümü 24.6.1"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "AWX is running: 1 instances; AWX version 24.6.1" {
		t.Fatalf("çeviri: %q", en)
	}
	if !strings.Contains(lastQuery, "status__in=failed%2Cerror") || !strings.Contains(lastQuery, "finished__gt=") {
		t.Fatalf("sorgu: %s", lastQuery)
	}
	jobs, count = strings.Join([]string{j(41, "Yedek al"), j(42, "Yama uygula")}, ","), 2
	r := run(base + `}`)
	if r.Up || r.Message != "AWX: son 60 dk: 2 iş başarısız: Yedek al #41, Yama uygula #42" {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "AWX: last 60 min: 2 jobs failed: Yedek al #41, Yama uygula #42" {
		t.Fatalf("çeviri down: %q", en)
	}
	if en := i18n.Message("en", "AWX: son 60 dk: 9 iş başarısız: a #1, b #2, c #3, d #4, e #5 ve 4 iş daha"); en != "AWX: last 60 min: 9 jobs failed: a #1, b #2, c #3, d #4, e #5 and 4 more jobs" {
		t.Fatalf("çeviri 5+: %q", en)
	}
	r = run(base + `,"max_failed":2,"window_min":30}`)
	if !r.Up || r.Message != "AWX çalışıyor: 1 örnek; son 30 dk: başarısız 2 iş (sınır 2); AWX sürümü 24.6.1" {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "AWX is running: 1 instances; last 30 min: 2 failed jobs (limit 2); AWX version 24.6.1" {
		t.Fatalf("çeviri sınır: %q", en)
	}
	if r := run(base + `,"jobs":"Yama*"}`); r.Up || r.Message != "AWX: son 60 dk: 1 iş başarısız: Yama uygula #42" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"jobs":"Başka"}`); !r.Up {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	jobs, count = "", 0
	instances = `{"node":"awx-task-1","node_type":"control","capacity":136},{"node":"awx-exec-2","node_type":"execution","capacity":0}`
	if r := run(base + `}`); r.Up || r.Message != "AWX: 1/2 örneğin kapasitesi 0: awx-exec-2" {
		t.Fatalf("kapasite: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "AWX: 1/2 instances have zero capacity: awx-exec-2" {
		t.Fatalf("çeviri kapasite: %q", en)
	}
	instances = `{"node":"awx-task-1","node_type":"hybrid","capacity":50}`
	gateway = true
	if r := run(`{"url":"` + srv.URL + `","username":"admin","password":"parola"}`); !r.Up {
		t.Fatalf("ağ geçidi + basic: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("kimlik: %+v", r)
	}
}

func TestAWXJobsVerdictCount(t *testing.T) {
	// Süzgeçsizken API toplamı (sayfa dışı işler dahil) kullanılır.
	n, bad := awxJobsVerdict(AWXConfig{}, 250, []awxJob{{ID: 1, Name: "a"}})
	if n != 250 || len(bad) != 1 {
		t.Fatal(n, bad)
	}
}

func TestAWXNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","token":"a"}`, `{"url":"https://x"}`, `{"url":"https://x","username":"a b"}`, `{"url":"https://x","token":"a b"}`, `{"url":"https://u:p@x","token":"a"}`, `{"url":"https://x","token":"a","max_failed":-1}`, `{"url":"https://x","token":"a","window_min":2}`, `{"url":"https://x","token":"a","jobs":"a*b"}`} {
		if _, err := (awxChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := awxChecker{}.Normalize(json.RawMessage(`{"url":" https://awx.ornek.com/api/controller/v2/ ","username":" admin ","jobs":" a , ,b* "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c AWXConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://awx.ornek.com" || c.Username != "admin" || c.Jobs != "a,b*" || c.WindowMin != 60 {
		t.Fatalf("%+v", c)
	}
	if got := (awxChecker{}).Target(raw); got != "awx.ornek.com" {
		t.Fatal(got)
	}
}
