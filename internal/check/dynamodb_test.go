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

func TestDynamoDBCheck(t *testing.T) {
	var table, pitr, body string
	code := 0
	var targets []string
	h := func(w http.ResponseWriter, r *http.Request) {
		tg := r.Header.Get("X-Amz-Target")
		targets = append(targets, tg)
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-amz-json-1.0" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/dynamodb/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"com.amazon.coral.service#UnrecognizedClientException"}`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		if tg == "DynamoDB_20120810.DescribeContinuousBackups" {
			w.Write([]byte(`{"ContinuousBackupsDescription":{"ContinuousBackupsStatus":"ENABLED","PointInTimeRecoveryDescription":{"PointInTimeRecoveryStatus":"` + pitr + `"}}}`))
			return
		}
		w.Write([]byte(`{"Table":` + table + `}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := dynamoDBChecker{}
	run := func(extra string) Result {
		targets = nil
		cfg := `{"table":"arn:aws:dynamodb:eu-central-1:123456789012:table/siparisler","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	table = `{"TableName":"siparisler","TableStatus":"ACTIVE","GlobalSecondaryIndexes":[{"IndexName":"musteri","IndexStatus":"ACTIVE"}]}`
	r := run("")
	if !r.Up || !strings.Contains(r.Message, "siparisler tablosu etkin, 1 küresel dizin") || len(targets) != 1 || targets[0] != "DynamoDB_20120810.DescribeTable" {
		t.Fatalf("etkin: %+v %v", r, targets)
	}
	if e := en(r); !strings.Contains(e, "table siparisler is active, 1 global indexes") {
		t.Fatalf("en: %s", e)
	}
	pitr = "ENABLED"
	if r = run(`,"pitr":true`); !r.Up || !strings.Contains(r.Message, "PITR açık") || len(targets) != 2 {
		t.Fatalf("pitr açık: %+v", r)
	}
	pitr = "DISABLED"
	if r = run(`,"pitr":true`); r.Up || !strings.Contains(r.Message, "PITR) kapalı") {
		t.Fatalf("pitr kapalı: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "point-in-time recovery (PITR) is off for table siparisler") {
		t.Fatalf("en: %s", e)
	}
	table = `{"TableName":"siparisler","TableStatus":"ACTIVE","GlobalSecondaryIndexes":[{"IndexName":"tarih","IndexStatus":"CREATING"}]}`
	if r = run(""); !r.Up || !strings.Contains(r.Message, "tarih dizini oluşturuluyor") {
		t.Fatalf("dizin: %+v", r)
	}
	table = `{"TableName":"siparisler","TableStatus":"UPDATING"}`
	if r = run(`,"pitr":true`); !r.Up || !strings.Contains(r.Message, "güncelleniyor, bekleniyor") || len(targets) != 1 {
		t.Fatalf("güncelleniyor: %+v", r)
	}
	table = `{"TableName":"siparisler","TableStatus":"INACCESSIBLE_ENCRYPTION_CREDENTIALS"}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "INACCESSIBLE_ENCRYPTION_CREDENTIALS durumunda") {
		t.Fatalf("kms: %+v", r)
	}
	table = `{"TableName":"siparisler","TableStatus":"ARCHIVED","ArchivalSummary":{"ArchivalReason":"INACCESSIBLE_ENCRYPTION_CREDENTIALS"}}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "ARCHIVED durumunda (INACCESSIBLE") {
		t.Fatalf("arşiv: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "table siparisler is in state ARCHIVED") {
		t.Fatalf("en: %s", e)
	}
	table = `{"TableName":"siparisler","TableStatus":"ACTIVE","Replicas":[{"RegionName":"eu-west-1","ReplicaStatus":"ACTIVE"},{"RegionName":"us-east-1","ReplicaStatus":"REGION_DISABLED"}]}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "us-east-1 bölgesindeki kopyası REGION_DISABLED") {
		t.Fatalf("kopya: %+v", r)
	}

	for _, tc := range []struct {
		code int
		body string
		want string
	}{
		{400, `{"__type":"com.amazonaws.dynamodb.v20120810#ResourceNotFoundException"}`, "eu-central-1 bölgesinde bulunamadı"},
		{400, `{"__type":"com.amazonaws.dynamodb.v20120810#AccessDeniedException"}`, "dynamodb:DescribeTable"},
		{400, `{"__type":"com.amazonaws.dynamodb.v20120810#ThrottlingException"}`, "istek sınırı"},
		{302, ``, "yönlendirme"},
		{200, `<html>`, "gibi görünmüyor"},
		{200, `{}`, "gibi görünmüyor"},
		{500, `oops`, "gibi görünmüyor"},
	} {
		code, body = tc.code, tc.body
		if r = run(""); r.Up || !strings.Contains(r.Message, tc.want) {
			t.Fatalf("%d %s: %+v", tc.code, tc.body, r)
		}
		if e := en(r); e == r.Message {
			t.Fatalf("çevrilmedi: %s", e)
		}
	}
	code = 0
	n, _ := ch.Normalize(json.RawMessage(`{"table":"siparisler","region":"us-east-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"}`))
	if r = ch.Check(context.Background(), n); r.Up || !strings.Contains(r.Message, "kimlik bilgisi reddedildi") {
		t.Fatalf("imza: %+v", r)
	}
}

func TestDynamoDBNormalize(t *testing.T) {
	ch := dynamoDBChecker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli"`
	for _, tc := range []struct{ ref, extra string }{
		{"arn:aws:dynamodb:eu-central-1:123456789012:table/siparisler", ""},
		{"arn:aws:dynamodb:eu-central-1:123456789012:table/siparisler/stream/2026-01-01T00:00:00.000", ""},
		{"siparisler", `,"region":"eu-central-1"`},
		{"https://eu-central-1.console.aws.amazon.com/dynamodbv2/home?region=eu-central-1#table?name=siparisler", ""},
		{"https://eu-central-1.console.aws.amazon.com/dynamodbv2/home#item-explorer?table=siparisler&maximize=true", ""},
	} {
		n, err := ch.Normalize(json.RawMessage(`{"table":"` + tc.ref + `",` + base + tc.extra + `}`))
		if err != nil {
			t.Fatalf("%s: %v", tc.ref, err)
		}
		if ch.Target(n) != "DynamoDB siparisler (eu-central-1)" {
			t.Fatalf("%s hedef %s", tc.ref, ch.Target(n))
		}
	}
	for _, bad := range []string{
		`{"table":"",` + base + `,"region":"eu-central-1"}`,
		`{"table":"ab",` + base + `,"region":"eu-central-1"}`,
		`{"table":"siparisler",` + base + `}`,
		`{"table":"arn:aws:eks:eu-central-1:123456789012:cluster/x",` + base + `}`,
		`{"table":"https://evil.example.com/#table?name=siparisler",` + base + `}`,
		`{"table":"siparisler","region":"eu-central-1","access_key":"x","secret_key":"gizli"}`,
		`{"table":"siparisler","region":"eu-central-1",` + base + `,"api_url":"https://x/yol"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}
