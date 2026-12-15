package store

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestIncomingTokenAndAlerts(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	m := newMonitor(t, s, "am")

	if _, err := s.RotateIncomingToken(ctx, 999999, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("olmayan monitör: %v", err)
	}
	tok, err := s.RotateIncomingToken(ctx, m.ID, 100)
	if err != nil || !strings.HasPrefix(tok, IncomingTokenPrefix) || len(tok) != len(IncomingTokenPrefix)+32 {
		t.Fatalf("belirteç: %q %v", tok, err)
	}
	if id, err := s.ResolveIncomingToken(ctx, tok, 200); err != nil || id != m.ID {
		t.Fatalf("çöz: %d %v", id, err)
	}
	if in, err := s.IncomingToken(ctx, m.ID); err != nil || in.CreatedAt != 100 || in.LastUsedAt != 200 {
		t.Fatalf("bilgi: %+v %v", in, err)
	}
	// Dakika dolmadan son kullanım yazılmaz.
	s.ResolveIncomingToken(ctx, tok, 230)
	if in, _ := s.IncomingToken(ctx, m.ID); in.LastUsedAt != 200 {
		t.Fatalf("son kullanım erken yazıldı: %+v", in)
	}
	for _, bad := range []string{"", "upk_x", IncomingTokenPrefix + "yok", tok + "x"} {
		if _, err := s.ResolveIncomingToken(ctx, bad, 300); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	tok2, err := s.RotateIncomingToken(ctx, m.ID, 400)
	if err != nil || tok2 == tok {
		t.Fatalf("yenile: %v", err)
	}
	if _, err := s.ResolveIncomingToken(ctx, tok, 500); !errors.Is(err, ErrNotFound) {
		t.Fatalf("eski belirteç geçerli kaldı: %v", err)
	}
	if in, _ := s.IncomingToken(ctx, m.ID); in.CreatedAt != 400 || in.LastUsedAt != 0 {
		t.Fatalf("yenilemede bilgi: %+v", in)
	}

	// Uyarı kayıtları.
	err = s.OpenIncident(ctx, m.ID, 5, "test")
	if err != nil {
		t.Fatal(err)
	}
	inc, err := s.OpenIncidentID(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	err = s.IncomingTx(ctx, func(tx *Tx) error {
		if _, err := IncomingAlertTx(ctx, tx, m.ID, "fp1"); !errors.Is(err, ErrNotFound) {
			t.Errorf("olmayan kayıt: %v", err)
		}
		if err := UpsertIncomingAlertTx(ctx, tx, IncomingAlert{MonitorID: m.ID, Fingerprint: "fp1", IncidentID: inc,
			Status: IncomingFiring, Severity: "critical", FirstSeen: 10, LastSeen: 10}, true); err != nil {
			return err
		}
		if err := UpsertIncomingAlertTx(ctx, tx, IncomingAlert{MonitorID: m.ID, Fingerprint: "fp2",
			Status: IncomingFiring, Severity: "warning", FirstSeen: 20, LastSeen: 20}, true); err != nil {
			return err
		}
		// Tekrar firing: first_seen korunur.
		if err := UpsertIncomingAlertTx(ctx, tx, IncomingAlert{MonitorID: m.ID, Fingerprint: "fp1", IncidentID: inc,
			Status: IncomingFiring, Severity: "critical", FirstSeen: 50, LastSeen: 50}, false); err != nil {
			return err
		}
		if err := UpsertIncomingAlertTx(ctx, tx, IncomingAlert{MonitorID: m.ID, Fingerprint: "x", Status: "acik"}, true); err == nil {
			t.Error("geçersiz durum kabul edildi")
		}
		n, err := CountOpenIncomingAlertsTx(ctx, tx, m.ID)
		if n != 2 {
			t.Errorf("açık sayı: %d %v", n, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	open, err := s.OpenIncomingAlerts(ctx, m.ID)
	if err != nil || len(open) != 2 || open[0].Fingerprint != "fp1" || open[0].FirstSeen != 10 || open[0].LastSeen != 50 || open[0].IncidentID != inc {
		t.Fatalf("açık liste: %+v %v", open, err)
	}
	// Çözülme + yeniden firing (first_seen sıfırlanır).
	s.IncomingTx(ctx, func(tx *Tx) error {
		UpsertIncomingAlertTx(ctx, tx, IncomingAlert{MonitorID: m.ID, Fingerprint: "fp2", Status: IncomingResolved, Severity: "warning", LastSeen: 60}, false)
		a, err := IncomingAlertTx(ctx, tx, m.ID, "fp2")
		if err != nil || a.Status != IncomingResolved || a.FirstSeen != 20 {
			t.Errorf("çözülen: %+v %v", a, err)
		}
		return nil
	})
	if open, _ := s.OpenIncomingAlerts(ctx, m.ID); len(open) != 1 {
		t.Fatalf("çözülme sonrası: %+v", open)
	}
	// Olay silinince bağ NULL olur.
	if _, err := s.db.ExecContext(ctx, "DELETE FROM incidents WHERE id = ?", inc); err != nil {
		t.Fatal(err)
	}
	if open, _ := s.OpenIncomingAlerts(ctx, m.ID); len(open) != 1 || open[0].IncidentID != 0 {
		t.Fatalf("olay silinince: %+v", open)
	}
	// Temizlik yalnız eski çözülmüşleri siler.
	if n, err := s.DeleteResolvedIncomingAlertsBefore(ctx, 1000); err != nil || n != 1 {
		t.Fatalf("temizlik: %d %v", n, err)
	}
	if open, _ := s.OpenIncomingAlerts(ctx, m.ID); len(open) != 1 {
		t.Fatalf("temizlik açığı sildi: %+v", open)
	}
	// Monitör silinince kayıtlar gider.
	if err := s.DeleteMonitor(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResolveIncomingToken(ctx, tok2, 2000); !errors.Is(err, ErrNotFound) {
		t.Fatalf("monitör silinince belirteç: %v", err)
	}
}
