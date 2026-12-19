package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const logstashSample = `{"version":"8.17.0","status":"green","pipelines":{
"main":{"queue":{"type":"memory","events_count":0,"queue_size_in_bytes":0,"max_queue_size_in_bytes":0},"reloads":{"failures":0,"last_error":null,"last_success_timestamp":null,"last_failure_timestamp":null}},
"pq":{"queue":{"type":"persisted","capacity":{"queue_size_in_bytes":900,"max_queue_size_in_bytes":1000}},"reloads":{"failures":1,"last_error":{"message":"Expected one of [ \\t\\r\\n], \"#\", \"{\" at line 3"},"last_success_timestamp":"2026-12-19T07:00:00.000Z","last_failure_timestamp":"2026-12-19T08:00:00.000Z"}},
".monitoring-logstash":{"queue":{"type":"memory"}}}}`

func TestLogstashCheck(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != logstashStatsPath {
			http.NotFound(w, r)
			return
		}
		auth = r.Header.Get("Authorization")
		w.Write([]byte(logstashSample))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := logstashChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return logstashChecker{}.Check(context.Background(), raw)
	}
	u := `"url":"` + srv.URL + `/"`
	if r := run(`{` + u + `}`); !r.Up || !strings.Contains(r.Message, "2 pipeline") || !strings.Contains(r.Message, "%90.0") {
		t.Fatalf("varsayılan: %+v", r)
	}
	if r := run(`{` + u + `,"max_queue_pct":80}`); r.Up || !strings.Contains(r.Message, "pq (kuyruk %90.0)") {
		t.Fatalf("kuyruk: %+v", r)
	}
	if r := run(`{` + u + `,"check_reloads":true}`); r.Up || !strings.Contains(r.Message, "yeniden yükleme başarısız: Expected") {
		t.Fatalf("yeniden yükleme: %+v", r)
	}
	if r := run(`{` + u + `,"pipelines":"main,yok","check_reloads":true}`); r.Up || !strings.Contains(r.Message, "yok (bulunamadı)") || strings.Contains(r.Message, "pq") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{` + u + `,"username":"ls","password":"p"}`); !r.Up || !strings.HasPrefix(auth, "Basic ") {
		t.Fatalf("kimlik: %+v %q", r, auth)
	}
}

func TestLogstashVerdict(t *testing.T) {
	s := logstashStats{Status: "yellow", Pipelines: map[string]logstashPipeline{"main": {}}}
	if r := logstashVerdict(LogstashConfig{}, s, 1); !r.Up {
		t.Fatalf("yellow: %+v", r)
	}
	if r := logstashVerdict(LogstashConfig{FailYellow: true}, s, 1); r.Up {
		t.Fatalf("fail_yellow: %+v", r)
	}
	s.Status = "red"
	if r := logstashVerdict(LogstashConfig{}, s, 1); r.Up || !strings.Contains(r.Message, "durum red") {
		t.Fatalf("red: %+v", r)
	}
	if r := logstashVerdict(LogstashConfig{}, logstashStats{Status: "green", Pipelines: map[string]logstashPipeline{}}, 1); r.Up {
		t.Fatalf("boş: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://x","max_queue_pct":101}`, `{"url":"http://x","pipelines":"a b"}`} {
		if _, err := (logstashChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçmeli değildi: %s", bad)
		}
	}
}
