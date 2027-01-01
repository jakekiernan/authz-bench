package cedarauthz

import (
	"context"
	"testing"

	"github.com/jakekiernan/authz-bench/internal/authz"
	"github.com/jakekiernan/authz-bench/internal/domains"
)

func TestCedarOwnerAllowAndUnknownDeny(t *testing.T) {
	w := domains.Generate(42, domains.DemoSize())
	eng, err := Load(w, domains.Drive)
	if err != nil {
		t.Fatal(err)
	}
	d := w.Drive.Documents[0]
	ok, err := eng.Check(context.Background(), authz.Query{
		Domain: domains.Drive, Principal: d.Owner, Action: "edit", Resource: "document:" + d.ID,
	})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	ok, err = eng.Check(context.Background(), authz.Query{
		Domain: domains.Drive, Principal: d.Owner, Action: "delete", Resource: "document:" + d.ID,
	})
	if err != nil || ok {
		t.Fatalf("delete: ok=%v err=%v", ok, err)
	}
}

func TestCedarSaaSCrossTenantBindingDenied(t *testing.T) {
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
			{User: "bob", Project: "p1", Permission: "edit"},
		},
	}}
	eng, err := Load(w, domains.SaaS)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := eng.Check(context.Background(), authz.Query{
		Domain: domains.SaaS, Principal: "alice", Action: "edit", Resource: "p1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("cross-tenant binding allowed")
	}
	ok, err = eng.Check(context.Background(), authz.Query{
		Domain: domains.SaaS, Principal: "bob", Action: "edit", Resource: "p1",
	})
	if err != nil || !ok {
		t.Fatalf("same-tenant binding: ok=%v err=%v", ok, err)
	}
}
