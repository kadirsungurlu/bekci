package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestZabbixCheck(t *testing.T) {
	version := "7.0.5"
	problems := `[]`
	nodes := `[{"name":"","status":"3","lastaccess":"` + strconv.FormatInt(time.Now().Unix(), 10) + `"}]`
	hosts := `"4"`
	denyAPI := false
	var lastParams map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/zabbix/api_jsonrpc.php" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var req struct {
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
			Auth   *string        `json:"auth"`
			ID     int            `json:"id"`
		}
		json.Unmarshal(b, &req)
		w.Header().Set("Content-Type", "application/json")
		reply := func(res string) { w.Write([]byte(`{"jsonrpc":"2.0","result":` + res + `,"id":1}`)) }
		if req.Method == "apiinfo.version" {
			if req.Auth != nil || r.Header.Get("Authorization") != "" {
				w.Write([]byte(`{"jsonrpc":"2.0","error":{"code":-32602,"message":"Invalid params.","data":"must be called without auth"},"id":1}`))
				return
			}
			reply(`"` + version + `"`)
			return
		}
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if strings.HasPrefix(version, "6.0") {
			if req.Auth == nil || r.Header.Get("Authorization") != "" {
				t.Errorf("6.0: auth alanı bekleniyordu")
			}
			tok = *req.Auth
		} else if req.Auth != nil {
			t.Errorf("7.0: auth alanı gönderilmemeli")
		}
		if tok != "gizli" {
			w.Write([]byte(`{"jsonrpc":"2.0","error":{"code":-32602,"message":"Invalid params.","data":"Not authorized."},"id":1}`))
			return
		}
		if denyAPI {
			w.Write([]byte(`{"jsonrpc":"2.0","error":{"code":-32500,"message":"Application error.","data":"No permissions to call \"` + req.Method + `\"."},"id":1}`))
			return
		}
		switch req.Method {
		case "hanode.get":
			if nodes == "" {
				w.Write([]byte(`{"jsonrpc":"2.0","error":{"code":-32500,"message":"Application error.","data":"You do not have permission to perform this operation."},"id":1}`))
				return
			}
			reply(nodes)
		case "host.get":
			reply(hosts)
		case "hostgroup.get":
			reply(`[{"groupid":"2","name":"Linux servers"},{"groupid":"7","name":"Web"}]`)
		case "problem.get":
			lastParams = req.Params
			reply(problems)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := zabbixChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return zabbixChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/zabbix/api_jsonrpc.php","api_token":"gizli"`
	want := "Zabbix çalışıyor: 0 sorun (en az Average, sınır 0); Zabbix sürümü 7.0.5"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("boş: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Zabbix is running: 0 problems (at least Average, limit 0); Zabbix version 7.0.5" {
		t.Fatalf("çeviri: %q", en)
	}
	if s, _ := json.Marshal(lastParams["severities"]); string(s) != "[3,4,5]" {
		t.Fatalf("önem: %s", s)
	}
	problems = `[
		{"eventid":"1","name":"web1: Disk dolu","severity":"4","acknowledged":"0","suppressed":"0"},
		{"eventid":"2","name":"db1: Yüksek yük","severity":"3","acknowledged":"1","suppressed":"0"},
		{"eventid":"3","name":"db2: Bakımda","severity":"5","acknowledged":"0","suppressed":"1"}]`
	if r := run(base + `}`); r.Up || r.Message != "Zabbix: 1 sorun (en az Average): web1: Disk dolu (High)" {
		t.Fatalf("sorun: %+v", r)
	}
	want = "Zabbix çalışıyor: 1 sorun (en az Average, sınır 1); onaylı ya da bakımda 2; Zabbix sürümü 7.0.5"
	if r := run(base + `,"max_down":1}`); !r.Up || r.Message != want {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"include_handled":true}`); r.Up || !strings.HasPrefix(r.Message, "Zabbix: 3 sorun (en az Average): ") {
		t.Fatalf("onaylılar: %+v", r)
	}
	// Grup süzgeci kimliklere çevrilir; uymayan süzgeç down.
	if r := run(base + `,"groups":"Linux*"}`); r.Up {
		t.Fatalf("grup: %+v", r)
	}
	if s, _ := json.Marshal(lastParams["groupids"]); string(s) != `["2"]` {
		t.Fatalf("grup kimlikleri: %s", s)
	}
	if r := run(base + `,"groups":"Yok"}`); r.Up || r.Message != "Zabbix: süzgece uyan ana makine grubu yok" {
		t.Fatalf("grup yok: %+v", r)
	}
	// Yanlış belirteç; ileti belirteci içermez.
	r := run(`{"url":"` + srv.URL + `/zabbix","api_token":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "belirtecini reddetti") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("belirteç: %+v", r)
	}
	// 6.0: belirteç auth alanında.
	version = "6.0.30"
	problems = `[]`
	if r := run(base + `,"min_severity":0}`); !r.Up || r.Message != "Zabbix çalışıyor: 0 sorun (en az Not classified, sınır 0); Zabbix sürümü 6.0.30" {
		t.Fatalf("6.0: %+v", r)
	}
	version = "5.0.40"
	if r := run(base + `}`); r.Up || r.Message != "Zabbix API belirteci 5.4 ve üstü sürüm ister" {
		t.Fatalf("5.0: %+v", r)
	}
	// Gerçek 8.0.1'de ölçülen durumlar (SAĞLAM-39b).
	version = "8.0.1"
	if r := run(base + `}`); !r.Up {
		t.Fatalf("8.0: %+v", r)
	}
	// Sunucu süreci durdurulmuş: ön yüz eski veriyi verir, düğüm durumu 1.
	nodes = `[{"name":"","status":"1","lastaccess":"1798100486"}]`
	if r := run(base + `}`); r.Up || r.Message != "Zabbix sunucu süreci çalışmıyor (etkin düğüm yok): sorunlar güncellenmiyor" {
		t.Fatalf("durmuş sunucu: %+v", r)
	}
	// Öldürülmüş süreç: durum 3 kalır, son erişim eskir.
	nodes = `[{"name":"","status":"3","lastaccess":"` + strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10) + `"}]`
	if r := run(base + `}`); r.Up || !strings.HasPrefix(r.Message, "Zabbix sunucu süreci 10 dakikadır yanıt vermiyor") {
		t.Fatalf("bayat düğüm: %+v", r)
	}
	// Super admin olmayan kullanıcı hanode.get okuyamaz: atlanır.
	nodes = ""
	if r := run(base + `}`); !r.Up {
		t.Fatalf("hanode yetkisi: %+v", r)
	}
	// Hiç ana makine göremeyen kullanıcı: 0 sorun yeşil değil.
	hosts = `"0"`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "hiç ana makine göremiyor") {
		t.Fatalf("izinsiz: %+v", r)
	}
	hosts = `"4"`
	// Rolünde API erişimi kapalı (8.0 varsayılan rolleri).
	denyAPI = true
	if r := run(base + `}`); r.Up || !strings.HasPrefix(r.Message, "Zabbix API erişimi kapalı") {
		t.Fatalf("api erişimi: %+v", r)
	}
	denyAPI = false
	// Yanlış yol: 404.
	if r := run(`{"url":"` + srv.URL + `","api_token":"gizli"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
}

func TestZabbixNormalize(t *testing.T) {
	for _, cfg := range []string{
		`{"url":"","api_token":"a"}`,
		`{"url":"ftp://x","api_token":"a"}`,
		`{"url":"https://x"}`,
		`{"url":"https://x","api_token":"a b"}`,
		`{"url":"https://x","api_token":"a","min_severity":6}`,
		`{"url":"https://x","api_token":"a","max_down":-1}`,
		`{"url":"https://x","api_token":"a","groups":"a*b"}`,
	} {
		if _, err := (zabbixChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Errorf("kabul edilmemeliydi: %s", cfg)
		}
	}
	raw, err := zabbixChecker{}.Normalize(json.RawMessage(`{"url":"https://z.ornek.com/zabbix/","api_token":"a"}`))
	if err != nil || !strings.Contains(string(raw), `"min_severity":3`) || !strings.Contains(string(raw), `"url":"https://z.ornek.com/zabbix"`) {
		t.Fatalf("%s %v", raw, err)
	}
	if got := (zabbixChecker{}).Target(raw); got != "z.ornek.com" {
		t.Fatalf("hedef %q", got)
	}
}
