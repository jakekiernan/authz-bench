// Package consistency runs the Zanzibar new-enemy sequence (paper §2.2).
package consistency

import (
	"context"
	"fmt"

	"github.com/jakekiernan/authz-bench/internal/rebac"
)

// Result is one printed step.
type Result struct {
	Name    string
	Allowed bool
	Detail  string
}

// Scenario is the new-enemy run. StaleAllows is the leak; FreshDenies is the fix.
type Scenario struct {
	Steps       []Result
	StaleAllows bool
	FreshDenies bool
}

// Run revokes Bob from folder f, then checks document d at the pre-revoke
// snapshot and at the revocation zookie. Content writes are implied: the
// content store would record the ACL zookie from the revoke.
func Run(ctx context.Context) (Scenario, error) {
	schema := rebac.Schema{Namespaces: map[string]rebac.Namespace{
		"user": {Name: "user", Relations: map[string]rebac.Rewrite{"self": rebac.This{}}},
		"folder": {Name: "folder", Relations: map[string]rebac.Rewrite{
			"viewer": rebac.This{},
		}},
		"document": {Name: "document", Relations: map[string]rebac.Rewrite{
			"parent": rebac.This{},
			"viewer": rebac.Union{Children: []rebac.Rewrite{
				rebac.This{},
				rebac.TupleToUserset{Tupleset: "parent", Computed: "viewer"},
			}},
		}},
	}}
	store, err := rebac.NewStore(schema)
	if err != nil {
		return Scenario{}, err
	}

	mustWrite := func(raw string) error {
		_, err := store.Write(rebac.MustParseTuple(raw))
		return err
	}
	for _, raw := range []string{
		"folder:f#viewer@user:bob",
		"document:d#parent@folder:f",
	} {
		if err := mustWrite(raw); err != nil {
			return Scenario{}, err
		}
	}

	bob := rebac.Subject{Object: rebac.Object{Namespace: "user", ID: "bob"}}
	doc := rebac.Object{Namespace: "document", ID: "d"}
	check := func(at rebac.Zookie) (bool, error) {
		return store.Check(ctx, rebac.CheckRequest{Object: doc, Relation: "viewer", Subject: bob, At: at})
	}

	var out Scenario
	ok, err := check("")
	if err != nil {
		return Scenario{}, err
	}
	out.Steps = append(out.Steps, Result{Name: "bob views d before revoke", Allowed: ok, Detail: "expected allow"})
	if !ok {
		return out, fmt.Errorf("setup failed: bob should view d")
	}

	stale := store.LatestZookie()
	rev, err := store.Delete(rebac.MustParseTuple("folder:f#viewer@user:bob"))
	if err != nil {
		return Scenario{}, err
	}
	contentZookie := rebac.ZookieAt(rev)
	out.Steps = append(out.Steps, Result{
		Name:   "alice revokes bob and writes content",
		Detail: fmt.Sprintf("content zookie=%s stale zookie=%s", contentZookie, stale),
	})

	staleAllow, err := check(stale)
	if err != nil {
		return Scenario{}, err
	}
	out.StaleAllows = staleAllow
	out.Steps = append(out.Steps, Result{
		Name:    "check at stale snapshot",
		Allowed: staleAllow,
		Detail:  "new-enemy window: stale ACL still grants bob",
	})

	freshAllow, err := check(contentZookie)
	if err != nil {
		return Scenario{}, err
	}
	out.FreshDenies = !freshAllow
	out.Steps = append(out.Steps, Result{
		Name:    "check at content zookie",
		Allowed: freshAllow,
		Detail:  "snapshot token closes the window",
	})

	latest, err := check("")
	if err != nil {
		return Scenario{}, err
	}
	out.Steps = append(out.Steps, Result{Name: "check at latest", Allowed: latest, Detail: "expected deny"})
	return out, nil
}
