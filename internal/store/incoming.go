package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
)

// Gelen uyarı (ÜRÜN-19, docs/GELEN-UYARI-TASARIM.md bölüm 3).
//
//   - 66 incoming_tokens: incoming türündeki monitörün belirteci; DB'de yalnız
//     SHA-256 özeti. Monitör başına tek belirteç (yenileme eskisini geçersiz kılar).
//   - 67 incoming_alerts: monitör + parmak izi başına son durum. Açık kayıt
//     olaya bağlıdır; çözülenler CleanupIncomingAlertsBefore ile silinir.
func init() {
	RegisterMigration(66, `
CREATE TABLE incoming_tokens (
	monitor_id   INTEGER PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
	token_hash   TEXT    NOT NULL UNIQUE,
	created_at   INTEGER NOT NULL,
	last_used_at INTEGER
);
`)
	RegisterMigration(67, `
CREATE TABLE incoming_alerts (
	monitor_id  INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
	fingerprint TEXT    NOT NULL,
	incident_id INTEGER REFERENCES incidents(id) ON DELETE SET NULL,
	status      TEXT    NOT NULL,
	severity    TEXT    NOT NULL DEFAULT '',
	first_seen  INTEGER NOT NULL,
	last_seen   INTEGER NOT NULL,
	PRIMARY KEY (monitor_id, fingerprint)
);
CREATE INDEX incoming_alerts_status ON incoming_alerts(monitor_id, status);
`)
	// ÜRÜN-19e-3: uyarının bağlandığı sunucu (server_label). Olay satırının
	// server_id'si KULLANILMAZ: o alan "sunucu olayı" anlamı taşır ve sunucu
	// silinince olayı CASCADE ile siler. Buradaki bağ silinince yalnız boşalır.
	RegisterMigration(74, `
ALTER TABLE incoming_alerts ADD COLUMN server_id INTEGER REFERENCES probes(id) ON DELETE SET NULL;
CREATE INDEX incoming_alerts_server ON incoming_alerts(server_id);
`)
}

// SetIncomingAlertServerTx uyarıyı sunucuya bağlar (0 = bağı kaldırır).
func SetIncomingAlertServerTx(ctx context.Context, tx *Tx, monitorID int64, fp string, serverID int64) error {
	_, err := tx.ExecContext(ctx, "UPDATE incoming_alerts SET server_id = ? WHERE monitor_id = ? AND fingerprint = ?",
		nullInt(serverID), monitorID, fp)
	return err
}

// IncomingTokenPrefix gelen uyarı belirtecinin öneki.
const IncomingTokenPrefix = "bki_"

// Gelen uyarı durumları.
const (
	IncomingFiring   = "firing"
	IncomingResolved = "resolved"
)

// incomingTouchEvery son kullanım zamanı en sık bu kadar saniyede bir yazılır.
const incomingTouchEvery = 60

// IncomingTokenHash belirtecin DB'de saklanan özeti.
func IncomingTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newIncomingToken() string {
	var b [24]byte // 192 bit
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand hata vermez (Go 1.24+)
	}
	return IncomingTokenPrefix + base64.RawURLEncoding.EncodeToString(b[:])
}

// RotateIncomingToken monitöre yeni belirteç üretir, özetini yazar ve düz
// metni döner (bir kez gösterilir). Var olan belirteç geçersiz olur.
func (s *Store) RotateIncomingToken(ctx context.Context, monitorID, now int64) (string, error) {
	tok := newIncomingToken()
	err := s.tx(ctx, func(tx *Tx) error {
		var one int
		err := tx.QueryRowContext(ctx, "SELECT 1 FROM monitors WHERE id = ?", monitorID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO incoming_tokens (monitor_id, token_hash, created_at) VALUES (?, ?, ?)
			ON CONFLICT (monitor_id) DO UPDATE SET token_hash = excluded.token_hash, created_at = excluded.created_at, last_used_at = NULL`,
			monitorID, IncomingTokenHash(tok), now)
		return err
	})
	if err != nil {
		return "", err
	}
	return tok, nil
}

// IncomingTokenInfo belirtecin bilgisi (düz metin yok).
type IncomingTokenInfo struct {
	CreatedAt  int64 `json:"created_at"`
	LastUsedAt int64 `json:"last_used_at,omitempty"`
}

// IncomingToken monitörün belirteç bilgisi; yoksa ErrNotFound.
func (s *Store) IncomingToken(ctx context.Context, monitorID int64) (IncomingTokenInfo, error) {
	var in IncomingTokenInfo
	var last sql.NullInt64
	err := s.db.QueryRowContext(ctx, "SELECT created_at, last_used_at FROM incoming_tokens WHERE monitor_id = ?", monitorID).
		Scan(&in.CreatedAt, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return in, ErrNotFound
	}
	in.LastUsedAt = last.Int64
	return in, err
}

// ResolveIncomingToken belirteci monitör kimliğine çözer ve son kullanım
// zamanını (en sık dakikada bir) yazar. Biçimsiz ya da bilinmeyen belirteç
// ErrNotFound (var/yok ayırt edilmez). Monitörün türü denetlenmez: çağıran
// monitörü yükleyip incoming olduğunu doğrular.
func (s *Store) ResolveIncomingToken(ctx context.Context, token string, now int64) (int64, error) {
	if !strings.HasPrefix(token, IncomingTokenPrefix) || len(token) > 128 {
		return 0, ErrNotFound
	}
	var id int64
	var last sql.NullInt64
	err := s.db.QueryRowContext(ctx, "SELECT monitor_id, last_used_at FROM incoming_tokens WHERE token_hash = ?",
		IncomingTokenHash(token)).Scan(&id, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if !last.Valid || now-last.Int64 >= incomingTouchEvery {
		// Hata önemsiz: istek yine işlenir.
		s.db.ExecContext(ctx, "UPDATE incoming_tokens SET last_used_at = ? WHERE monitor_id = ?", now, id)
	}
	return id, nil
}

// IncomingAlert monitör + parmak izi başına son durum.
type IncomingAlert struct {
	MonitorID   int64  `json:"monitor_id"`
	Fingerprint string `json:"fingerprint"`
	IncidentID  int64  `json:"incident_id,omitempty"`
	Status      string `json:"status"`
	Severity    string `json:"severity"`
	FirstSeen   int64  `json:"first_seen"`
	LastSeen    int64  `json:"last_seen"`
	// Title yalnız OpenIncomingAlerts'te dolar (bağlı olayın başlığı).
	Title string `json:"title,omitempty"`
}

const incomingCols = "monitor_id, fingerprint, incident_id, status, severity, first_seen, last_seen"

func scanIncomingAlert(r rowScanner) (IncomingAlert, error) {
	var a IncomingAlert
	var inc sql.NullInt64
	err := r.Scan(&a.MonitorID, &a.Fingerprint, &inc, &a.Status, &a.Severity, &a.FirstSeen, &a.LastSeen)
	a.IncidentID = inc.Int64
	return a, err
}

// IncomingAlertTx işlem içinde tek kaydı okur; yoksa ErrNotFound.
func IncomingAlertTx(ctx context.Context, tx *Tx, monitorID int64, fp string) (IncomingAlert, error) {
	a, err := scanIncomingAlert(tx.QueryRowContext(ctx,
		"SELECT "+incomingCols+" FROM incoming_alerts WHERE monitor_id = ? AND fingerprint = ?", monitorID, fp))
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// UpsertIncomingAlertTx kaydı yazar ya da günceller. Var olan kayıtta
// first_seen korunur (yeniden firing olan çözülmüş kayıt için çağıran
// FirstSeen'i yeni değerle verir ve resetFirst true geçer).
func UpsertIncomingAlertTx(ctx context.Context, tx *Tx, a IncomingAlert, resetFirst bool) error {
	if a.Status != IncomingFiring && a.Status != IncomingResolved {
		return errors.New("incoming: geçersiz durum " + a.Status)
	}
	first := "incoming_alerts.first_seen"
	if resetFirst {
		first = "excluded.first_seen"
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO incoming_alerts (`+incomingCols+`) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (monitor_id, fingerprint) DO UPDATE SET incident_id = excluded.incident_id, status = excluded.status,
		severity = excluded.severity, first_seen = `+first+`, last_seen = excluded.last_seen`,
		a.MonitorID, a.Fingerprint, nullInt(a.IncidentID), a.Status, a.Severity, a.FirstSeen, a.LastSeen)
	return err
}

// OpenIncomingAlerts monitörün açık (firing) uyarıları, ilk görülme sırasıyla;
// bağlı olay varsa başlığı Title'a gelir.
func (s *Store) OpenIncomingAlerts(ctx context.Context, monitorID int64) ([]IncomingAlert, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.monitor_id, a.fingerprint, a.incident_id, a.status, a.severity,
		a.first_seen, a.last_seen, COALESCE(i.cause, '') FROM incoming_alerts a LEFT JOIN incidents i ON i.id = a.incident_id
		WHERE a.monitor_id = ? AND a.status = ? ORDER BY a.first_seen, a.fingerprint`, monitorID, IncomingFiring)
	if err != nil {
		return nil, err
	}
	return scanIncomingTitled(rows)
}

// StaleIncomingAlertsTx D7 otomatik kapanma: before'dan beri yeniden firing
// gelmemiş açık uyarılar (kota olayı hariç), başlıklarıyla.
func StaleIncomingAlertsTx(ctx context.Context, tx *Tx, monitorID, before int64) ([]IncomingAlert, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.monitor_id, a.fingerprint, a.incident_id, a.status, a.severity,
		a.first_seen, a.last_seen, COALESCE(i.cause, '') FROM incoming_alerts a LEFT JOIN incidents i ON i.id = a.incident_id
		WHERE a.monitor_id = ? AND a.status = ? AND a.last_seen < ? AND a.fingerprint <> ? ORDER BY a.first_seen, a.fingerprint`,
		monitorID, IncomingFiring, before, IncomingQuotaFP)
	if err != nil {
		return nil, err
	}
	return scanIncomingTitled(rows)
}

func scanIncomingTitled(rows *sql.Rows) ([]IncomingAlert, error) {
	defer rows.Close()
	out := []IncomingAlert{}
	for rows.Next() {
		var a IncomingAlert
		var inc sql.NullInt64
		if err := rows.Scan(&a.MonitorID, &a.Fingerprint, &inc, &a.Status, &a.Severity, &a.FirstSeen, &a.LastSeen, &a.Title); err != nil {
			return nil, err
		}
		a.IncidentID = inc.Int64
		out = append(out, a)
	}
	return out, rows.Err()
}

// CountOpenIncomingAlertsTx açık uyarı sayısı (D9 kota denetimi).
func CountOpenIncomingAlertsTx(ctx context.Context, tx *Tx, monitorID int64) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM incoming_alerts WHERE monitor_id = ? AND status = ?",
		monitorID, IncomingFiring).Scan(&n)
	return n, err
}

// IncomingTx s.tx'i dışa açar: engine uyarı kaydı + olay yazımını tek işlemde yapar.
func (s *Store) IncomingTx(ctx context.Context, fn func(*Tx) error) error { return s.tx(ctx, fn) }

// IncomingKeepDays çözülmüş gelen uyarı kayıtlarının saklama süresi.
const IncomingKeepDays = 30

// DeleteResolvedIncomingAlertsBefore t'den önce son görülmüş çözülmüş kayıtları siler.
func (s *Store) DeleteResolvedIncomingAlertsBefore(ctx context.Context, t int64) (int64, error) {
	res, err := s.db.ExecContext(ctx, "DELETE FROM incoming_alerts WHERE status = ? AND last_seen < ?", IncomingResolved, t)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// IncidentIncoming gelen uyarı olayı (D2): parmak izi başına bir olay,
// monitor_id entegrasyon monitörü; data = incoming.Alert.Data JSON'u.
const IncidentIncoming = "incoming"

// OpenIncomingIncidentTx gelen uyarı olayı açar ve başlangıç kaydını yazar.
func OpenIncomingIncidentTx(ctx context.Context, tx *Tx, monitorID, t int64, cause, data string) (int64, error) {
	id, err := insertID(ctx, tx, "INSERT INTO incidents (kind, monitor_id, started_at, cause, data) VALUES (?, ?, ?, ?, ?)",
		IncidentIncoming, monitorID, t, cause, data)
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx,
		"INSERT INTO incident_events (incident_id, time, kind, location, message, data) VALUES (?, ?, ?, '', ?, ?)",
		id, t, EventDown, cause, data)
	return id, err
}

// ResolveIncomingIncidentTx açık gelen uyarı olayını t anında kapatır ve
// çözülme kaydını yazar. Olay açık değilse (silinmiş/kapanmış) closed false.
// msg çözülme kaydının iletisi (boş olabilir).
func ResolveIncomingIncidentTx(ctx context.Context, tx *Tx, id, t int64, msg string) (started int64, closed bool, err error) {
	err = tx.QueryRowContext(ctx, "SELECT started_at FROM incidents WHERE id = ? AND kind = ? AND resolved_at IS NULL",
		id, IncidentIncoming).Scan(&started)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if t < started {
		t = started
	}
	if _, err = tx.ExecContext(ctx, "UPDATE incidents SET resolved_at = ? WHERE id = ?", t, id); err != nil {
		return 0, false, err
	}
	_, err = tx.ExecContext(ctx,
		"INSERT INTO incident_events (incident_id, time, kind, location, message, data) VALUES (?, ?, ?, '', ?, ?)",
		id, t, EventUp, msg, `{"downtime":`+strconv.FormatInt(t-started, 10)+`}`)
	return started, err == nil, err
}

// OpenIncomingSeveritiesTx açık uyarıların şiddetleri (monitör durumu, D3).
func OpenIncomingSeveritiesTx(ctx context.Context, tx *Tx, monitorID int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT severity FROM incoming_alerts WHERE monitor_id = ? AND status = ?",
		monitorID, IncomingFiring)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// IncomingQuotaFP kota doldu bilgi olayının ayrılmış parmak izi (D9). Gerçek
// parmak izleri onaltılık olduğundan çakışmaz.
const IncomingQuotaFP = "bekci:kota"

// IncomingIncidentDataTx açık gelen uyarı olayının data JSON'u (D2 değişiklik
// karşılaştırması). Olay açık değilse ErrNotFound.
func IncomingIncidentDataTx(ctx context.Context, tx *Tx, id int64) (string, error) {
	var data string
	err := tx.QueryRowContext(ctx, "SELECT data FROM incidents WHERE id = ? AND kind = ? AND resolved_at IS NULL",
		id, IncidentIncoming).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return data, err
}

// UpdateIncomingIncidentTx açık olayın data'sını günceller (boşsa dokunmaz) ve
// işlem geçmişine kayıt ekler; kayıt sınırına (MaxIncidentEvents) ulaşılmışsa
// yalnız data güncellenir.
func UpdateIncomingIncidentTx(ctx context.Context, tx *Tx, id int64, data string, ev IncidentEvent) error {
	if data != "" {
		if _, err := tx.ExecContext(ctx, "UPDATE incidents SET data = ? WHERE id = ?", data, id); err != nil {
			return err
		}
	}
	return AddIncidentEventTx(ctx, tx, id, ev)
}

// AddIncidentEventTx işlem içinde tek kayıt ekler (MaxIncidentEvents sınırıyla).
func AddIncidentEventTx(ctx context.Context, tx *Tx, id int64, ev IncidentEvent) error {
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM incident_events WHERE incident_id = ?", id).Scan(&n); err != nil {
		return err
	}
	if n >= MaxIncidentEvents-1 {
		return nil
	}
	data := ""
	if len(ev.Data) > 0 && string(ev.Data) != "null" {
		data = string(ev.Data)
	}
	_, err := tx.ExecContext(ctx,
		"INSERT INTO incident_events (incident_id, time, kind, location, message, data) VALUES (?, ?, ?, ?, ?, ?)",
		id, ev.Time, ev.Kind, ev.Location, ev.Message, data)
	return err
}

// IncidentHasEventTx olayın işlem geçmişinde verilen türde kayıt var mı
// (bağımlılık nedeniyle bastırılmış uyarının düzelme bildirimi de gitmez).
func IncidentHasEventTx(ctx context.Context, tx *Tx, id int64, kind string) (bool, error) {
	var n int
	err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM incident_events WHERE incident_id = ? AND kind = ?", id, kind).Scan(&n)
	return n > 0, err
}
