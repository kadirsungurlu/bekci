package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestKafkaConnectNormalize(t *testing.T) {
	n, err := (kafkaConnectChecker{}).Normalize(json.RawMessage(`{"url":"http://c.example.com:8083/","connectors":" a , b,a,","password":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c KafkaConnectConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://c.example.com:8083" || c.Connectors != "a,b" || c.Password != "" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","connectors":"a/b"}`, `{"url":"http://x","max_failed":-1}`, `{"url":"http://x","username":"a:b"}`}
	for _, s := range bad {
		if _, err := (kafkaConnectChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestKafkaConnectCheck(t *testing.T) {
	const root = `{"version":"3.9.1","commit":"abc","kafka_cluster_id":"k1"}`
	st := func(name, cs string, tasks ...string) string {
		var ts []string
		for i, s := range tasks {
			tr := ""
			if s == "FAILED" {
				tr = `,"trace":"org.apache.kafka.connect.errors.ConnectException: baglanti yok\n\tat x.y"`
			}
			ts = append(ts, `{"id":`+string(rune('0'+i))+`,"state":"`+s+`","worker_id":"w:8083"`+tr+`}`)
		}
		return `{"name":"` + name + `","connector":{"state":"` + cs + `","worker_id":"w:8083"},"tasks":[` + strings.Join(ts, ",") + `],"type":"sink"}`
	}
	okA := st("a", "RUNNING", "RUNNING", "RUNNING")
	badB := st("b", "RUNNING", "FAILED", "RUNNING")
	pausedC := st("c", "PAUSED", "PAUSED")
	cases := []struct {
		name       string
		rootCode   int
		rootBody   string
		list       string
		legacy     bool
		connectors string
		max        int
		user       string
		want       bool
		msg        string
	}{
		{"sağlıklı", 200, root, `{"a":{"status":` + okA + `}}`, false, "", 0, "", true, "Kafka Connect 3.9.1: 1 bağlayıcı, 2 görev"},
		{"görev başarısız", 200, root, `{"a":{"status":` + okA + `},"b":{"status":` + badB + `}}`, false, "", 0, "", false, "1 başarısız bağlayıcı/görev (sınır 0): b/0; hata: org.apache.kafka.connect.errors.ConnectException: baglanti yok"},
		{"sınır içinde", 200, root, `{"b":{"status":` + badB + `}}`, false, "", 1, "", true, "sınır içinde: b/0"},
		{"duraklatılmış", 200, root, `{"a":{"status":` + okA + `},"c":{"status":` + pausedC + `}}`, false, "", 0, "", true, "çalışmayan: c (paused)"},
		{"bağlayıcı başarısız", 200, root, `{"d":{"status":` + st("d", "FAILED") + `}}`, false, "", 0, "", false, "(sınır 0): d"},
		{"bağlayıcı yok", 200, root, `{}`, false, "", 0, "", true, "0 bağlayıcı, 0 görev"},
		{"eski sürüm", 200, root, `["a","b"]`, true, "", 0, "", false, "b/0"},
		{"süzgeç", 200, root, "", false, "a", 0, "", true, "1 bağlayıcı, 2 görev"},
		{"süzgeç yok", 200, root, "", false, "a,z", 0, "", false, "bağlayıcısı bulunamadı: z"},
		{"yetki", 401, "", "", false, "", 0, "u", false, "yetki reddi (HTTP 401)"},
		{"başka", 200, `<html>`, "", false, "", 0, "", false, "REST API'si gibi görünmüyor"},
		{"atanmamış", 200, root, `{"u":{"status":` + st("u", "UNASSIGNED", "UNASSIGNED") + `}}`, false, "", 0, "", false, "2 başarısız bağlayıcı/görev (sınır 0): u (unassigned), u/0 (unassigned)"},
		{"işçi sağlıksız", 200, root, `{"a":{"status":` + okA + `}}`, false, "", 0, "", false, "işçisi sağlıksız (HTTP 500): Worker was unable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.user != "" {
					if u, p, ok := r.BasicAuth(); !ok || u != tc.user || p != "gizli" {
						w.WriteHeader(401)
						return
					}
				}
				switch r.URL.Path {
				case "/":
					w.WriteHeader(tc.rootCode)
					w.Write([]byte(tc.rootBody))
				case "/health":
					if tc.name == "işçi sağlıksız" {
						w.WriteHeader(500)
						w.Write([]byte(`{"status":"unhealthy","message":"Worker was unable to handle this request"}`))
						return
					}
					w.Write([]byte(`{"status":"healthy","message":"Worker has completed startup and is ready to handle requests."}`))
				case "/connectors":
					if tc.legacy || r.URL.Query().Get("expand") == "status" {
						w.Write([]byte(tc.list))
						return
					}
					w.WriteHeader(400)
				case "/connectors/a/status":
					w.Write([]byte(okA))
				case "/connectors/b/status":
					w.Write([]byte(badB))
				default:
					w.WriteHeader(404)
					w.Write([]byte(`{"error_code":404,"message":"Connector z not found"}`))
				}
			}))
			defer srv.Close()
			cfg := map[string]any{"url": srv.URL, "connectors": tc.connectors, "max_failed": tc.max}
			if tc.user != "" {
				cfg["username"], cfg["password"] = tc.user+"x", "gizli"
			}
			raw, _ := json.Marshal(cfg)
			n, err := (kafkaConnectChecker{}).Normalize(raw)
			if err != nil {
				t.Fatal(err)
			}
			r := (kafkaConnectChecker{}).Check(context.Background(), n)
			if r.Up != tc.want || !strings.Contains(r.Message, tc.msg) {
				t.Errorf("up=%v msg=%q", r.Up, r.Message)
			}
		})
	}
}
