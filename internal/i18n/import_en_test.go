package i18n

import "testing"

// ÜRÜN-82: içe aktarma uçlarının (api/importer.go, backup.go, backup_csv.go,
// internal/backup) kullanıcıya dönen iletileri EN arayüzde İngilizce görünür.
// Beklenen boşsa yalnız çevrildiği denetlenir.
func TestImportErrorsEN(t *testing.T) {
	cases := map[string]string{
		"Bu dosya bir Bekci yedeği değil; Uptime Kuma yedeği için “Uptime Kuma'dan içe aktar”ı kullanın": "",
		"Dosya çok büyük (en fazla 20 MB)":                       "",
		"Better Stack hatası: API belirteci geçersiz":            "Better Stack error: Invalid API token",
		"Healthchecks hatası: yanıt çözülemedi":                  "Healthchecks error: couldn't parse the response",
		"Better Stack hatası: HTTP 500":                          "",
		"Geçerli bir Better Stack API belirteci girin":           "Enter a valid Better Stack API token",
		"Geçerli bir Healthchecks adresi girin (https://...)":    "Enter a valid Healthchecks URL (https://...)",
		"Zamanlama bu uygulamada çözülemedi: */5 * * * *":        "The schedule couldn't be parsed by this app: */5 * * * *",
		"Beklenen aralık 30 sn → 60 sn":                          "Expected interval 30 s → 60 s",
		"Kontrol noktası bulunamadı: ist; bu konum(lar) atlandı": "Check location not found: ist; these location(s) were skipped",
		"3 geçersiz abone atlandı":                               "3 invalid subscribers skipped",
		"Yedek şifresi en az 8 karakter olmalı":                  "",
		"Başka bir içe aktarma sürüyor; bitmesini bekleyin":      "",
		"CSV'de en fazla 1000 satır olabilir":                    "The CSV can have at most 1000 rows",
	}
	for tr, want := range cases {
		got := Error(EN, tr)
		if got == tr {
			t.Errorf("çevrilmedi: %q", tr)
			continue
		}
		if want != "" && got != want {
			t.Errorf("%q -> %q, beklenen %q", tr, got, want)
		}
	}
}
