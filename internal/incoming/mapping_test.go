package incoming

import "testing"

func TestParseMappedSingle(t *testing.T) {
	// Zabbix benzeri tek nesne.
	body := `{"event":{"id":"4711","value":"1","severity":"High"},"trigger":{"name":"CPU yüksek","description":"web1"},"host":"web1","url":"https://zbx.local/e/4711"}`
	m := Mapping{Status: "event.value", Resolved: []string{"0"}, Title: "trigger.name", Message: "trigger.description",
		Fingerprint: "event.id", Severity: "event.severity", URL: "url"}
	p, err := ParseMapped([]byte(body), m)
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != SourceCustom || len(p.Alerts) != 1 {
		t.Fatalf("payload %+v", p)
	}
	a := p.Alerts[0]
	if a.Status != StatusFiring || a.Title != "CPU yüksek" || a.Message != "web1" || a.Fingerprint != "4711" ||
		a.Severity != "high" || a.GeneratorURL != "https://zbx.local/e/4711" {
		t.Fatalf("alert %+v", a)
	}
	if a.Labels["host"] != "web1" || a.Labels["event.id"] != "4711" || a.Labels["alertname"] != "CPU yüksek" {
		t.Fatalf("labels %v", a.Labels)
	}
	resolved := `{"event":{"id":"4711","value":"0"},"trigger":{"name":"CPU yüksek"}}`
	p, err = ParseMapped([]byte(resolved), m)
	if err != nil || p.Alerts[0].Status != StatusResolved || p.Alerts[0].Fingerprint != "4711" {
		t.Fatalf("resolved %+v %v", p, err)
	}
}

func TestParseMappedArrayAndDefaults(t *testing.T) {
	body := `{"data":{"items":[{"title":"A","state":"Triggered"},{"title":"B","state":"RESOLVED"},{"title":"A","n":3}]}}`
	p, err := ParseMapped([]byte(body), Mapping{Alerts: "data.items", Status: "state", Title: "title"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Alerts) != 3 || p.Alerts[0].Status != StatusFiring || p.Alerts[1].Status != StatusResolved {
		t.Fatalf("%+v", p.Alerts)
	}
	// Parmak izi yolu yok: aynı başlık aynı iz, farklı başlık farklı.
	if p.Alerts[0].Fingerprint != p.Alerts[2].Fingerprint || p.Alerts[0].Fingerprint == p.Alerts[1].Fingerprint {
		t.Fatal("başlıktan parmak izi kararsız")
	}
	if p.Alerts[0].Severity != DefaultSev || p.Alerts[2].Labels["n"] != "3" {
		t.Fatalf("%+v", p.Alerts[2])
	}
	// Kök dizi, başlık yok.
	p, err = ParseMapped([]byte(`[{"x":1}]`), Mapping{Status: "s"})
	if err != nil || p.Alerts[0].Title != DefaultTitle {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestParseMappedErrors(t *testing.T) {
	m := Mapping{Alerts: "items", Title: "t"}
	for _, b := range []string{``, `{`, `{"other":[]}`, `{"items":[]}`, `{"items":["x"]}`} {
		if _, err := ParseMapped([]byte(b), m); err == nil {
			t.Fatalf("hata beklenirdi: %q", b)
		}
	}
	for p, ok := range map[string]bool{"": true, "a.b.0": true, "a..b": false, ".a": false, "a b": false} {
		if ValidPath(p) != ok {
			t.Fatalf("ValidPath(%q)", p)
		}
	}
}
