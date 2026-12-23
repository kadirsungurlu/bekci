// Package stats periyodik bakım işlerini yürütür: eski kayıtların temizliği,
// süresi dolan oturumların silinmesi ve gece yedeği.
package stats

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// BackupHour yedeğin alınacağı yerel saat (03:xx, trafiğin en az olduğu zaman).
const BackupHour = 3

type Maintenance struct {
	pgDumpDSN string // PostgreSQL'de gece yedeği için pg_dump bağlantısı (boşsa yedek alınmaz)
	store     *store.Store
	log       *slog.Logger
	backupDir string
	loc       *time.Location
	now       func() time.Time
}

// SetPostgresDump PostgreSQL kullanılırken gece yedeğinin pg_dump ile
// alınmasını sağlar (pg_dump PATH'te yoksa yedek atlanır).
func (m *Maintenance) SetPostgresDump(dsn string) { m.pgDumpDSN = dsn }

func NewMaintenance(s *store.Store, log *slog.Logger, dataDir string, loc *time.Location) *Maintenance {
	return &Maintenance{store: s, log: log, backupDir: filepath.Join(dataDir, "backups"), loc: loc, now: time.Now}
}

// Run ctx iptal edilene kadar 10 dakikada bir bakım yapar.
func (m *Maintenance) Run(ctx context.Context) {
	// İlk temizlik açılıştan biraz sonra: başlangıçta motorla yarışmasın.
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			m.Tick(ctx)
			timer.Reset(10 * time.Minute)
		}
	}
}

// Tick tek bir bakım turu (testlerden de çağrılır).
func (m *Maintenance) Tick(ctx context.Context) {
	settings, err := m.store.LoadSettings(ctx)
	if err != nil {
		m.log.Error("ayarlar okunamadı", "hata", err)
		return
	}
	now := m.now()
	if n, err := m.store.DeleteBeatsBefore(ctx, now.AddDate(0, 0, -settings.RetentionRawDays).Unix()); err != nil {
		m.log.Error("eski kayıtlar silinemedi", "hata", err)
	} else if n > 0 {
		m.log.Info("eski kontrol kayıtları silindi", "adet", n)
	}
	if _, err := m.store.DeleteHourlyBefore(ctx, now.AddDate(0, 0, -settings.RetentionHourlyDays).Unix()); err != nil {
		m.log.Error("eski saatlik özetler silinemedi", "hata", err)
	}
	// Saklama süreleri ayarlardan (0 = süresiz: silinmez).
	if d := settings.AuditKeep(); d > 0 {
		if _, err := m.store.DeleteAuditBefore(ctx, now.AddDate(0, 0, -d).Unix()); err != nil {
			m.log.Error("eski işlem kayıtları silinemedi", "hata", err)
		}
	}
	m.pruneServerStats(ctx, now)
	if d := settings.CaptureKeep(); d > 0 {
		if _, err := m.store.DeleteIncidentCapturesBefore(ctx, now.AddDate(0, 0, -d).Unix()); err != nil {
			m.log.Error("eski olay istek/yanıt kayıtları silinemedi", "hata", err)
		}
		if _, err := m.store.DeletePushOutputsBefore(ctx, now.AddDate(0, 0, -d).Unix()); err != nil {
			m.log.Error("eski push çıktıları silinemedi", "hata", err)
		}
	}
	// Çözülmüş eski olaylar işlem geçmişleriyle birlikte silinir; süren olaya dokunulmaz.
	if d := settings.IncidentKeep(); d > 0 {
		if n, err := m.store.DeleteResolvedIncidentsBefore(ctx, now.AddDate(0, 0, -d).Unix()); err != nil {
			m.log.Error("eski olaylar silinemedi", "hata", err)
		} else if n > 0 {
			m.log.Info("eski olaylar silindi", "adet", n)
		}
	}
	if _, err := m.store.DeleteResolvedIncomingAlertsBefore(ctx, now.AddDate(0, 0, -store.IncomingKeepDays).Unix()); err != nil {
		m.log.Error("eski gelen uyarı kayıtları silinemedi", "hata", err)
	}
	if err := m.store.DeleteExpiredSessions(ctx); err != nil {
		m.log.Error("süresi dolan oturumlar silinemedi", "hata", err)
	}
	if err := m.store.DeleteExpiredAuthTokens(ctx, now.Unix()); err != nil {
		m.log.Error("süresi dolan sıfırlama / SSO kayıtları silinemedi", "hata", err)
	}
	// Durum sayfası aboneliği 7 gün içinde onaylanmadıysa kayıt silinir.
	if n, err := m.store.DeletePendingSubscribersBefore(ctx, now.AddDate(0, 0, -7).Unix()); err != nil {
		m.log.Error("onaylanmamış aboneler silinemedi", "hata", err)
	} else if n > 0 {
		m.log.Info("onaylanmamış aboneler silindi", "adet", n)
	}

	local := now.In(m.loc)
	if settings.BackupKeep > 0 && local.Hour() >= BackupHour {
		if err := m.backup(ctx, local, settings.BackupKeep); err != nil {
			m.log.Error("yedek alınamadı", "hata", err)
		}
	}
}

// Sunucu metriklerinin saklama süreleri (docs/PLAN.md §12.4); ayarlardan değişmez.
var serverStatsKeep = map[int]time.Duration{
	store.ServerRes1:    24 * time.Hour,
	store.ServerRes10:   7 * 24 * time.Hour,
	store.ServerRes60:   90 * 24 * time.Hour,
	store.ServerRes1440: 730 * 24 * time.Hour,
}

// serverEventsKeep bitmiş sunucu uyarılarının saklama süresi.
const serverEventsKeep = 90 * 24 * time.Hour

// pruneServerStats eski sunucu örneklerini, özetlerini ve uyarı geçmişini siler.
func (m *Maintenance) pruneServerStats(ctx context.Context, now time.Time) {
	for _, res := range []int{store.ServerRes1, store.ServerRes10, store.ServerRes60, store.ServerRes1440} {
		if _, err := m.store.DeleteServerStatsBefore(ctx, res, now.Add(-serverStatsKeep[res]).Unix()); err != nil {
			m.log.Error("eski sunucu metrikleri silinemedi", "çözünürlük", res, "hata", err)
		}
	}
	if _, err := m.store.DeleteServerAlertEventsBefore(ctx, now.Add(-serverEventsKeep).Unix()); err != nil {
		m.log.Error("eski sunucu uyarıları silinemedi", "hata", err)
	}
	if err := m.store.PruneTimelineEvents(ctx, now.Unix()); err != nil {
		m.log.Error("eski sunucu olayları silinemedi", "hata", err)
	}
	if err := m.store.PruneSecAuth(ctx, now.Unix()); err != nil {
		m.log.Error("eski SSH giriş sayıları silinemedi", "hata", err)
	}
	if err := m.store.PruneChecks(ctx, now.Unix()); err != nil {
		m.log.Error("eski denetim örnekleri silinemedi", "hata", err)
	}
}

// backup bugünün yedeği yoksa alır ve en yeni keep adet yedeği tutar.
func (m *Maintenance) backup(ctx context.Context, local time.Time, keep int) error {
	if err := os.MkdirAll(m.backupDir, 0o750); err != nil {
		return err
	}
	ext, dump := ".db", m.store.Backup
	if m.store.Postgres() {
		// PostgreSQL: imajlarda pg_dump var (uygulama imajında istemci paketi);
		// yoksa yedek veritabanı tarafında alınmalı.
		if m.pgDumpDSN == "" {
			return nil
		}
		if _, err := exec.LookPath("pg_dump"); err != nil {
			return nil
		}
		ext, dump = ".dump", m.pgDump
	}
	path := filepath.Join(m.backupDir, "uptime-"+local.Format("2006-01-02")+ext)
	if _, err := os.Stat(path); err == nil {
		return nil // bugünün yedeği zaten var
	}
	tmp := path + ".tmp"
	os.Remove(tmp)
	if err := dump(ctx, tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	m.log.Info("gece yedeği alındı", "dosya", path)
	return m.prune(keep)
}

func (m *Maintenance) prune(keep int) error {
	entries, err := os.ReadDir(m.backupDir)
	if err != nil {
		return err
	}
	var files []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasPrefix(name, "uptime-") && (strings.HasSuffix(name, ".db") || strings.HasSuffix(name, ".dump")) {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files) // tarih adın içinde: alfabetik = kronolojik
	for len(files) > keep {
		if err := os.Remove(filepath.Join(m.backupDir, files[0])); err != nil {
			return err
		}
		files = files[1:]
	}
	return nil
}

// pgDump PostgreSQL veritabanını pg_dump'ın sıkıştırılmış özel biçiminde
// yazar. Geri yükleme boş veritabanına yapılır (pg_restore --clean değil: yeni
// sürümün tabloları kalır, sonraki migration düşer); belge 09 "Geri yükleme".
func (m *Maintenance) pgDump(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	// Parola argv'de görünmesin (ps): bağlantı dizesinden çıkarılıp PGPASSWORD ile verilir.
	dsn, pw := splitDSNPassword(m.pgDumpDSN)
	cmd := exec.CommandContext(ctx, "pg_dump", "--format=custom", "--no-owner", "--file", path, "--dbname", dsn)
	cmd.Env = os.Environ()
	if pw != "" {
		cmd.Env = append(cmd.Env, "PGPASSWORD="+pw)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("pg_dump: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

var dsnPasswordRe = regexp.MustCompile(`(^|\s)password\s*=\s*('(?:[^'\\]|\\.)*'|\S+)`)

// splitDSNPassword bağlantı dizesinden (URL ya da anahtar=değer) parolayı
// çıkarır; parolasız dize ve parola döner. Ayrıştırılamazsa dize olduğu gibi kalır.
func splitDSNPassword(dsn string) (string, string) {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return dsn, ""
		}
		var pw string
		if u.User != nil {
			if p, ok := u.User.Password(); ok {
				pw = p
				u.User = url.User(u.User.Username())
			}
		}
		if q := u.Query(); q.Has("password") {
			if pw == "" {
				pw = q.Get("password")
			}
			q.Del("password")
			u.RawQuery = q.Encode()
		}
		return u.String(), pw
	}
	m := dsnPasswordRe.FindStringSubmatchIndex(dsn)
	if m == nil {
		return dsn, ""
	}
	v := dsn[m[4]:m[5]]
	if strings.HasPrefix(v, "'") {
		v = strings.NewReplacer(`\'`, "'", `\\`, `\`).Replace(v[1 : len(v)-1])
	}
	rest := strings.TrimSpace(dsn[:m[0]] + dsn[m[1]:])
	return rest, v
}
