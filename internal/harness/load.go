// Package harness loads the engines and compares their decisions.
package harness

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jakekiernan/authz-bench/internal/authz"
	"github.com/jakekiernan/authz-bench/internal/authzen"
	"github.com/jakekiernan/authz-bench/internal/cedarauthz"
	"github.com/jakekiernan/authz-bench/internal/domains"
	"github.com/jakekiernan/authz-bench/internal/fgaauthz"
	"github.com/jakekiernan/authz-bench/internal/opaauthz"
	"github.com/jakekiernan/authz-bench/internal/rebacauthz"
)

// EngineNames is the evaluation order used by demo, diff, and bench.
var EngineNames = []string{"rebac", "cedar", "opa", "openfga"}

// Engines is one loaded backend set for a single domain.
type Engines struct {
	Domain  string
	Rebac   authz.Engine
	Cedar   authz.Engine
	OPA     authz.Engine
	OpenFGA *fgaauthz.Engine
}

// All returns ReBAC, Cedar, OPA, and OpenFGA in that order.
func (e Engines) All() []authz.Engine {
	return []authz.Engine{e.Rebac, e.Cedar, e.OPA, e.OpenFGA}
}

// Close releases engines that hold an OpenFGA server.
func (e Engines) Close() {
	if e.OpenFGA != nil {
		e.OpenFGA.Close()
	}
}

// Load prepares every engine for one domain.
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
	fgaEng, err := fgaauthz.Load(ctx, w, domain, policyDir)
	if err != nil {
		return Engines{}, fmt.Errorf("openfga: %w", err)
	}
	return Engines{Domain: domain, Rebac: rebacEng, Cedar: cedarEng, OPA: opaEng, OpenFGA: fgaEng}, nil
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

// CloseAll closes every OpenFGA store in a LoadAll map.
func CloseAll(engines map[string]Engines) {
	for _, e := range engines {
		e.Close()
	}
}

// AuthZENPDPs builds one multi-domain PDP per backend.
func AuthZENPDPs(engines map[string]Engines) map[string]authzen.MultiPDP {
	rebac := map[string]authz.Engine{}
	cedar := map[string]authz.Engine{}
	opa := map[string]authz.Engine{}
	fga := map[string]authz.Engine{}
	for domain, e := range engines {
		rebac[domain] = e.Rebac
		cedar[domain] = e.Cedar
		opa[domain] = e.OPA
		fga[domain] = e.OpenFGA
	}
	return map[string]authzen.MultiPDP{
		"rebac":   {Engines: rebac},
		"cedar":   {Engines: cedar},
		"opa":     {Engines: opa},
		"openfga": {Engines: fga},
	}
}
