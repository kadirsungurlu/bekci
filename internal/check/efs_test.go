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

func TestEFSRef(t *testing.T) {
	cases := []struct{ in, id, region string }{
		{"fs-0123456789abcdef0", "fs-0123456789abcdef0", ""},
		{"arn:aws:elasticfilesystem:eu-central-1:123456789012:file-system/fs-0123456789abcdef0", "fs-0123456789abcdef0", "eu-central-1"},
		{"https://eu-west-1.console.aws.amazon.com/efs/home?region=eu-west-1#/file-systems/fs-0abc12345def67890", "fs-0abc12345def67890", "eu-west-1"},
	}
	for _, c := range cases {
		id, r, ok := efsRef(c.in)
		if !ok || id != c.id || r != c.region {
			t.Fatalf("%s: %q %q %v", c.in, id, r, ok)
		}
	}
	for _, bad := range []string{"fs-abc", "arn:aws:fsx:eu-central-1:123456789012:file-system/fs-0123456789abcdef0", "https://example.com/#/file-systems/fs-0123456789abcdef0"} {
		if _, _, ok := efsRef(bad); ok {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
	if _, err := (efsChecker{}).Normalize(json.RawMessage(`{"file_system":"fs-0123456789abcdef0","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"g"}`)); err == nil {
		t.Fatal("bölgesiz kimlik reddedilmeli")
	}
	if _, err := (efsChecker{}).Normalize(json.RawMessage(`{"file_system":"fs-0123456789abcdef0","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"g","min_mount_targets":51}`)); err == nil {
		t.Fatal("51 bağlama noktası reddedilmeli")
	}
}

func TestEFSCheck(t *testing.T) {
	var fsBody, mtBody string
	code, mtCalls := 0, 0
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Query().Get("FileSystemId") != "fs-0123456789abcdef0" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/elasticfilesystem/aws4_request") {
			w.WriteHeader(400)
			return
		}
		if code != 0 {
			w.WriteHeader(code)
		}
		switch r.URL.Path {
		case "/2015-02-01/file-systems":
			w.Write([]byte(fsBody))
		case "/2015-02-01/mount-targets":
			mtCalls++
			w.Write([]byte(mtBody))
		default:
			w.WriteHeader(404)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := efsChecker{}
	extra := ""
	run := func() Result {
		cfg := `{"file_system":"arn:aws:elasticfilesystem:eu-central-1:123456789012:file-system/fs-0123456789abcdef0","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		if tg := ch.Target(n); tg != "EFS fs-0123456789abcdef0 (eu-central-1)" {
			t.Fatalf("hedef: %s", tg)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	fsInfo := func(st string, n int) string {
		return `{"FileSystems":[{"FileSystemId":"fs-0123456789abcdef0","Name":"paylasim","LifeCycleState":"` + st + `","NumberOfMountTargets":` + string(rune('0'+n)) + `}]}`
	}
	mt := func(id, st, az string) string {
		return `{"MountTargetId":"` + id + `","LifeCycleState":"` + st + `","AvailabilityZoneName":"` + az + `","SubnetId":"subnet-1"}`
	}

	fsBody = fsInfo("available", 2)
	mtBody = `{"MountTargets":[` + mt("fsmt-a", "available", "eu-central-1a") + `,` + mt("fsmt-b", "available", "eu-central-1b") + `]}`
	r := run()
	if !r.Up || r.Message != "EFS: paylasim (fs-0123456789abcdef0) dosya sistemi kullanılabilir, 2 bağlama noktası" {
		t.Fatalf("kullanılabilir: %+v", r)
	}
	if en(r) != "EFS: file system paylasim (fs-0123456789abcdef0) is available, 2 mount targets" {
		t.Fatalf("en: %s", en(r))
	}

	mtBody = `{"MountTargets":[` + mt("fsmt-b", "error", "eu-central-1b") + `,` + mt("fsmt-a", "available", "eu-central-1a") + `]}`
	if r = run(); r.Up || r.Message != "EFS: paylasim (fs-0123456789abcdef0) dosya sisteminin 1 bağlama noktası hata durumunda: fsmt-b (eu-central-1b, subnet-1)" || strings.Contains(en(r), "hata") {
		t.Fatalf("hatalı bağlama: %+v / %s", r, en(r))
	}
	mtBody = `{"MountTargets":[` + mt("fsmt-b", "deleting", "eu-central-1b") + `,` + mt("fsmt-a", "available", "eu-central-1a") + `]}`
	if r = run(); !r.Up || !strings.HasSuffix(r.Message, "1 bağlama noktası (1 siliniyor)") || strings.Contains(en(r), "silin") {
		t.Fatalf("siliniyor bağlama: %+v / %s", r, en(r))
	}
	extra = `,"min_mount_targets":2`
	if r = run(); r.Up || !strings.Contains(r.Message, "en az 2 gerekli") || strings.Contains(en(r), "gerekli") {
		t.Fatalf("en az: %+v / %s", r, en(r))
	}
	extra = ""

	before := mtCalls
	fsBody = fsInfo("available", 0)
	if r = run(); !r.Up || !strings.HasSuffix(r.Message, "bağlama noktası yok") || mtCalls != before || strings.Contains(en(r), "yok") {
		t.Fatalf("bağlamasız: %+v / %s", r, en(r))
	}
	fsBody = fsInfo("error", 1)
	if r = run(); r.Up || !strings.HasSuffix(r.Message, "error durumunda") || mtCalls != before {
		t.Fatalf("hata: %+v", r)
	}
	fsBody = fsInfo("updating", 1)
	if r = run(); !r.Up || !strings.Contains(r.Message, "(updating), bekleniyor") || strings.Contains(en(r), "bekleniyor") {
		t.Fatalf("güncelleniyor: %+v / %s", r, en(r))
	}
	fsBody = `{"FileSystems":[]}`
	if r = run(); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("boş liste: %+v", r)
	}

	fsBody, code = `{"ErrorCode":"FileSystemNotFound","Message":"File system 'fs-0123456789abcdef0' does not exist."}`, 404
	if r = run(); r.Up || !strings.Contains(r.Message, "bulunamadı") || strings.Contains(en(r), "bulun") {
		t.Fatalf("yok: %+v / %s", r, en(r))
	}
	fsBody, code = `{"__type":"AccessDeniedException","Message":"no"}`, 403
	if r = run(); r.Up || !strings.Contains(r.Message, "elasticfilesystem:DescribeFileSystems") || strings.Contains(en(r), "izin") {
		t.Fatalf("izin: %+v", r)
	}
	fsBody, code = `<html>`, 200
	if r = run(); r.Up || !strings.Contains(r.Message, "EFS API") || strings.Contains(en(r), "görün") {
		t.Fatalf("yabancı: %+v", r)
	}
}

func TestEFSVerdictTransientMax(t *testing.T) {
	c := EFSConfig{FileSystem: "fs-0123456789abcdef0", TransientMaxMin: 30}
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	f := efsFileSystem{LifeCycleState: "creating"}
	if up, m := efsVerdict(f, nil, c, now.Add(-10*time.Minute), now); !up {
		t.Fatalf("kısa: %s", m)
	}
	up, m := efsVerdict(f, nil, c, now.Add(-45*time.Minute), now)
	if up || m != "EFS: fs-0123456789abcdef0 dosya sistemi 45 dakikadır creating durumunda (oluşturuluyor)" {
		t.Fatalf("uzun: %v %s", up, m)
	}
	if en := i18n.Message("en", m); strings.Contains(en, "dakika") || strings.Contains(en, "oluştur") {
		t.Fatalf("en: %s", en)
	}
}
