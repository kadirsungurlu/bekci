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
