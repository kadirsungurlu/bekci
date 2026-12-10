package mesh

import "testing"

// 446: ajanın yüklediği bozuk yorum metne dökülürken paniğe düşmez.
func TestFindingTextMalformed(t *testing.T) {
	for _, k := range []string{KindNode, KindOneWay, KindLink, KindInsufficient} {
		if got := FindingText("tr", Finding{Kind: k}, Names{}); got != k {
			t.Fatalf("%s: %q", k, got)
		}
	}
}
