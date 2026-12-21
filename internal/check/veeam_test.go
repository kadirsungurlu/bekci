package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestVeeamCheck(t *testing.T) {
	jobs := ""
	logout := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-version") != "1.1-rev0" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Path == "/api/oauth2/token" {
			r.ParseForm()
			if r.Method != http.MethodPost || r.Form.Get("grant_type") != "password" || r.Form.Get("username") != `ALAN\izle` || r.Form.Get("password") != "gizli" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"access_token":"tk1","token_type":"bearer","expires_in":900}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer tk1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch r.URL.Path {
		case "/api/oauth2/logout":
			logout++
		case "/api/v1/serverInfo":
			w.Write([]byte(`{"vbrId":"x","name":"vbr01","buildVersion":"12.3.1.1139"}`))
		case "/api/v1/jobs/states":
			n := strings.Count(jobs, "{")
			fmt.Fprintf(w, `{"data":[%s],"pagination":{"total":%d,"count":%d,"skip":0,"limit":500}}`, jobs, n, n)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := veeamChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return veeamChecker{}.Check(context.Background(), raw)
	}
	j := func(name, st, res string) string {
		return fmt.Sprintf(`{"id":"1","name":%q,"type":"Backup","status":%q,"lastResult":%q}`, name, st, res)
	}
	list := func(xs ...string) string { return strings.Join(xs, ",") }
	base := `{"url":"` + srv.URL + `/api/v1/","username":"ALAN\\izle","password":"gizli"`
	jobs = list(j("SQL", "inactive", "Success"), j("Dosya", "running", "Warning"), j("Eski", "disabled", "Failed"))
	want := "Veeam çalışıyor: 2 iş; uyarılı 1; şu an çalışan 1; Veeam sürümü 12.3.1.1139"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if logout != 1 {
		t.Fatalf("oturum kapatılmadı: %d", logout)
	}
	if en := i18n.Message("en", want); en != "Veeam is running: 2 jobs; 1 with warnings; 1 running now; Veeam version 12.3.1.1139" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"warn_down":true}`); r.Up || r.Message != "Veeam: 1/2 iş uyarıyla bitti: Dosya" {
		t.Fatalf("uyarı: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "Veeam: 1/2 jobs finished with warnings: Dosya" {
		t.Fatalf("çeviri uyarı: %q", en)
	}
	jobs = list(j("SQL", "inactive", "Failed"), j("Dosya", "inactive", "Success"), j("VM", "inactive", "Failed"))
	if r := run(base + `}`); r.Up || r.Message != "Veeam: 2/3 iş başarısız: SQL, VM" {
		t.Fatalf("başarısız: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "Veeam: 2/3 jobs failed: SQL, VM" {
		t.Fatalf("çeviri down: %q", en)
	}
	if en := i18n.Message("en", "Veeam: 7/9 iş başarısız: a, b, c, d, e ve 2 iş daha"); en != "Veeam: 7/9 jobs failed: a, b, c, d, e and 2 more jobs" {
		t.Fatalf("çeviri 5+: %q", en)
	}
	r := run(base + `,"max_failed":2}`)
	if !r.Up || r.Message != "Veeam çalışıyor: 3 iş; başarısız 2 (sınır 2); Veeam sürümü 12.3.1.1139" {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Veeam is running: 3 jobs; 2 failed (limit 2); Veeam version 12.3.1.1139" {
		t.Fatalf("çeviri sınır: %q", en)
	}
	if r := run(base + `,"jobs":"VM*,Dosya"}`); r.Up || r.Message != "Veeam: 1/2 iş başarısız: VM" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"jobs":"yok*"}`); r.Up || !strings.Contains(r.Message, "süzgece uyan") {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"ALAN\\izle","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("kimlik: %+v", r)
	}
	if r := run(base + `,"api_version":"1.2-rev0"}`); r.Up || !strings.Contains(r.Message, "HTTP 400") {
		t.Fatalf("sürüm başlığı: %+v", r)
	}
}

func TestVeeamNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","username":"a","password":"b"}`, `{"url":"https://x","username":"a"}`, `{"url":"https://u:p@x","username":"a","password":"b"}`, `{"url":"https://x","username":"a","password":"b","max_failed":-1}`, `{"url":"https://x","username":"a","password":"b","jobs":"a*b"}`, `{"url":"https://x","username":"a","password":"b","api_version":"v1"}`} {
		if _, err := (veeamChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := veeamChecker{}.Normalize(json.RawMessage(`{"url":" https://vbr.ornek.com:9419/api/ ","username":" izle ","password":"p","jobs":" a , ,b* "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c VeeamConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://vbr.ornek.com:9419" || c.Username != "izle" || c.APIVersion != "1.1-rev0" || c.Jobs != "a,b*" {
		t.Fatalf("%+v", c)
	}
	if got := (veeamChecker{}).Target(raw); got != "vbr.ornek.com:9419" {
		t.Fatal(got)
	}
}
