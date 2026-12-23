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

func TestLambdaCheck(t *testing.T) {
	fn := `{}`
	var gotPath, gotQuery, gotTok string
	h := func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") ||
			!strings.Contains(a, "/eu-central-1/lambda/aws4_request") {
			w.Header().Set("X-Amzn-Errortype", "InvalidSignatureException:http://internal.amazon.com/coral/")
			w.WriteHeader(403)
			w.Write([]byte(`{"message":"x"}`))
			return
		}
		if r.Method != http.MethodGet {
			w.WriteHeader(400)
			return
		}
		gotPath, gotQuery, gotTok = r.URL.Path, r.URL.RawQuery, r.Header.Get("X-Amz-Security-Token")
		name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/2015-03-31/functions/"), "/configuration")
		switch name {
		case "api":
			w.Write([]byte(fn))
		case "yok":
			w.Header().Set("X-Amzn-Errortype", "ResourceNotFoundException:http://internal.amazon.com/coral/")
			w.WriteHeader(404)
			w.Write([]byte(`{"Type":"User","Message":"Function not found"}`))
		case "yasak":
			w.Header().Set("X-Amzn-Errortype", "AccessDeniedException")
			w.WriteHeader(403)
		case "sinir":
			w.Header().Set("X-Amzn-Errortype", "TooManyRequestsException")
			w.WriteHeader(429)
		case "html":
			w.Write([]byte(`<html></html>`))
		case "bos":
			w.Write([]byte(`{}`))
		case "yon":
			http.Redirect(w, r, "/login", http.StatusFound)
		default:
			w.WriteHeader(500)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := lambdaChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return lambdaChecker{}.Check(context.Background(), raw)
	}
	base := `"api_url":"` + srv.URL + `/","region":"EU-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s3cr3t"`
	cfg := func(name, extra string) string {
		return `{` + base + `,"function":"` + name + `"` + extra + `}`
	}
	set := func(state, upd, code, reason string) {
		b, _ := json.Marshal(map[string]string{
			"FunctionName": "api", "Runtime": "python3.13", "Version": "$LATEST", "State": state,
			"StateReason": reason, "StateReasonCode": code, "LastUpdateStatus": upd,
			"LastUpdateStatusReason": reason, "LastUpdateStatusReasonCode": code,
		})
		fn = string(b)
	}

	set("Active", "Successful", "", "")
	r := run(cfg("api", ""))
	if !r.Up || !strings.HasSuffix(r.Message, "api işlevi etkin (python3.13)") || gotPath != "/2015-03-31/functions/api/configuration" || gotQuery != "" || gotTok != "" {
		t.Fatalf("etkin: %+v %q %q %q", r, gotPath, gotQuery, gotTok)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "function api is active (python3.13)") {
		t.Fatalf("EN: %q", en)
	}
	// Nitelik sorguya gider, oturum belirteci başlığa.
	r = run(cfg("api", `,"qualifier":"$LATEST","session_token":"tok123"`))
	if !r.Up || gotQuery != "Qualifier=%24LATEST" || gotTok != "tok123" || !strings.Contains(r.Message, "api:$LATEST") {
		t.Fatalf("nitelik: %+v %q %q", r, gotQuery, gotTok)
	}
	// Failed durum + neden.
	set("Failed", "Failed", "InvalidSubnet", "The subnet subnet-123 does not exist.\nayrıntı")
	if r = run(cfg("api", "")); r.Up || !strings.HasSuffix(r.Message, "hatalı durumda (Failed): InvalidSubnet: The subnet subnet-123 does not exist.") {
		t.Fatalf("failed: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "is in a failed state (Failed): InvalidSubnet") {
		t.Fatalf("EN: %q", en)
	}
	set("Failed", "", "", "")
	if r = run(cfg("api", "")); r.Up || !strings.HasSuffix(r.Message, "hatalı durumda (Failed)") {
		t.Fatalf("failed nedensiz: %+v", r)
	}
	// Son güncelleme başarısız (işlev etkin kalır).
	set("Active", "Failed", "ImageAccessDenied", "Lambda does not have permission to access the ECR image.")
	if r = run(cfg("api", "")); r.Up || !strings.Contains(r.Message, "son güncellemesi başarısız: ImageAccessDenied: Lambda does not") {
		t.Fatalf("güncelleme: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "last update failed: ImageAccessDenied") {
		t.Fatalf("EN: %q", en)
	}
	set("Active", "Failed", "", "")
	if r = run(cfg("api", "")); r.Up || !strings.HasSuffix(r.Message, "son güncellemesi başarısız") {
		t.Fatalf("güncelleme nedensiz: %+v", r)
	}
	// Inactive: varsayılan down, inactive_ok ile up.
	set("Inactive", "Successful", "Idle", "")
	if r = run(cfg("api", "")); r.Up || !strings.Contains(r.Message, "Inactive") {
		t.Fatalf("inactive: %+v", r)
	}
	if r = run(cfg("api", `,"inactive_ok":true`)); !r.Up || !strings.Contains(r.Message, "boşta") {
		t.Fatalf("inactive_ok: %+v", r)
	}
	// Bekleyenler.
	set("Pending", "", "", "")
	if r = run(cfg("api", "")); !r.Up || !strings.Contains(r.Message, "Pending") {
		t.Fatalf("pending: %+v", r)
	}
	set("Active", "InProgress", "", "")
	if r = run(cfg("api", "")); !r.Up || !strings.HasSuffix(r.Message, "güncelleniyor") {
		t.Fatalf("inprogress: %+v", r)
	}
	for _, m := range []string{"Lambda: api işlevi hazırlanıyor (Pending)", "Lambda: api güncelleniyor", "Lambda: api işlevi etkin değil (Inactive)", "Lambda: api işlevi boşta (Inactive), ilk çağrıda yeniden etkinleşir", "Lambda: api işlevi etkin", "Lambda: api işlevi hatalı durumda (Failed)", "Lambda: api son güncellemesi başarısız"} {
		if en := i18n.Message("en", m); en == m {
			t.Fatalf("EN çevrilmedi: %q", m)
		}
	}
	// Hatalar.
	for name, want := range map[string]string{
		"yok":   "işlevi eu-central-1 bölgesinde bulunamadı",
		"yasak": "lambda:GetFunctionConfiguration",
		"sinir": "istek sınırı",
		"html":  "gibi görünmüyor",
		"bos":   "gibi görünmüyor",
		"yon":   "yönlendirme",
		"bilin": "HTTP 500",
	} {
		if r = run(cfg(name, "")); r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", name, r)
		}
		if en := i18n.Message("en", r.Message); en == r.Message {
			t.Fatalf("%s EN çevrilmedi: %q", name, en)
		}
	}
	bad := `{"api_url":"` + srv.URL + `","region":"eu-central-1","access_key":"AKIAOTHERKEYEXAMPLE","secret_key":"s","function":"api"}`
	if r = run(bad); r.Up || !strings.Contains(r.Message, "InvalidSignatureException") {
		t.Fatalf("imza: %+v", r)
	}
}

func TestLambdaNormalize(t *testing.T) {
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"`
	for in, want := range map[string][3]string{
		`{` + base + `,"function":"arn:aws:lambda:eu-west-1:123456789012:function:odeme"}`:                                                  {"odeme", "", "eu-west-1"},
		`{` + base + `,"function":"arn:aws:lambda:eu-west-1:123456789012:function:odeme:canli"}`:                                            {"odeme", "canli", "eu-west-1"},
		`{` + base + `,"function":"https://eu-central-1.console.aws.amazon.com/lambda/home?region=eu-central-1#/functions/odeme?tab=code"}`: {"odeme", "", "eu-central-1"},
		`{` + base + `,"function":"https://us-east-1.console.aws.amazon.com/lambda/home#/functions/odeme/aliases/canli?tab=configure"}`:     {"odeme", "canli", "us-east-1"},
		`{` + base + `,"region":"ap-south-1","function":"arn:aws:lambda:eu-west-1:123456789012:function:odeme","qualifier":"7"}`:            {"odeme", "7", "ap-south-1"},
	} {
		raw, err := lambdaChecker{}.Normalize(json.RawMessage(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c LambdaConfig
		json.Unmarshal(raw, &c)
		if c.Function != want[0] || c.Qualifier != want[1] || c.Region != want[2] {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, in := range []string{
		`{` + base + `,"region":"eu-central-1","function":""}`,
		`{` + base + `,"region":"eu-central-1","function":"bad name"}`,
		`{` + base + `,"function":"odeme"}`,
		`{` + base + `,"region":"eu-central-1","function":"odeme","qualifier":"a:b"}`,
		`{` + base + `,"region":"eu-central-1","function":"arn:aws:s3:::kova"}`,
		`{"access_key":"x","secret_key":"s","region":"eu-central-1","function":"odeme"}`,
		`{` + base + `,"region":"eu-central-1","function":"odeme","api_url":"https://h/yol"}`,
	} {
		if _, err := (lambdaChecker{}).Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", in)
		}
	}
}
