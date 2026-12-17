package i18n

// Aylık uptime özeti e-postası (ÜRÜN-39).
func init() {
	for k, v := range map[string]Msg{
		"mail.monthly.subject":   {"%s: %s uptime özeti", "%s: %s uptime summary"},
		"mail.monthly.status":    {"Aylık özet", "Monthly summary"},
		"mail.monthly.heading":   {"%s uptime özeti", "%s uptime summary"},
		"mail.monthly.overall":   {"Genel uptime: %s (%d izleyici)", "Overall uptime: %s (%d monitors)"},
		"mail.monthly.incidents": {"Kesinti: %d olay, toplam %s", "Outages: %d incidents, %s in total"},
		"mail.monthly.clean":     {"Bu ay hiç kesinti olmadı.", "No outages this month."},
		"mail.monthly.worst":     {"En düşük uptime", "Lowest uptime"},
		"mail.monthly.nodata":    {"Bu dönemde veri yok.", "No data for this period."},
		"mail.monthly.off":       {"Bu e-postayı Ayarlar > Genel > Aylık uptime özeti seçeneğinden kapatabilirsiniz.", "You can turn this email off in Settings > General > Monthly uptime summary."},
		"mail.monthly.open":      {"Paneli aç", "Open dashboard"},
		"mail.weekly.status":     {"Haftalık özet", "Weekly summary"},
		"mail.weekly.clean":      {"Bu hafta hiç kesinti olmadı.", "No outages this week."},
		"mail.weekly.off":        {"Bu e-postayı Ayarlar > Genel > Haftalık uptime özeti seçeneğinden kapatabilirsiniz.", "You can turn this email off in Settings > General > Weekly uptime summary."},
		"mail.monthly.row":       {"%s, %d kesinti, %s", "%s, %d outages, %s"},
	} {
		messages[k] = v
	}
}
