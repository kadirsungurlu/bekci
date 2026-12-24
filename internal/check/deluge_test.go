package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestDelugeCheck(t *testing.T) {
	connected := "true"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var req struct {
			Method string `json:"method"`
			Params []any  `json:"params"`
		}
		json.Unmarshal(b, &req)
		if req.Method == "auth.login" {
			if len(req.Params) == 1 && req.Params[0] == "gizli" {
				http.SetCookie(w, &http.Cookie{Name: "_session_id", Value: "abc", Path: "/"})
				w.Write([]byte(`{"id":1,"result":true,"error":null}`))
			} else {
				w.Write([]byte(`{"id":1,"result":false,"error":null}`))
			}
			return
		}
		if ck, err := r.Cookie("_session_id"); err != nil || ck.Value != "abc" {
			w.Write([]byte(`{"id":1,"result":null,"error":{"message":"Not authenticated","code":1}}`))
			return
		}
		switch req.Method {
		case "web.connected":
			w.Write([]byte(`{"id":1,"result":` + connected + `,"error":null}`))
		case "daemon.info":
			w.Write([]byte(`{"id":1,"result":"2.1.1","error":null}`))
		case "core.get_torrents_status":
			w.Write([]byte(`{"id":1,"result":{"a1":{"name":"debian.iso","state":"Seeding","message":"OK"},"b2":{"name":"ubuntu.iso","state":"Error","message":"No space"},"c3":{"name":"arch.iso","state":"Error","message":"Tracker"}},"error":null}`))
		case "core.get_free_space":
			w.Write([]byte(`{"id":1,"result":2147483648,"error":null}`))
		default:
			w.Write([]byte(`{"id":1,"result":null,"error":{"message":"Unknown method","code":2}}`))
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := delugeChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return delugeChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `","password":"gizli"`
	want := "Deluge: 2/3 torrent hata durumunda: arch.iso, ubuntu.iso (Deluge 2.1.1)"
	if r := run(base + `}`); r.Up || r.Message != want {
		t.Fatalf("hata: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Deluge: 2/3 torrents are in error state: arch.iso, ubuntu.iso (Deluge 2.1.1)" {
		t.Fatalf("çeviri: %q", en)
	}
	ok := "Deluge: 3 torrent, 2 hata durumunda (sınır 2), boş disk 2048 MB (Deluge 2.1.1)"
	if r := run(base + `,"max_errors":2}`); !r.Up || r.Message != ok {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", ok); en != "Deluge: 3 torrents, 2 in error state (limit 2), free disk 2048 MB (Deluge 2.1.1)" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_errors":5,"min_free_mb":4096}`); r.Up || r.Message != "Deluge: boş disk 2048 MB, sınır 4096 MB (Deluge 2.1.1)" {
		t.Fatalf("disk: %+v", r)
	}
	connected = "false"
	if r := run(base + `}`); r.Up || r.Message != "Deluge web arayüzü daemon'a bağlı değil" {
		t.Fatalf("bağlı değil: %+v", r)
	}
	r := run(`{"url":"` + srv.URL + `","password":"yanlis"}`)
	if r.Up || r.Message != "Deluge parolası reddedildi" || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("parola: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Deluge rejected the password" {
		t.Fatalf("çeviri: %q", en)
	}
}

func TestDelugeVerdictNoFree(t *testing.T) {
	up, msg := delugeVerdict(DelugeConfig{}, "", map[string]delugeTorrent{"a": {Name: "x", State: "Downloading"}}, -1)
	if !up || msg != "Deluge: 1 torrent, 0 hata durumunda (sınır 0)" {
		t.Fatalf("%v %q", up, msg)
	}
	// Sınır istenmişken okunamayan boş alan yeşil kalmamalı.
	up, msg = delugeVerdict(DelugeConfig{MinFreeMB: 100}, "", nil, -1)
	if up || !strings.Contains(msg, "boş alan bilgisi vermedi") {
		t.Fatalf("%v %q", up, msg)
	}
}

func TestDelugeNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"http://10.0.0.5:8112":       "http://10.0.0.5:8112/json",
		"http://10.0.0.5:8112/":      "http://10.0.0.5:8112/json",
		"https://ev.lan/deluge":      "https://ev.lan/deluge/json",
		"http://10.0.0.5:8112/json/": "http://10.0.0.5:8112/json",
	} {
		raw, err := delugeChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `","password":"p"}`))
		var c DelugeConfig
		json.Unmarshal(raw, &c)
		if err != nil || c.URL != want {
			t.Fatalf("%s: %+v %v", in, c, err)
		}
	}
	for _, bad := range []string{
		`{}`,
		`{"url":"http://x"}`,
		`{"url":"ftp://x","password":"p"}`,
		`{"url":"http://u:p@x","password":"p"}`,
		`{"url":"http://x?a=1","password":"p"}`,
		`{"url":"http://x","password":"p","max_errors":-1}`,
		`{"url":"http://x","password":"p","min_free_mb":-5}`,
	} {
		if _, err := (delugeChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}
