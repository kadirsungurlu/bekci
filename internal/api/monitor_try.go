package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// POST /api/monitors/try: formdaki monitörü kaydetmeden bir kez çalıştırır
// (ÜRÜN-15e, tasarım D13). Kayıtlı monitör düzenleniyorsa (id) maskeli gizli
// alanlar kayıttan tamamlanır; geri koyma kuralları kaydetmeyle aynıdır
// (mergeMonitorSecrets), iç ağ içerik kuralı da (checkInternalContent).
// Sonuç saklanmaz, olay açılmaz, bildirim gitmez.

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("POST /api/monitors/try", s.editor(s.tryMonitor))
	})
}

const (
	tryPerUser  = 10 // kullanıcı başına dakikada deneme
	tryParallel = 4  // panel genelinde aynı anda deneme
	tryMaxWait  = 60 * time.Second
)

var (
	trySem = make(chan struct{}, tryParallel)
)

type tryResult struct {
	Up      bool          `json:"up"`
	Pending bool          `json:"pending,omitempty"`
	PingMs  int64         `json:"ping_ms"`
	Message string        `json:"message"`
	Detail  *check.Detail `json:"detail,omitempty"`
}

func (s *Server) tryMonitor(w http.ResponseWriter, r *http.Request) {
	if ok, wait := s.tryRL.allow("u:"+strconv.FormatInt(userFrom(r).ID, 10), s.now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		writeError(w, http.StatusTooManyRequests, "Çok fazla deneme; "+strconv.Itoa(wait)+" saniye sonra tekrar deneyin")
		return
	}
	var in struct {
		monitorInput
		ID int64 `json:"id"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Type == check.TypePush || in.Type == check.TypeGroup || in.Type == check.TypeManual {
		writeError(w, http.StatusBadRequest, "Bu monitör tipi denenemez")
		return
	}
	var old *store.Monitor
	if in.ID > 0 {
		o, err := s.store.GetMonitor(r.Context(), in.ID)
		if err != nil {
			s.dbError(w, err)
			return
		}
		old = &o
		if in.Type == o.Type {
			merged, err := mergeMonitorSecrets(in.Type, in.Config, o.Config)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			in.Config = merged
		}
	}
	if in.Name == "" {
		in.Name = "deneme" // ad denemede kullanılmaz; doğrulama düşmesin
	}
	m, err := in.toMonitor(!s.relaxTimeoutRule)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.checkInternalContent(w, r, m, old) {
		return
	}
	checker, _ := check.Get(m.Type) // toMonitor türü doğruladı
	timeout := time.Duration(m.Timeout) * time.Second
	if timeout <= 0 || timeout > tryMaxWait {
		timeout = tryMaxWait
	}
	select {
	case trySem <- struct{}{}:
	default:
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusTooManyRequests, "Şu an başka denemeler sürüyor; birkaç saniye sonra tekrar deneyin")
		return
	}
	defer func() { <-trySem }()
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	res := runTry(ctx, checker, m)
	if res.Detail != nil {
		res.Detail.Sanitize()
	}
	writeJSON(w, http.StatusOK, tryResult{Up: res.Up, Pending: res.Pending, PingMs: res.PingMs, Message: i18n.Message(responseLang(w), res.Message), Detail: res.Detail})
}

func runTry(ctx context.Context, c check.Checker, m store.Monitor) (res check.Result) {
	defer func() {
		if p := recover(); p != nil {
			res = check.Result{PingMs: -1, Message: "İç hata"}
		}
	}()
	return c.Check(ctx, m.Config)
}
