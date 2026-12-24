package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Ollama izleyicisi. GET /api/version yanıt vermezse down. models doluysa
// GET /api/tags ile her modelin indirilmiş olduğuna bakılır (etiketsiz ad
// ":latest" ile eşleşir); eksik model down. require_loaded açıksa GET /api/ps
// ile modellerin bellekte olduğuna bakılır (models boşsa en az bir model
// bellekte olmalı). Kimlik: isteğe bağlı Bearer (ters vekil arkasında).

type OllamaConfig struct {
	URL           string `json:"url"` // ör. http://127.0.0.1:11434
	Models        string `json:"models,omitempty"`
	RequireLoaded bool   `json:"require_loaded,omitempty"`
	Token         string `json:"token,omitempty"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

const ollamaMaxModels = 50

type ollamaChecker struct{}

func init() { Register("ollama", ollamaChecker{}) }

func (ollamaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c OllamaConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.Token = strings.TrimSpace(c.Token)
	if c.URL == "" {
		return nil, invalid("Ollama adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Ollama adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Ollama adresinde sorgu ya da kimlik olmamalı")
	}
	c.URL = ollamaRoot(c.URL)
	models := bsTubes(c.Models)
	if len(models) > ollamaMaxModels {
		return nil, invalid("En çok 50 model denetlenebilir")
	}
	for _, m := range models {
		if strings.ContainsAny(m, " ?#%\\") {
			return nil, invalid("Model adı geçersiz: %s", m)
		}
	}
	c.Models = strings.Join(models, ",")
	return encode(c), nil
}

func (ollamaChecker) Target(raw json.RawMessage) string {
	var c OllamaConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type ollamaModels struct {
	Models []struct {
		Name  string `json:"name"`
		Model string `json:"model"`
	} `json:"models"`
}

// ollamaKey model adını karşılaştırma için düzler: küçük harf, etiketsizse ":latest".
func ollamaKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.LastIndex(s, "/"); !strings.Contains(s[i+1:], ":") {
		s += ":latest"
	}
	return s
}

// ollamaRoot kopyalanan API adresini (OpenAI uyumlu /v1, /api/tags...) köke
// indirir: denetim yolları köke eklenir, sonek kalırsa her istek 404 olur
// (SAĞLAM-42, Ollama 0.40.25).
func ollamaRoot(s string) string {
	low := strings.ToLower(s)
	for _, seg := range []string{"/api", "/v1"} {
		if i := strings.Index(low, seg+"/"); i > strings.Index(low, "://")+2 {
			return strings.TrimRight(s[:i], "/")
		}
		if strings.HasSuffix(low, seg) {
			return strings.TrimRight(s[:len(s)-len(seg)], "/")
		}
	}
	return s
}

// ollamaTagOf etiketsiz istenen adın indirilmiş başka etiketini verir
// (smollm2 istenip yalnız smollm2:135m varsa "smollm2:135m"); yoksa "".
func ollamaTagOf(want string, have ollamaModels) string {
	w := strings.ToLower(strings.TrimSpace(want))
	if i := strings.LastIndex(w, "/"); strings.Contains(w[i+1:], ":") {
		return ""
	}
	for _, m := range have.Models {
		if n := strings.ToLower(m.Name); strings.HasPrefix(n, w+":") {
			return m.Name
		}
	}
	return ""
}

// ollamaMissing istenen modellerden listede olmayanları verir (saf).
func ollamaMissing(want []string, have ollamaModels) []string {
	set := map[string]bool{}
	for _, m := range have.Models {
		set[ollamaKey(m.Name)] = true
		if m.Model != "" {
			set[ollamaKey(m.Model)] = true
		}
	}
	var miss []string
	for _, w := range want {
		if !set[ollamaKey(w)] {
			miss = append(miss, w)
		}
	}
	return miss
}

func ollamaFirst(list []string) string {
	if len(list) > 5 {
		return strings.Join(list[:5], ", ") + fmt.Sprintf(" (+%d)", len(list)-5)
	}
	return strings.Join(list, ", ")
}

func (ollamaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c OllamaConfig
	json.Unmarshal(raw, &c)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: c.IgnoreTLS},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start := time.Now()
	get := func(path string, out any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r
		}
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		ping := time.Since(start).Milliseconds()
		fail := func(msg string) *Result { return &Result{Up: false, PingMs: ping, Message: msg} }
		if err != nil {
			return fail(describeErr(ctx, err))
		}
		switch code := resp.StatusCode; {
		case code == http.StatusNotFound:
			return fail("Yanıt Ollama gibi görünmüyor (HTTP 404): adres Ollama kök adresi olmalı (varsayılan 11434)")
		case code == http.StatusUnauthorized:
			return fail("Ollama belirteci reddedildi (HTTP 401)")
		case code == http.StatusForbidden:
			return fail("Ollama erişimi reddetti (HTTP 403)")
		case code >= 300 && code < 400:
			return fail(fmt.Sprintf("Ollama yönlendirdi (HTTP %d): adres yanlış olabilir", code))
		case code != http.StatusOK:
			return fail(fmt.Sprintf("Ollama yanıtı HTTP %d", code))
		}
		if err := json.Unmarshal(body, out); err != nil {
			return fail("Ollama yanıtı okunamadı")
		}
		return nil
	}
	var ver struct {
		Version string `json:"version"`
	}
	if r := get("/api/version", &ver); r != nil {
		return *r
	}
	if ver.Version == "" {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Ollama yanıtı okunamadı"}
	}
	want := bsTubes(c.Models)
	var tags ollamaModels
	if len(want) > 0 {
		if r := get("/api/tags", &tags); r != nil {
			return *r
		}
		if miss := ollamaMissing(want, tags); len(miss) > 0 {
			if tag := ollamaTagOf(miss[0], tags); tag != "" {
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Ollama %s: model indirilmemiş: %s (indirilen etiket: %s)", ver.Version, ollamaFirst(miss), tag)}
			}
			return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Ollama %s: model indirilmemiş: %s", ver.Version, ollamaFirst(miss))}
		}
	}
	loaded := -1
	if c.RequireLoaded {
		var ps ollamaModels
		if r := get("/api/ps", &ps); r != nil {
			return *r
		}
		loaded = len(ps.Models)
		if len(want) == 0 && loaded == 0 {
			return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Ollama %s: bellekte model yok", ver.Version)}
		}
		if miss := ollamaMissing(want, ps); len(miss) > 0 {
			return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Ollama %s: model bellekte değil: %s", ver.Version, ollamaFirst(miss))}
		}
	}
	ping := time.Since(start).Milliseconds()
	switch {
	case len(want) > 0 && loaded >= 0:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Ollama %s çalışıyor: %d model bellekte", ver.Version, len(want))}
	case len(want) > 0:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Ollama %s çalışıyor: %d model indirilmiş", ver.Version, len(want))}
	case loaded >= 0:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Ollama %s çalışıyor: bellekte %d model", ver.Version, loaded)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Ollama %s çalışıyor", ver.Version)}
}
