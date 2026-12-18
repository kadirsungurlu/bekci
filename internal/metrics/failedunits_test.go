package metrics

import (
	"slices"
	"testing"
)

func TestParseFailedUnits(t *testing.T) {
	out := "● nginx.service loaded failed failed A high performance web server\n" +
		"backup.timer   loaded failed failed Nightly backup\n" +
		"* mnt-data.mount loaded failed failed /mnt/data\n" +
		"nginx.service loaded failed failed tekrar\n" +
		"\n0 loaded units listed.\n"
	got := parseFailedUnits(out)
	want := []string{"backup.timer", "mnt-data.mount", "nginx.service"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := parseFailedUnits(""); got == nil || len(got) != 0 {
		t.Fatalf("boş çıktı boş dizi olmalı: %#v", got)
	}
}

func TestSanitizeFailedUnits(t *testing.T) {
	u := make([]string, MaxFailedUnits+5)
	for i := range u {
		u[i] = " a.service "
	}
	u[0] = "  "
	s := Sample{Stats: &Stats{FailedUnits: &u}}
	s.Sanitize()
	if n := len(*s.Stats.FailedUnits); n != MaxFailedUnits-1 {
		t.Fatalf("len %d", n)
	}
	if (*s.Stats.FailedUnits)[0] != "a.service" {
		t.Fatalf("kırpılmadı: %q", (*s.Stats.FailedUnits)[0])
	}
}

func TestWinStoppedAuto(t *testing.T) {
	in := []winSvc{
		{Name: "MSSQL$SQLEXPRESS", Stopped: true, Auto: true},
		{Name: "W3SVC", Stopped: true, Auto: true},
		{Name: "W3SVC", Stopped: true, Auto: true},               // tekrar
		{Name: "Spooler", Stopped: false, Auto: true},            // çalışıyor
		{Name: "wuauserv", Stopped: true, Auto: false},           // elle
		{Name: "BITS", Stopped: true, Auto: true, Trigger: true}, // tetiklemeli
		{Name: "gupdate", Stopped: true, Auto: true},             // kendiliğinden durur
		{Name: "GoogleUpdaterService140.0", Stopped: true, Auto: true},
		{Name: "", Stopped: true, Auto: true},
	}
	got := winStoppedAuto(in)
	want := []string{"MSSQL$SQLEXPRESS", "W3SVC"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := winStoppedAuto(nil); got == nil || len(got) != 0 {
		t.Fatalf("boş giriş boş dizi olmalı: %#v", got)
	}
}
