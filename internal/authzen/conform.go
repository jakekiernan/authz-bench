package authzen

import (
	"context"
	"fmt"

	"github.com/jakekiernan/authz-bench/internal/domains"
)

// Disagreement is one AuthZEN request where engines or the oracle diverged.
type Disagreement struct {
	Request   EvaluationRequest
	Oracle    bool
	Decisions map[string]bool
}

func (d Disagreement) String() string {
	return fmt.Sprintf("%v oracle=%v decisions=%v", d.Request, d.Oracle, d.Decisions)
}

// Conform sends the same AuthZEN requests to every PDP and checks agreement
// with each other and with the independent oracle.
func Conform(ctx context.Context, w domains.World, pdps map[string]MultiPDP, queries []domains.Query) ([]Disagreement, error) {
	var out []Disagreement
	for _, q := range queries {
		req := FromQuery(q)
		oracle := domains.Oracle(w, q)
		decisions := make(map[string]bool, len(pdps))
		mismatch := false
		for name, pdp := range pdps {
			dec, err := pdp.Evaluate(ctx, req)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", name, q, err)
			}
			decisions[name] = dec.Decision
			if dec.Decision != oracle {
				mismatch = true
			}
		}
		if mismatch {
			out = append(out, Disagreement{Request: req, Oracle: oracle, Decisions: decisions})
		}
	}
	return out, nil
}
