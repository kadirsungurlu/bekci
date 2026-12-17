package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// PageMonitor durum sayfasındaki bir monitör; Name boşsa monitörün kendi adı
// gösterilir. Auto: etiket kuralıyla geldi (saklanmaz, okunurken hesaplanır).
type PageMonitor struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Auto bool   `json:"auto,omitempty"`
}

// PageSection sayfadaki bir grup. TagID > 0 ise grup etikete bağlıdır: o
// etiketi (TagValue boş değilse o değerle) taşıyan monitörler açıkça
// eklenenlerin ardına kendiliğinden eklenir (migration 30; tag_rules.go).
type PageSection struct {
	Title    string        `json:"title"`
	Monitors []PageMonitor `json:"monitors"`
	TagID    int64         `json:"tag_id,omitempty"`
	TagValue string        `json:"tag_value,omitempty"`
	// Titles grup adının diğer dillerdeki karşılığı (ÜRÜN-49b); anahtar dil
	// kodu, boş = Title kullanılır. sections JSON içinde durur (migration yok).
	Titles map[string]string `json:"titles,omitempty"`
}

type StatusPage struct {
	ID           int64         `json:"id"`
	Slug         string        `json:"slug"`
	Title        string        `json:"title"`
	Description  string        `json:"description"`
	Footer       string        `json:"footer"`
	Sections     []PageSection `json:"sections"`
	CustomDomain string        `json:"custom_domain"`
	HasPassword  bool          `json:"has_password"`
	ShowTargets  bool          `json:"show_targets"`
	BarRange     string        `json:"bar_range"` // recent | 24h | 90d: herkese açık sayfadaki çubuklar
	// ShowIncidents herkese açık sayfada son 14 günün olayları gösterilsin mi.
	ShowIncidents bool `json:"show_incidents"`
	// Collapsible herkese açık sayfada grupların açılıp kapanabilmesi.
	Collapsible bool `json:"collapsible"`
	// Lang herkese açık sayfanın dili (tr | en; migration 16).
	Lang string `json:"lang"`
	// Layout yerleşim, genişlik ve bölüm sırası (migration 17). Olaylar
	// bölümünün görünürlüğü ShowIncidents'ın aynısıdır.
	Layout PageLayout `json:"layout"`
	// IncidentDays olay bölümünün penceresi (7/14/30/90 gün); UptimeWindows
	// monitör satırlarındaki uptime yüzdelerinin pencereleri (boş = çubuk
	// kapsamına göre tek pencere). Migration 24.
	IncidentDays  int      `json:"incident_days"`
	UptimeWindows []string `json:"uptime_windows"`
	Published     bool     `json:"published"`
	// Subscriptions ziyaretçiler e-postayla güncellemelere abone olabilir (migration 36).
	Subscriptions bool `json:"subscriptions"`
	// CustomCSS herkese açık sayfaya eklenen biçim (migration 63; denetim api/pages_css.go).
	CustomCSS string `json:"custom_css"`
	// ShowLatency herkese açık sayfada monitör başına son 24 sa yanıt süresi
	// grafiği (migration 68; ÜRÜN-20).
	ShowLatency bool `json:"show_latency"`
	// Analytics ziyaretçi analitiği (migration 79; ÜRÜN-44); nil = kapalı.
	Analytics *PageAnalytics `json:"analytics"`
	// Translations sayfanın kendi dili dışındaki dillerde başlık/açıklama/alt
	// bilgi (migration 80; ÜRÜN-49); anahtar dil kodu (tr | en).
	Translations map[string]PageText `json:"translations"`
	// MaintRemindHours abonelere bakım başlamadan kaç saat önce hatırlatılır
	// (0 = yok, en çok MaxMaintRemindHours; migration 87, ÜRÜN-68).
	MaintRemindHours int `json:"maint_remind_hours"`
	// MembersOnly sayfayı yalnız oturumlu panel kullanıcıları görür (migration 88, ÜRÜN-69).
	MembersOnly  bool   `json:"members_only"`
	// NoIndex arama motorlarından gizle (migration 92, ÜRÜN-80).
	NoIndex      bool   `json:"noindex"`
	HasLogo      bool   `json:"has_logo"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
	PasswordHash string `json:"-"`
}

// MonitorIDs sayfadaki tüm monitörlerin kimlikleri.
func (p StatusPage) MonitorIDs() []int64 {
	var ids []int64
	for _, s := range p.Sections {
		for _, m := range s.Monitors {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

const pageCols = `id, slug, title, description, footer, sections, custom_domain, password_hash,
	show_targets, published, CASE WHEN logo IS NULL THEN 0 ELSE 1 END, created_at, updated_at, bar_range,
	show_incidents, collapsible, lang, layout, incident_days, uptime_windows, subscriptions, custom_css, show_latency, analytics, translations, maint_remind_hours, members_only, noindex`

func scanPage(sc scanner) (StatusPage, error) {
	var (
		p        StatusPage
		sections string
		layout   string
		windows  string
		domain   sql.NullString
		pw       sql.NullString
		analytic string
		trans    string
	)
	err := sc.Scan(&p.ID, &p.Slug, &p.Title, &p.Description, &p.Footer, &sections, &domain, &pw,
		&p.ShowTargets, &p.Published, &p.HasLogo, &p.CreatedAt, &p.UpdatedAt, &p.BarRange, &p.ShowIncidents, &p.Collapsible, &p.Lang, &layout,
		&p.IncidentDays, &windows, &p.Subscriptions, &p.CustomCSS, &p.ShowLatency, &analytic, &trans, &p.MaintRemindHours, &p.MembersOnly, &p.NoIndex)
	if err != nil {
		return p, err
	}
	p.Layout = decodeLayout(layout, p.ShowIncidents)
	p.IncidentDays = incidentDaysOr(p.IncidentDays)
	p.UptimeWindows = decodeWindows(windows)
	p.Analytics = decodeAnalytics(analytic)
	p.Translations = decodeTranslations(trans)
	p.CustomDomain = domain.String
	p.PasswordHash = pw.String
	p.HasPassword = pw.String != ""
	if json.Unmarshal([]byte(sections), &p.Sections) != nil || p.Sections == nil {
		p.Sections = []PageSection{}
	}
	return p, nil
}

func (s *Store) getPage(ctx context.Context, where string, arg any) (StatusPage, error) {
	p, err := scanPage(s.db.QueryRowContext(ctx, "SELECT "+pageCols+" FROM status_pages WHERE "+where, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	return p, s.resolveTagSections(ctx, &p)
}

func (s *Store) GetPage(ctx context.Context, id int64) (StatusPage, error) {
	return s.getPage(ctx, "id = ?", id)
}

func (s *Store) PageBySlug(ctx context.Context, slug string) (StatusPage, error) {
	return s.getPage(ctx, "slug = ?", slug)
}

func (s *Store) PageByDomain(ctx context.Context, domain string) (StatusPage, error) {
	return s.getPage(ctx, "custom_domain = ?", strings.ToLower(domain))
}

func (s *Store) ListPages(ctx context.Context) ([]StatusPage, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+pageCols+" FROM status_pages ORDER BY LOWER(title), id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StatusPage{}
	for rows.Next() {
		p, err := scanPage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		if err := s.resolveTagSections(ctx, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// CustomDomains özel alan adı → sayfa kimliği eşlemesi (istek yönlendirmesi için).
func (s *Store) CustomDomains(ctx context.Context) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT custom_domain, id FROM status_pages WHERE custom_domain IS NOT NULL")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var d string
		var id int64
		if err := rows.Scan(&d, &id); err != nil {
			return nil, err
		}
		out[d] = id
	}
	return out, rows.Err()
}

func (s *Store) CreatePage(ctx context.Context, p *StatusPage) error {
	now := time.Now().Unix()
	p.CreatedAt, p.UpdatedAt = now, now
	p.Layout = NormalizeLayout(p.Layout, p.ShowIncidents)
	sections, _ := json.Marshal(ExplicitSections(p.Sections))
	return s.db.QueryRowContext(ctx, `
		INSERT INTO status_pages (slug, title, description, footer, sections, custom_domain,
			password_hash, show_targets, published, created_at, updated_at, bar_range, show_incidents, collapsible, lang, layout,
			incident_days, uptime_windows, subscriptions, custom_css, show_latency, analytics, translations, maint_remind_hours, members_only, noindex)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		p.Slug, p.Title, p.Description, p.Footer, string(sections), nullStr(p.CustomDomain),
		nullStr(p.PasswordHash), boolInt(p.ShowTargets), boolInt(p.Published), now, now, barRangeOr(p.BarRange),
		boolInt(p.ShowIncidents), boolInt(p.Collapsible), pageLangOr(p.Lang), encodeLayout(p.Layout),
		incidentDaysOr(p.IncidentDays), encodeWindows(p.UptimeWindows), boolInt(p.Subscriptions), p.CustomCSS, boolInt(p.ShowLatency), encodeAnalytics(p.Analytics), encodeTranslations(p.Translations), maintRemindOr(p.MaintRemindHours), boolInt(p.MembersOnly), boolInt(p.NoIndex)).Scan(&p.ID)
}

// UpdatePage logo dışındaki alanları günceller (PasswordHash dahil; çağıran
// eskisini korumak istiyorsa aynı değeri verir).
func (s *Store) UpdatePage(ctx context.Context, p *StatusPage) error {
	p.UpdatedAt = time.Now().Unix()
	p.Layout = NormalizeLayout(p.Layout, p.ShowIncidents)
	sections, _ := json.Marshal(ExplicitSections(p.Sections))
	res, err := s.db.ExecContext(ctx, `
		UPDATE status_pages SET slug = ?, title = ?, description = ?, footer = ?, sections = ?,
			custom_domain = ?, password_hash = ?, show_targets = ?, published = ?, updated_at = ?,
			bar_range = ?, show_incidents = ?, collapsible = ?, lang = ?, layout = ?, incident_days = ?, uptime_windows = ?,
			subscriptions = ?, custom_css = ?, show_latency = ?, analytics = ?, translations = ?, maint_remind_hours = ?, members_only = ?, noindex = ?
		WHERE id = ?`,
		p.Slug, p.Title, p.Description, p.Footer, string(sections), nullStr(p.CustomDomain),
		nullStr(p.PasswordHash), boolInt(p.ShowTargets), boolInt(p.Published), p.UpdatedAt,
		barRangeOr(p.BarRange), boolInt(p.ShowIncidents), boolInt(p.Collapsible), pageLangOr(p.Lang), encodeLayout(p.Layout),
		incidentDaysOr(p.IncidentDays), encodeWindows(p.UptimeWindows), boolInt(p.Subscriptions), p.CustomCSS, boolInt(p.ShowLatency), encodeAnalytics(p.Analytics), encodeTranslations(p.Translations), maintRemindOr(p.MaintRemindHours), boolInt(p.MembersOnly), boolInt(p.NoIndex), p.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeletePage(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM status_pages WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetPageLogo logoyu yazar; data nil ise logo kaldırılır.
func (s *Store) SetPageLogo(ctx context.Context, id int64, data []byte, contentType string) error {
	var logo any
	if data != nil {
		logo = data
	}
	res, err := s.db.ExecContext(ctx,
		"UPDATE status_pages SET logo = ?, logo_type = ?, updated_at = ? WHERE id = ?",
		logo, contentType, time.Now().Unix(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) PageLogo(ctx context.Context, id int64) ([]byte, string, error) {
	var data []byte
	var typ string
	err := s.db.QueryRowContext(ctx, "SELECT logo, logo_type FROM status_pages WHERE id = ? AND logo IS NOT NULL", id).Scan(&data, &typ)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	return data, typ, err
}

// Duyurular ------------------------------------------------------------------------

type Announcement struct {
	ID        int64  `json:"id"`
	PageID    int64  `json:"page_id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Severity  string `json:"severity"` // info | warning | danger | success
	StartsAt  int64  `json:"starts_at"`
	EndsAt    int64  `json:"ends_at"` // 0: süresiz
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
	// Translations diğer dillerdeki başlık/metin (ÜRÜN-49c).
	Translations map[string]AnnouncementText `json:"translations"`
}

const announcementCols = "id, page_id, title, body, severity, starts_at, ends_at, created_at, updated_at, translations"

func scanAnnouncement(sc scanner) (Announcement, error) {
	var a Announcement
	var ends sql.NullInt64
	var tr string
	err := sc.Scan(&a.ID, &a.PageID, &a.Title, &a.Body, &a.Severity, &a.StartsAt, &ends, &a.CreatedAt, &a.UpdatedAt, &tr)
	a.EndsAt = ends.Int64
	a.Translations = decodeAnnTranslations(tr)
	return a, err
}

func (s *Store) queryAnnouncements(ctx context.Context, q string, args ...any) ([]Announcement, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Announcement{}
	for rows.Next() {
		a, err := scanAnnouncement(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) ListAnnouncements(ctx context.Context, pageID int64) ([]Announcement, error) {
	return s.queryAnnouncements(ctx,
		"SELECT "+announcementCols+" FROM announcements WHERE page_id = ? ORDER BY starts_at DESC, id DESC", pageID)
}

// ActiveAnnouncements şu an yayında olan duyurular.
func (s *Store) ActiveAnnouncements(ctx context.Context, pageID, now int64) ([]Announcement, error) {
	return s.queryAnnouncements(ctx, `
		SELECT `+announcementCols+` FROM announcements
		WHERE page_id = ? AND starts_at <= ? AND (ends_at IS NULL OR ends_at > ?)
		ORDER BY starts_at DESC, id DESC`, pageID, now, now)
}

func (s *Store) GetAnnouncement(ctx context.Context, id int64) (Announcement, error) {
	a, err := scanAnnouncement(s.db.QueryRowContext(ctx, "SELECT "+announcementCols+" FROM announcements WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

func (s *Store) CreateAnnouncement(ctx context.Context, a *Announcement) error {
	now := time.Now().Unix()
	a.CreatedAt, a.UpdatedAt = now, now
	return s.db.QueryRowContext(ctx, `
		INSERT INTO announcements (page_id, title, body, severity, starts_at, ends_at, created_at, updated_at, translations)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		a.PageID, a.Title, a.Body, a.Severity, a.StartsAt, nullInt(a.EndsAt), now, now, encodeAnnTranslations(a.Translations)).Scan(&a.ID)
}

func (s *Store) UpdateAnnouncement(ctx context.Context, a *Announcement) error {
	a.UpdatedAt = time.Now().Unix()
	res, err := s.db.ExecContext(ctx, `
		UPDATE announcements SET title = ?, body = ?, severity = ?, starts_at = ?, ends_at = ?, updated_at = ?, translations = ?
		WHERE id = ?`, a.Title, a.Body, a.Severity, a.StartsAt, nullInt(a.EndsAt), a.UpdatedAt, encodeAnnTranslations(a.Translations), a.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteAnnouncement(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM announcements WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Herkese açık sayfa verileri --------------------------------------------------------

// MonitorsByIDs verilen monitörleri kimliğe göre döner (olmayanlar atlanır).
func (s *Store) MonitorsByIDs(ctx context.Context, ids []int64) (map[int64]Monitor, error) {
	out := map[int64]Monitor{}
	if len(ids) == 0 {
		return out, nil
	}
	q, args := inClause(ids)
	rows, err := s.db.QueryContext(ctx, "SELECT "+monitorCols+" FROM monitors WHERE id IN ("+q+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		out[m.ID] = m
	}
	return out, rows.Err()
}

// DailyFor verilen monitörlerin since'den itibaren günlük özetleri.
func (s *Store) DailyFor(ctx context.Context, ids []int64, since int64) (map[int64][]Bucket, error) {
	out := map[int64][]Bucket{}
	if len(ids) == 0 {
		return out, nil
	}
	q, args := inClause(ids)
	query, qargs := s.dailySQL("monitor_id IN ("+q+")", args, since)
	rows, err := s.db.QueryContext(ctx, query, qargs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		mid, b, err := scanBucket(rows)
		if err != nil {
			return nil, err
		}
		out[mid] = append(out[mid], b)
	}
	return out, rows.Err()
}

// IncidentsFor verilen monitörlerin since'den sonra başlamış veya hâlâ süren
// kesinti olayları (kısmi kesintiler ve sunucu olayları hariç: herkese açık
// sayfalarda ve özetlerde görünmezler).
func (s *Store) IncidentsFor(ctx context.Context, ids []int64, since int64, limit int) ([]Incident, error) {
	if len(ids) == 0 {
		return []Incident{}, nil
	}
	q, args := inClause(ids)
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, i.monitor_id, m.name, i.started_at, i.resolved_at, i.cause, COALESCE(i.parent_id, 0)
		FROM incidents i JOIN monitors m ON m.id = i.monitor_id
		WHERE i.monitor_id IN (`+q+`) AND i.kind = 'monitor' AND (i.started_at >= ? OR i.resolved_at IS NULL)
		ORDER BY i.started_at DESC LIMIT ?`, append(args, since, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Incident{}
	for rows.Next() {
		var in Incident
		var resolved sql.NullInt64
		if err := rows.Scan(&in.ID, &in.MonitorID, &in.MonitorName, &in.StartedAt, &resolved, &in.Cause, &in.ParentID); err != nil {
			return nil, err
		}
		in.ResolvedAt = resolved.Int64
		out = append(out, in)
	}
	return out, rows.Err()
}

// DayStarts bugün dahil son n günün (yerel saat diliminde) başlangıçları,
// eskiden yeniye. Günlük özet kovalarının zamanlarıyla birebir eşleşir.
func (s *Store) DayStarts(now int64, n int) []int64 {
	y, m, d := time.Unix(now, 0).In(s.loc).Date()
	out := make([]int64, n)
	for i := range out {
		// time.Date gün taşmasını düzeltir; yaz saati geçişinde de doğru gün başını verir.
		out[i] = time.Date(y, m, d-(n-1-i), 0, 0, 0, 0, s.loc).Unix()
	}
	return out
}

// PageConflict benzersizlik hatasının hangi alandan geldiğini söyler:
// "slug", "custom_domain" veya "" (başka bir hata).
func PageConflict(err error) string {
	if !IsUniqueViolation(err) {
		return ""
	}
	// SQLite: "status_pages.custom_domain"; PostgreSQL: "status_pages_custom_domain_key".
	switch msg := err.Error(); {
	case strings.Contains(msg, "custom_domain"):
		return "custom_domain"
	case strings.Contains(msg, "slug"):
		return "slug"
	}
	return ""
}

func inClause(ids []int64) (string, []any) {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return strings.TrimSuffix(strings.Repeat("?,", len(ids)), ","), args
}
