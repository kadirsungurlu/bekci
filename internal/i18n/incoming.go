package i18n

// Gelen uyarı (ÜRÜN-19, Alertmanager/Grafana webhook) metinleri.
func init() {
	for k, v := range map[string]Msg{
		"notify.incoming.title":          {"%s: %s", "%s: %s"},
		"notify.incoming_resolved.title": {"%s: %s düzeldi", "%s: %s resolved"},
		"notify.field.severity":          {"Şiddet", "Severity"},
		"notify.field.description":       {"Açıklama", "Description"},
	} {
		messages[k] = v
	}
}
