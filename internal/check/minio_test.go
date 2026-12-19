package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMinIONormalize(t *testing.T) {
	n, err := (minioChecker{}).Normalize(json.RawMessage(`{"url":"https://s3.example.com:9000/","mode":"read","maintenance":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var c MinIOConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://s3.example.com:9000" || c.Mode != "read" || c.Maintenance {
		t.Errorf("%+v", c)
	}
	n, _ = (minioChecker{}).Normalize(json.RawMessage(`{"url":"http://x"}`))
	json.Unmarshal(n, &c)
	if c.Mode != "cluster" {
		t.Errorf("varsayılan kip: %+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","mode":"write"}`}
	for _, s := range bad {
		if _, err := (minioChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestMinIOCheck(t *testing.T) {
	quorum := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "MinIO")
		switch r.URL.Path {
		case "/minio/health/live":
			return
		case "/minio/health/cluster", "/minio/health/cluster/read":
			w.Header().Set("X-Minio-Write-Quorum", "3")
			if r.URL.Query().Get("maintenance") == "true" {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			if !quorum {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(extra string) Result {
		raw, err := (minioChecker{}).Normalize(json.RawMessage(`{"url":"` + srv.URL + `"` + extra + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return (minioChecker{}).Check(context.Background(), raw)
	}
	if r := run(""); !r.Up || !strings.Contains(r.Message, "çoğunluk 3") {
		t.Errorf("sağlıklı: %+v", r)
	}
	if r := run(`,"mode":"live"`); !r.Up {
		t.Errorf("live: %+v", r)
	}
	if r := run(`,"maintenance":true`); r.Up || !strings.Contains(r.Message, "412") {
		t.Errorf("bakım: %+v", r)
	}
	quorum = false
	if r := run(""); r.Up || !strings.Contains(r.Message, "yazma çoğunluğu yok") {
		t.Errorf("çoğunluk yok: %+v", r)
	}
	if r := run(`,"mode":"read"`); r.Up || !strings.Contains(r.Message, "okuma çoğunluğu yok") {
		t.Errorf("okuma: %+v", r)
	}
	srv2 := httptest.NewServer(http.NotFoundHandler())
	defer srv2.Close()
	raw, _ := (minioChecker{}).Normalize(json.RawMessage(`{"url":"` + srv2.URL + `"}`))
	if r := (minioChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Errorf("yabancı: %+v", r)
	}
}
