package engine

import (
	"context"
	"fmt"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// certChangeStep TLS sertifikası beklenmeden değişti (ÜRÜN-133): cert_change
// açıksa daha önce görülmemiş parmak izinde bir kez bildirir. İlk sertifika
// taban olur; son CertSeenMax sertifikadan biri yeniden gelirse (CDN kenarları)
// sessiz kalır. Bakımda çağrılmaz (handleCert).
func (r *runner) certChangeStep(ctx context.Context, now time.Time, cert *check.CertInfo) {
	mode := check.CertChangeMode(r.m.Config)
	if mode == "" || cert.FP == "" {
		return
	}
	if !r.certLoaded {
		list, err := r.e.store.CertSeenList(ctx, r.m.ID)
		if err != nil {
			r.e.log.Error("sertifika geçmişi okunamadı", "monitor", r.m.Name, "hata", err)
			return
		}
		r.certSeen, r.certLoaded = list, true
	}
	for _, c := range r.certSeen {
		if c.FP == cert.FP {
			return
		}
	}
	next := store.CertSeen{FP: cert.FP, Issuer: cert.Issuer, NotAfter: cert.NotAfter.Unix(), SeenAt: now.Unix()}
	if err := r.e.store.AddCertSeen(ctx, r.m.ID, next); err != nil {
		r.e.log.Error("sertifika geçmişi yazılamadı", "monitor", r.m.Name, "hata", err)
		return
	}
	var prev *store.CertSeen
	if len(r.certSeen) > 0 {
		p := r.certSeen[0]
		prev = &p
	}
	r.certSeen = append([]store.CertSeen{next}, r.certSeen...)
	if len(r.certSeen) > store.CertSeenMax {
		r.certSeen = r.certSeen[:store.CertSeenMax]
	}
	if prev == nil || !certChangeNotable(mode, *prev, next, now) {
		return
	}
	r.e.notifier.Notify(notify.Event{
		Kind: notify.KindContentChange, MonitorID: r.m.ID, MonitorName: r.m.Name, MonitorType: r.m.Type,
		Target: r.checker.Target(r.m.Config), Time: now, URL: r.e.MonitorURL(r.m.ID), CertChanged: true,
		ContentOld: certSummary(*prev), ContentNew: certSummary(next),
		CertIssuer: next.Issuer, CertExpires: time.Unix(next.NotAfter, 0),
	})
}

// certChangeNotable değişikliğin bildirilip bildirilmeyeceği: any her zaman;
// unexpected yalnız veren değiştiyse ya da eski sertifikanın bitmesine
// check.CertRenewDays günden çok varken değiştiyse (olağan yenileme değil).
func certChangeNotable(mode string, prev, next store.CertSeen, now time.Time) bool {
	if mode == "any" {
		return true
	}
	if prev.Issuer != next.Issuer {
		return true
	}
	return time.Unix(prev.NotAfter, 0).Sub(now) > check.CertRenewDays*24*time.Hour
}

// certSummary bildirimdeki kısa sertifika özeti (dil bağımsız: tarih ISO,
// parmak izinin ilk 16 karakteri).
func certSummary(c store.CertSeen) string {
	fp := c.FP
	if len(fp) > 16 {
		fp = fp[:16]
	}
	issuer := c.Issuer
	if issuer == "" {
		issuer = "?"
	}
	return fmt.Sprintf("%s, %s, SHA-256 %s", issuer, time.Unix(c.NotAfter, 0).UTC().Format("2006-01-02"), fp)
}
