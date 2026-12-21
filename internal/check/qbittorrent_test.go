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

func TestQBittorrentCheck(t *testing.T) {
	all := `[{"name":"debian.iso","state":"uploading"},{"name":"ubuntu.iso","state":"error"},
{"name":"arch.iso","state":"missingFiles"},{"name":"fedora.iso","state":"stalledDL"},{"name":"mint.iso","state":"stalledUP"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/auth/login" {
			r.ParseForm()
			if r.PostForm.Get("username") == "admin" && r.PostForm.Get("password") == "gizli" {
				http.SetCookie(w, &http.Cookie{Name: "SID", Value: "s1", Path: "/"})
				w.Write([]byte("Ok."))
				return
			}
			w.Write([]byte("Fails."))
			return
		}
		if ck, err := r.Cookie("SID"); err != nil || ck.Value != "s1" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/api/v2/app/version":
			w.Write([]byte("v5.0.3"))
		case "/api/v2/torrents/info":
			if r.URL.Query().Get("category") == "linux" {
				w.Write([]byte(`[{"name":"debian.iso","state":"uploading"},{"name":"fedora.iso","state":"stalledDL"}]`))
				return
			}
			w.Write([]byte(all))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := qbittorrentChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return qbittorrentChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api/v2","username":"admin","password":"gizli"`
	want := "qBittorrent: 2/5 torrent hatalı: arch.iso, ubuntu.iso (qBittorrent v5.0.3)"
	if r := run(base + `}`); r.Up || r.Message != want {
		t.Fatalf("hatalı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "qBittorrent: 2/5 torrents in error: arch.iso, ubuntu.iso (qBittorrent v5.0.3)" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_errored":2}`); !r.Up || r.Message != "qBittorrent: 5 torrent, 2 hatalı (sınır 2), 1 takılı (qBittorrent v5.0.3)" {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"category":"linux"}`); !r.Up || r.Message != "qBittorrent: 2 torrent, 1 takılı (qBittorrent v5.0.3)" {
		t.Fatalf("kategori: %+v", r)
	}
	if r := run(base + `,"category":"linux","max_stalled":1}`); !r.Up {
		t.Fatalf("takılı sınırda: %+v", r)
	}
	if r := run(base + `,"max_errored":5,"max_stalled":1}`); !r.Up {
		t.Fatalf("takılı 1 sınır 1: %+v", r)
	}
	r := run(`{"url":"` + srv.URL + `","username":"admin","password":"yanlisparola"}`)
	if r.Up || r.Message != "qBittorrent girişi başarısız: kullanıcı adı ya da parola yanlış" {
		t.Fatalf("yanlış parola: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `"}`); r.Up || !strings.Contains(r.Message, "HTTP 403") {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if got := qbittorrentVerdictMsg(QBittorrentConfig{MaxErrored: 5, MaxStalled: 0}, []qbTorrent{{Name: "a", State: "stalledDL"}, {Name: "b", State: "stalledDL"}}); got != "qBittorrent: 2 torrent, 2 takılı" {
		t.Fatalf("takılı kapalı: %q", got)
	}
	if ok, m := qbittorrentVerdict(QBittorrentConfig{MaxStalled: 1}, "", []qbTorrent{{Name: "a", State: "stalledDL"}, {Name: "b", State: "stalledDL"}}); ok || m != "qBittorrent: 2/2 torrent indirmede takıldı: a, b" {
		t.Fatalf("takılı: %v %q", ok, m)
	}
}

func qbittorrentVerdictMsg(c QBittorrentConfig, ts []qbTorrent) string {
	_, m := qbittorrentVerdict(c, "", ts)
	return m
}

func TestQBittorrentNormalize(t *testing.T) {
	raw, err := qbittorrentChecker{}.Normalize(json.RawMessage(`{"url":"https://qb.ornek.com/api/v2/torrents/info","username":" admin ","category":" tv "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c QBittorrentConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://qb.ornek.com" || c.Username != "admin" || c.Category != "tv" {
		t.Fatalf("%+v", c)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://a:b@x"}`, `{"url":"http://x","password":"p"}`, `{"url":"http://x","max_errored":-1}`, `{"url":"http://x?a=1"}`} {
		if _, err := (qbittorrentChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}
