package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCeleryCheck(t *testing.T) {
	workers := `{"celery@web1": true, "celery@web2": true}`
	queues := `{"active_queues": [{"name": "celery", "messages": 3}, {"name": "mail", "messages": 0}]}`
	needAuth := false
	refreshed, afterRefresh := 0, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if needAuth {
			if u, p, ok := r.BasicAuth(); !ok || u != "admin" || p != "gizli" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		switch r.URL.Path {
		case "/flower/api/workers":
			if r.URL.Query().Get("refresh") == "1" {
				refreshed++
				if afterRefresh != "" {
					queues = afterRefresh
				}
				w.Write([]byte(`{}`))
				return
			}
			if r.URL.Query().Get("status") != "true" {
				t.Errorf("status sorgusu yok: %s", r.URL.RawQuery)
			}
			w.Write([]byte(workers))
		case "/flower/api/queues/length":
			w.Write([]byte(queues))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := celeryChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return celeryChecker{}.Check(context.Background(), raw)
	}
	u := `"url":"` + srv.URL + `/flower/"`
	if r := run(`{` + u + `}`); !r.Up || r.Message != "Celery sağlıklı: 2/2 işçi çevrimiçi" {
		t.Fatalf("varsayılan: %+v", r)
	}
	if r := run(`{` + u + `,"max_queue":10}`); !r.Up || !strings.Contains(r.Message, "en uzun kuyruk celery 3") {
		t.Fatalf("kuyruk: %+v", r)
	}
	if r := run(`{` + u + `,"max_queue":2}`); r.Up || !strings.Contains(r.Message, "kuyruk celery: 3 bekleyen ileti (sınır 2)") {
		t.Fatalf("kuyruk aşımı: %+v", r)
	}
	if r := run(`{` + u + `,"max_queue":2,"queues":"mail"}`); !r.Up {
		t.Fatalf("kuyruk süzgeci: %+v", r)
	}
	if r := run(`{` + u + `,"max_queue":2,"queues":"yok"}`); r.Up || !strings.Contains(r.Message, "kuyruk bulunamadı: yok") {
		t.Fatalf("eksik kuyruk: %+v", r)
	}
	if refreshed != 1 {
		t.Fatalf("eksik kuyrukta yenileme sayısı %d", refreshed)
	}
	// Sonradan başlayan işçinin kuyruğu Flower yenilenince görünür.
	afterRefresh = `{"active_queues": [{"name": "celery", "messages": 3}, {"name": "gec", "messages": 5}]}`
	if r := run(`{` + u + `,"max_queue":2,"queues":"gec"}`); r.Up || !strings.Contains(r.Message, "kuyruk gec: 5 bekleyen ileti (sınır 2)") || refreshed != 2 {
		t.Fatalf("yenilenen kuyruk: %+v %d", r, refreshed)
	}
	if r := run(`{` + u + `,"max_queue":10,"queues":"gec"}`); !r.Up || refreshed != 2 {
		t.Fatalf("bulunan kuyrukta yenileme olmamalı: %+v %d", r, refreshed)
	}
	workers = `{"celery@web1": true, "celery@web2": false, "celery@eski": false}`
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "2 çevrimdışı işçi (sınır 0): celery@eski, celery@web2; Flower kapanan işçiyi unutmaz") {
		t.Fatalf("çevrimdışı: %+v", r)
	}
	if r := run(`{` + u + `,"max_offline":2}`); !r.Up || r.Message != "Celery sağlıklı: 1/3 işçi çevrimiçi" {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(`{` + u + `,"max_offline":2,"min_online":2}`); r.Up || !strings.Contains(r.Message, "1 çevrimiçi işçi (en az 2)") {
		t.Fatalf("en az: %+v", r)
	}
	if r := run(`{` + u + `,"workers":"web1"}`); !r.Up || r.Message != "Celery sağlıklı: 1/1 işçi çevrimiçi" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{` + u + `,"workers":"celery@web2, web3"}`); r.Up || !strings.Contains(r.Message, "işçi bulunamadı: web3") || !strings.Contains(r.Message, "1 çevrimdışı işçi (sınır 0): celery@web2") {
		t.Fatalf("süzgeç eksik: %+v", r)
	}
	workers = `{}`
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "hiç işçi görmüyor") {
		t.Fatalf("boş: %+v", r)
	}
	workers = `{"celery@web1": true}`
	needAuth = true
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "FLOWER_UNAUTHENTICATED_API") {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if r := run(`{` + u + `,"username":"admin","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "kimlik reddi") {
		t.Fatalf("yanlış parola: %+v", r)
	}
	if r := run(`{` + u + `,"username":"admin","password":"gizli"}`); !r.Up {
		t.Fatalf("kimlikli: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") && !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("önek yok: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","max_offline":-1}`, `{"url":"http://x","max_queue":-1}`} {
		if _, err := (celeryChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
	raw, _ := celeryChecker{}.Normalize(json.RawMessage(`{"url":"http://x","queues":"a","username":" ","password":"p"}`))
	if strings.Contains(string(raw), `"queues"`) || strings.Contains(string(raw), `"password"`) {
		t.Errorf("temizlenmedi: %s", raw)
	}
}
