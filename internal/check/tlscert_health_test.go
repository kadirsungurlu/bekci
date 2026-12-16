package check

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

// tlsTestServer verilen yapılandırmayla el sıkışan yerel sunucu açar.
func tlsTestServer(t *testing.T, cfg *tls.Config) (string, int) {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				c.SetDeadline(time.Now().Add(3 * time.Second))
				c.(*tls.Conn).Handshake()
			}(c)
		}
	}()
	h, p, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(p)
	return h, port
}

func TestTLSCertMinTLS(t *testing.T) {
	cert := generateTestCert(t)
	old := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS13}
	h, p := tlsTestServer(t, old)
	r := run(t, "tlscert", map[string]any{"host": h, "port": p, "ignore_tls": true, "min_tls": "1.2"})
	if r.Up || !strings.Contains(r.Message, "TLS 1.1 kabul ediyor") || r.Cert == nil {
		t.Errorf("TLS 1.1 kabulü DOWN bekleniyordu: %+v", r)
	}
	r = run(t, "tlscert", map[string]any{"host": h, "port": p, "ignore_tls": true, "min_tls": "1.3"})
	if r.Up || !strings.Contains(r.Message, "TLS 1.2 kabul ediyor") {
		t.Errorf("TLS 1.2 kabulü DOWN bekleniyordu: %+v", r)
	}

	modern := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
	h, p = tlsTestServer(t, modern)
	if r := run(t, "tlscert", map[string]any{"host": h, "port": p, "ignore_tls": true, "min_tls": "1.3"}); !r.Up {
		t.Errorf("yalnız TLS 1.3 sunucu UP olmalı: %+v", r)
	}
	if r := run(t, "tlscert", map[string]any{"host": h, "port": p, "ignore_tls": true}); !r.Up {
		t.Errorf("min_tls yokken UP olmalı: %+v", r)
	}
}

func TestTLSCertMinTLSNormalize(t *testing.T) {
	c, _ := Get("tlscert")
	if _, err := c.Normalize(mustJSON(map[string]any{"host": "a", "port": 443, "min_tls": "1.1"})); err == nil {
		t.Error("1.1 reddedilmeliydi")
	}
	if _, err := c.Normalize(mustJSON(map[string]any{"host": "a", "port": 443, "min_tls": "1.3"})); err != nil {
		t.Errorf("1.3 kabul edilmeliydi: %v", err)
	}
}

func TestTLSCertMissingIntermediate(t *testing.T) {
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(10), Subject: pkix.Name{CommonName: "Test Ara CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, _ := x509.ParseCertificate(caDER)
	leafKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(11), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IssuingCertificateURL: []string{"http://ca.example/ara.crt"},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	onlyLeaf := tls.Certificate{Certificate: [][]byte{leafDER}, PrivateKey: leafKey}
	h, p := tlsTestServer(t, &tls.Config{Certificates: []tls.Certificate{onlyLeaf}})
	r := run(t, "tlscert", map[string]any{"host": h, "port": p})
	if r.Up || !strings.Contains(r.Message, "Ara sertifika eksik") || !strings.Contains(r.Message, "ca.example") {
		t.Errorf("eksik ara teşhisi bekleniyordu: %+v", r)
	}

	// Yayımcı zincirde varsa (kök güvenilmese de) eksik ara denmez.
	withCA := tls.Certificate{Certificate: [][]byte{leafDER, caDER}, PrivateKey: leafKey}
	h, p = tlsTestServer(t, &tls.Config{Certificates: []tls.Certificate{withCA}})
	if r := run(t, "tlscert", map[string]any{"host": h, "port": p}); r.Up || strings.Contains(r.Message, "Ara sertifika") {
		t.Errorf("zincir tamken eksik ara denmemeli: %+v", r)
	}
	// Kendinden imzalı: olağan SSL hatası.
	h, p = tlsTestServer(t, &tls.Config{Certificates: []tls.Certificate{generateTestCert(t)}})
	if r := run(t, "tlscert", map[string]any{"host": h, "port": p}); r.Up || strings.Contains(r.Message, "Ara sertifika") {
		t.Errorf("kendinden imzalıda eksik ara denmemeli: %+v", r)
	}
}
