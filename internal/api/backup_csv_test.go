package api

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestImportExportCSV(t *testing.T) {
	e := setupAdmin(t)
	body := "\ufeffname;type;target;interval;timeout;tags;active;description\n" +
		"Site;http;http://127.0.0.1:1/;120;;\"ekip=web;ortam\";true;Ana site\n" +
		"Port;tcp;127.0.0.1:1;60;5;;false;\n" +
		"Cron;push;;300;;;;\n" +
		"Kötü;sftp;x;60;;;;\n" +
		"Portsuz;tcp;127.0.0.1;60;;;;\n" +
		";http;http://x/;60;;;;\n" +
		"'=Formül;ping;127.0.0.1;60;;;;\n"
	code, data, _ := e.send("POST", "/api/import/csv?dry_run=1", "text/csv", strings.NewReader(body))
	var sum importSummary
	json.Unmarshal(data, &sum)
	if code != 200 || !sum.DryRun || sum.Created.Monitors != 4 || sum.Skipped.Monitors != 3 || len(e.monitors()) != 0 {
		t.Fatalf("deneme: %d %s", code, data)
	}
	code, data, _ = e.send("POST", "/api/import/csv", "text/csv", strings.NewReader(body))
	sum = importSummary{}
	json.Unmarshal(data, &sum)
	if code != 200 || sum.Source != "csv" || sum.Created.Monitors != 4 {
		t.Fatalf("içe aktarma: %d %s", code, data)
	}
	mons := e.monitors()
	if !mons["Site"].Active || len(mons["Site"].Tags) != 2 || mons["Port"].Active || mons["Port"].Timeout != 5 || mons["Cron"].PushToken == "" {
		t.Fatalf("monitörler: %+v", mons)
	}
	if _, ok := mons["=Formül"]; !ok {
		t.Fatalf("kaçışlı ad geri çözülmedi: %+v", mons)
	}

	code, data, _ = e.send("GET", "/api/export/monitors.csv", "", nil)
	out := string(data)
	if code != 200 || !strings.HasPrefix(out, "\ufeffname,type,target,interval") ||
		!strings.Contains(out, "Site,http,http://127.0.0.1:1/,120,") || !strings.Contains(out, "ekip=web;ortam") ||
		!strings.Contains(out, "Port,tcp,127.0.0.1:1,60,5,,false,") || !strings.Contains(out, "'=Formül") {
		t.Fatalf("dışa aktarma: %d %s", code, out)
	}
	// Dışa aktarılan dosya yeniden içe aktarılınca hepsi "zaten var".
	code, data, _ = e.send("POST", "/api/import/csv?dry_run=1", "text/csv", strings.NewReader(out))
	sum = importSummary{}
	json.Unmarshal(data, &sum)
	if code != 200 || sum.Created.Monitors != 0 || sum.Existing.Monitors != 4 {
		t.Fatalf("yeniden: %d %s", code, data)
	}
	code, _, _ = e.send("POST", "/api/import/csv", "text/csv", strings.NewReader("ad,tür\nx,y\n"))
	if code != 400 {
		t.Fatalf("başlıksız: %d", code)
	}
}
