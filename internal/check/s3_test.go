package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// AWS belgesindeki "GET Bucket (List Objects)" imza örneği.
func TestS3SignVector(t *testing.T) {
	c := S3Config{Region: "us-east-1", AccessKey: "AKIAIOSFODNN7EXAMPLE", SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
	req, _ := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/?max-keys=2&prefix=J", nil)
	s3Sign(req, c, "/", "max-keys=2&prefix=J", time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	want := "Signature=34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7"
	if a := req.Header.Get("Authorization"); !strings.HasSuffix(a, want) {
		t.Fatalf("imza: %s", a)
	}
}

func TestS3Normalize(t *testing.T) {
	n := func(m map[string]any) error {
		b, _ := json.Marshal(m)
		_, err := s3Checker{}.Normalize(b)
		return err
	}
	ok := map[string]any{"endpoint": "https://s3.example.com/", "bucket": "yedek", "max_age_h": 26}
	if err := n(ok); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]any{
		{"endpoint": "s3.example.com", "bucket": "y", "max_age_h": 1},
		{"endpoint": "https://s3.example.com/yedek", "bucket": "y", "max_age_h": 1},
		{"endpoint": "https://s3.example.com", "bucket": "", "max_age_h": 1},
		{"endpoint": "https://s3.example.com", "bucket": "y", "max_age_h": 0},
		{"endpoint": "https://s3.example.com", "bucket": "y", "max_age_h": 1, "access_key": "a"},
	} {
		if n(bad) == nil {
			t.Errorf("geçmemeliydi: %v", bad)
		}
	}
}

func TestS3Verdict(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	c := S3Config{Prefix: "db/", MaxAgeH: 26, MinSizeKB: 100}
	if r := s3Verdict(c, nil, 0, false, now, 1); r.Up || !strings.Contains(r.Message, "db/") {
		t.Fatal(r)
	}
	old := &s3Obj{key: "db/a.gz", mod: now.Add(-30 * time.Hour), size: 1 << 20}
	if r := s3Verdict(c, old, 3, false, now, 1); r.Up {
		t.Fatal(r)
	}
	small := &s3Obj{key: "db/b.gz", mod: now.Add(-time.Hour), size: 10 << 10}
	if r := s3Verdict(c, small, 3, false, now, 1); r.Up || !strings.Contains(r.Message, "10.0 KB") {
		t.Fatal(r)
	}
	good := &s3Obj{key: "db/c.gz", mod: now.Add(-time.Hour), size: 5 << 20}
	if r := s3Verdict(c, good, 3, true, now, 1); !r.Up || !strings.Contains(r.Message, "5.0 MB") {
		t.Fatal(r)
	}
}

// Sahte S3: sayfalama, klasör işareti, en yeni nesne, imza başlığı, hata kodu.
func TestS3CheckFake(t *testing.T) {
	now := time.Now().UTC()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/yedek" || r.URL.Query().Get("list-type") != "2" || r.URL.Query().Get("prefix") != "db/" {
			w.WriteHeader(404)
			w.Write([]byte(`<Error><Code>NoSuchBucket</Code></Error>`))
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=AK/") {
			w.WriteHeader(403)
			w.Write([]byte(`<Error><Code>AccessDenied</Code></Error>`))
			return
		}
		if r.URL.Query().Get("continuation-token") == "" {
			w.Write([]byte(`<ListBucketResult><Contents><Key>db/</Key><LastModified>` + now.Format(time.RFC3339) + `</LastModified><Size>0</Size></Contents>
<Contents><Key>db/a.gz</Key><LastModified>` + now.Add(-50*time.Hour).Format(time.RFC3339) + `</LastModified><Size>2048000</Size></Contents>
<IsTruncated>true</IsTruncated><NextContinuationToken>t/2+</NextContinuationToken></ListBucketResult>`))
			return
		}
		w.Write([]byte(`<ListBucketResult><Contents><Key>db/b.gz</Key><LastModified>` + now.Add(-2*time.Hour).Format(time.RFC3339) + `</LastModified><Size>2048000</Size></Contents><IsTruncated>false</IsTruncated></ListBucketResult>`))
	}))
	defer srv.Close()
	cfg := func(bucket, key string) json.RawMessage {
		b, _ := json.Marshal(S3Config{Endpoint: srv.URL, Region: "auto", Bucket: bucket, Prefix: "db/", AccessKey: key, SecretKey: "s", PathStyle: true, MaxAgeH: 26})
		return b
	}
	r := s3Checker{}.Check(context.Background(), cfg("yedek", "AK"))
	if !r.Up || !strings.Contains(r.Message, "db/b.gz") || !strings.Contains(r.Message, "2 nesne") {
		t.Fatal(r)
	}
	if r := (s3Checker{}).Check(context.Background(), cfg("yok", "AK")); r.Up || !strings.Contains(r.Message, "Kova bulunamadı") {
		t.Fatal(r)
	}
	if r := (s3Checker{}).Check(context.Background(), cfg("yedek", "")); r.Up || !strings.Contains(r.Message, "Kova herkese açık değil") {
		t.Fatal(r)
	}
}

func TestS3MessagesTranslated(t *testing.T) {
	now := time.Now()
	c := S3Config{Prefix: "db/", MaxAgeH: 2, MinSizeKB: 100}
	for _, o := range []*s3Obj{nil, {key: "db/a", mod: now.Add(-5 * time.Hour), size: 1}, {key: "db/a", mod: now, size: 1}, {key: "db/a", mod: now, size: 1 << 20}} {
		for _, p := range []bool{false, true} {
			assertEnglish(t, s3Verdict(c, o, 5, p, now, 1).Message)
		}
	}
	assertEnglish(t, s3Verdict(S3Config{MaxAgeH: 1}, nil, 0, false, now, 1).Message)
	for _, b := range []string{`<Error><Code>NoSuchBucket</Code></Error>`, `<Error><Code>SignatureDoesNotMatch</Code></Error>`, `<Error><Code>AccessDenied</Code></Error>`, `<Error><Code>SlowDown</Code></Error>`, `<Error><Code>RequestTimeTooSkewed</Code></Error>`, ``} {
		assertEnglish(t, s3ErrMessage(503, []byte(b), true))
		assertEnglish(t, s3ErrMessage(403, []byte(b), false))
	}
	assertEnglish(t, s3ErrMessage(301, nil, true))
}
