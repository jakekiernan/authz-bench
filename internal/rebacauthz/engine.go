// Package rebacauthz loads one domain into the in-memory ReBAC store.
package rebacauthz

import (
	"context"
	"fmt"

	"github.com/jakekiernan/authz-bench/internal/authz"
	"github.com/jakekiernan/authz-bench/internal/domains"
	"github.com/jakekiernan/authz-bench/internal/rebac"
)

// Engine is a domain snapshot in the ReBAC store.
type Engine struct {
	domain string
	store  *rebac.Store
}

// Name returns "rebac".
func (e *Engine) Name() string { return "rebac" }

// Store is the underlying tuple store.
func (e *Engine) Store() *rebac.Store { return e.store }

// Check denies unknown actions.
func (e *Engine) Check(ctx context.Context, q authz.Query) (bool, error) {
	if q.Domain != e.domain {
		return false, fmt.Errorf("rebac engine loaded for %s, query domain %s", e.domain, q.Domain)
	}
	req, err := domains.RebacCheck(domains.Query{
		Domain: q.Domain, Principal: q.Principal, Action: q.Action, Resource: q.Resource,
	})
	if err != nil {
		return false, nil
	}
	return e.store.Check(ctx, req)
}

// Load maps the world and writes tuples at revision 1.
func Load(w domains.World, domain string) (*Engine, error) {
	var (
		schema rebac.Schema
		tuples []rebac.Tuple
		err    error
	)
	switch domain {
	case domains.Drive:
		schema = domains.DriveSchema()
		tuples, err = domains.DriveTuples(w.Drive)
	case domains.SaaS:
		schema = domains.SaaSSchema()
		tuples, err = domains.SaaSTuples(w.SaaS)
	case domains.Codehost:
		schema = domains.CodeSchema()
		tuples, err = domains.CodeTuples(w.Codehost)
	default:
		return nil, fmt.Errorf("unknown domain %q", domain)
	}
	if err != nil {
		return nil, err
	}
	store, err := rebac.NewStore(schema)
	if err != nil {
		return nil, err
	}
	if _, err := store.Load(tuples); err != nil {
		return nil, err
	}
	return &Engine{domain: domain, store: store}, nil
}
