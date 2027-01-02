package harness

import (
	"context"
	"math/rand/v2"
	"testing"

	"github.com/jakekiernan/authz-bench/internal/domains"
)

func TestPropertyMutationsAgree(t *testing.T) {
	policyDir, err := PolicyDir()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for seed := uint64(1); seed <= 4; seed++ {
		w := domains.Generate(seed, domains.DemoSize())
		rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
		for step := 0; step < 8; step++ {
			w = domains.Mutate(w, rng)
			engines, err := LoadAll(ctx, w, policyDir)
			if err != nil {
				t.Fatalf("seed %d step %d: %v", seed, step, err)
			}
			queries := domains.Queries(w, 36, seed+uint64(step)+3)
			queries = append(queries, domains.IsolationQueries(w)...)
			dis, err := Compare(ctx, w, engines, queries)
			CloseAll(engines)
			if err != nil {
				t.Fatalf("seed %d step %d: %v", seed, step, err)
			}
			if len(dis) > 0 {
				t.Fatalf("seed %d step %d: %s", seed, step, dis[0])
			}
			for _, q := range domains.IsolationQueries(w) {
				if domains.Oracle(w, q) {
					t.Fatalf("oracle allowed isolation query %s", q)
				}
			}
		}
	}
}

func TestIsolationAfterCrossTenantMutation(t *testing.T) {
	policyDir, err := PolicyDir()
	if err != nil {
		t.Fatal(err)
	}
	w := domains.Generate(5, domains.DemoSize())
	rng := rand.New(rand.NewPCG(5, 11))
	for i := 0; i < 24; i++ {
		w = domains.Mutate(w, rng)
	}
	ctx := context.Background()
	engines, err := LoadAll(ctx, w, policyDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { CloseAll(engines) })
	qs := domains.IsolationQueries(w)
	if len(qs) == 0 {
		t.Fatal("no isolation queries")
	}
	dis, err := Compare(ctx, w, engines, qs)
	if err != nil {
		t.Fatal(err)
	}
	if len(dis) > 0 {
		t.Fatalf("%s", dis[0])
	}
}
