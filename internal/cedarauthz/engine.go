// Package cedarauthz evaluates generated Cedar policies with cedar-go.
package cedarauthz

import (
	"context"
	"fmt"
	"strings"

	cedar "github.com/cedar-policy/cedar-go"
	"github.com/cedar-policy/cedar-go/types"

	"github.com/jakekiernan/authz-bench/internal/authz"
	"github.com/jakekiernan/authz-bench/internal/domains"
)

// Engine is a loaded Cedar policy set and entity snapshot.
type Engine struct {
	policies *cedar.PolicySet
	entities cedar.EntityMap
}

// Name returns "cedar".
func (e *Engine) Name() string { return "cedar" }

// Check denies unknown actions and malformed resources.
func (e *Engine) Check(_ context.Context, q authz.Query) (bool, error) {
	req, err := requestFor(q)
	if err != nil {
		// Unknown actions and malformed resources deny rather than error,
		// matching the other engines' fail-closed Check path.
		return false, nil
	}
	decision, diag := cedar.Authorize(e.policies, e.entities, req)
	if len(diag.Errors) > 0 {
		return false, fmt.Errorf("cedar eval: %s", diag.Errors[0].Message)
	}
	return decision == cedar.Allow, nil
}

func requestFor(q authz.Query) (cedar.Request, error) {
	switch q.Domain {
	case domains.Drive:
		resType, resID, ok := strings.Cut(q.Resource, ":")
		if !ok {
			return cedar.Request{}, fmt.Errorf("drive resource %q", q.Resource)
		}
		cedarType := "Document"
		if resType == "folder" {
			cedarType = "Folder"
		} else if resType != "document" {
			return cedar.Request{}, fmt.Errorf("drive resource type %q", resType)
		}
		if q.Action != "view" && q.Action != "edit" {
			return cedar.Request{}, fmt.Errorf("unknown drive action %q", q.Action)
		}
		return cedar.Request{
			Principal: cedar.NewEntityUID("User", types.String(q.Principal)),
			Action:    cedar.NewEntityUID("Action", types.String(q.Action)),
			Resource:  cedar.NewEntityUID(types.EntityType(cedarType), types.String(resID)),
			Context:   cedar.NewRecord(cedar.RecordMap{}),
		}, nil
	case domains.SaaS:
		if q.Action != "view" && q.Action != "edit" {
			return cedar.Request{}, fmt.Errorf("unknown saas action %q", q.Action)
		}
		return cedar.Request{
			Principal: cedar.NewEntityUID("User", types.String(q.Principal)),
			Action:    cedar.NewEntityUID("Action", types.String(q.Action)),
			Resource:  cedar.NewEntityUID("Project", types.String(q.Resource)),
			Context:   cedar.NewRecord(cedar.RecordMap{}),
		}, nil
	case domains.Codehost:
		if q.Action != "read" && q.Action != "write" && q.Action != "admin" {
			return cedar.Request{}, fmt.Errorf("unknown codehost action %q", q.Action)
		}
		return cedar.Request{
			Principal: cedar.NewEntityUID("User", types.String(q.Principal)),
			Action:    cedar.NewEntityUID("Action", types.String(q.Action)),
			Resource:  cedar.NewEntityUID("Repo", types.String(q.Resource)),
			Context:   cedar.NewRecord(cedar.RecordMap{}),
		}, nil
	default:
		return cedar.Request{}, fmt.Errorf("unknown domain %q", q.Domain)
	}
}

func parsePolicies(src string) (*cedar.PolicySet, error) {
	ps, err := cedar.NewPolicySetFromBytes("generated.cedar", []byte(src))
	if err != nil {
		return nil, fmt.Errorf("parse cedar: %w", err)
	}
	return ps, nil
}

func entity(typ, id string, parents ...cedar.EntityUID) cedar.Entity {
	return cedar.Entity{
		UID:        cedar.NewEntityUID(types.EntityType(typ), types.String(id)),
		Parents:    cedar.NewEntityUIDSet(parents...),
		Attributes: cedar.NewRecord(cedar.RecordMap{}),
		Tags:       cedar.NewRecord(cedar.RecordMap{}),
	}
}

func uid(typ, id string) cedar.EntityUID {
	return cedar.NewEntityUID(types.EntityType(typ), types.String(id))
}
