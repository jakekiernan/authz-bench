package consistency

import (
	"context"
	"testing"
)

func TestNewEnemyClosedByZookie(t *testing.T) {
	got, err := Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !got.StaleAllows {
		t.Fatal("stale snapshot denied; scenario is not new-enemy")
	}
	if !got.FreshDenies {
		t.Fatal("content zookie allowed")
	}
}
