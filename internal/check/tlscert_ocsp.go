package check

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
	"golang.org/x/crypto/ocsp"
)

// ocspTimeout yanıtçıya sorma süresi; ocspMaxBody yanıt sınırı.
const (
	ocspTimeout = 10 * time.Second
	ocspMaxBody = 64 << 10
)

// ocspStatus uç sertifikanın iptal durumuna bakar (ÜRÜN-25b). İptal edilmişse
// rev dolu döner (DOWN iletisi); denetlenemediyse note dolu döner (durum
// değişmez, iletide not); ikisi de boşsa sertifika iptal edilmemiştir.
// Önce sunucunun zımbaladığı (staple) yanıt kullanılır, yoksa sertifikadaki
// OCSP yanıtçısına netguard'lı HTTP POST ile sorulur.
func ocspStatus(ctx context.Context, st *tls.ConnectionState) (rev, note string) {
	if st == nil || len(st.PeerCertificates) == 0 {
		return "", "sertifika yok"
	}
	leaf := st.PeerCertificates[0]
	issuer := ocspIssuer(st)
	if issuer == nil {
		return "", "yayımcı sertifikası yok"
	}
	der := st.OCSPResponse
	if len(der) == 0 {
		if len(leaf.OCSPServer) == 0 {
			return "", "sertifikada OCSP adresi yok"
		}
		var err error
		if der, err = ocspFetch(ctx, leaf.OCSPServer[0], leaf, issuer); err != nil {
			return "", err.Error()
		}
	}
	resp, err := ocsp.ParseResponseForCert(der, leaf, issuer)
	if err != nil {
		return "", "yanıt okunamadı"
	}
	switch resp.Status {
	case ocsp.Revoked:
		return fmt.Sprintf("Sertifika iptal edilmiş (OCSP, %s)", resp.RevokedAt.Format("02.01.2006")), ""
	case ocsp.Good:
		if !resp.NextUpdate.IsZero() && time.Now().After(resp.NextUpdate) {
			return "", "yanıt süresi dolmuş"
		}
		return "", ""
	}
	return "", "yanıtçı sertifikayı tanımıyor"
}

// ocspIssuer doğrulanmış zincirden, yoksa gönderilen zincirden uç
// sertifikanın yayımcısını bulur (ignore_tls açıkken de çalışsın diye).
func ocspIssuer(st *tls.ConnectionState) *x509.Certificate {
	if len(st.VerifiedChains) > 0 && len(st.VerifiedChains[0]) > 1 {
		return st.VerifiedChains[0][1]
	}
	leaf := st.PeerCertificates[0]
	for _, c := range st.PeerCertificates[1:] {
		if bytes.Equal(c.RawSubject, leaf.RawIssuer) {
			return c
		}
	}
	return nil
}

// ocspFetch yanıtçıya isteği POST eder (yalnız http/https; iç ağ netguard
// politikasıyla engellenir, yönlendirme izlenmez).
func ocspFetch(ctx context.Context, server string, leaf, issuer *x509.Certificate) ([]byte, error) {
	u, err := url.Parse(server)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("geçersiz OCSP adresi")
	}
	req, err := ocsp.CreateRequest(leaf, issuer, &ocsp.RequestOptions{Hash: 0})
	if err != nil {
		return nil, fmt.Errorf("istek oluşturulamadı")
	}
	ctx, cancel := context.WithTimeout(ctx, ocspTimeout)
	defer cancel()
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(req))
	if err != nil {
		return nil, fmt.Errorf("geçersiz OCSP adresi")
	}
	hr.Header.Set("Content-Type", "application/ocsp-request")
	hr.Header.Set("Accept", "application/ocsp-response")
	cl := &http.Client{
		Transport:     &http.Transport{DialContext: netguard.Dialer(net.Dialer{}).DialContext, Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := cl.Do(hr)
	if err != nil {
		return nil, fmt.Errorf("yanıtçıya ulaşılamadı (%s)", describeErr(ctx, err))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("yanıtçı HTTP %d döndü", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, ocspMaxBody))
	if err != nil {
		return nil, fmt.Errorf("yanıt okunamadı")
	}
	return body, nil
}
