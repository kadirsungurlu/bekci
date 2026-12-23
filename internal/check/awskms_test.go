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

func TestAWSKMSNormalize(t *testing.T) {
	ch := awsKMSChecker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli"`
	n, err := ch.Normalize(json.RawMessage(`{"keys":"https://eu-west-1.console.aws.amazon.com/kms/home?region=eu-west-1#/kms/keys/1234ABCD-12ab-34cd-56ef-1234567890ab\narn:aws:kms:eu-west-1:123456789012:alias/prod, 1234abcd-12ab-34cd-56ef-1234567890ab\nalias/aws/s3",` + base + `}`))
	if err != nil {
		t.Fatal(err)
	}
	var c AWSKMSConfig
	json.Unmarshal(n, &c)
	if c.Region != "eu-west-1" || c.Keys != "1234abcd-12ab-34cd-56ef-1234567890ab\narn:aws:kms:eu-west-1:123456789012:alias/prod\nalias/aws/s3" {
		t.Fatalf("%+v", c)
	}
	if got := ch.Target(n); got != "KMS 1234abcd-12ab-34cd-56ef-1234567890ab +2 (eu-west-1)" {
		t.Fatal(got)
	}
	for _, bad := range []string{
		`{"keys":"",` + base + `,"region":"eu-west-1"}`,
		`{"keys":"anahtar",` + base + `,"region":"eu-west-1"}`,
		`{"keys":"arn:aws:s3:::x",` + base + `,"region":"eu-west-1"}`,
		`{"keys":"alias/a b",` + base + `,"region":"eu-west-1"}`,
		`{"keys":"alias/x",` + base + `}`,
		`{"keys":"alias/x",` + base + `,"region":"eu-west-1","valid_days":-1}`,
		`{"keys":"alias/x",` + base + `,"region":"eu-west-1","api_url":"https://h/yol"}`,
		`{"keys":"https://console.aws.amazon.com/kms/home#/kms/keys/",` + base + `,"region":"eu-west-1"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçmemeliydi: %s", bad)
		}
	}
}

func TestAWSKMSVerdict(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	at := func(h int) awsTime { return awsTime{T: now.Add(time.Duration(h) * time.Hour)} }
	c := AWSKMSConfig{}
	ok := kmsKey{ref: "alias/prod", KeyID: "k1", KeyState: "Enabled"}
	if up, m := kmsVerdict([]kmsKey{ok}, c, now); !up || m != "KMS: alias/prod etkin" {
		t.Fatal(up, m)
	}
	dis := kmsKey{ref: "k2", KeyID: "k2", KeyState: "Disabled"}
	if up, m := kmsVerdict([]kmsKey{dis}, c, now); up || m != "KMS: 1/1 anahtar sorunlu: k2: devre dışı" {
		t.Fatal(up, m)
	}
	if up, m := kmsVerdict([]kmsKey{ok, dis}, AWSKMSConfig{DisabledOK: true}, now); !up || m != "KMS: 1 anahtar etkin, 1 devre dışı" {
		t.Fatal(up, m)
	}
	del := kmsKey{ref: "k3", KeyID: "k3", KeyState: "PendingDeletion", DeletionDate: at(24 * 7)}
	un := kmsKey{ref: "k4", KeyID: "k4", KeyState: "Unavailable"}
	if up, m := kmsVerdict([]kmsKey{ok, del, un, {ref: "yok", missing: true}}, c, now); up || m != "KMS: 3/4 anahtar sorunlu: k3: silinmeyi bekliyor (silme 2026-12-30, 7 gün sonra); k4: kullanılamıyor (özel anahtar deposu bağlantısı kopuk); yok: bulunamadı" {
		t.Fatal(up, m)
	}
	imp := kmsKey{ref: "k5", KeyID: "k5", KeyState: "Enabled", ValidTo: at(24 * 10)}
	if up, m := kmsVerdict([]kmsKey{imp}, c, now); !up || m != "KMS: k5 etkin, anahtar malzemesi 2027-01-02 bitiyor" {
		t.Fatal(up, m)
	}
	if up, m := kmsVerdict([]kmsKey{imp}, AWSKMSConfig{ValidDays: 14}, now); up || !strings.Contains(m, "k5: anahtar malzemesi 10 gün sonra bitiyor (2027-01-02)") {
		t.Fatal(up, m)
	}
	cr := kmsKey{ref: "k6", KeyID: "k6", KeyState: "Creating"}
	if up, m := kmsVerdict([]kmsKey{ok, cr}, c, now); !up || m != "KMS: 1 anahtar işlemde: k6: Creating" {
		t.Fatal(up, m)
	}
	if up, m := kmsVerdict([]kmsKey{{ref: "k7", KeyID: "k7", KeyState: "PendingImport"}}, c, now); up || !strings.Contains(m, "PendingImport") {
		t.Fatal(up, m)
	}
	if up, m := kmsVerdict([]kmsKey{ok, ok}, c, now); !up || m != "KMS: 2 anahtarın tümü etkin" {
		t.Fatal(up, m)
	}
}

func TestAWSKMSCheck(t *testing.T) {
	code, errBody := 0, ""
	var ids []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Header.Get("X-Amz-Target") != "TrentService.DescribeKey" || r.Header.Get("Content-Type") != "application/x-amz-json-1.1" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/kms/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"UnrecognizedClientException"}`))
			return
		}
		var in struct{ KeyId string }
		json.Unmarshal(b, &in)
		ids = append(ids, in.KeyId)
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(errBody))
			return
		}
		if in.KeyId == "alias/yok" {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"NotFoundException","message":"Alias arn:aws:kms:eu-central-1:123456789012:alias/yok is not found."}`))
			return
		}
		del := itoa(int(time.Now().Add(72 * time.Hour).Unix()))
		state := "Enabled"
		if in.KeyId == "alias/eski" {
			state = "PendingDeletion"
		}
		w.Write([]byte(`{"KeyMetadata":{"KeyId":"1234abcd-12ab-34cd-56ef-1234567890ab","KeyState":"` + state + `","DeletionDate":` + del + `,"KeyManager":"CUSTOMER"}}`))
	}))
	defer srv.Close()
	ch := awsKMSChecker{}
	run := func(keys string) Result {
		ids = nil
		n, err := ch.Normalize(json.RawMessage(`{"keys":"` + keys + `","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return ch.Check(context.Background(), n)
	}
	if r := run("alias/prod"); !r.Up || r.Message != "KMS: alias/prod etkin" {
		t.Fatal(r)
	}
	if r := run(`alias/prod\nalias/yok\nalias/eski`); r.Up || !strings.HasPrefix(r.Message, "KMS: 2/3 anahtar sorunlu: alias/yok: bulunamadı; alias/eski: silinmeyi bekliyor (silme ") || len(ids) != 3 {
		t.Fatal(r, ids)
	} else if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "KMS: 2/3 keys have problems: alias/yok: not found; alias/eski: pending deletion (deletion ") {
		t.Fatal(en)
	}
	code, errBody = 400, `{"__type":"AccessDeniedException"}`
	if r := run("alias/prod"); r.Up || !strings.Contains(r.Message, "kms:DescribeKey") {
		t.Fatal(r)
	}
	code, errBody = 500, `<html>`
	if r := run("alias/prod"); r.Up || r.Message != "Yanıt KMS API'si gibi görünmüyor (HTTP 500)" {
		t.Fatal(r)
	}
}
