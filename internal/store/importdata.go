package store

import (
	"context"
	"encoding/json"
	"time"
)

// İçe aktarma: doğrulanmış verinin tek işlemde (transaction) yazılması. Bir
// kayıt bile yazılamazsa hiçbir şey değişmez.

// ImportRef yeni veya mevcut bir kayda başvuru: New >= 0 ise ImportData'daki
// yeni kaydın sırası, aksi halde ID mevcut kaydın kimliği.
type ImportRef struct {
	New int
	ID  int64
}

// Existing mevcut kayda başvuru.
func Existing(id int64) ImportRef { return ImportRef{New: -1, ID: id} }

// NewRef bu içe aktarmada oluşturulan kayda başvuru.
func NewRef(i int) ImportRef { return ImportRef{New: i} }

type ImportTagRef struct {
	Tag   ImportRef
	Value string
}

type ImportMonitor struct {
	FileID        int64 // dosyadaki kimlik (durum sayfaları ve gruplar buna başvurur)
	Monitor       Monitor
	Notifications []ImportRef
	Tags          []ImportTagRef
	// Locations dosyadan gelen konum ayarı (kontrol noktaları kimliğe
	// çevrilmiş); nil ise yalnızca ana sunucu (değiştir modunda eski ayar
	// ada göre korunur, bkz. import_replace.go).
	Locations *LocationSetup
	// SLA dosyadan gelen hedef; yoksa değiştir modunda mevcut hedef korunur.
	SLA *MonitorSLA
	// ServerName çalıştığı sunucunun adı; bu kurulumda o adda sunucu yoksa bağ kurulmaz.
	ServerName string
	// DependsOn üst monitörün dosya kimliği (0 = yok); bütün monitörler
	// eklendikten sonra IDMap ile bağlanır.
	DependsOn int64
}

// ImportNotification kanal ve etiket kuralları (etiketler ImportRef ile).
type ImportNotification struct {
	Notification Notification
	TagRules     []ImportTagRef
}

// ImportPage bölümlerindeki monitör kimlikleri dosya kimlikleridir.
// SectionTags: bölüm sırası → etiket kuralı (etikete bağlı gruplar).
type ImportPage struct {
	Page          StatusPage
	Logo          []byte
	LogoType      string
	Announcements []Announcement
	SectionTags   map[int]ImportTagRef
	// Subscribers e-posta aboneleri; ID alanı yedekteki (eski) kimliktir ve
	// orig_id olarak saklanır (eski çıkış bağlantıları çalışsın).
	Subscribers []PageSubscriber
	// Webhooks webhook / Slack aboneleri; değiştir modunda korunan
	// aboneler geri yazıldıktan sonra eklenir, aynı adres atlanır.
	Webhooks []PageWebhook
}

// ImportMaintenance bakım penceresi: Maint.MonitorIDs dosya kimlikleridir
// (IDMap ile çevrilir), ServerIDs bu kurulumun sunucularıdır.
type ImportMaintenance struct {
	Maint Maintenance
	Tags  []ImportRef
}

type ImportData struct {
	Replace       bool         // önce mevcut monitör, bildirim, etiket ve durum sayfalarını sil
	Settings      *AppSettings // nil değilse kaydedilir
	Tags          []Tag
	Notifications []Notification
	// NotificationTags Notifications ile aynı sırada etiket kuralları (yoksa nil).
	NotificationTags [][]ImportTagRef
	Monitors         []ImportMonitor
	Pages            []ImportPage
	// KnownMonitors dosya kimliği → zaten var olan monitör (birleştirmede
	// kopya olduğu için eklenmeyenler); durum sayfaları ve gruplar bunlara bağlanır.
	KnownMonitors map[int64]int64
	// RemapConfig başka monitörlere başvuran ayarları (ör. grup) yeni
	// kimliklere çevirir; değişiklik yoksa false döner.
	RemapConfig func(typ string, cfg json.RawMessage, ids map[int64]int64) (json.RawMessage, bool)
	// Users eklenecek kullanıcılar (var olanlar planlamada ayıklanır; Replace
	// kullanıcıları SİLMEZ).
	Users []ImportUserData
	// SystemMailChannel sistem e-postası kanalının adı (dosyadaki
	// settings.system_mail_channel_id başka kurulumun kimliğidir; ad ile
	// yeniden çözülür). Boşsa ve Settings geliyorsa kanal 0 olur.
	SystemMailChannel string
	// Maintenance eklenecek bakım pencereleri (kopyalar planlamada ayıklanır;
	// Replace bakım pencerelerini SİLMEZ).
	Maintenance []ImportMaintenance
}

type ImportResult struct {
	MonitorIDs []int64         // oluşturulan monitörler (Monitors ile aynı sırada)
	IDMap      map[int64]int64 // dosya kimliği → veritabanı kimliği
	PageIDs    []int64
	UserIDs    []int64 // oluşturulan kullanıcılar (Users ile aynı sırada)
}

// ImportCounts mevcut kayıt sayıları (değiştir modunda silinecekler).
type ImportCounts struct {
	Monitors, Notifications, Tags, StatusPages int
}

func (s *Store) CountForImport(ctx context.Context) (ImportCounts, error) {
	var c ImportCounts
	for _, q := range []struct {
		table string
		dst   *int
	}{{"monitors", &c.Monitors}, {"notifications", &c.Notifications}, {"tags", &c.Tags}, {"status_pages", &c.StatusPages}} {
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+q.table).Scan(q.dst); err != nil {
			return c, err
		}
	}
	return c, nil
}

func (s *Store) Import(ctx context.Context, d *ImportData) (ImportResult, error) {
	res := ImportResult{IDMap: map[int64]int64{}}
	now := time.Now().Unix()
	err := s.tx(ctx, func(tx *Tx) error {
		var snap *replaceSnapshot
		if d.Replace {
			var err error
			if snap, err = snapshotForReplace(ctx, tx); err != nil {
				return err
			}
			// Sıra önemli değil (ON DELETE CASCADE), ama sayfalar monitörlere
			// JSON içinde başvurduğu için önce silinir.
			for _, q := range []string{"DELETE FROM status_pages", "DELETE FROM monitors", "DELETE FROM notifications", "DELETE FROM tags"} {
				if _, err := tx.ExecContext(ctx, q); err != nil {
					return err
				}
			}
		}

		// Ad → yeni kimlik (aynı addan birkaç kayıt varsa ilki): değiştir
		// modunda korunan bağlar ve sistem e-posta kanalı bununla çözülür.
		tagByName, notifByName, monByName, pageBySlug := map[string]int64{}, map[string]int64{}, map[string]int64{}, map[string]int64{}
		first := func(m map[string]int64, name string, id int64) {
			if _, ok := m[name]; !ok {
				m[name] = id
			}
		}
		tagIDs := make([]int64, len(d.Tags))
		for i, t := range d.Tags {
			id, err := insertID(ctx, tx,
				"INSERT INTO tags (name, name_key, color, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
				t.Name, TagKey(t.Name), t.Color, now, now)
			if err != nil {
				return err
			}
			tagIDs[i] = id
			first(tagByName, t.Name, id)
		}
		notifIDs := make([]int64, len(d.Notifications))
		for i, n := range d.Notifications {
			id, err := insertID(ctx, tx, `
				INSERT INTO notifications (name, type, config, is_default, active, created_at, updated_at,
					events, quiet_hours, delay_min, escalate_min, lang, fallback, group_sec, rate_per_hour)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				n.Name, n.Type, string(n.Config), boolInt(n.IsDefault), boolInt(n.Active), now, now,
				encodeEvents(n.Events), encodeQuiet(n.Quiet), n.DelayMin, n.EscalateMin, n.Lang, boolInt(n.Fallback), n.GroupSec, n.RatePerHour)
			if err != nil {
				return err
			}
			notifIDs[i] = id
			first(notifByName, n.Name, id)
		}
		// Sistem e-posta kanalı: dosyadaki ad, yoksa (aynı kurulumda değiştir)
		// silinmeden önceki ad; hiçbiri çözülmezse 0 (sarkık kimlik kalmaz).
		var mailID int64
		if id, ok := notifByName[d.SystemMailChannel]; ok && d.SystemMailChannel != "" {
			mailID = id
		} else if snap != nil && snap.systemMail != "" {
			mailID = notifByName[snap.systemMail]
		}
		if d.Settings != nil {
			d.Settings.SystemMailChannelID = mailID
			b, err := json.Marshal(d.Settings)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value",
				appSettingsKey, string(b)); err != nil {
				return err
			}
		} else if snap != nil {
			if err := setSystemMailTx(ctx, tx, mailID); err != nil {
				return err
			}
		}
		resolve := func(r ImportRef, ids []int64) int64 {
			if r.New >= 0 {
				return ids[r.New]
			}
			return r.ID
		}
		for i, rules := range d.NotificationTags {
			if i >= len(notifIDs) || len(rules) == 0 {
				continue
			}
			tr := make([]TagRule, 0, len(rules))
			for _, r := range rules {
				tr = append(tr, TagRule{TagID: resolve(r.Tag, tagIDs), Value: r.Value})
			}
			if err := setTagRulesTx(ctx, tx, "notification_tags", "notification_id", notifIDs[i], tr); err != nil {
				return err
			}
		}

		for fileID, id := range d.KnownMonitors {
			res.IDMap[fileID] = id
		}
		res.MonitorIDs = make([]int64, len(d.Monitors))
		for i, im := range d.Monitors {
			m := im.Monitor
			id, err := insertID(ctx, tx, `
				INSERT INTO monitors (name, type, description, active, interval_sec, retry_interval_sec,
					max_retries, timeout_sec, resend_every, upside_down, config, push_token, status,
					created_at, updated_at, slow_ms, slow_checks, domain_expiry, slow_factor, slow_min_ms,
					runbook_url, recovery_retries, flap_changes, flap_window_min, server_id)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
					(SELECT id FROM probes WHERE kind = ? AND name = ?))`,
				m.Name, m.Type, m.Description, boolInt(m.Active), m.Interval, m.RetryInterval,
				m.MaxRetries, m.Timeout, m.ResendEvery, boolInt(m.UpsideDown), string(m.Config),
				nullStr(m.PushToken), StatusPending, now, now, m.SlowMs, slowChecksOr(m.SlowChecks), boolInt(m.DomainExpiry), m.SlowFactor, m.SlowMinMs,
				m.RunbookURL, m.RecoveryRetries, m.FlapChanges, m.FlapWindowMin,
				ProbeKindServer, im.ServerName)
			if err != nil {
				return err
			}
			res.MonitorIDs[i] = id
			first(monByName, m.Name, id)
			if im.FileID != 0 {
				res.IDMap[im.FileID] = id
			}
			if im.SLA != nil {
				if _, err := tx.ExecContext(ctx, "INSERT INTO monitor_sla (monitor_id, target, window_days, updated_at) VALUES (?, ?, ?, ?)",
					id, im.SLA.Target, im.SLA.WindowDays, now); err != nil {
					return err
				}
			}
			if im.Locations != nil {
				if err := setMonitorLocationsTx(ctx, tx, id, *im.Locations); err != nil {
					return err
				}
			}
			links := make([]int64, 0, len(im.Notifications))
			for _, r := range im.Notifications {
				links = append(links, resolve(r, notifIDs))
			}
			if err := setMonitorNotifications(ctx, tx, id, links); err != nil {
				return err
			}
			tags := make([]MonitorTagInput, 0, len(im.Tags))
			for _, t := range im.Tags {
				tags = append(tags, MonitorTagInput{TagID: resolve(t.Tag, tagIDs), Value: t.Value})
			}
			if err := setMonitorTagsTx(ctx, tx, id, tags); err != nil {
				return err
			}
		}
		for i, im := range d.Monitors {
			parent := res.IDMap[im.DependsOn]
			if im.DependsOn == 0 || parent == 0 || parent == res.MonitorIDs[i] {
				continue
			}
			if _, err := tx.ExecContext(ctx, "UPDATE monitors SET depends_on = ? WHERE id = ?", parent, res.MonitorIDs[i]); err != nil {
				return err
			}
		}
		if d.RemapConfig != nil {
			for i, im := range d.Monitors {
				cfg, changed := d.RemapConfig(im.Monitor.Type, im.Monitor.Config, res.IDMap)
				if !changed {
					continue
				}
				if _, err := tx.ExecContext(ctx, "UPDATE monitors SET config = ? WHERE id = ?", string(cfg), res.MonitorIDs[i]); err != nil {
					return err
				}
			}
		}

		for _, ip := range d.Pages {
			p := ip.Page
			sections := make([]PageSection, 0, len(p.Sections))
			for si, sec := range p.Sections {
				ms := make([]PageMonitor, 0, len(sec.Monitors))
				for _, pm := range sec.Monitors {
					if id, ok := res.IDMap[pm.ID]; ok {
						ms = append(ms, PageMonitor{ID: id, Name: pm.Name})
					}
				}
				ns := PageSection{Title: sec.Title, Monitors: ms, Titles: sec.Titles}
				if ref, ok := ip.SectionTags[si]; ok {
					ns.TagID, ns.TagValue = resolve(ref.Tag, tagIDs), ref.Value
				}
				sections = append(sections, ns)
			}
			sj, _ := json.Marshal(sections)
			var logo any
			if len(ip.Logo) > 0 {
				logo = ip.Logo
			}
			id, err := insertID(ctx, tx, `
				INSERT INTO status_pages (slug, title, description, footer, sections, custom_domain,
					password_hash, show_targets, published, logo, logo_type, created_at, updated_at, bar_range,
					show_incidents, collapsible, lang, layout, incident_days, uptime_windows, subscriptions,
					custom_css, show_latency, analytics, translations, maint_remind_hours, members_only, noindex)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				p.Slug, p.Title, p.Description, p.Footer, string(sj), nullStr(p.CustomDomain),
				nullStr(p.PasswordHash), boolInt(p.ShowTargets), boolInt(p.Published), logo, ip.LogoType, now, now,
				barRangeOr(p.BarRange), boolInt(p.ShowIncidents), boolInt(p.Collapsible), pageLangOr(p.Lang), encodeLayout(p.Layout),
				incidentDaysOr(p.IncidentDays), encodeWindows(p.UptimeWindows), boolInt(p.Subscriptions),
				p.CustomCSS, boolInt(p.ShowLatency), encodeAnalytics(p.Analytics), encodeTranslations(p.Translations),
				maintRemindOr(p.MaintRemindHours), boolInt(p.MembersOnly), boolInt(p.NoIndex))
			if err != nil {
				return err
			}
			res.PageIDs = append(res.PageIDs, id)
			first(pageBySlug, p.Slug, id)
			for _, a := range ip.Announcements {
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO announcements (page_id, title, body, severity, starts_at, ends_at, created_at, updated_at, translations)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					id, a.Title, a.Body, a.Severity, a.StartsAt, nullInt(a.EndsAt), now, now, encodeAnnTranslations(a.Translations)); err != nil {
					return err
				}
			}
			for _, sb := range ip.Subscribers {
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO page_subscribers (page_id, email, lang, base_url, confirmed_at, created_at, confirm_hash,
						confirm_expires, confirm_sent_at, unsub_key, orig_id, sections)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					id, sb.Email, sb.Lang, sb.BaseURL, sb.ConfirmedAt, sb.CreatedAt, sb.ConfirmHash,
					sb.ConfirmExpires, sb.ConfirmSentAt, sb.UnsubKey, sb.ID, encodeSubSections(sb.Sections)); err != nil {
					return err
				}
			}
		}
		for _, im := range d.Maintenance {
			m := im.Maint
			mons := make([]int64, 0, len(m.MonitorIDs))
			for _, fid := range m.MonitorIDs {
				if id, ok := res.IDMap[fid]; ok {
					mons = append(mons, id)
				}
			}
			tags := make([]int64, 0, len(im.Tags))
			for _, r := range im.Tags {
				tags = append(tags, resolve(r, tagIDs))
			}
			id, err := insertID(ctx, tx, `
				INSERT INTO maintenance (title, description, active, strategy, timezone, start_local, end_local,
					weekdays, start_time, end_time, date_from, date_to, cron, duration_min, all_monitors, all_servers,
					created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				append(maintArgs(&m), now, now)...)
			if err != nil {
				return err
			}
			if err := setMaintenanceMonitors(ctx, tx, id, importUniqueIDs(mons)); err != nil {
				return err
			}
			if err := setMaintenanceServers(ctx, tx, id, m.ServerIDs); err != nil {
				return err
			}
			if err := setMaintenanceTags(ctx, tx, id, importUniqueIDs(tags)); err != nil {
				return err
			}
		}
		if len(d.Users) > 0 {
			ids, err := importUsersTx(ctx, tx, d.Users, res.IDMap, tagIDs, now)
			if err != nil {
				return err
			}
			res.UserIDs = ids
		}
		if snap != nil {
			if err := snap.restore(ctx, tx, monByName, tagByName, notifByName, pageBySlug); err != nil {
				return err
			}
		}
		for _, ip := range d.Pages {
			id, ok := pageBySlug[ip.Page.Slug]
			if !ok {
				continue
			}
			if len(ip.Webhooks) == 0 {
				continue
			}
			have := map[string]bool{}
			rows, err := tx.QueryContext(ctx, "SELECT url FROM page_webhooks WHERE page_id = ?", id)
			if err != nil {
				return err
			}
			for rows.Next() {
				var u string
				if err := rows.Scan(&u); err != nil {
					rows.Close()
					return err
				}
				have[u] = true
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			for _, h := range ip.Webhooks {
				if have[h.URL] || len(have) >= MaxPageWebhooks {
					continue
				}
				have[h.URL] = true
				if _, err := tx.ExecContext(ctx, `INSERT INTO page_webhooks (page_id, kind, url, secret, created_at)
					VALUES (?, ?, ?, ?, ?)`, id, h.Kind, h.URL, h.Secret, h.CreatedAt); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return res, err
}

// importUniqueIDs sırayı koruyarak tekrarları atar (birleşik anahtarlı bağ tabloları).
func importUniqueIDs(in []int64) []int64 {
	seen := make(map[int64]bool, len(in))
	out := in[:0:0]
	for _, id := range in {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
