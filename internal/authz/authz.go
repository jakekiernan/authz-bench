// Package authz is the shared Check surface for the three engines.
package authz

import "context"

// Query is one authorization check. Domain selects Drive, SaaS, or Codehost.
type Query struct {
	Domain    string `json:"domain"`
	Principal string `json:"principal"`
	Action    string `json:"action"`
	Resource  string `json:"resource"`
}

// Engine answers Check against a loaded snapshot. Implementations must be
// safe for concurrent Check after load returns.
type Engine interface {
	Name() string
	Check(ctx context.Context, q Query) (bool, error)
}
