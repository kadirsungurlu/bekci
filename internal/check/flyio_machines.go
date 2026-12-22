package check

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Fly.io makineleri izleyicisi. Machines API GET /v1/apps/{uygulama}/machines
// (Bearer ya da "FlyV1 ..." belirteç; `fly tokens create readonly` salt okunur)
// ile uygulamanın makineleri okunur. Süreç grubu (config.metadata
// fly_process_group) ve bölge süzgeci istemci tarafındadır. Silinmiş/silinen
// makineler sayılmaz; geçiş durumları (starting, stopping, replacing ...)
// sorun sayılmaz. failed her zaman, stopped/suspended ise allow_stopped
// kapalıyken sorundur (autostop kullanan uygulamada açılır). started makinede
// critical durumlu sağlık denetimi sorundur. min_started > 0 ise en az o kadar
// started makine gerekir. İletide en çok ilk 5 sorunlu makine yazılır.
// Belirteç sır olarak saklanır, iletiye yazılmaz. Yönlendirme izlenmez.

type FlyioMachinesConfig struct {
	App          string `json:"app"`
	Token        string `json:"token"`
	ProcessGroup string `json:"process_group,omitempty"`
	Region       string `json:"region,omitempty"`
	AllowStopped bool   `json:"allow_stopped,omitempty"`
	MinStarted   int    `json:"min_started,omitempty"`
}

type flyioMachinesChecker struct{}

func init() { Register("flyio_machines", flyioMachinesChecker{}) }

// flyioAPI testte httptest adresine çevrilir.
var flyioAPI = "https://api.machines.dev"

var (
	flyioAppRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,61}[a-z0-9]$|^[a-z0-9]$`)
	flyioGroupRe  = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,63}$`)
	flyioRegionRe = regexp.MustCompile(`^[a-z]{3}$`)
)

const flyioAppMsg = "Fly.io uygulaması ad ya da https://fly.io/apps/<ad> adresi olmalı"

func (flyioMachinesChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c FlyioMachinesConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	a := strings.TrimSpace(c.App)
	if strings.Contains(a, "://") {
		u, err := url.Parse(a)
		h := ""
		if err == nil {
			h = strings.ToLower(u.Hostname())
		}
		if h != "fly.io" && h != "www.fly.io" {
			return nil, invalid(flyioAppMsg)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 || parts[0] != "apps" {
			return nil, invalid(flyioAppMsg)
		}
		a = parts[1]
	}
	a = strings.ToLower(a)
	if a == "" {
		return nil, invalid("Fly.io uygulama adı gerekli")
	}
	if !flyioAppRe.MatchString(a) {
		return nil, invalid(flyioAppMsg)
	}
	c.App = a
	// "FlyV1 fm2_..." biçiminde tek boşluk olabilir.
	c.Token = strings.TrimSpace(c.Token)
	tok := strings.TrimPrefix(c.Token, "FlyV1 ")
	if c.Token == "" {
		return nil, invalid("Fly.io API belirteci gerekli")
	}
	if len(c.Token) > 4000 || tok == "" || c.Token == "FlyV1" || strings.ContainsAny(tok, " \t\r\n") {
		return nil, invalid("Fly.io API belirteci geçersiz")
	}
	c.ProcessGroup = strings.TrimSpace(c.ProcessGroup)
	if c.ProcessGroup != "" && !flyioGroupRe.MatchString(c.ProcessGroup) {
		return nil, invalid("Süreç grubu yalnız harf, rakam, _ ve - içerebilir")
	}
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if c.Region != "" && !flyioRegionRe.MatchString(c.Region) {
		return nil, invalid("Bölge üç harfli Fly.io bölge kodu olmalı (ör. ams)")
	}
	if c.MinStarted < 0 || c.MinStarted > 1000 {
		return nil, invalid("En az çalışan makine 0-1000 arasında olmalı")
	}
	return encode(c), nil
}

func (flyioMachinesChecker) Target(raw json.RawMessage) string {
	var c FlyioMachinesConfig
	json.Unmarshal(raw, &c)
	return "flyio:" + c.App
}

type flyioMachine struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Region string `json:"region"`
	Config struct {
		Metadata map[string]string `json:"metadata"`
	} `json:"config"`
	Checks []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"checks"`
}

// flyioVerdict makineleri değerlendirir (saf).
func flyioVerdict(ms []flyioMachine, c FlyioMachinesConfig) (bool, string) {
	name := c.App
	total, started := 0, 0
	var bad []string
	for _, m := range ms {
		if c.ProcessGroup != "" && m.Config.Metadata["fly_process_group"] != c.ProcessGroup {
			continue
		}
		if c.Region != "" && strings.ToLower(m.Region) != c.Region {
			continue
		}
		st := strings.ToLower(m.State)
		if st == "destroyed" || st == "destroying" {
			continue
		}
		total++
		id := m.Name
		if id == "" {
			id = m.ID
		}
		switch st {
		case "started":
			started++
			for _, ck := range m.Checks {
				if strings.ToLower(ck.Status) == "critical" {
					bad = append(bad, fmt.Sprintf("%s (%s critical)", id, ck.Name))
					break
				}
			}
		case "failed":
			bad = append(bad, id+" (failed)")
		case "stopped", "suspended":
			if !c.AllowStopped {
				bad = append(bad, id+" ("+st+")")
			}
		}
	}
	if total == 0 {
		return false, fmt.Sprintf("Fly.io: %s için makine yok", name)
	}
	if len(bad) > 0 {
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("Fly.io: %s %d/%d makine sorunlu: %s", name, len(bad), total, strings.Join(list, ", "))
	}
	if c.MinStarted > 0 && started < c.MinStarted {
		return false, fmt.Sprintf("Fly.io: %s %d makine çalışıyor, en az %d olmalı", name, started, c.MinStarted)
	}
	return true, fmt.Sprintf("Fly.io: %s %d/%d makine çalışıyor", name, started, total)
}

func (flyioMachinesChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c FlyioMachinesConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		flyioAPI+"/v1/apps/"+url.PathEscape(c.App)+"/machines", nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	if strings.HasPrefix(c.Token, "FlyV1 ") {
		req.Header.Set("Authorization", c.Token)
	} else {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return res(false, "Fly.io yetki reddi (HTTP 401): API belirtecini denetleyin")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Fly.io yetki reddi (HTTP 403): belirtecin bu uygulamaya erişimi yok")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Fly.io: uygulama bulunamadı (adı denetleyin)")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Fly.io istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Fly.io yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var ms []flyioMachine
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &ms) != nil || ms == nil {
		return res(false, fmt.Sprintf("Yanıt Fly.io API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := flyioVerdict(ms, c)
	return res(up, msg)
}
