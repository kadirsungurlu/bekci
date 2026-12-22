package check

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func gcbTestKey(t *testing.T, tokenURI string) (string, *rsa.PrivateKey) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	p := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	b, _ := json.Marshal(map[string]string{
		"type": "service_account", "project_id": "demo-proj-1", "private_key_id": "kid1",
		"private_key": p, "client_email": "bekci@demo-proj-1.iam.gserviceaccount.com", "token_uri": tokenURI,
	})
	return string(b), k
}

func TestCloudBuildCheck(t *testing.T) {
	var key *rsa.PrivateKey
	var tokenCalls atomic.Int32
	body := `{}`
	status := 200
	var gotQuery string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		tokenCalls.Add(1)
		r.ParseForm()
		a := strings.Split(r.Form.Get("assertion"), ".")
		if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || len(a) != 3 {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":"invalid_request"}`))
			return
		}
		sig, _ := base64.RawURLEncoding.DecodeString(a[2])
		sum := sha256.Sum256([]byte(a[0] + "." + a[1]))
		cl, _ := base64.RawURLEncoding.DecodeString(a[1])
		if rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig) != nil ||
			!strings.Contains(string(cl), `"scope":"https://www.googleapis.com/auth/cloud-platform"`) ||
			!strings.Contains(string(cl), `"iss":"bekci@demo-proj-1.iam.gserviceaccount.com"`) {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":"invalid_grant","error_description":"Invalid JWT Signature."}`))
			return
		}
		w.Write([]byte(`{"access_token":"ya29.tok","expires_in":3599,"token_type":"Bearer"}`))
	})
	mux.HandleFunc("GET /v1/projects/demo-proj-1/locations/europe-west1/builds", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ya29.tok" {
			w.WriteHeader(401)
			return
		}
		gotQuery = r.URL.RawQuery
		w.WriteHeader(status)
		w.Write([]byte(body))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	creds, k := gcbTestKey(t, srv.URL+"/token")
	key = k

	raw, err := cloudBuildChecker{}.Normalize(json.RawMessage(`{"location":"europe-west1","trigger":"abc-123","credentials":` + jsonStr(creds) + `,"api_url":"` + srv.URL + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c CloudBuildConfig
	json.Unmarshal(raw, &c)
	if c.Project != "demo-proj-1" {
		t.Fatalf("proje anahtardan alınmalı: %q", c.Project)
	}
	ago := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }
	run := func(b string) Result {
		body = b
		return cloudBuildChecker{}.Check(context.Background(), raw)
	}
	r := run(`{}`)
	if r.Up || !strings.Contains(r.Message, "biten derleme yok") {
		t.Fatalf("boş: %+v", r)
	}
	if !strings.Contains(gotQuery, "filter=trigger_id%3D%22abc-123%22") || !strings.Contains(gotQuery, "pageSize=20") {
		t.Fatalf("sorgu: %s", gotQuery)
	}
	r = run(`{"builds":[{"id":"aaaaaaaa1111","status":"WORKING","createTime":"` + ago(time.Minute) + `"},
		{"id":"bbbbbbbb2222","status":"CANCELLED","finishTime":"` + ago(time.Hour) + `"},
		{"id":"cccccccc3333","status":"SUCCESS","finishTime":"` + ago(2*time.Hour) + `","substitutions":{"TRIGGER_NAME":"web-deploy"}}]}`)
	if !r.Up || !strings.Contains(r.Message, "web-deploy derleme cccccccc başarılı") {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "succeeded") {
		t.Fatalf("EN: %s", en)
	}
	r = run(`{"builds":[{"id":"dddddddd4444","status":"FAILURE","statusDetail":"Build step failure: build step 1 failed","finishTime":"` + ago(time.Hour) + `",
		"failureInfo":{"type":"USER_BUILD_STEP","detail":"Build step failure: build step 1 \"gcr.io/cloud-builders/go\" failed: step exited with non-zero status: 1\nmore"}}]}`)
	if r.Up || !strings.Contains(r.Message, "dddddddd başarısız") || !strings.Contains(r.Message, "non-zero status: 1") || strings.Contains(r.Message, "more") {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "failed,") {
		t.Fatalf("EN: %s", en)
	}
	r = run(`{"builds":[{"id":"eeeeeeee","status":"TIMEOUT","finishTime":"` + ago(time.Hour) + `"}]}`)
	if r.Up || !strings.Contains(r.Message, "zaman aşımına uğradı") {
		t.Fatalf("zaman aşımı: %+v", r)
	}
	r = run(`{"builds":[{"id":"ffffffff","status":"INTERNAL_ERROR","statusDetail":"internal","finishTime":"` + ago(time.Hour) + `"}]}`)
	if r.Up || !strings.Contains(r.Message, "iç hatayla bitti, ") || !strings.Contains(r.Message, ": internal") {
		t.Fatalf("iç hata: %+v", r)
	}
	if n := tokenCalls.Load(); n != 1 {
		t.Fatalf("belirteç önbelleklenmeli, çağrı %d", n)
	}

	// cancelled_down + dal süzgeci + max_age_h
	c.CancelledDown, c.Branch, c.MaxAgeH = true, "main", 1
	raw2 := encode(c)
	body = `{"builds":[{"id":"11111111x","status":"CANCELLED","finishTime":"` + ago(time.Minute) + `","substitutions":{"BRANCH_NAME":"dev"}},
		{"id":"22222222x","status":"CANCELLED","finishTime":"` + ago(time.Minute) + `","substitutions":{"BRANCH_NAME":"main"}}]}`
	r = cloudBuildChecker{}.Check(context.Background(), raw2)
	if r.Up || !strings.Contains(r.Message, "22222222 iptal edildi") || !strings.Contains(gotQuery, "pageSize=50") {
		t.Fatalf("iptal: %+v %s", r, gotQuery)
	}
	body = `{"builds":[{"id":"33333333x","status":"SUCCESS","finishTime":"` + ago(3*time.Hour) + `","substitutions":{"BRANCH_NAME":"main"}}]}`
	r = cloudBuildChecker{}.Check(context.Background(), raw2)
	if r.Up || !strings.Contains(r.Message, "en fazla 1 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "at most 1 h") {
		t.Fatalf("EN: %s", en)
	}

	for _, tc := range []struct {
		st   int
		b    string
		want string
	}{
		{403, `{"error":{"code":403,"message":"Cloud Build API has not been used in project 1 before","status":"PERMISSION_DENIED","details":[{"reason":"SERVICE_DISABLED"}]}}`, "etkin değil"},
		{403, `{"error":{"code":403,"message":"The caller does not have permission","status":"PERMISSION_DENIED"}}`, "cloudbuild.builds.list"},
		{404, `{"error":{"code":404,"message":"not found","status":"NOT_FOUND"}}`, "bulunamadı"},
		{400, `{"error":{"code":400,"message":"invalid filter","status":"INVALID_ARGUMENT"}}`, "reddedildi: invalid filter"},
		{429, `{}`, "istek sınırı"},
		{500, `<html>`, "gibi görünmüyor (HTTP 500)"},
		{200, `<html>`, "gibi görünmüyor (HTTP 200)"},
	} {
		status = tc.st
		r = run(tc.b)
		if r.Up || !strings.Contains(r.Message, tc.want) {
			t.Fatalf("%d %s: %+v", tc.st, tc.want, r)
		}
		if en := i18n.Message("en", r.Message); en == r.Message {
			t.Fatalf("EN çevrilmedi: %s", en)
		}
	}
	status = 200

	// başka anahtar: imza tutmaz -> invalid_grant
	bad, _ := gcbTestKey(t, srv.URL+"/token")
	c2 := c
	c2.Credentials = bad
	r = cloudBuildChecker{}.Check(context.Background(), encode(c2))
	if r.Up || !strings.Contains(r.Message, "anahtarı reddedildi (Invalid JWT Signature.)") {
		t.Fatalf("yanlış anahtar: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "rejected") {
		t.Fatalf("EN: %s", en)
	}
}

func jsonStr(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestCloudBuildNormalize(t *testing.T) {
	creds, _ := gcbTestKey(t, "")
	n := func(s string) (CloudBuildConfig, error) {
		raw, err := cloudBuildChecker{}.Normalize(json.RawMessage(s))
		var c CloudBuildConfig
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	c, err := n(`{"project":"https://console.cloud.google.com/cloud-build/triggers;region=europe-west4/edit/0f1e2d3c-aaaa?project=other-proj","credentials":` + jsonStr(creds) + `}`)
	if err != nil || c.Project != "other-proj" || c.Location != "europe-west4" || c.Trigger != "0f1e2d3c-aaaa" {
		t.Fatalf("konsol adresi: %+v %v", c, err)
	}
	c, err = n(`{"project":"demo-proj-1","credentials":` + jsonStr(creds) + `}`)
	if err != nil || c.Location != "global" {
		t.Fatalf("varsayılan konum: %+v %v", c, err)
	}
	if tgt := (cloudBuildChecker{}).Target(encode(c)); tgt != "demo-proj-1 (global)" {
		t.Fatalf("hedef: %s", tgt)
	}
	for _, bad := range []string{
		`{"project":"demo-proj-1"}`,
		`{"project":"demo-proj-1","credentials":"{}"}`,
		`{"project":"demo-proj-1","credentials":"not json"}`,
		`{"project":"demo-proj-1","credentials":` + jsonStr(strings.Replace(creds, "MII", "XXX", 1)) + `}`,
		`{"project":"Bad_Proj","credentials":` + jsonStr(creds) + `}`,
		`{"project":"demo-proj-1","location":"eu west","credentials":` + jsonStr(creds) + `}`,
		`{"project":"demo-proj-1","trigger":"a b","credentials":` + jsonStr(creds) + `}`,
		`{"project":"demo-proj-1","api_url":"https://x/y","credentials":` + jsonStr(creds) + `}`,
		`{"project":"demo-proj-1","max_age_h":-1,"credentials":` + jsonStr(creds) + `}`,
	} {
		if _, err := n(bad); err == nil {
			t.Fatalf("reddedilmeliydi: %.80s", bad)
		}
	}
}
