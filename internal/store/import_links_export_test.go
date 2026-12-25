package store

// ReplaceLinkTables değiştir modunda satırı geri yazılan tablolar (test için).
func ReplaceLinkTables() map[string]bool {
	out := map[string]bool{}
	for _, l := range replaceLinks {
		out[l.Table] = true
	}
	return out
}
