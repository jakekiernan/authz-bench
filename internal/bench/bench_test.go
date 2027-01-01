package bench

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jakekiernan/authz-bench/internal/domains"
)

func TestQuickBench(t *testing.T) {
	rep, err := Run(context.Background(), Config{
		Seed:      1,
		Size:      domains.DemoSize(),
		PolicyDir: filepath.Join("..", "..", "policies"),
		Quick:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Results) != 9 {
		t.Fatalf("got %d results, want 9", len(rep.Results))
	}
}
