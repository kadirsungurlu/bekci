package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestMWAACheck(t *testing.T) {
	var body, path string
	code := 0
	errType := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/airflow/aws4_request") {
			w.WriteHeader(400)
			return
		}
		if errType != "" {
			w.Header().Set("X-Amzn-Errortype", errType)
		}
		if code != 0 {
			w.WriteHeader(code)
		}
		w.Write([]byte(body))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := mwaaChecker{}
	run := func(extra string) Result {
		cfg := `{"environment":"veri-akisi","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	env := func(st, extra string) string {
		return `{"Environment":{"Name":"veri-akisi","Status":"` + st + `","AirflowVersion":"2.10.3"` + extra + `}}`
	}
	failed := `,"LastUpdate":{"Status":"FAILED","Error":{"ErrorCode":"INCORRECT_CONFIGURATION","ErrorMessage":"requirements.txt yuklenemedi\nikinci satir"}}`

	body = env("AVAILABLE", `,"LastUpdate":{"Status":"SUCCESS"}`)
	r := run("")
	if !r.Up || r.Message != "MWAA: veri-akisi ortamı kullanılabilir (Airflow 2.10.3)" || path != "/environments/veri-akisi" {
		t.Fatalf("kullanılabilir: %+v %s", r, path)
	}
	assertEnglish(t, r.Message)

	body = env("AVAILABLE", failed)
	r = run("")
	if r.Up || !strings.Contains(r.Message, "INCORRECT_CONFIGURATION: requirements.txt yuklenemedi") || strings.Contains(r.Message, "ikinci") {
		t.Fatalf("son güncelleme hatası: %+v", r)
	}
	assertEnglish(t, r.Message)
	r = run(`,"last_update_ok":true`)
	if !r.Up || !strings.Contains(r.Message, "son güncelleme başarısız") {
		t.Fatalf("last_update_ok: %+v", r)
	}
	assertEnglish(t, r.Message)

	for _, st := range []string{"CREATE_FAILED", "UPDATE_FAILED", "UNAVAILABLE", "DELETING", "DELETED"} {
		body = env(st, "")
		if r = run(""); r.Up || !strings.Contains(r.Message, st) {
			t.Fatalf("%s: %+v", st, r)
		}
		assertEnglish(t, r.Message)
	}
	body = env("UPDATE_FAILED", failed)
	if r = run(""); r.Up || !strings.Contains(r.Message, "INCORRECT_CONFIGURATION") {
		t.Fatalf("UPDATE_FAILED hata: %+v", r)
	}

	for _, st := range []string{"CREATING", "UPDATING", "ROLLING_BACK", "CREATING_SNAPSHOT", "PENDING", "MAINTENANCE"} {
		body = env(st, "")
		if r = run(""); !r.Up || !strings.Contains(r.Message, "bekleniyor") {
			t.Fatalf("%s: %+v", st, r)
		}
		assertEnglish(t, r.Message)
	}

	body, code, errType = `{"Message":"Environment veri-akisi not found"}`, 404, "ResourceNotFoundException"
	if r = run(""); r.Up || r.Message != "MWAA ortamı eu-central-1 bölgesinde bulunamadı: veri-akisi" {
		t.Fatalf("bulunamadı: %+v", r)
	}
	assertEnglish(t, r.Message)
	code, errType = 403, "AccessDeniedException"
	if r = run(""); r.Up || !strings.Contains(r.Message, "airflow:GetEnvironment") {
		t.Fatalf("erişim: %+v", r)
	}
	assertEnglish(t, r.Message)
	code, errType = 0, ""
	body = `{"foo":1}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "MWAA API") {
		t.Fatalf("biçim: %+v", r)
	}
}

func TestMWAAVerdictTransientLimit(t *testing.T) {
	now := time.Now()
	c := MWAAConfig{Environment: "e", TransientMaxMin: 30}
	up, msg := mwaaVerdict(mwaaEnv{Name: "e", Status: "UPDATING"}, c, now.Add(-45*time.Minute), now)
	if up || !strings.Contains(msg, "45 dakikadır UPDATING") {
		t.Fatalf("%v %s", up, msg)
	}
	if en := i18n.Message("en", msg); en != "MWAA: environment e has been in state UPDATING for 45 minutes (updating)" {
		t.Fatalf("en: %s", en)
	}
	if up, _ = mwaaVerdict(mwaaEnv{Name: "e", Status: "UPDATING"}, c, now.Add(-10*time.Minute), now); !up {
		t.Fatal("sınır altında düşmemeli")
	}
}

func TestMWAANormalize(t *testing.T) {
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"`
	ok := map[string][2]string{
		`"environment":"arn:aws:airflow:eu-west-1:123456789012:environment/Veri_Akisi"`:                             {"Veri_Akisi", "eu-west-1"},
		`"environment":"https://eu-west-2.console.aws.amazon.com/mwaa/home?region=eu-west-2#environments/akis-1"`:   {"akis-1", "eu-west-2"},
		`"environment":"https://console.aws.amazon.com/mwaa/home#environments/akis-2/details","region":"us-east-1"`: {"akis-2", "us-east-1"},
		`"environment":"akis","region":"EU-CENTRAL-1"`:                                                              {"akis", "eu-central-1"},
	}
	for in, want := range ok {
		n, err := mwaaChecker{}.Normalize(json.RawMessage(`{` + in + `,` + base + `}`))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c MWAAConfig
		json.Unmarshal(n, &c)
		if c.Environment != want[0] || c.Region != want[1] {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, in := range []string{
		`"environment":""`,
		`"environment":"akis"`,
		`"environment":"1akis","region":"eu-central-1"`,
		`"environment":"https://example.com/#environments/a","region":"eu-central-1"`,
		`"environment":"akis","region":"eu-central-1","api_url":"https://x/yol"`,
		`"environment":"akis","region":"eu-central-1","transient_max_min":20000`,
	} {
		if _, err := (mwaaChecker{}).Normalize(json.RawMessage(`{` + in + `,` + base + `}`)); err == nil {
			t.Fatalf("hata bekleniyordu: %s", in)
		} else {
			assertEnglish(t, err.Error())
		}
	}
}
