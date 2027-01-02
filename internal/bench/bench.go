// Package bench records load time, heap, check latency, and throughput.
package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jakekiernan/authz-bench/internal/authz"
	"github.com/jakekiernan/authz-bench/internal/cedarauthz"
	"github.com/jakekiernan/authz-bench/internal/domains"
	"github.com/jakekiernan/authz-bench/internal/fgaauthz"
	"github.com/jakekiernan/authz-bench/internal/harness"
	"github.com/jakekiernan/authz-bench/internal/opaauthz"
	"github.com/jakekiernan/authz-bench/internal/rebacauthz"
)

// Config is one measurement run.
type Config struct {
	Seed       uint64
	Size       domains.Size
	Queries    int
	Warmup     int
	Throughput time.Duration
	PolicyDir  string
	Quick      bool
}

// LatencyStats is p50/p99 in microseconds.
type LatencyStats struct {
	P50 float64 `json:"p50_us"`
	P99 float64 `json:"p99_us"`
	N   int     `json:"n"`
}

// EngineResult is one engine on one domain.
type EngineResult struct {
	Engine       string       `json:"engine"`
	Domain       string       `json:"domain"`
	LoadMS       float64      `json:"load_ms"`
	HeapBytes    uint64       `json:"heap_bytes"`
	Cold         LatencyStats `json:"cold"`
	Warm         LatencyStats `json:"warm"`
	ThroughputPS float64      `json:"throughput_per_sec"`
}

// ScalePoint is one depth or width sample.
type ScalePoint struct {
	Engine    string  `json:"engine"`
	Dimension string  `json:"dimension"`
	Value     int     `json:"value"`
	P50US     float64 `json:"p50_us"`
	P99US     float64 `json:"p99_us"`
	LoadMS    float64 `json:"load_ms"`
	Tuples    int     `json:"tuples"`
}

// Report is written to results/bench.json.
type Report struct {
	GeneratedAt string         `json:"generated_at"`
	GoVersion   string         `json:"go_version"`
	GOMAXPROCS  int            `json:"gomaxprocs"`
	Seed        uint64         `json:"seed"`
	Quick       bool           `json:"quick"`
	Hardware    string         `json:"hardware"`
	Results     []EngineResult `json:"results"`
	Scaling     []ScalePoint   `json:"scaling"`
	Notes       []string       `json:"notes"`
}

// Run measures every engine on every domain. Quick skips scaling.
func Run(ctx context.Context, cfg Config) (Report, error) {
	if cfg.Queries == 0 {
		cfg.Queries = 400
	}
	if cfg.Warmup == 0 {
		cfg.Warmup = 100
	}
	if cfg.Throughput == 0 {
		cfg.Throughput = 300 * time.Millisecond
	}
	if cfg.Quick {
		cfg.Queries = 60
		cfg.Warmup = 20
		cfg.Throughput = 80 * time.Millisecond
		cfg.Size = domains.DemoSize()
	}
	if cfg.Size.DriveUsers == 0 {
		cfg.Size = domains.BenchSize()
	}

	w := domains.Generate(cfg.Seed, cfg.Size)
	queries := domains.Queries(w, cfg.Queries, cfg.Seed+1)

	rep := Report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		GoVersion:   runtime.Version(),
		GOMAXPROCS:  runtime.GOMAXPROCS(0),
		Seed:        cfg.Seed,
		Quick:       cfg.Quick,
		Hardware:    hardwareNote(),
		Notes: []string{
			"In-process evaluation only; no network hop.",
			"Cold is the first pass after load. Warm follows a warmup pass of the same queries.",
			"Cedar policies are generated per grant; OPA uses graph.reachable because recursive rules do not compile.",
			"OpenFGA runs in-process on the memory datastore with the check query cache disabled.",
			"HeapBytes is HeapAlloc after load and GC, minus a baseline taken before load.",
		},
	}

	for _, domain := range []string{domains.Drive, domains.SaaS, domains.Codehost} {
		domainQueries := filterDomain(queries, domain)
		if len(domainQueries) == 0 {
			continue
		}
		for _, name := range harness.EngineNames {
			res, err := measureEngine(ctx, w, domain, name, cfg.PolicyDir, domainQueries, cfg)
			if err != nil {
				return Report{}, err
			}
			rep.Results = append(rep.Results, res)
		}
	}

	if !cfg.Quick {
		scale, err := measureScaling(ctx, cfg)
		if err != nil {
			return Report{}, err
		}
		rep.Scaling = scale
	}
	return rep, nil
}

func measureEngine(ctx context.Context, w domains.World, domain, name, policyDir string, queries []domains.Query, cfg Config) (EngineResult, error) {
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	start := time.Now()
	eng, closer, err := loadOne(ctx, w, domain, name, policyDir)
	if err != nil {
		return EngineResult{}, err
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

	cold, err := timeChecks(ctx, eng, queries)
	if err != nil {
		return EngineResult{}, err
	}
	warmQ := queries
	if cfg.Warmup < len(queries) {
		warmQ = queries[:cfg.Warmup]
	}
	if _, err := timeChecks(ctx, eng, warmQ); err != nil {
		return EngineResult{}, err
	}
	warm, err := timeChecks(ctx, eng, queries)
	if err != nil {
		return EngineResult{}, err
	}
	tps, err := throughput(ctx, eng, queries, cfg.Throughput)
	if err != nil {
		return EngineResult{}, err
	}
	return EngineResult{
		Engine: name, Domain: domain, LoadMS: loadMS, HeapBytes: heap,
		Cold: cold, Warm: warm, ThroughputPS: tps,
	}, nil
}

func loadOne(ctx context.Context, w domains.World, domain, name, policyDir string) (authz.Engine, func(), error) {
	switch name {
	case "rebac":
		eng, err := rebacauthz.Load(w, domain)
		return eng, nil, err
	case "cedar":
		eng, err := cedarauthz.Load(w, domain)
		return eng, nil, err
	case "opa":
		eng, err := opaauthz.Load(ctx, w, domain, policyDir)
		return eng, nil, err
	case "openfga":
		eng, err := fgaauthz.Load(ctx, w, domain, policyDir)
		if err != nil {
			return nil, nil, err
		}
		return eng, eng.Close, nil
	default:
		return nil, nil, fmt.Errorf("unknown engine %s", name)
	}
}

func timeChecks(ctx context.Context, eng authz.Engine, queries []domains.Query) (LatencyStats, error) {
	samples := make([]float64, 0, len(queries))
	for _, q := range queries {
		aq := harness.ToAuthz(q)
		start := time.Now()
		if _, err := eng.Check(ctx, aq); err != nil {
			return LatencyStats{}, err
		}
		samples = append(samples, float64(time.Since(start).Nanoseconds())/1000)
	}
	return summarize(samples), nil
}

func throughput(ctx context.Context, eng authz.Engine, queries []domains.Query, d time.Duration) (float64, error) {
	if len(queries) == 0 {
		return 0, nil
	}
	workers := runtime.GOMAXPROCS(0)
	var count atomic.Uint64
	var firstErr atomic.Value
	stop := time.Now().Add(d)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			n := 0
			for time.Now().Before(stop) {
				q := queries[(offset+n)%len(queries)]
				if _, err := eng.Check(ctx, harness.ToAuthz(q)); err != nil {
					firstErr.Store(err)
					return
				}
				count.Add(1)
				n++
			}
		}(i)
	}
	wg.Wait()
	if v := firstErr.Load(); v != nil {
		return 0, v.(error)
	}
	return float64(count.Load()) / d.Seconds(), nil
}

func summarize(samples []float64) LatencyStats {
	if len(samples) == 0 {
		return LatencyStats{}
	}
	cp := append([]float64(nil), samples...)
	sort.Float64s(cp)
	return LatencyStats{P50: percentile(cp, 0.50), P99: percentile(cp, 0.99), N: len(cp)}
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 1 {
		return sorted[0]
	}
	idx := int(float64(len(sorted)-1) * p)
	return sorted[idx]
}

func filterDomain(qs []domains.Query, domain string) []domains.Query {
	var out []domains.Query
	for _, q := range qs {
		if q.Domain == domain {
			out = append(out, q)
		}
	}
	return out
}

func measureScaling(ctx context.Context, cfg Config) ([]ScalePoint, error) {
	var out []ScalePoint
	depths := []int{2, 4, 8}
	for _, depth := range depths {
		size := domains.BenchSize()
		size.DriveDepth = depth
		size.DriveFolders = 20 * depth
		w := domains.Generate(cfg.Seed+uint64(depth), size)
		tuples, err := domains.DriveTuples(w.Drive)
		if err != nil {
			return nil, err
		}
		qs := filterDomain(domains.Queries(w, 90, 3), domains.Drive)
		for _, name := range harness.EngineNames {
			start := time.Now()
			eng, closer, err := loadOne(ctx, w, domains.Drive, name, cfg.PolicyDir)
			if err != nil {
				return nil, err
			}
			loadMS := float64(time.Since(start).Microseconds()) / 1000
			lat, err := timeChecks(ctx, eng, qs)
			if closer != nil {
				closer()
			}
			if err != nil {
				return nil, err
			}
			out = append(out, ScalePoint{
				Engine: name, Dimension: "drive_depth", Value: depth,
				P50US: lat.P50, P99US: lat.P99, LoadMS: loadMS, Tuples: len(tuples),
			})
		}
	}

	widths := []int{20, 60, 120}
	for _, docs := range widths {
		size := domains.DemoSize()
		size.DriveDocs = docs
		size.DriveFolders = docs / 2
		if size.DriveFolders < 4 {
			size.DriveFolders = 4
		}
		w := domains.Generate(cfg.Seed+uint64(docs), size)
		tuples, err := domains.DriveTuples(w.Drive)
		if err != nil {
			return nil, err
		}
		qs := filterDomain(domains.Queries(w, 90, 4), domains.Drive)
		for _, name := range harness.EngineNames {
			start := time.Now()
			eng, closer, err := loadOne(ctx, w, domains.Drive, name, cfg.PolicyDir)
			if err != nil {
				return nil, err
			}
			loadMS := float64(time.Since(start).Microseconds()) / 1000
			lat, err := timeChecks(ctx, eng, qs)
			if closer != nil {
				closer()
			}
			if err != nil {
				return nil, err
			}
			out = append(out, ScalePoint{
				Engine: name, Dimension: "drive_docs", Value: docs,
				P50US: lat.P50, P99US: lat.P99, LoadMS: loadMS, Tuples: len(tuples),
			})
		}
	}
	return out, nil
}

func hardwareNote() string {
	host, err := os.Hostname()
	if err != nil {
		host = "unknown"
	}
	return fmt.Sprintf("host=%s cpus=%d go=%s", host, runtime.NumCPU(), runtime.Version())
}

// WriteReport writes the bench JSON to path.
func WriteReport(path string, rep Report) error {
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
