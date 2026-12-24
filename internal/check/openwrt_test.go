package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestOpenWrtCheck(t *testing.T) {
	info := `{"uptime":200000,"load":[32768,16384,8192],"memory":{"total":1000,"free":300,"buffered":50,"cached":100,"available":500}}`
	ifaces := `{"interface":[{"interface":"wan","up":true},{"interface":"wan6","up":false},{"interface":"lan","up":true}]}`
	aclDeny, ifErr := false, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ubus" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var req struct {
			ID     int               `json:"id"`
			Params []json.RawMessage `json:"params"`
		}
		b, _ := io.ReadAll(r.Body)
		if json.Unmarshal(b, &req) != nil || len(req.Params) != 4 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var sid, obj, method string
		json.Unmarshal(req.Params[0], &sid)
		json.Unmarshal(req.Params[1], &obj)
		json.Unmarshal(req.Params[2], &method)
		reply := func(res string) {
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":` + res + `}`))
		}
		if obj == "session" && method == "login" {
			var a struct{ Username, Password string }
			json.Unmarshal(req.Params[3], &a)
			if a.Username != "izle" || a.Password != "gizli" {
				reply(`[6]`)
				return
			}
			reply(`[0,{"ubus_rpc_session":"abc","timeout":60}]`)
			return
		}
		if sid != "abc" {
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32002,"message":"Access denied"}}`))
			return
		}
		switch obj + "." + method {
		case "system.board":
			reply(`[0,{"model":"GL.iNet GL-MT3000","hostname":"gw","release":{"distribution":"OpenWrt","version":"23.05.3"}}]`)
		case "system.info":
			reply(`[0,` + info + `]`)
		case "network.interface.dump":
			if aclDeny {
				w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32002,"message":"Access denied"}}`))
				return
			}
			if ifErr == "takili" {
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				return
			}
			if ifErr != "" {
				w.Write([]byte(ifErr))
				return
			}
			reply(`[0,` + ifaces + `]`)
		default:
			reply(`[3]`)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := openwrtChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return openwrtChecker{}.Check(context.Background(), raw)
	}
	base := `"url":"` + srv.URL + `/ubus/","username":"izle","password":"gizli"`

	r := run(`{` + base + `}`)
	want := "OpenWrt çalışıyor: GL.iNet GL-MT3000; sürüm 23.05.3; açık kalma 2 gün 7 saat; yük 0.50; boş bellek %50; arayüz çalışıyor 1"
	if !r.Up || r.Message != want {
		t.Fatalf("varsayılan wan: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "OpenWrt is running: GL.iNet GL-MT3000; version 23.05.3; uptime 2 days 7 hours; load 0.50; free memory 50%; 1 interfaces up" {
		t.Fatalf("EN: %q", en)
	}

	r = run(`{` + base + `,"interfaces":"wan*, guest","max_load":0}`)
	if r.Up || r.Message != "OpenWrt: çalışmayan arayüz: wan6, guest (yok)" {
		t.Fatalf("arayüz: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "OpenWrt: interfaces not up: wan6, guest (missing)" {
		t.Fatalf("EN arayüz: %q", en)
	}

	info = `{"uptime":300,"load":[196608,0,0],"memory":{"total":1000,"free":50,"buffered":0,"cached":0}}`
	r = run(`{` + base + `,"max_load":2,"interfaces":""}`)
	if r.Up || r.Message != "OpenWrt: yük 3.00 > 2; boş bellek %5 < %10" {
		t.Fatalf("yük/bellek: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "OpenWrt: load 3.00 > 2; free memory 5% < 10%" {
		t.Fatalf("EN yük: %q", en)
	}
	r = run(`{` + base + `,"min_free_mem_pct":0,"interfaces":""}`)
	if !r.Up || !strings.Contains(r.Message, "yeni başladı, açık kalma 5 dk") || strings.Contains(r.Message, "arayüz") {
		t.Fatalf("yeni başladı: %+v", r)
	}

	// gerçek OpenWrt: netifd yokken -32000, takılıyken 200 başlığı gelir gövde gelmez
	ifErr = `{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"Object not found"}}`
	r = run(`{` + base + `,"min_free_mem_pct":0}`)
	if r.Up || r.Message != "OpenWrt network.interface nesnesini bulamadı: cihazda netifd çalışmıyor olabilir" {
		t.Fatalf("netifd yok: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "OpenWrt could not find the network.interface object: netifd may not be running on the device" {
		t.Fatalf("EN netifd: %q", en)
	}
	ifErr = "takili"
	raw, _ := openwrtChecker{}.Normalize(json.RawMessage(`{` + base + `,"min_free_mem_pct":0}`))
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	r = openwrtChecker{}.Check(ctx, raw)
	if r.Up || r.Message != "OpenWrt network.interface dump yanıtı gelmedi (zaman aşımı): cihazda netifd takılmış olabilir" {
		t.Fatalf("netifd takılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "No OpenWrt network.interface dump response (timeout): netifd may be stuck on the device" {
		t.Fatalf("EN takılı: %q", en)
	}
	ifErr = ""

	aclDeny = true
	r = run(`{` + base + `,"min_free_mem_pct":0}`)
	if r.Up || !strings.Contains(r.Message, "network.interface dump") || !strings.Contains(r.Message, "acl.d") {
		t.Fatalf("ACL: %+v", r)
	}

	r = run(`{"url":"` + srv.URL + `","username":"izle","password":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "parolayı reddetti") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("parola: %+v", r)
	}
}

func TestOpenWrtNormalize(t *testing.T) {
	raw, err := openwrtChecker{}.Normalize(json.RawMessage(`{"url":"https://192.168.1.1/cgi-bin/luci/"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c OpenWrtConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://192.168.1.1" || c.Username != "root" || c.Interfaces != "wan" || c.MinFreeMemPct != 10 {
		t.Fatalf("varsayılanlar: %+v", c)
	}
	if (openwrtChecker{}).Target(raw) != "192.168.1.1" {
		t.Fatal("target")
	}
	for in, want := range map[string]string{
		"https://192.168.1.1/cgi-bin/luci/admin/status/overview":     "https://192.168.1.1",
		"http://192.168.1.1/cgi-bin/luci/admin/network?x=1#tab":      "http://192.168.1.1",
		"http://192.168.1.1/ubus/":                                   "http://192.168.1.1",
		"https://ag.ornek.com/router/cgi-bin/luci/admin/status/logs": "https://ag.ornek.com/router",
	} {
		raw, err := openwrtChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		var c OpenWrtConfig
		json.Unmarshal(raw, &c)
		if err != nil || c.URL != want {
			t.Errorf("%s -> %q %v", in, c.URL, err)
		}
	}
	for _, bad := range []string{
		`{"url":"ftp://x"}`,
		`{"url":"https://x?a=1"}`,
		`{"url":"https://x","username":"a b"}`,
		`{"url":"https://x","max_load":-1}`,
		`{"url":"https://x","min_free_mem_pct":101}`,
		`{"url":"https://x","interfaces":"a*b"}`,
	} {
		if _, err := (openwrtChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		}
	}
}
