package check

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/robfig/cron/v3"
)

// pushChecker pasif tiptir: hedef sistem /api/push/{token} adresine sinyal
// gönderir, motor belirtilen aralıkta sinyal gelmezse monitörü DOWN yapar.
type pushChecker struct{}

func init() { Register(TypePush, pushChecker{}) }

// PushConfig push monitörünün ayarı. GraceSec tolerans: sinyal beklenen
// aralığın üstüne bu kadar saniye daha beklenir, sonra "sinyal gelmedi"
// sayılır (ör. bazen 20, bazen 35 dakika süren yedek için aralık 30 dk +
// tolerans 15 dk). 0: tolerans yok (eski davranış).
//
// Cron doluysa sinyal aralıkla değil zamanlamayla beklenir: her sinyalden
// sonraki ilk cron zamanı + tolerans geçince "sinyal gelmedi" sayılır
// (ör. her gece 02:00'de çalışan yedek: "0 2 * * *"). TZ boşsa
// DefaultTimezone. Cron boşsa aralık modu (eski davranış) aynen sürer.
type PushConfig struct {
	GraceSec int    `json:"grace_sec,omitempty"`
	Cron     string `json:"cron,omitempty"`
	TZ       string `json:"tz,omitempty"`
	// MaxRuntimeSec /start sinyalinden sonra iş bu kadar saniyede bitmezse
	// (bitti/hata sinyali gelmezse) monitör "iş bitmedi" ile DOWN olur.
	// 0: sınır yok.
	MaxRuntimeSec int `json:"max_runtime_sec,omitempty"`
}

// PushGraceMax toleransın üst sınırı (saniye; 24 saat).
const PushGraceMax = 86400

func (pushChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PushConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if c.GraceSec < 0 || c.GraceSec > PushGraceMax {
		return nil, invalid("Tolerans 0-86400 saniye arasında olmalı")
	}
	if c.MaxRuntimeSec < 0 || c.MaxRuntimeSec > PushGraceMax {
		return nil, invalid("En uzun çalışma süresi 0-86400 saniye arasında olmalı")
	}
	c.Cron = strings.Join(strings.Fields(c.Cron), " ")
	c.TZ = strings.TrimSpace(c.TZ)
	if c.Cron == "" {
		c.TZ = ""
	} else {
		if c.TZ == "" {
			c.TZ = DefaultTimezone
		}
		if _, err := CompileCron(c.Cron, c.TZ); err != nil {
			return nil, err
		}
	}
	b, _ := json.Marshal(c)
	return b, nil
}

// PushGrace ayardaki tolerans (saniye; bozuk veya eski ayarda 0).
func PushGrace(raw json.RawMessage) int {
	var c PushConfig
	if len(raw) == 0 || json.Unmarshal(raw, &c) != nil || c.GraceSec < 0 {
		return 0
	}
	return c.GraceSec
}

// PushMaxRuntime ayardaki en uzun çalışma süresi (saniye; yoksa 0).
func PushMaxRuntime(raw json.RawMessage) int {
	var c PushConfig
	if len(raw) == 0 || json.Unmarshal(raw, &c) != nil || c.MaxRuntimeSec < 0 {
		return 0
	}
	return c.MaxRuntimeSec
}

// PushSchedule cron modundaki zamanlama; aralık modunda ya da bozuk ayarda nil.
func PushSchedule(raw json.RawMessage) cron.Schedule {
	var c PushConfig
	if len(raw) == 0 || json.Unmarshal(raw, &c) != nil || c.Cron == "" {
		return nil
	}
	s, err := CompileCron(c.Cron, c.TZ)
	if err != nil {
		return nil
	}
	return s
}

func (pushChecker) Target(json.RawMessage) string { return "Push" }

func (pushChecker) Check(context.Context, json.RawMessage) Result {
	return down("Belirtilen sürede push sinyali gelmedi")
}
