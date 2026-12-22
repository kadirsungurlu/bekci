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

func TestHestiaCheck(t *testing.T) {
	body := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		r.ParseForm()
		if r.PostForm.Get("cmd") != "v-list-sys-services" || r.PostForm.Get("arg1") != "json" || r.PostForm.Get("returncode") != "no" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.PostForm.Get("hash") != "AK1:SK_2" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte("Error: authentication failed\n"))
			return
		}
		w.Write([]byte(body))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := hestiaChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return hestiaChecker{}.Check(context.Background(), raw)
	}
	cfg := `{"url":"` + srv.URL + `/api/","access_key":"AK1","secret_key":"SK_2"}`
	body = `{"nginx":{"SYSTEM":"web server","STATE":"running","CPU":"0.1"},"exim4":{"SYSTEM":"mail server","STATE":"running"}}`
	ok := "HestiaCP: 2 servis çalışıyor"
	if r := run(cfg); !r.Up || r.Message != ok {
		t.Fatalf("temiz: %+v", r)
	}
	if en := i18n.Message("en", ok); en != "HestiaCP: 2 services running" {
		t.Fatalf("çeviri: %q", en)
	}
	body = `{"nginx":{"STATE":"running"},"mariadb":{"STATE":"stopped"},"bind9":{"STATE":"Stopped"}}`
	down := "HestiaCP: 2 servis çalışmıyor: bind9, mariadb"
	if r := run(cfg); r.Up || r.Message != down {
		t.Fatalf("durmuş: %+v", r)
	}
	if en := i18n.Message("en", down); en != "HestiaCP: 2 services not running: bind9, mariadb" {
		t.Fatalf("çeviri: %q", en)
	}
	// süzgeç: büyük/küçük harf, bulunamayan down
	if r := run(`{"url":"` + srv.URL + `","access_key":"AK1","secret_key":"SK_2","services":" NGINX "}`); !r.Up || r.Message != "HestiaCP: 1 servis çalışıyor" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","access_key":"AK1","secret_key":"SK_2","services":"nginx,fail2ban"}`); r.Up || r.Message != "HestiaCP: servis bulunamadı: fail2ban" {
		t.Fatalf("süzgeç yok: %+v", r)
	}
	body = `{}`
	if r := run(cfg); r.Up || r.Message != "HestiaCP servis listesi boş" {
		t.Fatalf("boş: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","access_key":"AK1","secret_key":"yanlis"}`); r.Up || r.Message != "HestiaCP anahtarı reddedildi: Error: authentication failed" {
		t.Fatalf("401: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "HestiaCP key rejected: Error: authentication failed" {
		t.Fatalf("çeviri: %q", en)
	}
	body = "Error: command not allowed for this key"
	if r := run(cfg); r.Up || r.Message != "HestiaCP API hata verdi: Error: command not allowed for this key" {
		t.Fatalf("izin: %+v", r)
	}
	body = `<html>login</html>`
	if r := run(cfg); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("Hestia değil: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/yok","access_key":"AK1","secret_key":"SK_2"}`); r.Up || r.Message != "HestiaCP yanıtı HTTP 404" {
		t.Fatalf("404: %+v", r)
	}
}

func TestHestiaNormalize(t *testing.T) {
	raw, err := hestiaChecker{}.Normalize(json.RawMessage(`{"url":"https://h.ornek.com:8083/api/","access_key":" a1 ","secret_key":"s-2","services":" nginx , ,exim4 "}`))
	var c HestiaConfig
	json.Unmarshal(raw, &c)
	if err != nil || c.URL != "https://h.ornek.com:8083" || c.AccessKey != "a1" || c.Services != "nginx,exim4" {
		t.Fatalf("%+v %v", c, err)
	}
	for _, bad := range []string{`{}`, `{"url":"https://h","access_key":"a"}`, `{"url":"ftp://h","access_key":"a","secret_key":"b"}`, `{"url":"https://h?x=1","access_key":"a","secret_key":"b"}`, `{"url":"https://h","access_key":"a:b","secret_key":"c"}`, `{"url":"https://u:p@h","access_key":"a","secret_key":"b"}`} {
		if _, err := (hestiaChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
