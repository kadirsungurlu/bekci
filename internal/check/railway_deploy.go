package check

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Railway dağıtım sonucu izleyicisi. Public GraphQL API
// (POST https://backboard.railway.com/graphql/v2) deployments(first: 20,
// input: {serviceId, environmentId}) ile servisin o ortamdaki son 20 dağıtımı
// okunur (yeni önce). Süren dağıtım (QUEUED, WAITING, INITIALIZING, BUILDING,
// DEPLOYING, NEEDS_APPROVAL) beklenmez; REMOVED/REMOVING (yerine yenisi geçti)
// ve SKIPPED geçilir. Biten ilk dağıtım: SUCCESS ve SLEEPING (serverless uyku)
// başarılı, FAILED (derleme/dağıtım başarısız) ve CRASHED (çalışan süreç
// çöktü) çalışmıyor; iletide commit iletisinin ilk satırı. max_age_h > 0 ise
// en yeni biten dağıtım o kadar saatten eskiyse bayat.
// Belirteç: proje belirteci (Project-Access-Token başlığı, bir ortama bağlı)
// ya da hesap/çalışma alanı belirteci (Authorization: Bearer). Servis: UUID ya
// da https://railway.com/project/<p>/service/<s>?environmentId=<e> adresi.
// Belirteç sır olarak saklanır, iletiye yazılmaz. Yönlendirme izlenmez.

type RailwayDeployConfig struct {
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Token       string `json:"token"`
	TokenType   string `json:"token_type"` // project (varsayılan) | account
	MaxAgeH     int    `json:"max_age_h"`
}

type railwayDeployChecker struct{}

func init() { Register("railway_deploy", railwayDeployChecker{}) }

// railwayAPI testte httptest adresine çevrilir.
var railwayAPI = "https://backboard.railway.com/graphql/v2"

var railwayUUIDRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

const railwayServiceMsg = "Railway servisi UUID ya da https://railway.com/project/<p>/service/<s> adresi olmalı"

func (railwayDeployChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RailwayDeployConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	s := strings.TrimSpace(c.Service)
	env := strings.ToLower(strings.TrimSpace(c.Environment))
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		h := ""
		if err == nil {
			h = strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
		}
		if h != "railway.com" && h != "railway.app" {
			return nil, invalid(railwayServiceMsg)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		s = ""
		for i := 0; i+1 < len(parts); i++ {
			if parts[i] == "service" {
				s = parts[i+1]
			}
		}
		if e := u.Query().Get("environmentId"); env == "" && e != "" {
			env = strings.ToLower(e)
		}
	}
	s = strings.ToLower(s)
	if s == "" {
		return nil, invalid("Railway servis kimliği gerekli")
	}
	if !railwayUUIDRe.MatchString(s) {
		return nil, invalid(railwayServiceMsg)
	}
	if env == "" {
		return nil, invalid("Railway ortam kimliği gerekli (adresteki environmentId)")
	}
	if !railwayUUIDRe.MatchString(env) {
		return nil, invalid("Railway ortam kimliği UUID olmalı")
	}
	c.Service, c.Environment = s, env
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Railway API belirteci gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Railway API belirteci geçersiz")
	}
	switch c.TokenType {
	case "":
		c.TokenType = "project"
	case "project", "account":
	default:
		return nil, invalid("Belirteç türü project ya da account olmalı")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (railwayDeployChecker) Target(raw json.RawMessage) string {
	var c RailwayDeployConfig
	json.Unmarshal(raw, &c)
	return "railway:" + c.Service
}

type railwayDeploy struct {
	ID        string          `json:"id"`
	Status    string          `json:"status"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`
	Meta      json.RawMessage `json:"meta"`
}

func (d railwayDeploy) commit() string {
	var m struct {
		CommitMessage string `json:"commitMessage"`
	}
	json.Unmarshal(d.Meta, &m)
	return netlifyFirstLine(m.CommitMessage, 100)
}

// railwayVerdict dağıtımları değerlendirir (saf; yeni önce).
func railwayVerdict(ds []railwayDeploy, c RailwayDeployConfig, now time.Time) (bool, string) {
	name := c.Service[:8]
	for _, d := range ds {
		st := strings.ToUpper(d.Status)
		switch st {
		case "SUCCESS", "SLEEPING", "FAILED", "CRASHED":
		default:
			continue // süren, REMOVED, SKIPPED
		}
		var age time.Duration
		for _, ts := range []string{d.CreatedAt, d.UpdatedAt} {
			if at, err := time.Parse(time.RFC3339, ts); err == nil && ts != "" {
				if age = now.Sub(at); age < 0 {
					age = 0
				}
				break
			}
		}
		if st == "FAILED" || st == "CRASHED" {
			m := d.commit()
			switch {
			case st == "CRASHED" && m != "":
				return false, fmt.Sprintf("Railway: %s son dağıtımı çöktü, %s önce: %s", name, ghAgo(age), m)
			case st == "CRASHED":
				return false, fmt.Sprintf("Railway: %s son dağıtımı çöktü, %s önce", name, ghAgo(age))
			case m != "":
				return false, fmt.Sprintf("Railway: %s son dağıtımı başarısız, %s önce: %s", name, ghAgo(age), m)
			}
			return false, fmt.Sprintf("Railway: %s son dağıtımı başarısız, %s önce", name, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Railway: %s son dağıtım %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Railway: %s dağıtımı yayında, %s önce", name, ghAgo(age))
	}
	return false, fmt.Sprintf("Railway: %s için biten dağıtım yok", name)
}

const railwayQuery = `query($s: String!, $e: String!) { deployments(first: 20, input: {serviceId: $s, environmentId: $e}) { edges { node { id status createdAt updatedAt meta } } } }`

func (railwayDeployChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RailwayDeployConfig
	json.Unmarshal(raw, &c)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start := time.Now()
	res := func(up bool, m string) Result {
		return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	body, _ := json.Marshal(map[string]any{
		"query":     railwayQuery,
		"variables": map[string]string{"s": c.Service, "e": c.Environment},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, railwayAPI, bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/json")
	if c.TokenType == "account" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	} else {
		req.Header.Set("Project-Access-Token", c.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return res(false, fmt.Sprintf("Railway yetki reddi (HTTP %d): belirteci ve türünü denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Railway istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Railway yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Data *struct {
			Deployments *struct {
				Edges []struct {
					Node railwayDeploy `json:"node"`
				} `json:"edges"`
			} `json:"deployments"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(b, &out) != nil {
		return res(false, fmt.Sprintf("Yanıt Railway API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	if len(out.Errors) > 0 {
		m := strings.ToLower(out.Errors[0].Message)
		if strings.Contains(m, "not authorized") || strings.Contains(m, "unauthorized") {
			return res(false, "Railway yetki reddi: belirtecin bu servise ya da ortama erişimi yok")
		}
		if strings.Contains(m, "not found") {
			return res(false, "Railway: servis ya da ortam bulunamadı (kimlikleri denetleyin)")
		}
		return res(false, fmt.Sprintf("Railway API hatası: %s", netlifyFirstLine(out.Errors[0].Message, 120)))
	}
	if resp.StatusCode != http.StatusOK || out.Data == nil || out.Data.Deployments == nil {
		return res(false, fmt.Sprintf("Yanıt Railway API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	ds := make([]railwayDeploy, 0, len(out.Data.Deployments.Edges))
	for _, e := range out.Data.Deployments.Edges {
		ds = append(ds, e.Node)
	}
	sort.SliceStable(ds, func(i, j int) bool { return ds[i].CreatedAt > ds[j].CreatedAt })
	up, msg := railwayVerdict(ds, c, time.Now())
	return res(up, msg)
}
