package authzen

import (
	"context"
	"fmt"

	"github.com/jakekiernan/authz-bench/internal/authz"
)

// PDP evaluates AuthZEN requests against one loaded engine.
type PDP struct {
	Engine authz.Engine
}

// Evaluate maps the request and returns an AuthZEN decision.
// Mapping failures deny. Engine errors propagate; they are not converted to allow.
func (p PDP) Evaluate(ctx context.Context, req EvaluationRequest) (Decision, error) {
	q, err := ToAuthz(req)
	if err != nil {
		return Decision{Decision: false}, err
	}
	ok, err := p.Engine.Check(ctx, q)
	if err != nil {
		return Decision{Decision: false}, err
	}
	return Decision{Decision: ok}, nil
}

// MultiPDP holds one engine per domain for a single backend.
type MultiPDP struct {
	Engines map[string]authz.Engine
}

// Evaluate selects the domain engine, then checks.
func (p MultiPDP) Evaluate(ctx context.Context, req EvaluationRequest) (Decision, error) {
	q, err := ToAuthz(req)
	if err != nil {
		return Decision{Decision: false}, err
	}
	eng, ok := p.Engines[q.Domain]
	if !ok {
		return Decision{Decision: false}, fmt.Errorf("no engine for domain %s", q.Domain)
	}
	allowed, err := eng.Check(ctx, q)
	if err != nil {
		return Decision{Decision: false}, err
	}
	return Decision{Decision: allowed}, nil
}
