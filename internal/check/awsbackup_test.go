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

func TestAWSBackupCheck(t *testing.T) {
	now := time.Now()
	ts := func(h float64) float64 { return float64(now.Add(-time.Duration(h*float64(time.Hour))).Unix()) + 0.5 }
	job := func(id, arn, state, msg string, h float64) map[string]any {
		return map[string]any{"BackupJobId": id, "BackupVaultName": "Default", "ResourceArn": arn, "ResourceType": "EC2",
			"State": state, "StatusMessage": msg, "CreationDate": ts(h + 1), "CompletionDate": ts(h)}
	}
	var jobs []map[string]any
	var gotQ string
	pages := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") || !strings.Contains(a, "/eu-central-1/backup/aws4_request") {
			w.Header().Set("X-Amzn-Errortype", "UnrecognizedClientException")
			w.WriteHeader(403)
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != "/backup-jobs/" {
			w.WriteHeader(400)
			return
		}
		gotQ = r.URL.RawQuery
		switch r.URL.Query().Get("backupVaultName") {
		case "yok":
			w.Header().Set("X-Amzn-Errortype", "ResourceNotFoundException")
			w.WriteHeader(404)
			return
		case "yasak":
			w.WriteHeader(403)
			w.Write([]byte(`{"__type":"AccessDeniedException","Message":"x"}`))
			return
		case "html":
			w.Write([]byte(`<html></html>`))
			return
		case "uc404":
			w.WriteHeader(404)
			w.Write([]byte(`<!doctype html><title>404 Not Found</title>`))
			return
		case "sayfa":
			pages++
			if r.URL.Query().Get("nextToken") == "" {
				b, _ := json.Marshal(map[string]any{"BackupJobs": []any{job("1", "arn:aws:ec2:eu-central-1:1:volume/vol-a", "COMPLETED", "", 2)}, "NextToken": "t2"})
				w.Write(b)
				return
			}
			b, _ := json.Marshal(map[string]any{"BackupJobs": []any{job("2", "arn:aws:ec2:eu-central-1:1:volume/vol-b", "FAILED", "Snapshot quota exceeded\nayrıntı", 3)}})
			w.Write(b)
			return
		}
		b, _ := json.Marshal(map[string]any{"BackupJobs": jobs})
		w.Write(b)
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(extra string) Result {
		cfg := `{"api_url":"` + srv.URL + `","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"` + extra + `}`
		raw, err := awsBackupChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return awsBackupChecker{}.Check(context.Background(), raw)
	}
	en := func(m string) {
		t.Helper()
		if e := i18n.Message("en", m); e == m {
			t.Fatalf("EN çevrilmedi: %q", m)
		}
	}
	web, db := "arn:aws:ec2:eu-central-1:1:instance/i-web", "arn:aws:rds:eu-central-1:1:db:veri"

	// Başarılı: her kaynağın en yenisi COMPLETED; eski başarısızlık sayılmaz, süren iş beklenmez.
	jobs = []map[string]any{job("a", web, "FAILED", "eski", 30), job("b", web, "COMPLETED", "", 3), job("c", db, "COMPLETED", "", 5), job("d", db, "RUNNING", "", 0)}
	r := run(`,"vault":"Default","resource_type":"EC2"`)
	if !r.Up || !strings.Contains(r.Message, "2 kaynağın son yedeği başarılı") || !strings.Contains(gotQ, "backupVaultName=Default") ||
		!strings.Contains(gotQ, "resourceType=EC2") || !strings.Contains(gotQ, "createdAfter=") || !strings.Contains(gotQ, "maxResults=200") {
		t.Fatalf("başarılı: %+v %q", r, gotQ)
	}
	en(r.Message)

	// Başarısız en yeni iş: ileti ilk satırı.
	jobs = []map[string]any{job("e", web, "FAILED", "Insufficient privileges\nsatır 2", 1), job("b", web, "COMPLETED", "", 3), job("x", db, "ABORTED", "", 2)}
	r = run(``)
	if r.Up || !strings.Contains(r.Message, "i-web yedeği FAILED") || !strings.Contains(r.Message, "Insufficient privileges (+1 kaynak daha)") || strings.Contains(r.Message, "satır 2") {
		t.Fatalf("başarısız: %+v", r)
	}
	en(r.Message)

	// EXPIRED ve ResourceName.
	j := job("f", db, "EXPIRED", "", 2)
	j["ResourceName"] = "veritabani"
	jobs = []map[string]any{j}
	if r = run(``); r.Up || !strings.Contains(r.Message, "veritabani yedeği EXPIRED") {
		t.Fatalf("expired: %+v", r)
	}
	en(r.Message)

	// PARTIAL seçimli.
	jobs = []map[string]any{job("g", web, "PARTIAL", "1 of 3 files skipped", 1), job("h", db, "COMPLETED", "", 1)}
	if r = run(``); !r.Up || !strings.Contains(r.Message, "kısmen tamamlandı") {
		t.Fatalf("partial bilgi: %+v", r)
	}
	en(r.Message)
	if r = run(`,"partial_down":true`); r.Up || !strings.Contains(r.Message, "yedeği PARTIAL") {
		t.Fatalf("partial down: %+v", r)
	}

	// max_age_h: başarılı yedek bayat; hiç yok; iş yok.
	jobs = []map[string]any{job("b", web, "COMPLETED", "", 30)}
	if r = run(`,"max_age_h":26`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa olmalı") {
		t.Fatalf("bayat: %+v", r)
	}
	en(r.Message)
	jobs = []map[string]any{}
	if r = run(`,"max_age_h":26`); r.Up || !strings.Contains(r.Message, "eu-central-1 için son 26 sa içinde başarılı yedek yok") {
		t.Fatalf("hiç yok: %+v", r)
	}
	en(r.Message)
	if r = run(``); !r.Up || !strings.Contains(r.Message, "biten yedek işi yok") {
		t.Fatalf("iş yok: %+v", r)
	}
	en(r.Message)

	// Kaynak ARN süzgeci sorguda.
	jobs = []map[string]any{job("b", web, "COMPLETED", "", 1)}
	if r = run(`,"resource_arn":"` + web + `"`); !r.Up || !strings.Contains(gotQ, "resourceArn=arn%3Aaws%3Aec2") {
		t.Fatalf("arn: %+v %q", r, gotQ)
	}

	// Sayfalama: ikinci sayfadaki başarısızlık bulunur.
	if r = run(`,"vault":"sayfa"`); r.Up || pages != 2 || !strings.Contains(r.Message, "vol-b yedeği FAILED") || !strings.Contains(r.Message, "Snapshot quota exceeded") {
		t.Fatalf("sayfa: %+v %d", r, pages)
	}

	for vault, want := range map[string]string{
		"yok":   "yok eu-central-1 bölgesinde bulunamadı",
		"yasak": "backup:ListBackupJobs",
		"html":  "gibi görünmüyor",
		"uc404": "API ucu bulunamadı (HTTP 404)",
	} {
		if r = run(`,"vault":"` + vault + `"`); r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", vault, r)
		}
		en(r.Message)
	}
	bad := `{"api_url":"` + srv.URL + `","region":"eu-central-1","access_key":"AKIAOTHERKEYEXAMPLE","secret_key":"s"}`
	raw, _ := awsBackupChecker{}.Normalize(json.RawMessage(bad))
	if r = (awsBackupChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "UnrecognizedClientException") {
		t.Fatalf("imza: %+v", r)
	}
}

func TestAWSBackupNormalize(t *testing.T) {
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"`
	for in, want := range map[string][2]string{
		`{` + base + `,"vault":"arn:aws:backup:eu-west-1:123456789012:backup-vault:Gunluk"}`:                                                 {"Gunluk", "eu-west-1"},
		`{` + base + `,"vault":"https://eu-central-1.console.aws.amazon.com/backup/home?region=eu-central-1#/backupvaults/details/Default"}`: {"Default", "eu-central-1"},
		`{` + base + `,"vault":"https://us-east-1.console.aws.amazon.com/backup/home#/backupvaults/details/aylik.kasa"}`:                     {"aylik.kasa", "us-east-1"},
		`{` + base + `,"resource_arn":"arn:aws:rds:ap-south-1:123456789012:db:veri"}`:                                                        {"", "ap-south-1"},
		`{` + base + `,"region":"EU-north-1","vault":"arn:aws:backup:eu-west-1:123456789012:backup-vault:Gunluk"}`:                           {"Gunluk", "eu-north-1"},
	} {
		raw, err := awsBackupChecker{}.Normalize(json.RawMessage(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c AWSBackupConfig
		json.Unmarshal(raw, &c)
		if c.Vault != want[0] || c.Region != want[1] {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, in := range []string{
		`{` + base + `}`,
		`{` + base + `,"region":"eu-central-1","vault":"bad name"}`,
		`{` + base + `,"region":"eu-central-1","vault":"arn:aws:s3:::kova"}`,
		`{` + base + `,"region":"eu-central-1","resource_arn":"vol-1"}`,
		`{` + base + `,"region":"eu-central-1","resource_type":"EC2;DROP"}`,
		`{` + base + `,"region":"eu-central-1","max_age_h":9000}`,
		`{"access_key":"x","secret_key":"s","region":"eu-central-1"}`,
		`{` + base + `,"region":"eu-central-1","api_url":"https://h/yol"}`,
	} {
		if _, err := (awsBackupChecker{}).Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", in)
		}
	}
	if tg := (awsBackupChecker{}).Target(json.RawMessage(`{"region":"eu-central-1","vault":"Default","resource_type":"EC2"}`)); tg != "Default/EC2 (eu-central-1)" {
		t.Fatal(tg)
	}
}
