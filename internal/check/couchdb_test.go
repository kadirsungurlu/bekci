package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCouchDBNormalize(t *testing.T) {
	n, err := (couchdbChecker{}).Normalize(json.RawMessage(`{"url":"http://c.example.com:5984/","password":"x","max_missing":3}`))
	if err != nil {
		t.Fatal(err)
	}
	var c CouchDBConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://c.example.com:5984" || c.Password != "" || c.MaxMissing != 0 {
		t.Errorf("%+v", c)
	}
	for _, a := range []string{"http://x:5984/_utils/", "http://x:5984/_utils", "http://x:5984/_utils/#/_all_dbs"} {
		b, _ := json.Marshal(CouchDBConfig{URL: a})
		n, err := (couchdbChecker{}).Normalize(b)
		if err != nil {
			t.Fatalf("%s: %v", a, err)
		}
		json.Unmarshal(n, &c)
		if c.URL != "http://x:5984" {
			t.Errorf("%s -> %s", a, c.URL)
		}
	}
	bad := []string{`{"url":""}`, `{"url":"#"}`, `{"url":"ftp://x"}`, `{"url":"http://x/db"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","max_missing":-1}`, `{"url":"http://x","username":"a:b"}`}
	for _, s := range bad {
		if _, err := (couchdbChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestCouchDBCheck(t *testing.T) {
	cases := []struct {
		name, up, mem   string
		upCode, memCode int
		membership      bool
		maxMissing      int
		want            bool
		msg             string
	}{
		{"yalnız up", `{"status":"ok","seeds":{}}`, ``, 200, 200, false, 0, true, "CouchDB çalışıyor"},
		{"bakım", `{"status":"maintenance_mode"}`, ``, 404, 200, false, 0, false, "bakım kipinde"},
		{"başka yanıt", `<html>`, ``, 200, 200, false, 0, false, "/_up ucu"},
		{"kimlik", `{"error":"unauthorized"}`, ``, 401, 200, false, 0, false, "kimliği reddetti"},
		{"küme tam", `{"status":"ok"}`, `{"all_nodes":["a","b","c"],"cluster_nodes":["a","b","c"]}`, 200, 200, true, 0, true, "3/3 küme düğümü bağlı"},
		{"eksik", `{"status":"ok"}`, `{"all_nodes":["a"],"cluster_nodes":["a","c","b"]}`, 200, 200, true, 1, false, "2/3 küme düğümü bağlı değil (sınır 1): b, c"},
		{"sınır içinde", `{"status":"ok"}`, `{"all_nodes":["a","b"],"cluster_nodes":["a","b","c"]}`, 200, 200, true, 1, true, "sınır içinde: c"},
		{"yönetici değil", `{"status":"ok"}`, `{"error":"unauthorized"}`, 200, 401, true, 0, false, "sunucu yöneticisi"},
		{"üyelik bozuk", `{"status":"ok"}`, `{}`, 200, 200, true, 0, false, "üyeliği okunamadı"},
	}
	for _, c := range cases {
		var user string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, _, _ = r.BasicAuth()
			switch r.URL.Path {
			case "/_up":
				w.WriteHeader(c.upCode)
				w.Write([]byte(c.up))
			case "/_membership":
				w.WriteHeader(c.memCode)
				w.Write([]byte(c.mem))
			default:
				w.WriteHeader(404)
			}
		}))
		cfg, _ := json.Marshal(CouchDBConfig{URL: srv.URL, Username: "admin", Password: "gizli", Membership: c.membership, MaxMissing: c.maxMissing})
		raw, err := (couchdbChecker{}).Normalize(cfg)
		if err != nil {
			t.Fatal(err)
		}
		r := (couchdbChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.want || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
		if user != "admin" {
			t.Errorf("%s: Basic kimlik gönderilmedi", c.name)
		}
	}
}
