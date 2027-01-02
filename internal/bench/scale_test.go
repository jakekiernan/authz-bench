package bench

import (
	"context"
	"path/filepath"
	"testing"
)

func TestScaleCI(t *testing.T) {
	rep, err := RunScale(context.Background(), ScaleConfig{
		Seed:      1,
		PolicyDir: filepath.Join("..", "..", "policies"),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := len(CIScaleTargets()) * 4
	if len(rep.Points) != want {
		t.Fatalf("got %d points, want %d", len(rep.Points), want)
	}
	for _, p := range rep.Points {
		if p.Tuples == 0 || p.N == 0 {
			t.Fatalf("empty point %+v", p)
		}
	}
}
