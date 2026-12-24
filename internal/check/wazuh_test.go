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

func TestWazuhCheck(t *testing.T) {
	agents, mgr := "", ""
	versionOK := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/alt") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Path == "/security/user/authenticate" {
			u, p, ok := r.BasicAuth()
			if r.Method != http.MethodPost || !ok || u != "izle" || p != "gizli:1" {
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"title":"Unauthorized"}`))
				return
			}
			w.Write([]byte(`{"data":{"token":"jwt.abc"},"error":0}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer jwt.abc" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/manager/status":
			w.Write([]byte(mgr))
		case "/agents":
			if r.URL.Query().Get("select") != "name,status" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Write([]byte(agents))
		case "/":
			if !versionOK {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Write([]byte(`{"data":{"title":"Wazuh API REST","api_version":"4.9.2"},"error":0}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := wazuhChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return wazuhChecker{}.Check(context.Background(), raw)
	}
	agent := func(id, name, st string) string {
		return `{"id":"` + id + `","name":"` + name + `","status":"` + st + `"}`
	}
	list := func(a ...string) string {
		return `{"data":{"affected_items":[` + strings.Join(a, ",") + `],"total_affected_items":` + "0" + `},"error":0}`
	}
	okMgr := `{"data":{"affected_items":[{"wazuh-agentlessd":"stopped","wazuh-analysisd":"running","wazuh-remoted":"running","wazuh-db":"running","wazuh-modulesd":"running","wazuh-execd":"running","wazuh-monitord":"running","wazuh-logcollector":"running","wazuh-syscheckd":"running","wazuh-clusterd":"stopped"}]},"error":0}`
	base := `{"url":"` + srv.URL + `/","username":"izle","password":"gizli:1"`
	mgr = okMgr
	agents = list(agent("000", "wazuh-manager", "active"), agent("001", "web1", "active"), agent("002", "db1", "active"))
	if r := run(base + `}`); !r.Up || r.Message != "Wazuh çalışıyor: 2 ajan; Wazuh sürümü 4.9.2" {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", "Wazuh çalışıyor: 2 ajan; Wazuh sürümü 4.9.2"); en != "Wazuh running: 2 agents; Wazuh version 4.9.2" {
		t.Fatalf("çeviri: %q", en)
	}
	versionOK = false
	if r := run(base + `}`); !r.Up || r.Message != "Wazuh çalışıyor: 2 ajan" {
		t.Fatalf("sürüm yok: %+v", r)
	}
	agents = list(agent("000", "m", "active"), agent("001", "web1", "never_connected"), agent("002", "db1", "disconnected"), agent("003", "web2", "disconnected"), agent("004", "yeni", "pending"))
	if r := run(base + `}`); r.Up || r.Message != "Wazuh: 3/4 ajan bağlı değil: db1, web2, web1 (never)" {
		t.Fatalf("bağlı değil: %+v", r)
	}
	if en := i18n.Message("en", "Wazuh: 3/4 ajan bağlı değil: db1, web2"); en != "Wazuh: 3/4 agents disconnected: db1, web2" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_disconnected":2,"ignore_never":true}`); !r.Up || r.Message != "Wazuh çalışıyor: 4 ajan, 2 bağlı değil, 1 hiç bağlanmamış, 1 bekliyor" {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", "Wazuh çalışıyor: 4 ajan, 2 bağlı değil, 1 hiç bağlanmamış, 1 bekliyor"); en != "Wazuh running: 4 agents, 2 disconnected, 1 never connected, 1 pending" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"names":"web*"}`); r.Up || r.Message != "Wazuh: 2/2 ajan bağlı değil: web2, web1 (never)" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"names":"yok"}`); r.Up || r.Message != "Wazuh: süzgece uyan ajan yok" {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	agents = list(agent("000", "m", "active"))
	mgr = strings.Replace(okMgr, `"wazuh-remoted":"running"`, `"wazuh-remoted":"stopped"`, 1)
	if r := run(base + `}`); r.Up || r.Message != "Wazuh yönetici süreci çalışmıyor: wazuh-remoted (stopped)" {
		t.Fatalf("süreç: %+v", r)
	}
	if en := i18n.Message("en", r0(run(base+`}`))); en != "Wazuh manager process not running: wazuh-remoted (stopped)" {
		t.Fatalf("çeviri: %q", en)
	}
	mgr = `{"data":{"affected_items":[{"ossec-analysisd":"running","ossec-remoted":"running"}]}}`
	if r := run(base + `}`); !r.Up || r.Message != "Wazuh çalışıyor: 0 ajan" {
		t.Fatalf("3.x adları: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"izle","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "reddedildi (HTTP 401)") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("parola: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/alt","username":"izle","password":"gizli:1"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
	// Gerçek 4.14.1: agent:read izni yoksa /agents 200 ve boş liste döner.
	mgr, agents = okMgr, list()
	if r := run(base + `}`); r.Up || r.Message != "Wazuh hiç ajan göstermedi: kullanıcıya agent:read izni verin" {
		t.Fatalf("izinsiz: %+v", r)
	}
	if en := i18n.Message("en", r0(run(base+`}`))); en != "Wazuh returned no agents: grant the user agent:read" {
		t.Fatalf("çeviri: %q", en)
	}
	mgr = `<html></html>`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}

func r0(r Result) string { return r.Message }

// Gerçek 4.14.1 yanıtı: analysisd durunca giriş ucu 500 döner.
func TestWazuhDaemonDown(t *testing.T) {
	body := []byte(`{"title":"Wazuh Internal Error","detail":"Some Wazuh daemons are not ready yet in node \"node01\" (wazuh-analysisd->stopped)","error":1017}`)
	if m := wazuhHTTPErr(500, body); m != "Wazuh yönetici süreci çalışmıyor: wazuh-analysisd (stopped)" {
		t.Fatal(m)
	}
	if m := wazuhHTTPErr(502, []byte("<html>")); m != "Wazuh yanıtı HTTP 502" {
		t.Fatal(m)
	}
}

func TestWazuhNormalize(t *testing.T) {
	for _, u := range []string{"https://w:55000/app/login?nextUrl=%2Fapp#a", "https://w:55000/security/user/authenticate?raw=true", "https://w:55000/agents"} {
		raw, err := wazuhChecker{}.Normalize(json.RawMessage(`{"url":"` + u + `","username":"a","password":"b"}`))
		if err != nil || !strings.Contains(string(raw), `"https://w:55000"`) {
			t.Fatalf("%s: %s %v", u, raw, err)
		}
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://x","username":"a","password":"b"}`, `{"url":"https://x","username":"a"}`, `{"url":"https://x","password":"b"}`, `{"url":"https://u:p@x","username":"a","password":"b"}`, `{"url":"https://x","username":"a:b","password":"b"}`, `{"url":"https://x","username":"a","password":"b","max_disconnected":-1}`} {
		if _, err := (wazuhChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := wazuhChecker{}.Normalize(json.RawMessage(`{"url":" https://wz.ornek.com:55000/security/user/authenticate ","username":" izle ","password":"p","names":" a , ,b* "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c WazuhConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://wz.ornek.com:55000" || c.Username != "izle" || c.Names != "a,b*" {
		t.Fatalf("%+v", c)
	}
	if got := (wazuhChecker{}).Target(raw); got != "wz.ornek.com:55000" {
		t.Fatal(got)
	}
}
