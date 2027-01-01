package domains

import (
	"fmt"
	"strings"

	"github.com/jakekiernan/authz-bench/internal/rebac"
)

// DriveSchema inherits folder and document editors from parent editors.
func DriveSchema() rebac.Schema {
	return rebac.Schema{Namespaces: map[string]rebac.Namespace{
		"user": {Name: "user", Relations: map[string]rebac.Rewrite{
			"self": rebac.This{},
		}},
		"group": {Name: "group", Relations: map[string]rebac.Rewrite{
			"member": rebac.This{},
		}},
		"folder": {Name: "folder", Relations: map[string]rebac.Rewrite{
			"parent": rebac.This{},
			"owner":  rebac.This{},
			"editor": rebac.Union{Children: []rebac.Rewrite{
				rebac.This{},
				rebac.ComputedUserset{Relation: "owner"},
				rebac.TupleToUserset{Tupleset: "parent", Computed: "editor"},
			}},
			"viewer": rebac.Union{Children: []rebac.Rewrite{
				rebac.This{},
				rebac.ComputedUserset{Relation: "editor"},
				rebac.TupleToUserset{Tupleset: "parent", Computed: "viewer"},
			}},
		}},
		"document": {Name: "document", Relations: map[string]rebac.Rewrite{
			"parent": rebac.This{},
			"owner":  rebac.This{},
			"editor": rebac.Union{Children: []rebac.Rewrite{
				rebac.This{},
				rebac.ComputedUserset{Relation: "owner"},
				rebac.TupleToUserset{Tupleset: "parent", Computed: "editor"},
			}},
			"viewer": rebac.Union{Children: []rebac.Rewrite{
				rebac.This{},
				rebac.ComputedUserset{Relation: "editor"},
				rebac.TupleToUserset{Tupleset: "parent", Computed: "viewer"},
			}},
		}},
	}}
}

// SaaSSchema requires tenant membership after the grant check so a stale
// binding cannot cross orgs, and suspended users drop out of member.
func SaaSSchema() rebac.Schema {
	return rebac.Schema{Namespaces: map[string]rebac.Namespace{
		"user": {Name: "user", Relations: map[string]rebac.Rewrite{
			"self": rebac.This{},
		}},
		"org": {Name: "org", Relations: map[string]rebac.Rewrite{
			"admin":     rebac.This{},
			"suspended": rebac.This{},
			"member": rebac.Exclusion{
				Base:     rebac.This{},
				Subtract: rebac.ComputedUserset{Relation: "suspended"},
			},
		}},
		"project": {Name: "project", Relations: map[string]rebac.Rewrite{
			"org": rebac.This{},
			"editor": rebac.Union{Children: []rebac.Rewrite{
				rebac.This{},
				rebac.TupleToUserset{Tupleset: "org", Computed: "admin"},
			}},
			"viewer": rebac.Union{Children: []rebac.Rewrite{
				rebac.This{},
				rebac.ComputedUserset{Relation: "editor"},
			}},
			"in_tenant": rebac.TupleToUserset{Tupleset: "org", Computed: "member"},
			"can_edit": rebac.Intersection{Children: []rebac.Rewrite{
				rebac.ComputedUserset{Relation: "editor"},
				rebac.ComputedUserset{Relation: "in_tenant"},
			}},
			"can_view": rebac.Intersection{Children: []rebac.Rewrite{
				rebac.ComputedUserset{Relation: "viewer"},
				rebac.ComputedUserset{Relation: "in_tenant"},
			}},
		}},
	}}
}

// CodeSchema treats child team members as members of the parent team.
func CodeSchema() rebac.Schema {
	return rebac.Schema{Namespaces: map[string]rebac.Namespace{
		"user": {Name: "user", Relations: map[string]rebac.Rewrite{
			"self": rebac.This{},
		}},
		"org": {Name: "org", Relations: map[string]rebac.Rewrite{
			"owner": rebac.This{},
		}},
		"team": {Name: "team", Relations: map[string]rebac.Rewrite{
			"org":    rebac.This{},
			"parent": rebac.This{},
			"member": rebac.This{},
		}},
		"repo": {Name: "repo", Relations: map[string]rebac.Rewrite{
			"org": rebac.This{},
			"admin": rebac.Union{Children: []rebac.Rewrite{
				rebac.This{},
				rebac.TupleToUserset{Tupleset: "org", Computed: "owner"},
			}},
			"writer": rebac.Union{Children: []rebac.Rewrite{
				rebac.This{},
				rebac.ComputedUserset{Relation: "admin"},
			}},
			"reader": rebac.Union{Children: []rebac.Rewrite{
				rebac.This{},
				rebac.ComputedUserset{Relation: "writer"},
			}},
		}},
	}}
}

// DriveTuples encodes a Drive world as relationship tuples.
func DriveTuples(w DriveWorld) ([]rebac.Tuple, error) {
	var out []rebac.Tuple
	add := func(raw string) error {
		t, err := rebac.ParseTuple(raw)
		if err != nil {
			return err
		}
		out = append(out, t)
		return nil
	}
	for _, g := range w.Groups {
		for _, m := range g.Members {
			var sub string
			if !strings.HasPrefix(m, "group:") {
				sub = "user:" + m
			} else {
				sub = m + "#member"
			}
			if err := add(fmt.Sprintf("group:%s#member@%s", g.ID, sub)); err != nil {
				return nil, err
			}
		}
	}
	for _, f := range w.Folders {
		if err := add(fmt.Sprintf("folder:%s#owner@user:%s", f.ID, f.Owner)); err != nil {
			return nil, err
		}
		if f.Parent != "" {
			if err := add(fmt.Sprintf("folder:%s#parent@folder:%s", f.ID, f.Parent)); err != nil {
				return nil, err
			}
		}
	}
	for _, d := range w.Documents {
		if err := add(fmt.Sprintf("document:%s#owner@user:%s", d.ID, d.Owner)); err != nil {
			return nil, err
		}
		if err := add(fmt.Sprintf("document:%s#parent@folder:%s", d.ID, d.Parent)); err != nil {
			return nil, err
		}
	}
	for _, g := range w.Grants {
		sub := g.Subject
		if strings.HasPrefix(sub, "group:") {
			sub += "#member"
		} else {
			sub = "user:" + sub
		}
		if err := add(fmt.Sprintf("%s#%s@%s", g.Object, g.Relation, sub)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SaaSTuples encodes a SaaS world as relationship tuples.
func SaaSTuples(w SaaSWorld) ([]rebac.Tuple, error) {
	var out []rebac.Tuple
	add := func(raw string) error {
		t, err := rebac.ParseTuple(raw)
		if err != nil {
			return err
		}
		out = append(out, t)
		return nil
	}
	for _, tenant := range w.Tenants {
		for _, u := range w.Users {
			if u.Tenant != tenant {
				continue
			}
			if err := add(fmt.Sprintf("org:%s#member@user:%s", tenant, u.ID)); err != nil {
				return nil, err
			}
			if u.OrgAdmin {
				if err := add(fmt.Sprintf("org:%s#admin@user:%s", tenant, u.ID)); err != nil {
					return nil, err
				}
			}
			if u.Suspended {
				if err := add(fmt.Sprintf("org:%s#suspended@user:%s", tenant, u.ID)); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, p := range w.Projects {
		if err := add(fmt.Sprintf("project:%s#org@org:%s", p.ID, p.Tenant)); err != nil {
			return nil, err
		}
	}
	for _, b := range w.Bindings {
		rel := "viewer"
		if b.Permission == "edit" {
			rel = "editor"
		}
		if err := add(fmt.Sprintf("project:%s#%s@user:%s", b.Project, rel, b.User)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// CodeTuples encodes a Codehost world as relationship tuples.
func CodeTuples(w CodeWorld) ([]rebac.Tuple, error) {
	var out []rebac.Tuple
	add := func(raw string) error {
		t, err := rebac.ParseTuple(raw)
		if err != nil {
			return err
		}
		out = append(out, t)
		return nil
	}
	for _, org := range w.Orgs {
		for _, owner := range org.Owners {
			if err := add(fmt.Sprintf("org:%s#owner@user:%s", org.ID, owner)); err != nil {
				return nil, err
			}
		}
	}
	for _, team := range w.Teams {
		if err := add(fmt.Sprintf("team:%s#org@org:%s", team.ID, team.Org)); err != nil {
			return nil, err
		}
		if team.Parent != "" {
			if err := add(fmt.Sprintf("team:%s#parent@team:%s", team.ID, team.Parent)); err != nil {
				return nil, err
			}
			if err := add(fmt.Sprintf("team:%s#member@team:%s#member", team.Parent, team.ID)); err != nil {
				return nil, err
			}
		}
		for _, m := range team.Members {
			if err := add(fmt.Sprintf("team:%s#member@user:%s", team.ID, m)); err != nil {
				return nil, err
			}
		}
	}
	for _, repo := range w.Repos {
		if err := add(fmt.Sprintf("repo:%s#org@org:%s", repo.ID, repo.Org)); err != nil {
			return nil, err
		}
	}
	for _, g := range w.Grants {
		rel := "reader"
		switch g.Role {
		case "write":
			rel = "writer"
		case "admin":
			rel = "admin"
		}
		sub := "user:" + g.Subject
		if strings.HasPrefix(g.Subject, "team:") {
			sub = g.Subject + "#member"
		}
		if err := add(fmt.Sprintf("repo:%s#%s@%s", g.Repo, rel, sub)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// RebacCheck maps a domain query onto a tuple check. Unknown actions error.
func RebacCheck(q Query) (rebac.CheckRequest, error) {
	sub := rebac.Subject{Object: rebac.Object{Namespace: "user", ID: q.Principal}}
	switch q.Domain {
	case Drive:
		obj, err := rebac.ParseObject(q.Resource)
		if err != nil {
			return rebac.CheckRequest{}, err
		}
		rel := ""
		switch q.Action {
		case "view":
			rel = "viewer"
		case "edit":
			rel = "editor"
		default:
			return rebac.CheckRequest{}, fmt.Errorf("unknown drive action %q", q.Action)
		}
		return rebac.CheckRequest{Object: obj, Relation: rel, Subject: sub}, nil
	case SaaS:
		rel := ""
		switch q.Action {
		case "view":
			rel = "can_view"
		case "edit":
			rel = "can_edit"
		default:
			return rebac.CheckRequest{}, fmt.Errorf("unknown saas action %q", q.Action)
		}
		return rebac.CheckRequest{
			Object:   rebac.Object{Namespace: "project", ID: q.Resource},
			Relation: rel,
			Subject:  sub,
		}, nil
	case Codehost:
		rel := ""
		switch q.Action {
		case "read":
			rel = "reader"
		case "write":
			rel = "writer"
		case "admin":
			rel = "admin"
		default:
			return rebac.CheckRequest{}, fmt.Errorf("unknown codehost action %q", q.Action)
		}
		return rebac.CheckRequest{
			Object:   rebac.Object{Namespace: "repo", ID: q.Resource},
			Relation: rel,
			Subject:  sub,
		}, nil
	default:
		return rebac.CheckRequest{}, fmt.Errorf("unknown domain %q", q.Domain)
	}
}
