// Command authz-bench runs demo, diff, consistency, AuthZEN conformance, bench, and scale.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jakekiernan/authz-bench/internal/authzen"
	"github.com/jakekiernan/authz-bench/internal/bench"
	"github.com/jakekiernan/authz-bench/internal/charts"
	"github.com/jakekiernan/authz-bench/internal/consistency"
	"github.com/jakekiernan/authz-bench/internal/domains"
	"github.com/jakekiernan/authz-bench/internal/harness"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: authz-bench <demo|bench|bench-quick|diff|consistency|authzen|scale|scale-full|charts>\n")
		os.Exit(2)
	}
	ctx := context.Background()
	var err error
	switch os.Args[1] {
	case "demo":
		err = runDemo(ctx)
	case "bench":
		err = runBench(ctx, false)
	case "bench-quick":
		err = runBench(ctx, true)
	case "diff":
		err = runDiff(ctx)
	case "consistency":
		err = runConsistency(ctx)
	case "authzen":
		err = runAuthZEN(ctx)
	case "scale":
		err = runScale(ctx, false)
	case "scale-full":
		err = runScale(ctx, true)
	case "charts":
		err = runCharts()
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func runDemo(ctx context.Context) error {
	policyDir, err := harness.PolicyDir()
	if err != nil {
		return err
	}
	w := domains.Generate(42, domains.DemoSize())
	engines, err := harness.LoadAll(ctx, w, policyDir)
	if err != nil {
		return err
	}
	defer harness.CloseAll(engines)
	queries := domains.Queries(w, 9, 7)
	fmt.Println("authz-bench demo (synthetic data, seed=42)")
	fmt.Println("domain     principal  action  resource           rebac  cedar  opa  openfga  oracle")
	for _, q := range queries {
		aq := harness.ToAuthz(q)
		eng := engines[q.Domain]
		r, err := eng.Rebac.Check(ctx, aq)
		if err != nil {
			return err
		}
		c, err := eng.Cedar.Check(ctx, aq)
		if err != nil {
			return err
		}
		o, err := eng.OPA.Check(ctx, aq)
		if err != nil {
			return err
		}
		f, err := eng.OpenFGA.Check(ctx, aq)
		if err != nil {
			return err
		}
		oracle := domains.Oracle(w, q)
		fmt.Printf("%-10s %-10s %-7s %-18s %-6v %-6v %-4v %-8v %v\n",
			q.Domain, q.Principal, q.Action, q.Resource, r, c, o, f, oracle)
		if r != oracle || c != oracle || o != oracle || f != oracle {
			return fmt.Errorf("demo disagreement on %s", q)
		}
	}

	fmt.Println()
	fmt.Println("new-enemy consistency scenario")
	sc, err := consistency.Run(ctx)
	if err != nil {
		return err
	}
	for _, step := range sc.Steps {
		fmt.Printf("- %s: allowed=%v (%s)\n", step.Name, step.Allowed, step.Detail)
	}
	if !sc.StaleAllows || !sc.FreshDenies {
		return fmt.Errorf("consistency scenario did not show the expected window")
	}
	fmt.Println("demo ok")
	return nil
}

func runDiff(ctx context.Context) error {
	policyDir, err := harness.PolicyDir()
	if err != nil {
		return err
	}
	w := domains.Generate(42, domains.BenchSize())
	engines, err := harness.LoadAll(ctx, w, policyDir)
	if err != nil {
		return err
	}
	defer harness.CloseAll(engines)
	queries := domains.Queries(w, 300, 11)
	dis, err := harness.Compare(ctx, w, engines, queries)
	if err != nil {
		return err
	}
	if len(dis) > 0 {
		for _, d := range dis {
			fmt.Println(d)
		}
		return fmt.Errorf("%d disagreements", len(dis))
	}
	fmt.Printf("diff ok: %d queries, 4 engines, oracle agreement\n", len(queries))
	return nil
}

func runAuthZEN(ctx context.Context) error {
	policyDir, err := harness.PolicyDir()
	if err != nil {
		return err
	}
	w := domains.Generate(42, domains.BenchSize())
	engines, err := harness.LoadAll(ctx, w, policyDir)
	if err != nil {
		return err
	}
	defer harness.CloseAll(engines)
	queries := domains.Queries(w, 300, 11)
	dis, err := authzen.Conform(ctx, w, harness.AuthZENPDPs(engines), queries)
	if err != nil {
		return err
	}
	if len(dis) > 0 {
		for _, d := range dis {
			fmt.Println(d)
		}
		return fmt.Errorf("%d disagreements", len(dis))
	}
	fmt.Printf("authzen ok: %d requests, 4 engines, oracle agreement\n", len(queries))
	return nil
}

func runConsistency(ctx context.Context) error {
	sc, err := consistency.Run(ctx)
	if err != nil {
		return err
	}
	for _, step := range sc.Steps {
		fmt.Printf("%s allowed=%v %s\n", step.Name, step.Allowed, step.Detail)
	}
	return nil
}

func runBench(ctx context.Context, quick bool) error {
	policyDir, err := harness.PolicyDir()
	if err != nil {
		return err
	}
	rep, err := bench.Run(ctx, bench.Config{Seed: 42, PolicyDir: policyDir, Quick: quick})
	if err != nil {
		return err
	}
	if err := os.MkdirAll("results", 0o755); err != nil {
		return err
	}
	name := "results/bench.json"
	if quick {
		name = "results/bench-quick.json"
	}
	if err := bench.WriteReport(name, rep); err != nil {
		return err
	}
	if !quick {
		if err := charts.WriteAll(name, "results/charts"); err != nil {
			return err
		}
		fmt.Printf("wrote %s and results/charts\n", name)
	} else {
		fmt.Printf("wrote %s\n", name)
	}
	for _, r := range rep.Results {
		fmt.Printf("%s/%s load=%.2fms warm_p50=%.1fus warm_p99=%.1fus tps=%.0f heap=%d\n",
			r.Domain, r.Engine, r.LoadMS, r.Warm.P50, r.Warm.P99, r.ThroughputPS, r.HeapBytes)
	}
	return nil
}

func runScale(ctx context.Context, full bool) error {
	policyDir, err := harness.PolicyDir()
	if err != nil {
		return err
	}
	rep, err := bench.RunScale(ctx, bench.ScaleConfig{Seed: 42, PolicyDir: policyDir, Full: full})
	if err != nil {
		return err
	}
	if err := os.MkdirAll("results", 0o755); err != nil {
		return err
	}
	name := "results/scale-quick.json"
	if full {
		name = "results/scale.json"
	}
	if err := bench.WriteScaleReport(name, rep); err != nil {
		return err
	}
	if full {
		if err := charts.WriteScale(name, "results/charts"); err != nil {
			return err
		}
		fmt.Printf("wrote %s and scale charts\n", name)
	} else {
		fmt.Printf("wrote %s\n", name)
	}
	for _, p := range rep.Points {
		fmt.Printf("%s target=%d tuples=%d p99=%.1fus heap=%d load=%.1fms\n",
			p.Engine, p.Target, p.Tuples, p.P99US, p.HeapBytes, p.LoadMS)
	}
	return nil
}

func runCharts() error {
	path := "results/bench.json"
	if _, err := os.Stat(path); err != nil {
		path = "results/bench-quick.json"
	}
	if err := charts.WriteAll(path, filepath.Join("results", "charts")); err != nil {
		return err
	}
	scalePath := "results/scale.json"
	if _, err := os.Stat(scalePath); err == nil {
		return charts.WriteScale(scalePath, filepath.Join("results", "charts"))
	}
	return nil
}
