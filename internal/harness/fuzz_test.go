package harness

import (
	"context"
	"math/rand/v2"
	"testing"

	"github.com/jakekiernan/authz-bench/internal/domains"
)

func FuzzDifferential(f *testing.F) {
	f.Add(uint64(1), uint8(3))
	f.Add(uint64(42), uint8(5))
	f.Fuzz(func(t *testing.T, seed uint64, steps uint8) {
		if steps > 6 {
			steps = 6
		}
		policyDir, err := PolicyDir()
		if err != nil {
			t.Fatal(err)
		}
		w := domains.Generate(seed, domains.DemoSize())
		rng := rand.New(rand.NewPCG(seed, uint64(steps)+1))
		for i := 0; i < int(steps); i++ {
			w = domains.Mutate(w, rng)
		}
		ctx := context.Background()
		engines, err := LoadAll(ctx, w, policyDir)
		if err != nil {
			t.Fatal(err)
		}
		defer CloseAll(engines)
		queries := domains.Queries(w, 24, seed+7)
		queries = append(queries, domains.IsolationQueries(w)...)
		dis, err := Compare(ctx, w, engines, queries)
		if err != nil {
			t.Fatal(err)
		}
		if len(dis) > 0 {
			t.Fatalf("%s", dis[0])
		}
	})
}
