package stats

import "testing"

func TestSplitDSNPassword(t *testing.T) {
	cases := []struct{ in, dsn, pw string }{
		{"postgres://u:gizli@db:5432/uptime?sslmode=disable", "postgres://u@db:5432/uptime?sslmode=disable", "gizli"},
		{"postgresql://u@db/uptime?password=p%40s&sslmode=disable", "postgresql://u@db/uptime?sslmode=disable", "p@s"},
		{"postgres://db/uptime", "postgres://db/uptime", ""},
		{"host=db user=u password=gizli dbname=uptime", "host=db user=u dbname=uptime", "gizli"},
		{`host=db password='a b\'c' dbname=x`, "host=db dbname=x", "a b'c"},
		{"host=db dbname=x", "host=db dbname=x", ""},
	}
	for _, c := range cases {
		dsn, pw := splitDSNPassword(c.in)
		if dsn != c.dsn || pw != c.pw {
			t.Errorf("%q -> (%q, %q), beklenen (%q, %q)", c.in, dsn, pw, c.dsn, c.pw)
		}
	}
}
