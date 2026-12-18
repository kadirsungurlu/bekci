package check

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisNormalize(t *testing.T) {
	c, _ := Get("redis")
	bad := []string{
		`{}`,
		`{"host":"x","port":70000}`,
		`{"host":"x","db":16}`,
		`{"host":"x","db":-1}`,
		`{"host":"x","bilinmeyen":1}`,
	}
	for _, b := range bad {
		if _, err := c.Normalize(json.RawMessage(b)); err == nil {
			t.Errorf("%s: doğrulama hatası bekleniyordu", b)
		} else {
			var ve ValidationError
			if !errors.As(err, &ve) {
				t.Errorf("%s: ValidationError bekleniyordu, %v geldi", b, err)
			}
		}
	}
	norm, err := c.Normalize(json.RawMessage(`{"host":"cache.local","password":"gizli"}`))
	if err != nil {
		t.Fatal(err)
	}
	var cfg RedisConfig
	json.Unmarshal(norm, &cfg)
	if cfg.Port != 6379 || cfg.DB != 0 {
		t.Errorf("varsayılanlar yanlış: %+v", cfg)
	}
	target := c.Target(norm)
	if strings.Contains(target, "gizli") {
		t.Errorf("şifre hedefe sızdı: %s", target)
	}
	if target != "cache.local:6379" {
		t.Errorf("hedef yanlış: %s", target)
	}

	// expected boşsa ama key yoksa sessizce sıfırlanır (bekleme mantıksız).
	norm2, _ := c.Normalize(json.RawMessage(`{"host":"cache.local","expected":"bar"}`))
	var cfg2 RedisConfig
	json.Unmarshal(norm2, &cfg2)
	if cfg2.Expected != "" {
		t.Errorf("key yokken expected temizlenmeliydi: %+v", cfg2)
	}
}

func TestRedisConnRefused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	r := run(t, "redis", map[string]any{"host": "127.0.0.1", "port": port})
	if r.Up || r.Message != "Bağlantı reddedildi" {
		t.Errorf("bağlantı reddi bekleniyordu: %+v", r)
	}
}

// TestRedisLive gerçek bir Redis sunucusuna karşı çalışır.
// UPTIME_IT_REDIS="pass@host:port" (parolasız ise "@host:port") biçiminde
// beklenir.
func TestRedisLive(t *testing.T) {
	dsn := os.Getenv("UPTIME_IT_REDIS")
	if dsn == "" {
		t.Skip("UPTIME_IT_REDIS ayarlı değil, canlı test atlanıyor")
	}
	_, pass, host, port := splitUserPassHostPort(t, dsn)
	c, _ := Get("redis")
	norm, err := c.Normalize(json.RawMessage(`{"host":"` + host + `","port":` + port + `,"password":"` + pass + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r := c.Check(ctx, norm)
	if !r.Up || r.Message != "PONG" {
		t.Errorf("canlı Redis kontrolü başarısız: %+v", r)
	}
}

// TestRedisLiveMaxLen canlı Redis'te liste uzunluğu sınırı (ÜRÜN-156).
func TestRedisLiveMaxLen(t *testing.T) {
	dsn := os.Getenv("UPTIME_IT_REDIS")
	if dsn == "" {
		t.Skip("UPTIME_IT_REDIS ayarlı değil, canlı test atlanıyor")
	}
	_, pass, host, port := splitUserPassHostPort(t, dsn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cl := redis.NewClient(&redis.Options{Addr: net.JoinHostPort(host, port), Password: pass})
	defer cl.Close()
	cl.Del(ctx, "bekci_q", "bekci_s")
	cl.RPush(ctx, "bekci_q", 1, 2, 3)
	cl.Set(ctx, "bekci_s", "x", 0)
	defer cl.Del(ctx, "bekci_q", "bekci_s")
	c, _ := Get("redis")
	run := func(key string, max int) Result {
		norm, err := c.Normalize(json.RawMessage(`{"host":"` + host + `","port":` + port + `,"password":"` + pass + `","key":"` + key + `","max_len":` + strconv.Itoa(max) + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return c.Check(ctx, norm)
	}
	if r := run("bekci_q", 3); !r.Up {
		t.Errorf("3<=3 açık olmalı: %+v", r)
	}
	if r := run("bekci_q", 2); r.Up {
		t.Errorf("3>2 kapalı olmalı: %+v", r)
	}
	if r := run("bekci_yok", 1); !r.Up {
		t.Errorf("anahtar yok = 0: %+v", r)
	}
	if r := run("bekci_s", 1); r.Up {
		t.Errorf("string ölçülemez: %+v", r)
	}
}
