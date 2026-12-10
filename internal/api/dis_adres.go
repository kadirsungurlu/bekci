package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Dış adres: e-postaya giren bağlantıların kökü.
//
// BASE_URL ayarlıysa her zaman o kullanılır. Ayarlı değilse panel kendi
// adresini yönetici oturumlarından öğrenir: bir yöneticinin oturum çereziyle
// geldiği adresler (şema + sunucu adı) kaydedilir. E-posta bağlantısı yalnız
// bu adreslerden biriyle kurulur; istekteki ad bunlardan biri değilse en son
// öğrenilen adres kullanılır, hiç adres yoksa bağlantı üretilmez.

const (
	knownOriginsKey = "dis_adresler" // settings: JSON dizi, en yeni başta
	knownOriginsMax = 5
)

type knownOrigins struct {
	mu     sync.Mutex
	loaded bool
	list   []string
}

// requestOrigin isteğin şeması + sunucu adı ("https://panel.example:8443").
func requestOrigin(r *http.Request) (string, bool) {
	h := strings.ToLower(r.Host)
	if h == "" || len(h) > 255 {
		return "", false
	}
	for _, c := range h {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '.', c == '-', c == ':', c == '[', c == ']':
		default:
			return "", false
		}
	}
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + h, true
}

func originHost(o string) string {
	u, err := url.Parse(o)
	if err != nil {
		return ""
	}
	return u.Host
}

// load kayıtlı adresleri bir kez okur (mu tutulurken çağrılır).
func (k *knownOrigins) load(ctx context.Context, s *Server) {
	if k.loaded {
		return
	}
	v, ok, err := s.store.GetSetting(ctx, knownOriginsKey)
	if err != nil {
		return // sonraki çağrıda yeniden denenir
	}
	if ok {
		var list []string
		if json.Unmarshal([]byte(v), &list) == nil {
			k.list = list
		}
	}
	k.loaded = true
}

// learnOrigin yönetici oturumuyla gelen isteğin adresini kaydeder. Yalnız yeni
// bir adres görüldüğünde veritabanına yazar.
func (s *Server) learnOrigin(r *http.Request) {
	if s.BaseURL != "" {
		return
	}
	o, ok := requestOrigin(r)
	if !ok {
		return
	}
	k := &s.origins
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load(r.Context(), s)
	if !k.loaded {
		return
	}
	for _, have := range k.list {
		if have == o {
			return
		}
	}
	list := append([]string{o}, k.list...)
	if len(list) > knownOriginsMax {
		list = list[:knownOriginsMax]
	}
	b, _ := json.Marshal(list)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	if err := s.store.SetSettings(ctx, map[string]string{knownOriginsKey: string(b)}); err != nil {
		s.log.Warn("dış adres kaydedilemedi", "hata", err)
		return
	}
	k.list = list
}

// mailBase e-posta bağlantılarının kökü; ok=false ise güvenilir adres yok.
func (s *Server) mailBase(r *http.Request) (string, bool) {
	if s.BaseURL != "" {
		return strings.TrimRight(s.BaseURL, "/"), true
	}
	k := &s.origins
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load(r.Context(), s)
	if len(k.list) == 0 {
		return "", false
	}
	host := strings.ToLower(r.Host)
	best := ""
	for _, o := range k.list {
		if originHost(o) != host {
			continue
		}
		if best == "" || strings.HasPrefix(o, "https://") {
			best = o
		}
	}
	if best == "" {
		best = k.list[0]
	}
	return best, true
}

// knownBase adresin (BASE_URL ya da öğrenilmiş adreslerden biri) güvenilir
// olup olmadığını söyler; değilse panelin güvenilir adresini döndürür.
// ok=false: hiç güvenilir adres yok.
func (s *Server) knownBase(ctx context.Context, base string) (string, bool) {
	if s.BaseURL != "" {
		return strings.TrimRight(s.BaseURL, "/"), true
	}
	base = strings.ToLower(strings.TrimRight(base, "/"))
	k := &s.origins
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load(ctx, s)
	if len(k.list) == 0 {
		return "", false
	}
	for _, o := range k.list {
		if o == base {
			return o, true
		}
	}
	return k.list[0], true
}

// linkBase herkese açık isteğe verilecek ya da kaydedilecek bağlantıların
// kökü: istekteki adres yalnız panelin bildiği bir adresse kullanılır.
func (s *Server) linkBase(r *http.Request) (string, bool) {
	o, _ := requestOrigin(r)
	return s.knownBase(r.Context(), o)
}
