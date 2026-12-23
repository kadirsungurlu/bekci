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

// sahteRabbit yönetim API'sinin üç ucunu taklit eder.
func sahteRabbit(t *testing.T, alarm bool, msgs, cons int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "mon" || p != "gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.EscapedPath() {
		case "/api/health/checks/alarms":
			if alarm {
				w.WriteHeader(http.StatusServiceUnavailable)
				w.Write([]byte(`{"status":"failed","reason":"There are alarms in effect in the cluster","alarms":[{"resource":"disk_space","node":"rabbit@n1"}]}`))
				return
			}
			w.Write([]byte(`{"status":"ok"}`))
		case "/api/overview":
			w.Write([]byte(`{"rabbitmq_version":"4.0.5","queue_totals":{"messages":42}}`))
		case "/api/queues/%2F/isler", "/api/queues/v%2Fh/i%C5%9F%20ler":
			json.NewEncoder(w).Encode(map[string]any{"name": "isler", "messages": msgs, "consumers": cons, "state": "running"})
		default:
			http.NotFound(w, r)
		}
	}))
}

func rabbitRun(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	n, err := rabbitmqChecker{}.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	return rabbitmqChecker{}.Check(context.Background(), n)
}

func TestRabbitMQ(t *testing.T) {
	ok := sahteRabbit(t, false, 5, 2)
	defer ok.Close()
	al := sahteRabbit(t, true, 0, 0)
	defer al.Close()
	base := func(u string) map[string]any {
		return map[string]any{"url": u + "/", "username": "mon", "password": "gizli"}
	}

	cases := []struct {
		name string
		cfg  map[string]any
		up   bool
		msg  string
	}{
		{"genel", base(ok.URL), true, "RabbitMQ 4.0.5, alarm yok, toplam 42 mesaj"},
		{"alarm", base(al.URL), false, "RabbitMQ alarmı etkin: disk_space@rabbit@n1"},
		{"parola", map[string]any{"url": ok.URL, "username": "mon", "password": "yanlis"}, false, "Kimlik doğrulama başarısız"},
		{"kuyruk", with(base(ok.URL), "queue", "isler"), true, "Kuyrukta 5 mesaj, 2 tüketici"},
		{"vhost", with(with(base(ok.URL), "queue", "iş ler"), "vhost", "v/h"), true, "Kuyrukta 5 mesaj"},
		{"yok", with(base(ok.URL), "queue", "baska"), false, "Kuyruk bulunamadı: baska"},
		{"sinir", with(with(base(ok.URL), "queue", "isler"), "max_messages", 4), false, "Kuyrukta 5 mesaj, sınır 4"},
		{"tuketici", with(with(base(ok.URL), "queue", "isler"), "min_consumers", 3), false, "Kuyrukta 2 tüketici, en az 3"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := rabbitRun(t, c.cfg)
			if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
				t.Fatalf("up=%v msg=%q", r.Up, r.Message)
			}
			assertEnglish(t, r.Message)
		})
	}

	// Yönetim API'si olmayan bir HTTP sunucusu.
	html := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>")) }))
	defer html.Close()
	if r := rabbitRun(t, base(html.URL)); r.Up || !strings.Contains(r.Message, "gibi görünmüyor") {
		t.Fatalf("html: %+v", r)
	}
}

func with(m map[string]any, k string, v any) map[string]any {
	out := map[string]any{}
	for a, b := range m {
		out[a] = b
	}
	out[k] = v
	return out
}

func TestRabbitMQNormalize(t *testing.T) {
	bad := []string{
		`{}`,
		`{"url":"ftp://x","username":"a"}`,
		`{"url":"http://x:15672"}`,
		`{"url":"http://u:p@x","username":"a"}`,
		`{"url":"http://x","username":"a","queue":"q","max_messages":-1}`,
	}
	for _, b := range bad {
		if _, err := (rabbitmqChecker{}).Normalize(json.RawMessage(b)); err == nil {
			t.Errorf("kabul edildi: %s", b)
		} else if en := i18n.Error(i18n.EN, err.Error()); trLetters.MatchString(en) {
			t.Errorf("çevrilemedi: %q", en)
		}
	}
	n, err := rabbitmqChecker{}.Normalize(json.RawMessage(`{"url":" https://mq.example.com:15672/ ","username":"a","max_messages":9}`))
	if err != nil {
		t.Fatal(err)
	}
	var c RabbitMQConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://mq.example.com:15672" || c.VHost != "/" || c.MaxMessages != 0 {
		t.Fatalf("%+v", c)
	}
	if got := (rabbitmqChecker{}).Target(n); got != "mq.example.com:15672" {
		t.Fatalf("target %q", got)
	}
}
