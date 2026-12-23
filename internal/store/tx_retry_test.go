package store

import (
	"context"
	"testing"
)

// Kilitlenmenin kurbanı olan işlem txRetry ile baştan çalışır ve başarır
// (CI 51395911101: SaveServerSample Timescale arka plan işiyle 40P01 aldı).
func TestTxRetryDeadlock(t *testing.T) {
	s := openTest(t)
	if !s.postgres {
		t.Skip("yalnız PostgreSQL")
	}
	ctx := context.Background()
	if _, err := s.db.db.ExecContext(ctx, `CREATE TABLE kilit_deneme (id INT PRIMARY KEY, v INT);
		INSERT INTO kilit_deneme VALUES (1, 0), (2, 0)`); err != nil {
		t.Fatal(err)
	}
	// Karşı taraf: satır 2'yi tutar, bizim satır 1'i almamızı bekler, sonra
	// satır 1'i ister: kilitlenme. Kurban kısa deadlock_timeout'lu taraf
	// (denetimi önce o yapar): biz.
	other, err := s.db.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	if _, err := other.ExecContext(ctx, "SET LOCAL deadlock_timeout = '10s'; UPDATE kilit_deneme SET v = v + 1 WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	locked := make(chan struct{})
	otherDone := make(chan error, 1)
	go func() {
		<-locked
		_, err := other.ExecContext(ctx, "UPDATE kilit_deneme SET v = v + 1 WHERE id = 1")
		if err == nil {
			err = other.Commit()
		}
		otherDone <- err
	}()
	runs := 0
	err = s.txRetry(ctx, func(tx *Tx) error {
		runs++
		if _, err := tx.ExecContext(ctx, "SET LOCAL deadlock_timeout = '50ms'"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE kilit_deneme SET v = v + 10 WHERE id = 1"); err != nil {
			return err
		}
		if runs == 1 {
			close(locked)
		}
		_, err := tx.ExecContext(ctx, "UPDATE kilit_deneme SET v = v + 10 WHERE id = 2")
		return err
	})
	oerr := <-otherDone
	if err != nil {
		t.Fatalf("txRetry başarmalı: %v (karşı taraf: %v)", err, oerr)
	}
	if oerr != nil || runs != 2 {
		t.Fatalf("kurban biz olup bir kez yeniden denemeliydik: runs=%d karşı taraf=%v", runs, oerr)
	}
	var v1 int
	if err := s.db.db.QueryRowContext(ctx, "SELECT v FROM kilit_deneme WHERE id = 1").Scan(&v1); err != nil {
		t.Fatal(err)
	}
	if v1 != 11 {
		t.Fatalf("satır 1 = %d, bizim güncelleme bir kez uygulanmalı", v1)
	}
}
