package check

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Metadata adresine HTTP izleyici bağlantı anında engellenir.
func TestHTTPBlocksMetadata(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"url": "http://169.254.169.254/latest/meta-data/", "timeout": 2})
	r := httpChecker{}.Check(context.Background(), raw)
	if r.Up || !strings.Contains(r.Message, "blocked") {
		t.Fatalf("want blocked down, got up=%v msg=%q", r.Up, r.Message)
	}
}
