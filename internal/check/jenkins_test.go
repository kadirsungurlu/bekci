package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestJenkinsNormalize(t *testing.T) {
	n, err := (jenkinsChecker{}).Normalize(json.RawMessage(`{"url":"https://ci.example.com/jenkins/","nodes":" a , b,a,","token":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c JenkinsConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://ci.example.com/jenkins" || c.Nodes != "a,b" || c.Token != "" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","max_offline":-1}`, `{"url":"http://x","max_queue":-1}`, `{"url":"http://x","max_wait_min":20000}`,
		`{"url":"http://x","username":"a:b"}`, `{"url":"http://x","nodes":"a\"b"}`}
	for _, s := range bad {
		if _, err := (jenkinsChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestJenkinsCheck(t *testing.T) {
	now := time.Now().UnixMilli()
	comp := func(nodes ...string) string {
		var out []string
		for _, n := range nodes {
			name, st, _ := strings.Cut(n, "=")
			off, temp := st != "", st == "temp"
			out = append(out, `{"_class":"hudson.slaves.SlaveComputer","displayName":"`+name+`","offline":`+strconv.FormatBool(off)+
				`,"temporarilyOffline":`+strconv.FormatBool(temp)+`,"offlineCauseReason":"baglanti koptu\nayrinti"}`)
		}
		return `{"_class":"hudson.model.ComputerSet","busyExecutors":0,"computer":[` + strings.Join(out, ",") + `]}`
	}
	q := func(ageMin ...int) string {
		var out []string
		for i, a := range ageMin {
			out = append(out, `{"inQueueSince":`+strconv.FormatInt(now-int64(a)*60000, 10)+`,"stuck":false,"task":{"name":"is`+strconv.Itoa(i)+`"}}`)
		}
		return `{"_class":"hudson.model.Queue","items":[` + strings.Join(out, ",") + `]}`
	}
	cases := []struct {
		name  string
		code  int
		comp  string
		queue string
		cfg   string
		want  bool
		msg   string
	}{
		{"sağlıklı", 200, comp("Built-In Node", "a"), "", `{}`, true, "Jenkins 2.479.3: 2 düğüm"},
		{"çevrimdışı", 200, comp("Built-In Node", "a=off"), "", `{}`, false, "1 çevrimdışı düğüm (sınır 0): a; neden: baglanti koptu"},
		{"sınır içinde", 200, comp("Built-In Node", "a=off"), "", `{"max_offline":1}`, true, "1 çevrimdışı düğüm, sınır içinde: a"},
		{"geçici sayılmaz", 200, comp("Built-In Node", "a=temp"), "", `{}`, true, "geçici çevrimdışı: a"},
		{"geçici sayılır", 200, comp("Built-In Node", "a=temp"), "", `{"count_temp_offline":true}`, false, "1 çevrimdışı düğüm"},
		{"süzgeç", 200, comp("Built-In Node", "a=off", "b"), "", `{"nodes":"b"}`, true, "1 düğüm"},
		{"bulunamayan", 200, comp("a"), "", `{"nodes":"x"}`, false, "Jenkins düğümü bulunamadı: x"},
		{"kuyruk sınırı", 200, comp("a"), q(1, 2, 3), `{"max_queue":2}`, false, "3 iş bekliyor (sınır 2)"},
		{"bekleme", 200, comp("a"), q(1, 45), `{"max_wait_min":30}`, false, "is1 45 dakikadır bekliyor"},
		{"kuyruk iyi", 200, comp("a"), q(5), `{"max_queue":10,"max_wait_min":30}`, true, "kuyrukta 1 iş, en eski 5 dk"},
		{"yetki", 403, "", "", `{}`, false, "yetki reddi (HTTP 403)"},
		{"jenkins değil", 200, `{"a":1}`, "", `{}`, false, "Jenkins API'si gibi görünmüyor"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if u, p, ok := r.BasicAuth(); ok && (u != "ci" || p != "tok") {
					w.WriteHeader(401)
					return
				}
				w.Header().Set("X-Jenkins", "2.479.3")
				switch r.URL.Path {
				case "/computer/api/json":
					w.WriteHeader(tc.code)
					w.Write([]byte(tc.comp))
				case "/queue/api/json":
					w.Write([]byte(tc.queue))
				default:
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			var cfg map[string]any
			json.Unmarshal([]byte(tc.cfg), &cfg)
			cfg["url"], cfg["username"], cfg["token"] = srv.URL, "ci", "tok"
			raw, _ := json.Marshal(cfg)
			r := (jenkinsChecker{}).Check(context.Background(), raw)
			if r.Up != tc.want || !strings.Contains(r.Message, tc.msg) {
				t.Errorf("up=%v msg=%q", r.Up, r.Message)
			}
		})
	}
}
