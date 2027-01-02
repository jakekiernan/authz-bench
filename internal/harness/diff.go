package harness

import (
	"context"
	"fmt"

	"github.com/jakekiernan/authz-bench/internal/domains"
)

// Disagreement is one query where an engine disagreed with the oracle.
type Disagreement struct {
	Query   domains.Query
	Oracle  bool
	Rebac   bool
	Cedar   bool
	OPA     bool
	OpenFGA bool
	Details string
}

func (d Disagreement) String() string {
	return fmt.Sprintf("%s oracle=%v rebac=%v cedar=%v opa=%v openfga=%v %s",
		d.Query, d.Oracle, d.Rebac, d.Cedar, d.OPA, d.OpenFGA, d.Details)
}

// Compare checks every query against all engines and the oracle.
func Compare(ctx context.Context, w domains.World, engines map[string]Engines, queries []domains.Query) ([]Disagreement, error) {
	var out []Disagreement
	for _, q := range queries {
		eng, ok := engines[q.Domain]
		if !ok {
			return nil, fmt.Errorf("no engines for domain %s", q.Domain)
		}
		aq := ToAuthz(q)
		rebacOK, err := eng.Rebac.Check(ctx, aq)
		if err != nil {
			return nil, fmt.Errorf("rebac %s: %w", q, err)
		}
		cedarOK, err := eng.Cedar.Check(ctx, aq)
		if err != nil {
			return nil, fmt.Errorf("cedar %s: %w", q, err)
		}
		opaOK, err := eng.OPA.Check(ctx, aq)
		if err != nil {
			return nil, fmt.Errorf("opa %s: %w", q, err)
		}
		fgaOK, err := eng.OpenFGA.Check(ctx, aq)
		if err != nil {
			return nil, fmt.Errorf("openfga %s: %w", q, err)
		}
		oracle := domains.Oracle(w, q)
		if rebacOK != oracle || cedarOK != oracle || opaOK != oracle || fgaOK != oracle {
			out = append(out, Disagreement{
				Query: q, Oracle: oracle, Rebac: rebacOK, Cedar: cedarOK, OPA: opaOK, OpenFGA: fgaOK,
			})
		}
	}
	return out, nil
}

// LoadAll loads Drive, SaaS, and Codehost.
func LoadAll(ctx context.Context, w domains.World, policyDir string) (map[string]Engines, error) {
	out := make(map[string]Engines, 3)
	for _, domain := range []string{domains.Drive, domains.SaaS, domains.Codehost} {
		eng, err := Load(ctx, w, domain, policyDir)
		if err != nil {
			CloseAll(out)
			return nil, err
		}
		out[domain] = eng
	}
	return out, nil
}
