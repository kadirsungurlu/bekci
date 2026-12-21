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

func TestArtifactoryCheck(t *testing.T) {
	ping, pingCode := "OK", 200
	storage := `{"fileStoreSummary":{"storageType":"file-system","storageDirectory":"/var/opt/jfrog","totalSpace":"100.00 GB","usedSpace":"40.50 GB (40.5%)","freeSpace":"59.50 GB (59.5%)"}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/artifactory/api/system/ping":
			if r.Header.Get("Authorization") != "" {
				t.Errorf("ping ucuna belirteç gitmemeli")
			}
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(pingCode)
			w.Write([]byte(ping))
		case "/artifactory/api/storageinfo", "/artifactory/api/system/version":
			switch r.Header.Get("Authorization") {
			case "Bearer adm":
			case "Bearer okur":
				w.WriteHeader(http.StatusForbidden)
				return
			default:
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "version") {
				w.Write([]byte(`{"version":"7.98.7","revision":"79807900"}`))
				return
			}
			w.Write([]byte(storage))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := artifactoryChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return artifactoryChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `"`
	if r := run(base + `}`); !r.Up || r.Message != "Artifactory çalışıyor: ping OK" {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/artifactory/api/system/ping"}`); !r.Up {
		t.Fatalf("tam ping adresi: %+v", r)
	}
	tok := base + `,"token":"Bearer adm","max_used_pct":90`
	if r := run(tok + `}`); !r.Up || r.Message != "Artifactory çalışıyor: depolama %41 dolu (file-system); Artifactory sürümü 7.98.7" {
		t.Fatalf("depolama: %+v", r)
	}
	if en := i18n.Message("en", "Artifactory çalışıyor: depolama %41 dolu (file-system); Artifactory sürümü 7.98.7"); en != "Artifactory running: storage 41% used (file-system); Artifactory version 7.98.7" {
		t.Fatalf("çeviri: %q", en)
	}
	storage = `{"fileStoreSummary":{"storageType":"file-system","totalSpace":"100.00 GB","usedSpace":"95.10 GB (95.1%)"}}`
	if r := run(tok + `}`); r.Up || r.Message != "Artifactory dosya deposu %95 dolu (sınır %90): 95.10 GB (95.1%) / 100.00 GB" {
		t.Fatalf("dolu: %+v", r)
	}
	if en := i18n.Message("en", "Artifactory dosya deposu %95 dolu (sınır %90): 95.10 GB (95.1%) / 100.00 GB"); en != "Artifactory file store 95% used (limit 90%): 95.10 GB (95.1%) / 100.00 GB" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"token":"adm","max_used_pct":0}`); !r.Up || !strings.Contains(r.Message, "%95 dolu") {
		t.Fatalf("sınır kapalı: %+v", r)
	}
	storage = `{"fileStoreSummary":{"storageType":"s3-storage-v3","totalSpace":"","usedSpace":""}}`
	if r := run(tok + `}`); !r.Up || !strings.HasPrefix(r.Message, "Artifactory çalışıyor: depolama türü s3-storage-v3;") {
		t.Fatalf("bulut: %+v", r)
	}
	if r := run(base + `,"token":"okur"}`); r.Up || !strings.Contains(r.Message, "HTTP 403") {
		t.Fatalf("yetki 403: %+v", r)
	}
	if r := run(base + `,"token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("yetki 401: %+v", r)
	}
	ping, pingCode = "Artifactory service is not ready", 503
	if r := run(base + `}`); r.Up || r.Message != "Artifactory yanıtı HTTP 503: Artifactory service is not ready" {
		t.Fatalf("503: %+v", r)
	}
	ping, pingCode = "<html>", 200
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "Artifactory değil") {
		t.Fatalf("html: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/baska"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("yol: %+v", r)
	}
}

func TestArtifactoryNormalize(t *testing.T) {
	raw, err := artifactoryChecker{}.Normalize(json.RawMessage(`{"url":"https://a.example/"}`))
	if err != nil || !strings.Contains(string(raw), `"url":"https://a.example/artifactory"`) {
		t.Fatalf("yol eklenmeli: %s %v", raw, err)
	}
	for _, cfg := range []string{
		`{"url":""}`,
		`{"url":"ftp://a"}`,
		`{"url":"https://u:p@a"}`,
		`{"url":"https://a?x=1"}`,
		`{"url":"https://a","token":"a b"}`,
		`{"url":"https://a","max_used_pct":101}`,
		`{"url":"https://a","max_used_pct":-1}`,
	} {
		if _, err := (artifactoryChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Errorf("kabul edilmemeli: %s", cfg)
		}
	}
}
