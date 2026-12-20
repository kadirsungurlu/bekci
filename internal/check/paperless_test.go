package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPaperlessNormalize(t *testing.T) {
	c := paperlessChecker{}
	for _, bad := range []string{`{}`, `{"url":"http://x"}`, `{"url":"ftp://x","token":"a"}`, `{"url":"http://u:p@x","token":"a"}`, `{"url":"http://x?a=1","token":"a"}`, `{"url":"http://x","token":"a\nb"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:8000/ ","token":" abc ","warn_down":true}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:8000"`) || !strings.Contains(string(out), `"token":"abc"`) || !strings.Contains(string(out), `"warn_down":true`) {
		t.Fatalf("%s %v", out, err)
	}
}

func TestPaperlessCheck(t *testing.T) {
	body, code := "", 200
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/status/" {
			w.WriteHeader(404)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		if gotAuth == "Token yanlis" {
			w.WriteHeader(401)
			w.Write([]byte(`{"detail":"Invalid token."}`))
			return
		}
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	st := func(db, redis, celery, index, clf, sanity, mig string) string {
		return `{"pngx_version":"2.14.7","database":{"type":"postgresql","status":"` + db + `","migration_status":{"latest_migration":"x","unapplied_migrations":[` + mig + `]}},"tasks":{"redis_status":"` + redis + `","celery_status":"` + celery + `","index_status":"` + index + `","classifier_status":"` + clf + `","sanity_check_status":"` + sanity + `"}}`
	}
	run := func(token string, warnDown bool) Result {
		cfg, err := paperlessChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","token":"` + token + `","warn_down":` + map[bool]string{true: "true", false: "false"}[warnDown] + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return paperlessChecker{}.Check(context.Background(), cfg)
	}
	cases := []struct {
		name, body string
		code       int
		token      string
		warnDown   bool
		up         bool
		msg        string
	}{
		{"sağlıklı", st("OK", "OK", "OK", "OK", "OK", "OK", ""), 200, "abc", false, true, "sürüm 2.14.7"},
		{"redis hata", st("OK", "ERROR", "ERROR", "OK", "OK", "OK", ""), 200, "abc", false, false, "redis, celery"},
		{"db hata", st("ERROR", "OK", "OK", "OK", "OK", "OK", ""), 200, "abc", false, false, "database"},
		{"sınıflandırıcı uyarı", st("OK", "OK", "OK", "OK", "WARNING", "OK", ""), 200, "abc", false, true, "classifier"},
		{"uyarı down", st("OK", "OK", "OK", "OK", "WARNING", "OK", ""), 200, "abc", true, false, "classifier"},
		{"migration", st("OK", "OK", "OK", "OK", "OK", "OK", `"a","b"`), 200, "abc", false, true, "2 migration"},
		{"yanlış belirteç", "", 200, "yanlis", false, false, "401"},
		{"yetkisiz", `{"detail":"no"}`, 403, "abc", false, false, "yönetici"},
		{"json değil", "<html>", 200, "abc", false, false, "okunamadı"},
		{"500", "x", 500, "abc", false, false, "HTTP 500"},
	}
	for _, tc := range cases {
		body, code = tc.body, tc.code
		r := run(tc.token, tc.warnDown)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	if gotAuth != "Token abc" {
		t.Errorf("başlık %q", gotAuth)
	}
}
