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

func TestUnraidCheck(t *testing.T) {
	array := `{"state":"STARTED","parities":[{"name":"parity","status":"DISK_OK","temp":34}],
		"disks":[{"name":"disk1","status":"DISK_OK","temp":38},{"name":"disk2","status":"DISK_OK","temp":null},{"name":"disk3","status":"DISK_NP","temp":null}],
		"caches":[{"name":"cache","status":"DISK_OK","temp":41}]}`
	parity := `{"status":"COMPLETED","progress":100,"errors":0}`
	parityErr := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "gizli-anahtar" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/graphql" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var q struct{ Query string }
		json.Unmarshal(b, &q)
		if strings.Contains(q.Query, "mutation") {
			t.Errorf("mutation gönderildi: %s", q.Query)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch {
		case strings.Contains(q.Query, "parityCheckStatus"):
			if parityErr {
				w.Write([]byte(`{"errors":[{"message":"Cannot query field \"parityCheckStatus\" on type \"UnraidArray\"."}],"data":null}`))
				return
			}
			w.Write([]byte(`{"data":{"array":{"parityCheckStatus":` + parity + `}}}`))
		case strings.Contains(q.Query, "vars"):
			w.Write([]byte(`{"data":{"vars":{"version":"7.2.0"}}}`))
		case strings.Contains(q.Query, "state"):
			w.Write([]byte(`{"data":{"array":` + array + `}}`))
		default:
			w.Write([]byte(`{"errors":[{"message":"bilinmeyen"}]}`))
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := unraidChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return unraidChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/graphql","api_key":"gizli-anahtar"`
	want := "Unraid dizisi çalışıyor: 4 disk; Unraid sürümü 7.2.0"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Unraid array is running: 4 disks; Unraid version 7.2.0" {
		t.Fatalf("çeviri: %q", en)
	}
	parity = `{"status":"RUNNING","progress":42.4,"errors":0}`
	want = "Unraid dizisi çalışıyor: 4 disk; parite denetimi sürüyor %42; Unraid sürümü 7.2.0"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("parite: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Unraid array is running: 4 disks; parity check running 42%; Unraid version 7.2.0" {
		t.Fatalf("çeviri parite: %q", en)
	}
	parityErr = true
	if r := run(base + `}`); !r.Up || r.Message != "Unraid dizisi çalışıyor: 4 disk; Unraid sürümü 7.2.0" {
		t.Fatalf("parite alanı yok: %+v", r)
	}
	r := run(base + `,"max_temp":40}`)
	if r.Up || r.Message != "Unraid: 1 disk 40°C üstünde: cache 41°C" {
		t.Fatalf("sıcaklık: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Unraid: 1 disks above 40°C: cache 41°C" {
		t.Fatalf("çeviri sıcaklık: %q", en)
	}
	array = `{"state":"STARTED","parities":[{"name":"parity","status":"DISK_DSBL","temp":null}],
		"disks":[{"name":"disk1","status":"DISK_OK"},{"name":"disk2","status":"DISK_NP_MISSING"},
		{"name":"disk3","status":"DISK_INVALID"},{"name":"disk4","status":"DISK_WRONG"},{"name":"disk5","status":"DISK_NEW"}],"caches":[]}`
	r = run(base + `}`)
	if r.Up || r.Message != "Unraid: 5 disk sorunlu: parity (DSBL), disk2 (NP_MISSING), disk3 (INVALID), disk4 (WRONG), disk5 (NEW)" {
		t.Fatalf("sorunlu: %+v", r)
	}
	if r := run(base + `,"max_bad":5}`); !r.Up || !strings.HasPrefix(r.Message, "Unraid dizisi çalışıyor: 6 disk; sorunlu disk 5 (sınır 5)") {
		t.Fatalf("sınır: %+v", r)
	}
	array = `{"state":"STOPPED","parities":[],"disks":[],"caches":[]}`
	r = run(base + `}`)
	if r.Up || r.Message != "Unraid dizisi başlatılmamış: STOPPED" {
		t.Fatalf("durmuş: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Unraid array is not started: STOPPED" {
		t.Fatalf("çeviri durmuş: %q", en)
	}
	r = run(`{"url":"` + srv.URL + `","api_key":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("401: %+v", r)
	}
	if en := i18n.Message("en", r.Message); strings.Contains(en, "reddetti") {
		t.Fatalf("çeviri 401: %q", en)
	}
}

func TestUnraidVerdictMany(t *testing.T) {
	var a unraidArray
	a.State = "STARTED"
	for _, n := range []string{"d1", "d2", "d3", "d4", "d5", "d6", "d7"} {
		a.Disks = append(a.Disks, unraidDisk{Name: n, Status: "DISK_DSBL"})
	}
	up, msg := unraidVerdict(UnraidConfig{}, a)
	if up || msg != "Unraid: 7 disk sorunlu: d1 (DSBL), d2 (DSBL), d3 (DSBL), d4 (DSBL), d5 (DSBL) ve 2 disk daha" {
		t.Fatalf("çok: %v %q", up, msg)
	}
	if en := i18n.Message("en", msg); en != "Unraid: 7 disks have problems: d1 (DSBL), d2 (DSBL), d3 (DSBL), d4 (DSBL), d5 (DSBL) and 2 more disks" {
		t.Fatalf("çeviri: %q", en)
	}
	e := 3
	if s := unraidParityText(unraidParity{Status: "COMPLETED", Errors: &e}); s != "son parite denetiminde 3 hata" {
		t.Fatalf("parite hata: %q", s)
	}
}

func TestUnraidNormalize(t *testing.T) {
	raw, err := unraidChecker{}.Normalize(json.RawMessage(`{"url":" https://tower.local/graphql/ ","api_key":" abc "}`))
	var c UnraidConfig
	json.Unmarshal(raw, &c)
	if err != nil || c.URL != "https://tower.local" || c.APIKey != "abc" {
		t.Fatalf("normalize: %+v %v", c, err)
	}
	for _, bad := range []string{
		`{"url":"","api_key":"a"}`,
		`{"url":"ftp://x","api_key":"a"}`,
		`{"url":"https://u:p@x","api_key":"a"}`,
		`{"url":"https://x?a=1","api_key":"a"}`,
		`{"url":"https://x"}`,
		`{"url":"https://x","api_key":"a b"}`,
		`{"url":"https://x","api_key":"a","max_bad":-1}`,
		`{"url":"https://x","api_key":"a","max_temp":200}`,
	} {
		if _, err := (unraidChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçmemeliydi: %s", bad)
		}
	}
}
