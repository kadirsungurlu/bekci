package check

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestAWSSecretsNormalize(t *testing.T) {
	ch := awsSecretsChecker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli"`
	n, err := ch.Normalize(json.RawMessage(`{"secrets":"https://eu-west-1.console.aws.amazon.com/secretsmanager/secret?name=prod%2Fdb&region=eu-west-1\narn:aws:secretsmanager:eu-west-1:123456789012:secret:api-AbCdEf, prod/db",` + base + `}`))
	if err != nil {
		t.Fatal(err)
	}
	var c AWSSecretsConfig
	json.Unmarshal(n, &c)
	if c.Region != "eu-west-1" || c.Secrets != "prod/db\narn:aws:secretsmanager:eu-west-1:123456789012:secret:api-AbCdEf" {
		t.Fatalf("%+v", c)
	}
	if got := ch.Target(n); got != "Secrets Manager prod/db +1 (eu-west-1)" {
		t.Fatal(got)
	}
	for _, bad := range []string{
		`{"secrets":"",` + base + `,"region":"eu-west-1"}`,
		`{"secrets":"a b",` + base + `,"region":"eu-west-1"}`,
		`{"secrets":"arn:aws:s3:::x",` + base + `,"region":"eu-west-1"}`,
		`{"secrets":"x",` + base + `}`,
		`{"secrets":"x",` + base + `,"region":"eu-west-1","max_age_d":-1}`,
		`{"secrets":"x",` + base + `,"region":"eu-west-1","api_url":"https://h/yol"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçmeliydi değil: %s", bad)
		}
	}
}

func TestAWSSecretsVerdict(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	at := func(h int) awsTime { return awsTime{T: now.Add(time.Duration(h) * time.Hour)} }
	c := AWSSecretsConfig{}
	ok := secSecret{Name: "db", RotationEnabled: true, LastRotatedDate: at(-72), NextRotationDate: at(24)}
	if up, m := secVerdict([]secSecret{ok}, c, now); !up || m != "Secrets Manager: db döndürme açık, son döndürme 3 gün önce" {
		t.Fatal(up, m)
	}
	late := secSecret{Name: "db", RotationEnabled: true, LastRotatedDate: at(-800), NextRotationDate: at(-30)}
	if up, m := secVerdict([]secSecret{late}, c, now); up || !strings.Contains(m, "db: döndürme gecikti (beklenen 2026-12-22 06:00, 30 sa önce)") {
		t.Fatal(up, m)
	}
	// Bir saatlik pay.
	if up, _ := secVerdict([]secSecret{{Name: "db", RotationEnabled: true, NextRotationDate: awsTime{T: now.Add(-30 * time.Minute)}}}, c, now); !up {
		t.Fatal("pay içinde")
	}
	off := secSecret{Name: "api", CreatedDate: at(-24 * 100)}
	if up, m := secVerdict([]secSecret{off}, c, now); !up || m != "Secrets Manager: api erişilebilir, döndürme kapalı" {
		t.Fatal(up, m)
	}
	if up, m := secVerdict([]secSecret{off}, AWSSecretsConfig{RequireRotation: true}, now); up || !strings.Contains(m, "api: döndürme kapalı") {
		t.Fatal(up, m)
	}
	if up, m := secVerdict([]secSecret{off}, AWSSecretsConfig{MaxAgeDays: 90}, now); up || !strings.Contains(m, "api: 100 gündür döndürülmedi (sınır 90)") {
		t.Fatal(up, m)
	}
	del := secSecret{Name: "eski", DeletedDate: at(-1)}
	if up, m := secVerdict([]secSecret{ok, del, {Name: "yok", missing: true}}, c, now); up || m != "Secrets Manager: 2/3 sır sorunlu: eski: silinmek üzere işaretli (2026-12-23); yok: bulunamadı" {
		t.Fatal(up, m)
	}
	pend := ok
	pend.Versions = map[string][]string{"v1": {"AWSCURRENT"}, "v2": {"AWSPENDING"}}
	if up, m := secVerdict([]secSecret{pend, off}, c, now); !up || m != "Secrets Manager: 2 sır sağlıklı; not: db: AWSPENDING sürümü bekliyor" {
		t.Fatal(up, m)
	}
	if up, m := secVerdict([]secSecret{ok, off}, c, now); !up || m != "Secrets Manager: 2 sırrın tümü sağlıklı" {
		t.Fatal(up, m)
	}
}

func TestAWSSecretsCheck(t *testing.T) {
	code, errBody := 0, ""
	var ids []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Header.Get("X-Amz-Target") != "secretsmanager.DescribeSecret" || r.Header.Get("Content-Type") != "application/x-amz-json-1.1" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/secretsmanager/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"UnrecognizedClientException"}`))
			return
		}
		var in struct{ SecretId string }
		json.Unmarshal(b, &in)
		ids = append(ids, in.SecretId)
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(errBody))
			return
		}
		if in.SecretId == "yok" {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"ResourceNotFoundException","Message":"Secrets Manager can't find the specified secret."}`))
			return
		}
		next := float64(time.Now().Add(48*time.Hour).Unix()) + 0.5
		w.Write([]byte(`{"Name":"` + in.SecretId + `","RotationEnabled":true,"LastRotatedDate":` + itoa(int(time.Now().Add(-2*time.Hour).Unix())) + `,"NextRotationDate":` + fmt.Sprintf("%.1f", next) + `}`))
	}))
	defer srv.Close()
	ch := awsSecretsChecker{}
	run := func(secrets string) Result {
		ids = nil
		n, err := ch.Normalize(json.RawMessage(`{"secrets":"` + secrets + `","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return ch.Check(context.Background(), n)
	}
	if r := run("prod/db"); !r.Up || r.Message != "Secrets Manager: prod/db döndürme açık, son döndürme 2 sa önce" {
		t.Fatal(r)
	}
	if r := run(`prod/db\nyok`); r.Up || r.Message != "Secrets Manager: 1/2 sır sorunlu: yok: bulunamadı" || len(ids) != 2 {
		t.Fatal(r, ids)
	} else if en := i18n.Message("en", r.Message); en != "Secrets Manager: 1/2 secrets have problems: yok: not found" {
		t.Fatal(en)
	}
	code, errBody = 400, `{"__type":"AccessDeniedException"}`
	if r := run("prod/db"); r.Up || !strings.Contains(r.Message, "secretsmanager:DescribeSecret") {
		t.Fatal(r)
	}
	code, errBody = 500, `<html>`
	if r := run("prod/db"); r.Up || r.Message != "Yanıt Secrets Manager API'si gibi görünmüyor (HTTP 500)" {
		t.Fatal(r)
	}
}
