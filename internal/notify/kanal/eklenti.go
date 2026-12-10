package kanal

// extTitles eklenti (Pro) olay türlerinin başlık üreticileri. Kanal seçimi
// store'a bağlı olduğu için notify.RegisterKind'da kalır; burada yalnız başlık.
var extTitles = map[string]func(Event) string{}

// RegisterKindTitle eklenti olay türünün başlığını kaydeder (notify.RegisterKind
// çağırır; init içinde).
func RegisterKindTitle(kind string, title func(Event) string) {
	if title != nil {
		extTitles[kind] = title
	}
}

// OptInEvents yalnızca kanal açıkça seçtiyse giden olay türleri (store.OptInEvents
// ile aynı olmalı; notify.TestOptInEventsMatchStore denetler).
var OptInEvents = map[string]bool{"acked": true}
