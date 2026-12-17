package metrics

import (
	"os"
	"testing"
)

func TestParseMdstat(t *testing.T) {
	b, err := os.ReadFile("testdata/mdstat/karisik.txt")
	if err != nil {
		t.Fatal(err)
	}
	got := parseMdstat(string(b))
	want := []RaidArray{
		{Name: "md0", Kind: "md", State: RaidOK, Detail: "raid1 [2/2] [UU]"},
		{Name: "md1", Kind: "md", State: RaidDegraded, Detail: "raid1 [2/1] [U_]"},
		{Name: "md2", Kind: "md", State: RaidRecovering, Detail: "raid5 [4/3] [UUU_] recovery 12.6%"},
		{Name: "md3", Kind: "md", State: RaidResync, Detail: "raid1 [2/2] [UU] resync 47.3%"},
		{Name: "md4", Kind: "md", State: RaidOK, Detail: "raid0"},
		{Name: "md5", Kind: "md", State: RaidFailed, Detail: "inactive"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v want %+v", i, got[i], want[i])
		}
	}
	if n := parseMdstat("Personalities : \nunused devices: <none>\n"); len(n) != 0 {
		t.Fatalf("boş: %+v", n)
	}
	if !got[1].Bad() || !got[2].Bad() || got[3].Bad() || got[0].Bad() || !got[5].Bad() {
		t.Fatal("Bad yanlış")
	}
}

func TestParseZpool(t *testing.T) {
	got := parseZpool("rpool\tONLINE\ndata\tDEGRADED\nyedek\tFAULTED\n\n")
	if len(got) != 3 || got[0].State != RaidOK || got[1].State != RaidDegraded || got[2].State != RaidFailed || got[1].Detail != "DEGRADED" {
		t.Fatalf("%+v", got)
	}
}

func TestSanitizeRaid(t *testing.T) {
	r := make([]RaidArray, MaxRaid+3)
	for i := range r {
		r[i] = RaidArray{Name: " md0 ", Kind: "md", State: "tuhaf"}
	}
	r[0].Name = " "
	s := Sample{Stats: &Stats{Raid: &r}}
	s.Sanitize()
	got := *s.Stats.Raid
	if len(got) != MaxRaid-1 || got[0].Name != "md0" || got[0].State != RaidFailed {
		t.Fatalf("%d %+v", len(got), got[0])
	}
}
