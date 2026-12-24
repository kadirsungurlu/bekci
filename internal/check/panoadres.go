package check

import (
	"net/url"
	"slices"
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

// panoKoku yolu değişken pano adresleri içindir (/endpoints/<ad>, /settings/general):
// yolda verilen bölümlerden biri geçiyorsa adres o bölümün önünde kesilir, sorgu
// ve "#..." düşer. Bölüm yoksa yalnız "#..." ve sondaki eğik çizgi atılır.
func panoKoku(raw string, segs ...string) string {
	s, _, _ := strings.Cut(strings.TrimSpace(raw), "#")
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		head, _, _ := strings.Cut(s, "?")
		base := strings.TrimSuffix(head, u.EscapedPath())
		parts := strings.Split(u.EscapedPath(), "/")
		for i, p := range parts {
			if p != "" && slices.Contains(segs, strings.ToLower(p)) {
				return strings.TrimRight(base+strings.Join(parts[:i], "/"), "/")
			}
		}
	}
	return strings.TrimRight(s, "/")
}
