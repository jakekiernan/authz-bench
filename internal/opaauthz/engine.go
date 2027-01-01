// Package opaauthz prepares Rego and evaluates data.drive/saas/codehost.allow.
package opaauthz

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/open-policy-agent/opa/v1/rego"
	"github.com/open-policy-agent/opa/v1/storage/inmem"

	"github.com/jakekiernan/authz-bench/internal/authz"
	"github.com/jakekiernan/authz-bench/internal/domains"
)

// Engine holds a prepared query for one domain.
type Engine struct {
	domain   string
	prepared rego.PreparedEvalQuery
}

// Name returns "opa".
func (e *Engine) Name() string { return "opa" }

// Check evaluates the prepared allow query.
func (e *Engine) Check(ctx context.Context, q authz.Query) (bool, error) {
	if q.Domain != e.domain {
		return false, fmt.Errorf("opa engine loaded for %s, query domain %s", e.domain, q.Domain)
	}
	input := map[string]any{
		"user":     q.Principal,
		"action":   q.Action,
		"resource": q.Resource,
	}
	rs, err := e.prepared.Eval(ctx, rego.EvalInput(input))
	if err != nil {
		return false, err
	}
	if len(rs) == 0 {
		return false, nil
	}
	allowed, ok := rs[0].Expressions[0].Value.(bool)
	if !ok {
		return false, fmt.Errorf("opa result is %T, want bool", rs[0].Expressions[0].Value)
	}
	return allowed, nil
}

// Load compiles the domain module against the generated data document.
func Load(ctx context.Context, w domains.World, domain, policyDir string) (*Engine, error) {
	module, query, data, err := domainBundle(w, domain)
	if err != nil {
		return nil, err
	}
	src, err := os.ReadFile(filepath.Join(policyDir, module))
	if err != nil {
		return nil, err
	}
	store := inmem.NewFromObject(data)
	r := rego.New(
		rego.Query(query),
		rego.Module(module, string(src)),
		rego.Store(store),
	)
	prepared, err := r.PrepareForEval(ctx)
	if err != nil {
		return nil, fmt.Errorf("prepare %s: %w", domain, err)
	}
	return &Engine{domain: domain, prepared: prepared}, nil
}

func domainBundle(w domains.World, domain string) (module, query string, data map[string]any, err error) {
	switch domain {
	case domains.Drive:
		return "drive.rego", "data.drive.allow", map[string]any{"drive": driveData(w.Drive)}, nil
	case domains.SaaS:
		return "saas.rego", "data.saas.allow", map[string]any{"saas": saasData(w.SaaS)}, nil
	case domains.Codehost:
		return "codehost.rego", "data.codehost.allow", map[string]any{"codehost": codeData(w.Codehost)}, nil
	default:
		return "", "", nil, fmt.Errorf("unknown domain %q", domain)
	}
}

func driveData(w domains.DriveWorld) map[string]any {
	folders := map[string]any{}
	owners := map[string]any{}
	parents := map[string]any{}
	for _, f := range w.Folders {
		folders[f.ID] = map[string]any{"parent": f.Parent, "owner": f.Owner}
		owners["folder:"+f.ID] = f.Owner
		if f.Parent != "" {
			parents["folder:"+f.ID] = []any{"folder:" + f.Parent}
		} else {
			// graph.reachable only walks vertices that appear as keys.
			parents["folder:"+f.ID] = []any{}
		}
	}
	docs := map[string]any{}
	for _, d := range w.Documents {
		docs[d.ID] = map[string]any{"parent": d.Parent, "owner": d.Owner}
		owners["document:"+d.ID] = d.Owner
		parents["document:"+d.ID] = []any{"folder:" + d.Parent}
	}
	groups := map[string]any{}
	groupGraph := map[string]any{}
	addEdge := func(from, to string) {
		cur, _ := groupGraph[from].([]any)
		groupGraph[from] = append(cur, to)
	}
	for _, g := range w.Groups {
		if _, ok := groupGraph["group:"+g.ID]; !ok {
			groupGraph["group:"+g.ID] = []any{}
		}
		members := make([]any, len(g.Members))
		for i, m := range g.Members {
			members[i] = m
			if gid, ok := strings.CutPrefix(m, "group:"); ok {
				addEdge("group:"+gid, "group:"+g.ID)
			} else {
				addEdge(m, "group:"+g.ID)
			}
		}
		groups[g.ID] = members
	}
	grants := make([]any, len(w.Grants))
	for i, g := range w.Grants {
		grants[i] = map[string]any{"object": g.Object, "relation": g.Relation, "subject": g.Subject}
	}
	return map[string]any{
		"folders": folders, "documents": docs, "groups": groups, "grants": grants,
		"owners": owners, "parents": parents, "group_graph": groupGraph,
	}
}

func saasData(w domains.SaaSWorld) map[string]any {
	users := map[string]any{}
	for _, u := range w.Users {
		users[u.ID] = map[string]any{"tenant": u.Tenant, "org_admin": u.OrgAdmin, "suspended": u.Suspended}
	}
	projects := map[string]any{}
	for _, p := range w.Projects {
		projects[p.ID] = map[string]any{"tenant": p.Tenant}
	}
	bindings := make([]any, len(w.Bindings))
	for i, b := range w.Bindings {
		bindings[i] = map[string]any{"user": b.User, "project": b.Project, "permission": b.Permission}
	}
	return map[string]any{"users": users, "projects": projects, "bindings": bindings}
}

func codeData(w domains.CodeWorld) map[string]any {
	orgs := map[string]any{}
	for _, o := range w.Orgs {
		owners := make([]any, len(o.Owners))
		for i, owner := range o.Owners {
			owners[i] = owner
		}
		orgs[o.ID] = map[string]any{"owners": owners}
	}
	teams := map[string]any{}
	teamGraph := map[string]any{}
	addEdge := func(from, to string) {
		cur, _ := teamGraph[from].([]any)
		teamGraph[from] = append(cur, to)
	}
	for _, t := range w.Teams {
		members := make([]any, len(t.Members))
		for i, m := range t.Members {
			members[i] = m
			addEdge(m, "team:"+t.ID)
		}
		if _, ok := teamGraph["team:"+t.ID]; !ok {
			teamGraph["team:"+t.ID] = []any{}
		}
		if t.Parent != "" {
			addEdge("team:"+t.ID, "team:"+t.Parent)
		}
		teams[t.ID] = map[string]any{"org": t.Org, "parent": t.Parent, "members": members}
	}
	repos := map[string]any{}
	for _, r := range w.Repos {
		repos[r.ID] = map[string]any{"org": r.Org}
	}
	grants := make([]any, len(w.Grants))
	for i, g := range w.Grants {
		grants[i] = map[string]any{"repo": g.Repo, "role": g.Role, "subject": g.Subject}
	}
	return map[string]any{"orgs": orgs, "teams": teams, "repos": repos, "grants": grants, "team_graph": teamGraph}
}
