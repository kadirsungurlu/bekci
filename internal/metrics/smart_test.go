package metrics

import "testing"

func TestParseSmartScan(t *testing.T) {
	devs, err := parseSmartScan([]byte(`{"devices":[
		{"name":"/dev/sda","type":"sat"},
		{"name":"/dev/nvme0","type":"nvme"},
		{"name":"/dev/bus/0","type":"megaraid,0"},
		{"name":"/dev/bus/0","type":"sat+megaraid,1"},
		{"name":"/dev/sda","type":"sat"},
		{"name":"bad","type":"x"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"sda", "nvme0", "megaraid0", "megaraid1"}
	if len(devs) != len(want) {
		t.Fatalf("aygıtlar: %+v", devs)
	}
	for i, w := range want {
		if devs[i].Name != w {
			t.Fatalf("%d: %q, beklenen %q", i, devs[i].Name, w)
		}
	}
	if devs[3].Type != "sat+megaraid,1" || devs[3].Path != "/dev/bus/0" {
		t.Fatalf("megaraid: %+v", devs[3])
	}
}

func TestParseSmartReport(t *testing.T) {
	cases := []struct {
		name, json, state, detail string
		ok                         bool
	}{
		{"ata-ok", `{"model_name":"WDC WD40","smart_status":{"passed":true},"temperature":{"current":34},
			"ata_smart_attributes":{"table":[{"id":5,"raw":{"value":0}},{"id":197,"raw":{"value":0}},{"id":198,"raw":{"value":0}}]}}`, SmartOK, "", true},
		{"ata-realloc", `{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":5,"raw":{"value":8}}]}}`, SmartOK, "reallocated 8", true},
		{"ata-pending", `{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":197,"raw":{"value":3}},{"id":198,"raw":{"value":1}}]}}`, SmartWarning, "pending 3, uncorrectable 1", true},
		{"ata-failed", `{"smart_status":{"passed":false},"ata_smart_attributes":{"table":[{"id":197,"raw":{"value":2}}]}}`, SmartFailed, "health FAILED, pending 2", true},
		{"nvme-ok", `{"model_name":"Samsung 980","smart_status":{"passed":true},"temperature":{"current":41},
			"nvme_smart_health_information_log":{"critical_warning":0,"media_errors":0,"percentage_used":3}}`, SmartOK, "", true},
		{"nvme-wear", `{"smart_status":{"passed":true},"nvme_smart_health_information_log":{"critical_warning":4,"media_errors":5,"percentage_used":95}}`, SmartWarning, "critical_warning 0x04, media_errors 5, wear 95%", true},
		{"scsi-defects", `{"scsi_model_name":"ST600","smart_status":{"passed":true},"scsi_grown_defect_list":12}`, SmartOK, "reallocated 12", true},
		{"raw-high-bytes", `{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":5,"raw":{"value":4294967296}}]}}`, SmartOK, "", true},
		{"unreadable", `{"smartctl":{"exit_status":2}}`, "", "", false},
		{"garbage", `nope`, "", "", false},
	}
	for _, c := range cases {
		d, ok := parseSmartReport("sda", []byte(c.json))
		if ok != c.ok {
			t.Fatalf("%s: ok=%v", c.name, ok)
		}
		if !ok {
			continue
		}
		if d.State != c.state || d.Detail != c.detail {
			t.Fatalf("%s: durum %q ayrıntı %q", c.name, d.State, d.Detail)
		}
		if d.Bad() != (c.state != SmartOK) {
			t.Fatalf("%s: Bad", c.name)
		}
	}
	d, _ := parseSmartReport("nvme0", []byte(`{"model_name":" Samsung 980 ","temperature":{"current":41},"smart_status":{"passed":true}}`))
	if d.Model != "Samsung 980" || d.TempC == nil || *d.TempC != 41 {
		t.Fatalf("model/sıcaklık: %+v", d)
	}
}
