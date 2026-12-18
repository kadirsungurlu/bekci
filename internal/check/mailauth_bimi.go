package check

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// BIMI denetimi (ÜRÜN-178), mailauth türünün seçeneği:
// <seçici>._bimi.<alan> TXT kaydı (v=BIMI1; l=<svg>; a=<vmc>), l= logosu
// https, image/svg+xml, en çok 32 KB, SVG Tiny PS (baseProfile="tiny-ps");
// a= doluysa https ve PEM sertifika. BIMI DMARC p=quarantine|reject ister.

const (
	bimiMaxSVG = 32 << 10
	bimiMaxVMC = 256 << 10
)

// Testlerde değiştirilir.
var bimiTransport http.RoundTripper

var errBimiScheme = errors.New("scheme")

type bimiStatus int

func (s bimiStatus) Error() string { return fmt.Sprint(int(s)) }

func bimiFetch(ctx context.Context, raw string, limit int64) (string, []byte, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", nil, errBimiScheme
	}
	tr := bimiTransport
	if tr == nil {
		t := &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         netguard.DialContext,
			TLSHandshakeTimeout: 10 * time.Second,
		}
		defer t.CloseIdleConnections()
		tr = t
	}
	client := &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 || req.URL.Scheme != "https" {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("User-Agent", "Bekci-BIMI/1")
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", nil, errors.New(describeErr(ctx, err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, bimiStatus(resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return "", nil, errors.New(describeErr(ctx, err))
	}
	mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	return mt, body, nil
}

func bimiCheck(ctx context.Context, q rblQuery, c MailAuthConfig, dmarcP string, bad, ok []string) ([]string, []string) {
	sel := c.BimiSelector
	if sel == "" {
		sel = "default"
	}
	if dmarcP != "quarantine" && dmarcP != "reject" {
		bad = append(bad, "BIMI için DMARC p=quarantine ya da reject gerekir")
	}
	recs, err := q.txt(ctx, sel+"._bimi."+c.Host)
	bimi := withPrefix(recs, "v=BIMI1")
	switch {
	case err != nil:
		return append(bad, "BIMI okunamadı: "+describeErr(ctx, err)), ok
	case len(bimi) == 0:
		return append(bad, "BIMI kaydı yok"), ok
	case len(bimi) > 1:
		return append(bad, fmt.Sprintf("Birden çok BIMI kaydı (%d)", len(bimi))), ok
	}
	tags := dmarcTags(bimi[0])
	logo, vmc := tags["l"], tags["a"]
	if logo == "" {
		return append(bad, "BIMI kaydında logo (l=) yok"), ok
	}
	mt, body, err := bimiFetch(ctx, logo, bimiMaxSVG)
	var st bimiStatus
	switch {
	case errors.Is(err, errBimiScheme):
		bad = append(bad, "BIMI logosu https değil")
	case errors.As(err, &st):
		bad = append(bad, fmt.Sprintf("BIMI logosu HTTP %d", int(st)))
	case err != nil:
		bad = append(bad, "BIMI logosu alınamadı: "+err.Error())
	case len(body) > bimiMaxSVG:
		bad = append(bad, "BIMI logosu 32 KB sınırını aşıyor")
	case !bytes.Contains(body, []byte("<svg")):
		bad = append(bad, "BIMI logosu SVG değil")
	case mt != "image/svg+xml":
		bad = append(bad, "BIMI logosu image/svg+xml değil")
	case !bytes.Contains(bytes.ReplaceAll(body, []byte("'"), []byte(`"`)), []byte(`baseProfile="tiny-ps"`)):
		bad = append(bad, "BIMI logosu SVG Tiny PS değil")
	}
	switch {
	case vmc == "" && c.BimiVMC:
		bad = append(bad, "BIMI kaydında VMC (a=) yok")
	case vmc != "":
		_, body, err := bimiFetch(ctx, vmc, bimiMaxVMC)
		switch {
		case errors.Is(err, errBimiScheme):
			bad = append(bad, "BIMI VMC https değil")
		case errors.As(err, &st):
			bad = append(bad, fmt.Sprintf("BIMI VMC HTTP %d", int(st)))
		case err != nil:
			bad = append(bad, "BIMI VMC alınamadı: "+err.Error())
		case len(body) > bimiMaxVMC || !bytes.Contains(body, []byte("-----BEGIN CERTIFICATE-----")):
			bad = append(bad, "BIMI VMC PEM sertifika değil")
		}
	}
	if vmc != "" {
		return bad, append(ok, "BIMI + VMC")
	}
	return bad, append(ok, "BIMI")
}
