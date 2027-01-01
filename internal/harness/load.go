// Package harness loads the three engines and compares their decisions.
package harness

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jakekiernan/authz-bench/internal/authz"
	"github.com/jakekiernan/authz-bench/internal/cedarauthz"
	"github.com/jakekiernan/authz-bench/internal/domains"
	"github.com/jakekiernan/authz-bench/internal/opaauthz"
	"github.com/jakekiernan/authz-bench/internal/rebacauthz"
)

// Engines is one loaded backend triple for a single domain.
type Engines struct {
	Domain string
	Rebac  authz.Engine
	Cedar  authz.Engine
	OPA    authz.Engine
}

// All returns ReBAC, Cedar, and OPA in that order.
func (e Engines) All() []authz.Engine {
	return []authz.Engine{e.Rebac, e.Cedar, e.OPA}
}

// Load prepares ReBAC, Cedar, and OPA for one domain.
func Load(ctx context.Context, w domains.World, domain, policyDir string) (Engines, error) {
	rebacEng, err := rebacauthz.Load(w, domain)
	if err != nil {
		return Engines{}, fmt.Errorf("rebac: %w", err)
	}
	cedarEng, err := cedarauthz.Load(w, domain)
	if err != nil {
		return Engines{}, fmt.Errorf("cedar: %w", err)
	}
	opaEng, err := opaauthz.Load(ctx, w, domain, policyDir)
	if err != nil {
		return Engines{}, fmt.Errorf("opa: %w", err)
	}
	return Engines{Domain: domain, Rebac: rebacEng, Cedar: cedarEng, OPA: opaEng}, nil
}

// PolicyDir walks parents of the working directory looking for policies/.
func PolicyDir() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	dir := wd
	for {
		candidate := filepath.Join(dir, "policies")
		if st, err := os.Stat(candidate); err == nil && st.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("policies directory not found from %s", wd)
		}
		dir = parent
	}
}

// ToAuthz converts a domain query to the shared Check type.
func ToAuthz(q domains.Query) authz.Query {
	return authz.Query{Domain: q.Domain, Principal: q.Principal, Action: q.Action, Resource: q.Resource}
}
