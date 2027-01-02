package harness

import (
	"context"
	"testing"

	"github.com/jakekiernan/authz-bench/internal/domains"
)

func TestDifferentialManySeeds(t *testing.T) {
	policyDir, err := PolicyDir()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for seed := uint64(1); seed <= 8; seed++ {
		w := domains.Generate(seed, domains.BenchSize())
		engines, err := LoadAll(ctx, w, policyDir)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		queries := domains.Queries(w, 120, seed+99)
		dis, err := Compare(ctx, w, engines, queries)
		CloseAll(engines)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if len(dis) > 0 {
			t.Errorf("seed %d: %d disagreements; first: %s", seed, len(dis), dis[0])
		}
	}
}

func TestUnknownActionDenied(t *testing.T) {
	policyDir, err := PolicyDir()
	if err != nil {
		t.Fatal(err)
	}
	w := domains.Generate(1, domains.DemoSize())
	ctx := context.Background()
	eng, err := Load(ctx, w, domains.Drive, policyDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	q := ToAuthz(domains.Query{Domain: domains.Drive, Principal: w.Drive.Users[0], Action: "delete", Resource: "folder:" + w.Drive.Folders[0].ID})
	for _, e := range eng.All() {
		ok, err := e.Check(ctx, q)
		if err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		if ok {
			t.Fatalf("%s allowed unknown action delete", e.Name())
		}
	}
}
