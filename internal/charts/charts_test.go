package charts

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteAllFromCheckedInReport(t *testing.T) {
	report := filepath.Join("..", "..", "results", "bench.json")
	if _, err := os.Stat(report); err != nil {
		t.Skip("no results/bench.json")
	}
	dir := t.TempDir()
	if err := WriteAll(report, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "latency_p50.svg")); err != nil {
		t.Fatal(err)
	}
}
