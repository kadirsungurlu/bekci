package engine

import (
	"context"
	"errors"

	"github.com/kadirsungurlu/bekci/internal/check"
)

var ErrManualNotRunning = errors.New("elle izleyici çalışmıyor (durdurulmuş)")

// Manual elle izleyicinin (ÜRÜN-101) durumunu belirler: sonuç runner'a
// push kanalıyla gider, olay açma/kapama ve bildirim olağan yoldan geçer.
func (e *Engine) Manual(ctx context.Context, id int64, up bool, msg string) error {
	e.mu.Lock()
	r := e.runners[id]
	e.mu.Unlock()
	if r == nil || r.m.Type != check.TypeManual {
		return ErrManualNotRunning
	}
	if msg == "" {
		msg = "Elle: çalışıyor"
		if !up {
			msg = "Elle: çalışmıyor"
		}
	}
	select {
	case r.pushCh <- check.Result{Up: up, PingMs: -1, Message: msg}:
		return nil
	case <-r.done:
		return ErrManualNotRunning
	case <-ctx.Done():
		return ctx.Err()
	}
}
