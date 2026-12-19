package check

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

func TestCeleryGercek(t *testing.T) {
	for _, cfg := range []string{os.Getenv("C1"), os.Getenv("C2"), os.Getenv("C3")} {
		if cfg == "" {
			continue
		}
		raw, err := celeryChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s => %+v", cfg, celeryChecker{}.Check(context.Background(), raw))
	}
}
