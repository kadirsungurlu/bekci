package check

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// MTA-STS (RFC 8461) ve TLS-RPT (RFC 8460) denetimi (ÜRÜN-157), mailauth
// türünün seçenekleri. MTA-STS: _mta-sts.<alan> TXT kaydı (v=STSv1; id=)
// ve https://mta-sts.<alan>/.well-known/mta-sts.txt politika dosyası; MX
// kayıtları politikadaki mx desenlerinden birine uymalı. TLS-RPT:
// _smtp._tls.<alan> TXT kaydı (v=TLSRPTv1; rua=mailto:|https:).

const (
	mtaStsMaxBody = 64 << 10
	mtaStsMaxAge  = 31557600 // RFC 8461 3.2
)

// Testlerde değiştirilir.
var (
	mtaStsURL       = func(host string) string { return "https://mta-sts." + host + "/.well-known/mta-sts.txt" }
	mtaStsTransport http.RoundTripper
)

var mtaStsIDRe = regexp.MustCompile(`^[A-Za-z0-9]{1,32}$`)

type mtaStsPolicy struct {
	Mode   string
	MaxAge int
	MX     []string
}

// parseMtaStsPolicy politika dosyasını ayrıştırır; hata iletisi Türkçe ve
// çeviri tablosunda.
func parseMtaStsPolicy(body string) (mtaStsPolicy, error) {
	var p mtaStsPolicy
	version, hasAge := "", false
	for _, line := range strings.Split(body, "\n") {
		k, v, found := strings.Cut(strings.TrimRight(line, "\r"), ":")
		if !found {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "version":
			version = v
		case "mode":
			p.Mode = v
		case "max_age":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > mtaStsMaxAge {
				return p, errors.New("MTA-STS politikasında max_age geçersiz")
			}
			p.MaxAge, hasAge = n, true
		case "mx":
			p.MX = append(p.MX, strings.ToLower(strings.TrimSuffix(v, ".")))
		}
	}
	switch {
	case version != "STSv1":
		return p, errors.New("MTA-STS politikasında version: STSv1 yok")
	case p.Mode != "enforce" && p.Mode != "testing" && p.Mode != "none":
		return p, errors.New("MTA-STS politikasında mode geçersiz")
	case !hasAge:
		return p, errors.New("MTA-STS politikasında max_age geçersiz")
	case len(p.MX) == 0 && p.Mode != "none":
		return p, errors.New("MTA-STS politikasında mx yok")
	}
	return p, nil
}

// mtaStsMatch MX adı desene uyuyor mu; "*." yalnız en soldaki tek etiketi
// karşılar (RFC 8461 4.1).
func mtaStsMatch(pattern, host string) bool {
	if rest, ok := strings.CutPrefix(pattern, "*."); ok {
		label, suffix, found := strings.Cut(host, ".")
		return found && label != "" && suffix == rest
	}
	return pattern == host
}

func mtaStsFetch(ctx context.Context, host string) (string, error) {
	tr := mtaStsTransport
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
		// RFC 8461 3.3: yönlendirme izlenmez.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mtaStsURL(host), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Bekci-MTA-STS/1")
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", fmt.Errorf("MTA-STS politikası alınamadı: %s", describeErr(ctx, err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("MTA-STS politikası HTTP %d", resp.StatusCode)
	}
	if mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); mt != "text/plain" {
		return "", errors.New("MTA-STS politikası text/plain değil")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, mtaStsMaxBody+1))
	if err != nil {
		return "", fmt.Errorf("MTA-STS politikası alınamadı: %s", describeErr(ctx, err))
	}
	if len(body) > mtaStsMaxBody {
		return "", errors.New("MTA-STS politikası 64 KB sınırını aşıyor")
	}
	return string(body), nil
}

func mtaStsCheck(ctx context.Context, q rblQuery, c MailAuthConfig, mxHosts, bad, ok []string) ([]string, []string) {
	recs, err := q.txt(ctx, "_mta-sts."+c.Host)
	sts := withPrefix(recs, "v=STSv1")
	switch {
	case err != nil:
		return append(bad, "MTA-STS okunamadı: "+describeErr(ctx, err)), ok
	case len(sts) == 0:
		return append(bad, "MTA-STS kaydı yok"), ok
	case len(sts) > 1:
		return append(bad, fmt.Sprintf("Birden çok MTA-STS kaydı (%d)", len(sts))), ok
	}
	if !mtaStsIDRe.MatchString(dmarcTags(sts[0])["id"]) {
		return append(bad, "MTA-STS kaydında id geçersiz"), ok
	}
	body, err := mtaStsFetch(ctx, c.Host)
	if err != nil {
		return append(bad, err.Error()), ok
	}
	p, err := parseMtaStsPolicy(body)
	if err != nil {
		return append(bad, err.Error()), ok
	}
	if c.StsEnforce && p.Mode != "enforce" {
		bad = append(bad, fmt.Sprintf("MTA-STS mode=%s (enforce değil)", p.Mode))
	}
	if p.Mode != "none" {
		var miss []string
		for _, h := range mxHosts {
			matched := false
			for _, pat := range p.MX {
				if mtaStsMatch(pat, h) {
					matched = true
					break
				}
			}
			if !matched {
				miss = append(miss, h)
			}
		}
		if len(miss) > 0 {
			bad = append(bad, "MX MTA-STS politikasına uymuyor: "+strings.Join(miss, ", "))
		}
	}
	return bad, append(ok, "MTA-STS mode="+p.Mode)
}

func tlsRptCheck(ctx context.Context, q rblQuery, host string, bad, ok []string) ([]string, []string) {
	recs, err := q.txt(ctx, "_smtp._tls."+host)
	rpt := withPrefix(recs, "v=TLSRPTv1")
	switch {
	case err != nil:
		return append(bad, "TLS-RPT okunamadı: "+describeErr(ctx, err)), ok
	case len(rpt) == 0:
		return append(bad, "TLS-RPT kaydı yok"), ok
	case len(rpt) > 1:
		return append(bad, fmt.Sprintf("Birden çok TLS-RPT kaydı (%d)", len(rpt))), ok
	}
	rua := dmarcTags(rpt[0])["rua"]
	n := 0
	for _, u := range strings.Split(rua, ",") {
		u = strings.ToLower(strings.TrimSpace(u))
		if (strings.HasPrefix(u, "mailto:") && strings.Contains(u, "@")) || strings.HasPrefix(u, "https://") {
			n++
		} else if u != "" {
			n = -1
			break
		}
	}
	if n <= 0 {
		return append(bad, "TLS-RPT rua geçersiz"), ok
	}
	return bad, append(ok, "TLS-RPT")
}
