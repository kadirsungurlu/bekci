package metrics

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// SAĞLAM-SERTYANLIS1: bilgi sertifikalarının sınıflandırılması.

func mkCert(t *testing.T, subj, issuer string, parentKey *ecdsa.PrivateKey, life time.Duration) *x509.Certificate {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: subj},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(life)}
	parent, signer := tpl, k
	if parentKey != nil {
		parent = &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: issuer}}
		signer = parentKey
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, parent, &k.PublicKey, signer)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestInvCertNote(t *testing.T) {
	ca, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	// (a) Plesk varsayılanı: konu = veren = CN=Plesk, kendi imzalı, süresi dolmuş.
	if n := invCert(mkCert(t, "Plesk", "", nil, -38*24*time.Hour)).Note; n != CertSelfSigned {
		t.Fatalf("plesk: %q", n)
	}
	// (b) Caddy yerel CA'sının 12 saatlik yaprağı.
	if n := invCert(mkCert(t, "onizleme.local", "Caddy Local Authority - ECC Intermediate", ca, 12*time.Hour)).Note; n != CertLocalCA {
		t.Fatalf("caddy: %q", n)
	}
	// Güvenilir verenli olağan sertifika: not yok.
	if n := invCert(mkCert(t, "cp.serversystem.com.tr", "R11", ca, 40*24*time.Hour)).Note; n != "" {
		t.Fatalf("olağan: %q", n)
	}
	// Eski ajan (not yok): panel addan çıkarır.
	if n := (InvCert{Subject: "Plesk", Issuer: "Plesk"}).InfoNote(); n != CertSelfSigned {
		t.Fatalf("eski ajan plesk: %q", n)
	}
	if n := (InvCert{Subject: "x", Issuer: "Caddy Local Authority - 2026 ECC Root"}).InfoNote(); n != CertLocalCA {
		t.Fatalf("eski ajan caddy: %q", n)
	}
	if n := (InvCert{Subject: "a.com", Issuer: "R11", Note: "uydurma"}); n.InfoNote() != "" {
		t.Fatal("bilinmeyen not geçersiz")
	}
}

func TestMarkUnusedVolumes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/containers/json":
			w.Write([]byte(`[{"Id":"a1","Names":["/caddy"],"State":"running"},{"Id":"b2","Names":["/eski"],"State":"exited"}]`))
		case "/containers/a1/json":
			w.Write([]byte(`{"Mounts":[{"Type":"volume","Name":"site_caddy"},{"Type":"bind","Name":""}]}`))
		default:
			w.Write([]byte(`{"Mounts":[{"Type":"volume","Name":"ayder-onizleme-caddy"}]}`))
		}
	}))
	defer srv.Close()
	c := NewTestInventoryCollector(t.TempDir())
	c.docker = newDockerClient(srv.URL)
	_, live, _ := c.inventoryContainers(context.Background())
	certs := markUnusedVolumes([]InvCert{
		{Source: "file", Location: "/var/lib/docker/volumes/ayder-onizleme-caddy/_data/caddy/certificates/local/x/x.crt"},
		{Source: "file", Location: "/var/lib/docker/volumes/site_caddy/_data/caddy/certificates/acme/a.com/a.com.crt"},
		{Source: "file", Location: "/etc/ssl/certs/b.pem"},
	}, live)
	if certs[0].Note != CertUnusedVolume || certs[1].Note != "" || certs[2].Note != "" {
		t.Fatalf("işaret: %+v", certs)
	}
	// Docker okunamadıysa hiçbir şey işaretlenmez.
	if g := markUnusedVolumes([]InvCert{{Source: "file", Location: "/var/lib/docker/volumes/v/_data/a.crt"}}, nil); g[0].Note != "" {
		t.Fatal("docker yokken işaretlendi")
	}
}
