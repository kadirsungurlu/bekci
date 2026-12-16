package api

import (
	"sync/atomic"
	"testing"
	"time"
)

// TestSessionIdle (ÜRÜN-61): boşta zaman aşımı açıkken son görülmeden bu
// yana sınırı aşan tarayıcı oturumu kapanır; etkin oturum sürer.
func TestSessionIdle(t *testing.T) {
	var skew atomic.Int64
	a := newEnv(t, func(s *Server) {
		s.now = func() time.Time { return time.Now().Add(time.Duration(skew.Load())) }
	})
	a.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	a.mustDo("PUT", "/api/settings", map[string]any{"backup_keep": 7, "session_idle_min": 10}, nil, 400)
	a.mustDo("PUT", "/api/settings", map[string]any{"backup_keep": 7, "session_idle_min": 20000}, nil, 400)
	a.mustDo("PUT", "/api/settings", map[string]any{"backup_keep": 7, "session_idle_min": 30}, nil, 200)
	var st map[string]any
	a.mustDo("GET", "/api/auth/state", nil, &st, 200)
	if st["session_idle_min"] != float64(30) {
		t.Fatalf("auth/state session_idle_min: %v", st["session_idle_min"])
	}
	// 20 dk sonra istek: sürer ve son görülme yazılır; 25 dk daha: yine sürer.
	skew.Store(int64(20 * time.Minute))
	a.mustDo("GET", "/api/auth/sessions", nil, nil, 200)
	skew.Store(int64(45 * time.Minute))
	a.mustDo("GET", "/api/auth/sessions", nil, nil, 200)
	// 35 dk boşta: oturum kapanır ve geri gelmez.
	skew.Store(int64(80 * time.Minute))
	a.mustDo("GET", "/api/auth/sessions", nil, nil, 401)
	skew.Store(int64(81 * time.Minute))
	a.mustDo("GET", "/api/auth/sessions", nil, nil, 401)

	// Kapalıyken (0) uzun boşluk oturumu kapatmaz.
	b := setupAdmin(t)
	b.mustDo("PUT", "/api/settings", map[string]any{"backup_keep": 7, "session_idle_min": 0}, nil, 200)
	b.mustDo("GET", "/api/auth/sessions", nil, nil, 200)
}
