package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestGlueCheck(t *testing.T) {
	now := time.Now()
	ts := func(h float64) float64 { return float64(now.Add(-time.Duration(h*float64(time.Hour))).Unix()) + 0.5 }
	run := func(id, st string, h float64, msg string) map[string]any {
		r := map[string]any{"Id": id, "JobName": "gece-etl", "JobRunState": st, "StartedOn": ts(h + 0.2)}
		if st != "RUNNING" && st != "STARTING" {
			r["CompletedOn"] = ts(h)
		}
		if msg != "" {
			r["ErrorMessage"] = msg
		}
		return r
	}
	var runs []map[string]any
	var listErr string
	var gotBody map[string]any
	h := func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") || !strings.Contains(a, "/eu-central-1/glue/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"UnrecognizedClientException","message":"x"}`))
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-amz-json-1.1" || r.Header.Get("X-Amz-Target") != "AWSGlue.GetJobRuns" {
			w.WriteHeader(400)
			return
		}
		b, _ := io.ReadAll(r.Body)
		gotBody = nil
		json.Unmarshal(b, &gotBody)
		switch listErr {
		case "html":
			w.Write([]byte(`<html></html>`))
			return
		case "":
		default:
			w.Header().Set("X-Amzn-Errortype", listErr+":http://internal.amazon.com/coral/com.amazonaws.glue/")
			w.WriteHeader(400)
			w.Write([]byte(`{"message":"x"}`))
			return
		}
		out, _ := json.Marshal(map[string]any{"JobRuns": runs})
		w.Write(out)
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	check := func(extra string) Result {
		cfg := `{"api_url":"` + srv.URL + `","job":"gece-etl","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"` + extra + `}`
		raw, err := glueChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return glueChecker{}.Check(context.Background(), raw)
	}
	en := func(m string) {
		t.Helper()
		if e := i18n.Message("en", m); e == m {
			t.Fatalf("EN çevrilmedi: %q", m)
		}
	}

	// Başarılı: süren beklenmez, eski başarısızlık sayılmaz.
	runs = []map[string]any{run("jr_c", "RUNNING", 0, ""), run("jr_b", "SUCCEEDED", 2, ""), run("jr_a", "FAILED", 5, "eski")}
	r := check(``)
	if !r.Up || !strings.Contains(r.Message, "gece-etl son çalıştırma başarılı") || gotBody["JobName"] != "gece-etl" || gotBody["MaxResults"] != float64(50) {
		t.Fatalf("başarılı: %+v %v", r, gotBody)
	}
	en(r.Message)

	// Başarısız: ErrorMessage ilk satırı, art arda sayısı, uzun kimlik kısaltılır.
	runs = []map[string]any{
		run("jr_0123456789abcdef0123", "FAILED", 1, "An error occurred while calling o99.save. Access Denied\nTraceback ..."),
		run("jr_d", "TIMEOUT", 2, ""), run("jr_b", "SUCCEEDED", 3, ""),
	}
	r = check(``)
	if r.Up || !strings.Contains(r.Message, "jr_0123456789a… FAILED") || !strings.Contains(r.Message, "Access Denied (art arda 2)") || strings.Contains(r.Message, "Traceback") {
		t.Fatalf("başarısız: %+v", r)
	}
	en(r.Message)
	for _, st := range []string{"ERROR", "EXPIRED", "TIMEOUT"} {
		runs = []map[string]any{run("jr_x", st, 1, "")}
		if r = check(``); r.Up || !strings.HasSuffix(r.Message, "önce") || !strings.Contains(r.Message, "jr_x "+st) {
			t.Fatalf("%s: %+v", st, r)
		}
		en(r.Message)
	}

	// STOPPED: varsayılan down, stopped_ok ile geçilir.
	runs = []map[string]any{run("jr_s", "STOPPED", 1, ""), run("jr_b", "SUCCEEDED", 4, "")}
	if r = check(``); r.Up || !strings.Contains(r.Message, "jr_s STOPPED") {
		t.Fatalf("stopped: %+v", r)
	}
	if r = check(`,"stopped_ok":true`); !r.Up {
		t.Fatalf("stopped_ok: %+v", r)
	}

	// max_age_h: bayat, hiç başarılı yok; boş; yalnız süren.
	runs = []map[string]any{run("jr_b", "SUCCEEDED", 30, "")}
	if r = check(`,"max_age_h":26`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa olmalı") {
		t.Fatalf("bayat: %+v", r)
	}
	en(r.Message)
	runs = []map[string]any{}
	if r = check(`,"max_age_h":26`); r.Up || !strings.Contains(r.Message, "başarılı yok") {
		t.Fatalf("hiç yok: %+v", r)
	}
	en(r.Message)
	if r = check(``); !r.Up || !strings.Contains(r.Message, "biten çalıştırma yok") {
		t.Fatalf("boş: %+v", r)
	}
	en(r.Message)
	runs = []map[string]any{run("jr_c", "STARTING", 0, "")}
	if r = check(``); !r.Up || !strings.Contains(r.Message, "1 çalıştırma sürüyor") {
		t.Fatalf("süren: %+v", r)
	}
	en(r.Message)

	for typ, want := range map[string]string{
		"EntityNotFoundException": "gece-etl işi eu-central-1 bölgesinde bulunamadı",
		"InvalidInputException":   "InvalidInputException",
		"AccessDeniedException":   "glue:GetJobRuns",
		"ThrottlingException":     "istek sınırı",
		"html":                    "gibi görünmüyor",
	} {
		listErr = typ
		if r = check(``); r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", typ, r)
		}
		en(r.Message)
	}
	listErr = ""
	bad := `{"api_url":"` + srv.URL + `","job":"gece-etl","region":"eu-central-1","access_key":"AKIAOTHERKEYEXAMPLE","secret_key":"s"}`
	raw, _ := glueChecker{}.Normalize(json.RawMessage(bad))
	if r = (glueChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "UnrecognizedClientException") {
		t.Fatalf("imza: %+v", r)
	}
	en(r.Message)
}

func TestGlueNormalize(t *testing.T) {
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"`
	for in, want := range map[string][2]string{
		`"job":"gece-etl","region":"eu-west-1"`:                                                                               {"gece-etl", "eu-west-1"},
		`"job":"arn:aws:glue:us-east-1:123456789012:job/Gece ETL"`:                                                            {"Gece ETL", "us-east-1"},
		`"job":"arn:aws:glue:us-east-1:123456789012:job/x","region":"eu-west-1"`:                                              {"x", "eu-west-1"},
		`"job":"https://eu-central-1.console.aws.amazon.com/gluestudio/home?region=eu-central-1#/editor/job/gece%20etl/runs"`: {"gece etl", "eu-central-1"},
		`"job":"https://us-east-2.console.aws.amazon.com/gluestudio/home#/job/satis-gunluk"`:                                  {"satis-gunluk", "us-east-2"},
	} {
		raw, err := glueChecker{}.Normalize(json.RawMessage(`{` + base + `,` + in + `}`))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c GlueConfig
		json.Unmarshal(raw, &c)
		if c.Job != want[0] || c.Region != want[1] {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, in := range []string{
		`{` + base + `}`,
		`{` + base + `,"job":"gece"}`,
		`{` + base + `,"job":"arn:aws:lambda:eu-west-1:123456789012:function:x"}`,
		`{` + base + `,"job":"https://eu-central-1.console.aws.amazon.com/gluestudio/home?region=eu-central-1#/jobs"}`,
		`{` + base + `,"job":"gece","region":"eu-west-1","max_age_h":9000}`,
		`{"access_key":"x","secret_key":"s","job":"gece","region":"eu-west-1"}`,
		`{` + base + `,"job":"gece","region":"eu-west-1","api_url":"https://h/yol"}`,
	} {
		if _, err := (glueChecker{}).Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", in)
		}
	}
	if tg := (glueChecker{}).Target(json.RawMessage(`{"region":"eu-central-1","job":"gece-etl"}`)); tg != "gece-etl (eu-central-1)" {
		t.Fatal(tg)
	}
}
