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

func TestMailcowCheck(t *testing.T) {
	containers := `{"postfix-mailcow":{"type":"info","container":"postfix-mailcow","state":"running"},"dovecot-mailcow":{"type":"info","container":"dovecot-mailcow","state":"running"},"ipv6nat-mailcow":{"type":"info","container":"ipv6nat-mailcow","state":"running"}}`
	queue := `[{"queue_name":"deferred","queue_id":"A1"},{"queue_name":"active","queue_id":"B2"}]`
	version := `{"version":"2025-03b"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "anahtar" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"type":"error","msg":"authentication failed"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/get/status/containers":
			w.Write([]byte(containers))
		case "/api/v1/get/mailq/all":
			w.Write([]byte(queue))
		case "/api/v1/get/status/version":
			w.Write([]byte(version))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := mailcowChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return mailcowChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api/v1/","api_key":"anahtar"`
	want := "mailcow çalışıyor: 3/3 kapsayıcı; Posta kuyruğu 2 ileti, 1 ertelenmiş; mailcow sürümü 2025-03b"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("yalın: %+v", r)
	}
	if en := i18n.Message("en", want); en != "mailcow running: 3/3 containers; Mail queue 2 messages, 1 deferred; mailcow version 2025-03b" {
		t.Fatalf("çeviri: %q", en)
	}
	full := "mailcow posta kuyruğunda 2 ileti var, 1 ertelenmiş (sınır 1)"
	if r := run(base + `,"max_queue":1}`); r.Up || r.Message != full {
		t.Fatalf("kuyruk: %+v", r)
	}
	if en := i18n.Message("en", full); en != "mailcow mail queue has 2 messages, 1 deferred (limit 1)" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_queue":0}`); !r.Up || strings.Contains(r.Message, "kuyru") {
		t.Fatalf("kuyruk kapalı: %+v", r)
	}
	containers = `{"postfix-mailcow":{"container":"postfix-mailcow","state":"exited"},"dovecot-mailcow":{"container":"dovecot-mailcow","state":"running"},"ipv6nat-mailcow":{"container":"ipv6nat-mailcow","state":"exited"}}`
	bad := "mailcow'da 2/3 kapsayıcı çalışmıyor (sınır 0): ipv6nat-mailcow, postfix-mailcow"
	if r := run(base + `}`); r.Up || r.Message != bad {
		t.Fatalf("durmuş: %+v", r)
	}
	if en := i18n.Message("en", bad); en != "2/3 mailcow containers not running (limit 0): ipv6nat-mailcow, postfix-mailcow" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"ignore":" ipv6nat ,","max_stopped":1}`); !r.Up || !strings.HasPrefix(r.Message, "mailcow çalışıyor: 1/2 kapsayıcı; Çalışmayan kapsayıcılar sınır içinde: postfix-mailcow") {
		t.Fatalf("yok say + sınır: %+v", r)
	}
	r := run(`{"url":"` + srv.URL + `","api_key":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "anahtar yanlış ya da API kapalı") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("anahtar: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "mailcow rejected the API key: ") {
		t.Fatalf("çeviri: %q", en)
	}
	containers = `<html>`
	if r := run(base + `}`); r.Up || r.Message != "mailcow yanıtı okunamadı: adres mailcow değil olabilir" {
		t.Fatalf("html: %+v", r)
	}
	for _, cfg := range []string{`{"api_key":"a"}`, `{"url":"ftp://x","api_key":"a"}`, `{"url":"http://x"}`, `{"url":"http://x","api_key":"a b"}`, `{"url":"http://x","api_key":"a","max_stopped":-1}`, `{"url":"http://x","api_key":"a","max_queue":-2}`} {
		if _, err := (mailcowChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Fatalf("geçersiz kabul: %s", cfg)
		}
	}
	raw, _ := mailcowChecker{}.Normalize(json.RawMessage(`{"url":"https://mail.example.com","api_key":"a"}`))
	var c MailcowConfig
	json.Unmarshal(raw, &c)
	if c.MaxQueue != 100 || (mailcowChecker{}).Target(raw) != "mail.example.com" {
		t.Fatalf("varsayılan: %+v", c)
	}
}
