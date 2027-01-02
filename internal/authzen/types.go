// Package authzen implements the OpenID AuthZEN Authorization API 1.0
// Access Evaluation request and decision types.
// Spec: https://openid.net/specs/authorization-api-1_0.html
package authzen

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jakekiernan/authz-bench/internal/authz"
	"github.com/jakekiernan/authz-bench/internal/domains"
)

// Subject is AuthZEN §5.1. type and id are required.
type Subject struct {
	Type       string         `json:"type"`
	ID         string         `json:"id"`
	Properties map[string]any `json:"properties,omitempty"`
}

// Resource is AuthZEN §5.2. type and id are required.
type Resource struct {
	Type       string         `json:"type"`
	ID         string         `json:"id"`
	Properties map[string]any `json:"properties,omitempty"`
}

// Action is AuthZEN §5.3. name is required.
type Action struct {
	Name       string         `json:"name"`
	Properties map[string]any `json:"properties,omitempty"`
}

// EvaluationRequest is AuthZEN §6.1.
type EvaluationRequest struct {
	Subject  Subject        `json:"subject"`
	Action   Action         `json:"action"`
	Resource Resource       `json:"resource"`
	Context  map[string]any `json:"context,omitempty"`
}

// Decision is AuthZEN §5.5. A successful evaluation is allow or deny;
// deny is not an HTTP error.
type Decision struct {
	Decision bool           `json:"decision"`
	Context  map[string]any `json:"context,omitempty"`
}

// Validate rejects a request that omits a required information-model field.
// AuthZEN §10.1.1: a missing required attribute is a Bad Request.
func (r EvaluationRequest) Validate() error {
	if r.Subject.Type == "" || r.Subject.ID == "" {
		return fmt.Errorf("subject.type and subject.id are required")
	}
	if r.Action.Name == "" {
		return fmt.Errorf("action.name is required")
	}
	if r.Resource.Type == "" || r.Resource.ID == "" {
		return fmt.Errorf("resource.type and resource.id are required")
	}
	return nil
}

// FromQuery maps a domain check onto an AuthZEN evaluation request.
// Resource type carries the Drive folder/document split; SaaS and Codehost
// use project and repo. context.domain selects the loaded snapshot.
func FromQuery(q domains.Query) EvaluationRequest {
	req := EvaluationRequest{
		Subject: Subject{Type: "user", ID: q.Principal},
		Action:  Action{Name: q.Action},
		Context: map[string]any{"domain": q.Domain},
	}
	switch q.Domain {
	case domains.Drive:
		kind, id, ok := strings.Cut(q.Resource, ":")
		if !ok {
			req.Resource = Resource{Type: "document", ID: q.Resource}
			return req
		}
		req.Resource = Resource{Type: kind, ID: id}
	case domains.SaaS:
		req.Resource = Resource{Type: "project", ID: q.Resource}
	case domains.Codehost:
		req.Resource = Resource{Type: "repo", ID: q.Resource}
	default:
		req.Resource = Resource{Type: "unknown", ID: q.Resource}
	}
	return req
}

// ToAuthz maps an AuthZEN request onto the shared Check query.
// Domain comes from context.domain, or from resource type when that is absent.
func ToAuthz(r EvaluationRequest) (authz.Query, error) {
	if err := r.Validate(); err != nil {
		return authz.Query{}, err
	}
	domain, err := domainOf(r)
	if err != nil {
		return authz.Query{}, err
	}
	resource := r.Resource.ID
	switch domain {
	case domains.Drive:
		resource = r.Resource.Type + ":" + r.Resource.ID
	case domains.SaaS, domains.Codehost:
	default:
		return authz.Query{}, fmt.Errorf("unknown domain %q", domain)
	}
	return authz.Query{
		Domain:    domain,
		Principal: r.Subject.ID,
		Action:    r.Action.Name,
		Resource:  resource,
	}, nil
}

func domainOf(r EvaluationRequest) (string, error) {
	if r.Context != nil {
		if v, ok := r.Context["domain"].(string); ok && v != "" {
			return v, nil
		}
	}
	switch r.Resource.Type {
	case "folder", "document":
		return domains.Drive, nil
	case "project":
		return domains.SaaS, nil
	case "repo":
		return domains.Codehost, nil
	default:
		return "", fmt.Errorf("cannot infer domain from resource type %q", r.Resource.Type)
	}
}

// DecodeRequest parses a JSON Access Evaluation body and ignores unknown fields.
func DecodeRequest(b []byte) (EvaluationRequest, error) {
	var req EvaluationRequest
	if err := json.Unmarshal(b, &req); err != nil {
		return EvaluationRequest{}, err
	}
	if err := req.Validate(); err != nil {
		return EvaluationRequest{}, err
	}
	return req, nil
}
