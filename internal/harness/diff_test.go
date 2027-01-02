package harness

import (
	"context"
	"testing"

	"github.com/jakekiernan/authz-bench/internal/authzen"
	"github.com/jakekiernan/authz-bench/internal/domains"
)

func TestDifferentialAgreement(t *testing.T) {
	policyDir, err := PolicyDir()
	if err != nil {
		t.Fatal(err)
	}
	w := domains.Generate(42, domains.DemoSize())
	ctx := context.Background()
	engines, err := LoadAll(ctx, w, policyDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { CloseAll(engines) })
	queries := domains.Queries(w, 90, 7)
	for _, p := range domains.PropertyQueries(w) {
		queries = append(queries, p.Query)
	}
	dis, err := Compare(ctx, w, engines, queries)
	if err != nil {
		t.Fatal(err)
	}
	if len(dis) > 0 {
		for _, d := range dis {
			t.Errorf("disagreement: %s", d)
		}
	}
}

func TestAuthZENConformance(t *testing.T) {
	policyDir, err := PolicyDir()
	if err != nil {
		t.Fatal(err)
	}
	w := domains.Generate(42, domains.DemoSize())
	ctx := context.Background()
	engines, err := LoadAll(ctx, w, policyDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { CloseAll(engines) })
	queries := domains.Queries(w, 60, 7)
	dis, err := authzen.Conform(ctx, w, AuthZENPDPs(engines), queries)
	if err != nil {
		t.Fatal(err)
	}
	if len(dis) > 0 {
		t.Fatalf("disagreement: %s", dis[0])
	}
}

func TestPropertyQueriesHold(t *testing.T) {
	w := domains.Generate(99, domains.BenchSize())
	for _, p := range domains.PropertyQueries(w) {
		got := domains.Oracle(w, p.Query)
		if got != p.Want {
			t.Errorf("%s: oracle=%v want=%v (%s)", p.Query, got, p.Want, p.Why)
		}
	}
}

func TestCrossTenantDenied(t *testing.T) {
	policyDir, err := PolicyDir()
	if err != nil {
		t.Fatal(err)
	}
	w := domains.Generate(3, domains.DemoSize())
	ctx := context.Background()
	eng, err := Load(ctx, w, domains.SaaS, policyDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	var user domains.SaaSUser
	var project domains.SaaSProject
	found := false
	for _, u := range w.SaaS.Users {
		for _, p := range w.SaaS.Projects {
			if u.Tenant != p.Tenant {
				user, project, found = u, p, true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("generator produced no cross-tenant pair")
	}
	q := ToAuthz(domains.Query{Domain: domains.SaaS, Principal: user.ID, Action: "view", Resource: project.ID})
	for _, e := range eng.All() {
		ok, err := e.Check(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			t.Fatalf("%s allowed cross-tenant access", e.Name())
		}
	}
}

func TestCrossTenantBindingDenied(t *testing.T) {
	policyDir, err := PolicyDir()
	if err != nil {
		t.Fatal(err)
	}
	w := domains.World{SaaS: domains.SaaSWorld{
		Tenants: []string{"t0", "t1"},
		Users: []domains.SaaSUser{
			{ID: "alice", Tenant: "t0"},
			{ID: "bob", Tenant: "t1"},
		},
		Projects: []domains.SaaSProject{
			{ID: "p0", Tenant: "t0"},
			{ID: "p1", Tenant: "t1"},
		},
		Bindings: []domains.SaaSBinding{
			{User: "alice", Project: "p1", Permission: "edit"},
		},
	}}
	ctx := context.Background()
	eng, err := Load(ctx, w, domains.SaaS, policyDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	q := ToAuthz(domains.Query{Domain: domains.SaaS, Principal: "alice", Action: "edit", Resource: "p1"})
	if domains.Oracle(w, domains.Query{Domain: domains.SaaS, Principal: "alice", Action: "edit", Resource: "p1"}) {
		t.Fatal("oracle allowed cross-tenant binding")
	}
	for _, e := range eng.All() {
		ok, err := e.Check(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			t.Fatalf("%s allowed cross-tenant binding", e.Name())
		}
	}
}
