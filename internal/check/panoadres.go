package check

import (
	"net/url"
	"strings"
)

// panoAdresi tarayıcıdan kopyalanan pano adresini servisin kök adresine indirir:
// "#..." parçası atılır, yol verilen sayfa soneklerinden biriyle bitiyorsa sonek
// (ve o sayfanın sorgusu) düşer. Bilinen bir sayfa değilse sorgu korunur ki
// Normalize reddedebilsin. Çözülemeyen adres olduğu gibi döner.
func panoAdresi(raw string, pages ...string) string {
	s, _, _ := strings.Cut(strings.TrimSpace(raw), "#")
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return strings.TrimRight(s, "/")
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	for _, p := range pages {
		if strings.HasSuffix(path, p) {
			head, _, _ := strings.Cut(s, "?")
			head = strings.TrimSuffix(strings.TrimRight(head, "/"), p)
			return strings.TrimRight(head, "/")
		}
	}
	return strings.TrimRight(s, "/")
}
