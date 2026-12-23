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

func TestFSxRef(t *testing.T) {
	cases := []struct{ in, id, region string }{
		{"fs-0123456789abcdef0", "fs-0123456789abcdef0", ""},
		{"arn:aws:fsx:eu-central-1:123456789012:file-system/fs-0123456789abcdef0", "fs-0123456789abcdef0", "eu-central-1"},
		{"https://eu-west-1.console.aws.amazon.com/fsx/home?region=eu-west-1#file-system-details/fs-0abc12345def67890", "fs-0abc12345def67890", "eu-west-1"},
		{"https://us-east-2.console.aws.amazon.com/fsx/home#/file-systems/fs-0abc12345def67890/network", "fs-0abc12345def67890", "us-east-2"},
	}
	for _, c := range cases {
		id, r, ok := fsxRef(c.in)
		if !ok || id != c.id || r != c.region {
			t.Fatalf("%s: %q %q %v", c.in, id, r, ok)
		}
	}
	for _, bad := range []string{"fs-abc", "fs-0123456789ABCDEF0", "https://example.com/#file-system-details/fs-0123456789abcdef0", "arn:aws:fsx:eu-central-1:1:file-system/fs-0123456789abcdef0", "fs-0123 456789abcdef0"} {
		if _, _, ok := fsxRef(bad); ok {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
	if _, err := (fsxChecker{}).Normalize(json.RawMessage(`{"file_system":"fs-0123456789abcdef0","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"g"}`)); err == nil {
		t.Fatal("bölgesiz kimlik reddedilmeli")
	}
}

func TestFSxCheck(t *testing.T) {
	var body, gotBody string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 512)
		n, _ := r.Body.Read(b)
		gotBody = string(b[:n])
		if r.Method != http.MethodPost || r.Header.Get("X-Amz-Target") != "AWSSimbaAPIService_v20180301.DescribeFileSystems" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/fsx/aws4_request") {
			w.WriteHeader(400)
			return
		}
		if code != 0 {
			w.WriteHeader(code)
		}
		w.Write([]byte(body))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := fsxChecker{}
	run := func() Result {
		cfg := `{"file_system":"arn:aws:fsx:eu-central-1:123456789012:file-system/fs-0123456789abcdef0","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		if tg := ch.Target(n); tg != "FSx fs-0123456789abcdef0 (eu-central-1)" {
			t.Fatalf("hedef: %s", tg)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	info := func(st, msg string) string {
		return `{"FileSystems":[{"FileSystemId":"fs-0123456789abcdef0","FileSystemType":"WINDOWS","Lifecycle":"` + st + `","FailureDetails":{"Message":"` + msg + `"},"Tags":[{"Key":"Name","Value":"paylasim"}]}]}`
	}

	body = info("AVAILABLE", "")
	r := run()
	if !r.Up || r.Message != "FSx: paylasim (fs-0123456789abcdef0) [WINDOWS] dosya sistemi kullanılabilir" || gotBody != `{"FileSystemIds":["fs-0123456789abcdef0"]}` {
		t.Fatalf("kullanılabilir: %+v %s", r, gotBody)
	}
	if en(r) != "FSx: file system paylasim (fs-0123456789abcdef0) [WINDOWS] is available" {
		t.Fatalf("en: %s", en(r))
	}

	body = info("MISCONFIGURED", `Amazon FSx is unable to reach the DNS servers\nx`)
	r = run()
	if r.Up || r.Message != "FSx: paylasim (fs-0123456789abcdef0) [WINDOWS] dosya sistemi MISCONFIGURED durumunda: Amazon FSx is unable to reach the DNS servers" {
		t.Fatalf("yanlış yapılandırma: %+v", r)
	}
	if !strings.HasPrefix(en(r), "FSx: file system paylasim (fs-0123456789abcdef0) [WINDOWS] is in state MISCONFIGURED: Amazon FSx") {
		t.Fatalf("en: %s", en(r))
	}
	body = info("DELETING", "")
	if r = run(); r.Up || !strings.HasSuffix(r.Message, "DELETING durumunda") {
		t.Fatalf("siliniyor: %+v", r)
	}
	body = info("UPDATING", "")
	if r = run(); !r.Up || !strings.Contains(r.Message, "(UPDATING), bekleniyor") || strings.Contains(en(r), "bekleniyor") {
		t.Fatalf("güncelleniyor: %+v / %s", r, en(r))
	}
	body = `{"FileSystems":[]}`
	if r = run(); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("boş liste: %+v", r)
	}

	body, code = `{"__type":"FileSystemNotFound","Message":"File system 'fs-0123456789abcdef0' does not exist."}`, 400
	if r = run(); r.Up || !strings.Contains(r.Message, "bulunamadı") || strings.Contains(en(r), "bulun") {
		t.Fatalf("yok: %+v / %s", r, en(r))
	}
	body = `{"__type":"AccessDeniedException","Message":"no"}`
	if r = run(); r.Up || !strings.Contains(r.Message, "fsx:DescribeFileSystems") || strings.Contains(en(r), "izni") {
		t.Fatalf("izin: %+v", r)
	}
	body, code = `<html>`, 200
	if r = run(); r.Up || !strings.Contains(r.Message, "FSx API") || strings.Contains(en(r), "görün") {
		t.Fatalf("yabancı: %+v", r)
	}
}

func TestFSxVerdictTransientMax(t *testing.T) {
	c := FSxConfig{FileSystem: "fs-0123456789abcdef0", TransientMaxMin: 30}
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	f := fsxFileSystem{Lifecycle: "CREATING"}
	if up, m := fsxVerdict(f, c, now.Add(-10*time.Minute), now); !up {
		t.Fatalf("kısa: %s", m)
	}
	up, m := fsxVerdict(f, c, now.Add(-45*time.Minute), now)
	if up || m != "FSx: fs-0123456789abcdef0 dosya sistemi 45 dakikadır CREATING durumunda (oluşturuluyor)" {
		t.Fatalf("uzun: %v %s", up, m)
	}
	if en := i18n.Message("en", m); strings.Contains(en, "dakika") || strings.Contains(en, "oluştur") {
		t.Fatalf("en: %s", en)
	}
}
