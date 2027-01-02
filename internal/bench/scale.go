package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/jakekiernan/authz-bench/internal/domains"
	"github.com/jakekiernan/authz-bench/internal/harness"
)

// ScaleConfig selects CI-sized or full tuple curves.
type ScaleConfig struct {
	Seed      uint64
	PolicyDir string
	Full      bool
	Queries   int
}

// ScaleCurvePoint is one engine at one Drive tuple target.
type ScaleCurvePoint struct {
	Engine    string  `json:"engine"`
	Target    int     `json:"target_tuples"`
	Tuples    int     `json:"tuples"`
	Entities  int     `json:"entities"`
	HeapBytes uint64  `json:"heap_bytes"`
	LoadMS    float64 `json:"load_ms"`
	P50US     float64 `json:"p50_us"`
	P99US     float64 `json:"p99_us"`
	N         int     `json:"n"`
}

// ScaleReport is written to results/scale.json.
type ScaleReport struct {
	GeneratedAt string            `json:"generated_at"`
	GoVersion   string            `json:"go_version"`
	GOMAXPROCS  int               `json:"gomaxprocs"`
	Seed        uint64            `json:"seed"`
	Full        bool              `json:"full"`
	Hardware    string            `json:"hardware"`
	Points      []ScaleCurvePoint `json:"points"`
	Notes       []string          `json:"notes"`
}

// FullScaleTargets are the published curve sizes.
func FullScaleTargets() []int { return []int{1000, 10000, 100000, 500000} }

// CIScaleTargets keep go test inside a small Drive graph.
func CIScaleTargets() []int { return []int{200, 800} }

// RunScale measures heap and check latency as Drive tuple count grows.
func RunScale(ctx context.Context, cfg ScaleConfig) (ScaleReport, error) {
	targets := CIScaleTargets()
	if cfg.Full {
		targets = FullScaleTargets()
	}
	if cfg.Queries == 0 {
		cfg.Queries = 40
		if cfg.Full {
			cfg.Queries = 80
		}
	}
	rep := ScaleReport{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		GoVersion:   runtime.Version(),
		GOMAXPROCS:  runtime.GOMAXPROCS(0),
		Seed:        cfg.Seed,
		Full:        cfg.Full,
		Hardware:    hardwareNote(),
		Notes: []string{
			"Drive tuple count is the independent variable. SaaS and Codehost stay at DemoSize.",
			"HeapBytes is HeapAlloc after load and GC, minus a baseline taken before load.",
			"p99 is one timed pass after load. OpenFGA check query cache is disabled.",
			"500000-tuple runs are opt-in via authz-bench scale-full; CI uses 200 and 800.",
		},
	}
	for _, target := range targets {
		fmt.Fprintf(os.Stderr, "scale target=%d\n", target)
		w := domains.GenerateScale(cfg.Seed+uint64(target), target)
		tuples, err := domains.DriveTuples(w.Drive)
		if err != nil {
			return ScaleReport{}, err
		}
		qs := filterDomain(domains.Queries(w, cfg.Queries*3, cfg.Seed+3), domains.Drive)
		if len(qs) == 0 {
			return ScaleReport{}, fmt.Errorf("no drive queries at target %d", target)
		}
		for _, name := range harness.EngineNames {
			pt, err := measureScalePoint(ctx, w, name, cfg.PolicyDir, qs, target, len(tuples), domains.DriveEntityCount(w.Drive))
			if err != nil {
				return ScaleReport{}, fmt.Errorf("%s target %d: %w", name, target, err)
			}
			fmt.Fprintf(os.Stderr, "  %s tuples=%d p99=%.1fus heap=%d load=%.1fms\n",
				pt.Engine, pt.Tuples, pt.P99US, pt.HeapBytes, pt.LoadMS)
			rep.Points = append(rep.Points, pt)
		}
	}
	return rep, nil
}

func measureScalePoint(ctx context.Context, w domains.World, name, policyDir string, queries []domains.Query, target, tuples, entities int) (ScaleCurvePoint, error) {
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	start := time.Now()
	eng, closer, err := loadOne(ctx, w, domains.Drive, name, policyDir)
	if err != nil {
		return ScaleCurvePoint{}, err
	}
	if closer != nil {
		defer closer()
	}
	loadMS := float64(time.Since(start).Microseconds()) / 1000

	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	heap := uint64(0)
	if after.HeapAlloc > before.HeapAlloc {
		heap = after.HeapAlloc - before.HeapAlloc
	}

	lat, err := timeChecks(ctx, eng, queries)
	if err != nil {
		return ScaleCurvePoint{}, err
	}
	return ScaleCurvePoint{
		Engine: name, Target: target, Tuples: tuples, Entities: entities,
		HeapBytes: heap, LoadMS: loadMS, P50US: lat.P50, P99US: lat.P99, N: lat.N,
	}, nil
}

// WriteScaleReport writes the scale JSON to path.
func WriteScaleReport(path string, rep ScaleReport) error {
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
