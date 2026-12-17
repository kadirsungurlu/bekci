package metrics

import "testing"

func TestClockState(t *testing.T) {
	cases := []struct {
		state  int
		status int32
		maxerr int64
		unsync bool
		errMs  float64
	}{
		{0, 0x2001, 12500, false, 12.5}, // TIME_OK, PLL + NANO
		{timeError, 0, 16000000, true, 16000},
		{0, staUnsync, 300000, true, 300},
		{0, 0, -5, false, 0},
	}
	for _, c := range cases {
		u, e, err := clockState(c.state, c.status, c.maxerr)
		if err != nil || u != c.unsync || e != c.errMs {
			t.Errorf("clockState(%d,%#x,%d) = %v %v %v", c.state, c.status, c.maxerr, u, e, err)
		}
	}
}

func TestSanitizeClockErr(t *testing.T) {
	v := -3.0
	s := Sample{Stats: &Stats{ClockErrMs: &v}}
	s.Sanitize()
	if *s.Stats.ClockErrMs != 0 {
		t.Fatalf("negatif hata 0 olmalı: %v", *s.Stats.ClockErrMs)
	}
}

func TestW32tmClock(t *testing.T) {
	synced := "Leap Indicator: 0(no warning)\r\nStratum: 4 (secondary reference - syncd by (S)NTP)\r\nPrecision: -23 (119.209ns per tick)\r\nRoot Delay: 0.0312500s\r\nRoot Dispersion: 0.0200000s\r\nReferenceId: 0x14650E3A (source IP:  20.101.57.9)\r\nLast Successful Sync Time: 12/17/2026 8:20:15 PM\r\nSource: time.windows.com,0x9\r\nPoll Interval: 10 (1024s)\r\n"
	german := "Sprungindikator: 0(keine Warnung)\nStratum: 3 (Sekundärreferenz - synchr. über (S)NTP)\nGenauigkeit: -23 (119.209ns pro Tick)\nStammverzögerung: 0,0625000s\nStammabweichung: 7,7500000s\nReferenz-ID: 0x0A000001 (Quell-IP:  10.0.0.1)\nLetzte erfolgr. Synchronisierungszeit: 17.12.2026 20:20:15\nQuelle: dc01.example.local\nAbrufintervall: 10 (1024s)\n"
	cmos := "Leap Indicator: 3(not synchronized)\nStratum: 0 (unspecified)\nPrecision: -23 (119.209ns per tick)\nRoot Delay: 0.0000000s\nRoot Dispersion: 0.0000000s\nReferenceId: 0x00000000 (unspecified)\nLast Successful Sync Time: unspecified\nSource: Local CMOS Clock\nPoll Interval: 6 (64s)\n"
	cases := []struct {
		in     string
		unsync bool
		errMs  float64
		bad    bool
	}{
		{synced, false, 35.625, false},
		{german, false, 7781.25, false},
		{cmos, true, 16000, false},
		{"The following error occurred: The service has not been started. (0x80070426)", false, 0, true},
		{"", false, 0, true},
	}
	for i, c := range cases {
		u, e, err := w32tmClock(c.in)
		if (err != nil) != c.bad || u != c.unsync || e != c.errMs {
			t.Errorf("%d: w32tmClock = %v %v %v", i, u, e, err)
		}
	}
}
