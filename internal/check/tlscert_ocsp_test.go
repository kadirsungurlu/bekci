package check

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ocsp"
)

// ocspFixture yerel CA, OCSP yanıtçısı ve o yanıtçıyı gösteren uç sertifika.
type ocspFixture struct {
	ca     *x509.Certificate
	caDER  []byte
	caKey  *ecdsa.PrivateKey
	leaf   *x509.Certificate
	leafTL tls.Certificate
	status atomic.Int32 // -1: HTTP 500
}

func (f *ocspFixture) response(t *testing.T, status int) []byte {
	t.Helper()
	tmpl := ocsp.Response{Status: status, SerialNumber: f.leaf.SerialNumber,
		ThisUpdate: time.Now().Add(-time.Minute), NextUpdate: time.Now().Add(time.Hour)}
	if status == ocsp.Revoked {
		tmpl.RevokedAt = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	}
	der, err := ocsp.CreateResponse(f.ca, f.ca, tmpl, crypto.Signer(f.caKey))
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func newOCSPFixture(t *testing.T, withServer bool) *ocspFixture {
	t.Helper()
	f := &ocspFixture{}
	f.caKey, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(20), Subject: pkix.Name{CommonName: "Test OCSP CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	var err error
	if f.caDER, err = x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &f.caKey.PublicKey, f.caKey); err != nil {
		t.Fatal(err)
	}
	f.ca, _ = x509.ParseCertificate(f.caDER)
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(21), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if withServer {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if _, err := ocsp.ParseRequest(body); err != nil || r.Method != http.MethodPost {
				http.Error(w, "kotu istek", 400)
				return
			}
			st := int(f.status.Load())
			if st < 0 {
				http.Error(w, "yok", 500)
				return
			}
			w.Header().Set("Content-Type", "application/ocsp-response")
			w.Write(f.response(t, st))
		}))
		t.Cleanup(srv.Close)
		leafTmpl.OCSPServer = []string{srv.URL}
	}
	leafKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, f.ca, &leafKey.PublicKey, f.caKey)
	if err != nil {
		t.Fatal(err)
	}
	f.leaf, _ = x509.ParseCertificate(leafDER)
	f.leafTL = tls.Certificate{Certificate: [][]byte{leafDER, f.caDER}, PrivateKey: leafKey}
	return f
}

func TestTLSCertOCSPResponder(t *testing.T) {
	f := newOCSPFixture(t, true)
	h, p := tlsTestServer(t, &tls.Config{Certificates: []tls.Certificate{f.leafTL}})
	cfg := map[string]any{"host": h, "port": p, "ignore_tls": true, "ocsp": true}

	f.status.Store(int32(ocsp.Good))
	if r := run(t, "tlscert", cfg); !r.Up || !strings.Contains(r.Message, "OCSP: iptal yok") {
		t.Errorf("good: UP bekleniyordu: %+v", r)
	}
	f.status.Store(int32(ocsp.Revoked))
	if r := run(t, "tlscert", cfg); r.Up || !strings.Contains(r.Message, "iptal edilmiş (OCSP, 01.12.2026)") || r.Cert == nil {
		t.Errorf("revoked: DOWN bekleniyordu: %+v", r)
	}
	f.status.Store(-1)
	if r := run(t, "tlscert", cfg); !r.Up || !strings.Contains(r.Message, "OCSP denetlenemedi: yanıtçı HTTP 500") {
		t.Errorf("yanıtçı hatası: UP + not bekleniyordu: %+v", r)
	}
	f.status.Store(int32(ocsp.Unknown))
	if r := run(t, "tlscert", cfg); !r.Up || !strings.Contains(r.Message, "tanımıyor") {
		t.Errorf("unknown: UP + not bekleniyordu: %+v", r)
	}
	// ocsp kapalıyken iptal olsa da sorulmaz.
	f.status.Store(int32(ocsp.Revoked))
	if r := run(t, "tlscert", map[string]any{"host": h, "port": p, "ignore_tls": true}); !r.Up || strings.Contains(r.Message, "OCSP") {
		t.Errorf("ocsp kapalı: %+v", r)
	}
}

func TestTLSCertOCSPStaple(t *testing.T) {
	f := newOCSPFixture(t, false)
	stapled := f.leafTL
	stapled.OCSPStaple = f.response(t, ocsp.Revoked)
	h, p := tlsTestServer(t, &tls.Config{Certificates: []tls.Certificate{stapled}})
	if r := run(t, "tlscert", map[string]any{"host": h, "port": p, "ignore_tls": true, "ocsp": true}); r.Up || !strings.Contains(r.Message, "iptal edilmiş") {
		t.Errorf("zımbalı revoked: DOWN bekleniyordu: %+v", r)
	}
	// Zımba yok, adres yok: durum değişmez, not düşülür.
	h, p = tlsTestServer(t, &tls.Config{Certificates: []tls.Certificate{f.leafTL}})
	if r := run(t, "tlscert", map[string]any{"host": h, "port": p, "ignore_tls": true, "ocsp": true}); !r.Up || !strings.Contains(r.Message, "OCSP adresi yok") {
		t.Errorf("adres yok: UP + not bekleniyordu: %+v", r)
	}
}
