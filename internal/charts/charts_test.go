package charts

import (
	"bytes"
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
	checkedIn := filepath.Join("..", "..", "results", "charts")
	for _, name := range []string{
		"latency_p50.svg", "latency_p99.svg", "throughput.svg", "load_ms.svg",
		"scale_depth.svg", "scale_docs.svg",
	} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(checkedIn, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s does not match generator output from results/bench.json", name)
		}
	}
}

func TestWriteScaleFromCheckedInReport(t *testing.T) {
	report := filepath.Join("..", "..", "results", "scale.json")
	if _, err := os.Stat(report); err != nil {
		t.Skip("no results/scale.json")
	}
	dir := t.TempDir()
	if err := WriteScale(report, dir); err != nil {
		t.Fatal(err)
	}
	checkedIn := filepath.Join("..", "..", "results", "charts")
	for _, name := range []string{"scale_p99.svg", "scale_heap.svg"} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(checkedIn, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s does not match generator output from results/scale.json", name)
		}
	}
}
