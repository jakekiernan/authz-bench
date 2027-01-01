package cedarauthz

import (
	"fmt"
	"strings"

	cedar "github.com/cedar-policy/cedar-go"

	"github.com/jakekiernan/authz-bench/internal/domains"
)

// LoadDrive emits one Cedar policy per grant. Folder nesting is entity
// parents, so `resource in Folder::"f"` covers descendants.
func LoadDrive(w domains.DriveWorld) (*Engine, error) {
	var b strings.Builder
	entities := cedar.EntityMap{}

	// If g1 lists group:g0, members of g0 are members of g1, so Group::g0
	// is a child of Group::g1.
	childGroups := map[string][]cedar.EntityUID{}
	userParents := map[string][]cedar.EntityUID{}
	for _, g := range w.Groups {
		for _, m := range g.Members {
			if gid, ok := strings.CutPrefix(m, "group:"); ok {
				childGroups[gid] = append(childGroups[gid], uid("Group", g.ID))
				continue
			}
			userParents[m] = append(userParents[m], uid("Group", g.ID))
		}
	}
	for _, u := range w.Users {
		entities[uid("User", u)] = entity("User", u, userParents[u]...)
	}
	for _, g := range w.Groups {
		entities[uid("Group", g.ID)] = entity("Group", g.ID, childGroups[g.ID]...)
	}

	for _, f := range w.Folders {
		var parents []cedar.EntityUID
		if f.Parent != "" {
			parents = append(parents, uid("Folder", f.Parent))
		}
		entities[uid("Folder", f.ID)] = entity("Folder", f.ID, parents...)
		fmt.Fprintf(&b, "permit (principal == User::%q, action in [Action::\"view\", Action::\"edit\"], resource in Folder::%q);\n", f.Owner, f.ID)
	}
	for _, d := range w.Documents {
		entities[uid("Document", d.ID)] = entity("Document", d.ID, uid("Folder", d.Parent))
		fmt.Fprintf(&b, "permit (principal == User::%q, action in [Action::\"view\", Action::\"edit\"], resource == Document::%q);\n", d.Owner, d.ID)
	}
	for _, g := range w.Grants {
		principal := cedarPrincipal(g.Subject)
		resource, err := cedarResourceScope(g.Object)
		if err != nil {
			return nil, err
		}
		actions := `Action::"view"`
		if g.Relation == "editor" {
			actions = `Action::"view", Action::"edit"`
		}
		fmt.Fprintf(&b, "permit (principal in %s, action in [%s], %s);\n", principal, actions, resource)
	}

	ps, err := parsePolicies(b.String())
	if err != nil {
		return nil, err
	}
	return &Engine{policies: ps, entities: entities}, nil
}

func cedarPrincipal(subject string) string {
	if gid, ok := strings.CutPrefix(subject, "group:"); ok {
		return fmt.Sprintf("Group::%q", gid)
	}
	return fmt.Sprintf("User::%q", subject)
}

func cedarResourceScope(object string) (string, error) {
	kind, id, ok := strings.Cut(object, ":")
	if !ok {
		return "", fmt.Errorf("bad object %q", object)
	}
	switch kind {
	case "folder":
		return fmt.Sprintf("resource in Folder::%q", id), nil
	case "document":
		return fmt.Sprintf("resource == Document::%q", id), nil
	default:
		return "", fmt.Errorf("bad object kind %q", kind)
	}
}

// LoadSaaS uses forbid for suspension so a later permit cannot reopen access.
func LoadSaaS(w domains.SaaSWorld) (*Engine, error) {
	var b strings.Builder
	entities := cedar.EntityMap{}

	for _, t := range w.Tenants {
		entities[uid("Org", t)] = entity("Org", t)
	}
	for _, u := range w.Users {
		parents := []cedar.EntityUID{uid("Org", u.Tenant)}
		entities[uid("User", u.ID)] = entity("User", u.ID, parents...)
		if u.Suspended {
			fmt.Fprintf(&b, "forbid (principal == User::%q, action, resource);\n", u.ID)
		}
		if u.OrgAdmin && !u.Suspended {
			fmt.Fprintf(&b, "permit (principal == User::%q, action in [Action::\"view\", Action::\"edit\"], resource in Org::%q);\n", u.ID, u.Tenant)
		}
	}
	userTenant := make(map[string]string, len(w.Users))
	for _, u := range w.Users {
		userTenant[u.ID] = u.Tenant
	}
	projectTenant := make(map[string]string, len(w.Projects))
	for _, p := range w.Projects {
		entities[uid("Project", p.ID)] = entity("Project", p.ID, uid("Org", p.Tenant))
		projectTenant[p.ID] = p.Tenant
	}
	for _, bind := range w.Bindings {
		// Bindings are not a tenant bypass. ReBAC intersects in_tenant and
		// OPA requires active_member of the project tenant.
		if userTenant[bind.User] == "" || userTenant[bind.User] != projectTenant[bind.Project] {
			continue
		}
		if bind.Permission == "edit" {
			fmt.Fprintf(&b, "permit (principal == User::%q, action in [Action::\"view\", Action::\"edit\"], resource == Project::%q);\n", bind.User, bind.Project)
		} else {
			fmt.Fprintf(&b, "permit (principal == User::%q, action == Action::\"view\", resource == Project::%q);\n", bind.User, bind.Project)
		}
	}

	ps, err := parsePolicies(b.String())
	if err != nil {
		return nil, err
	}
	return &Engine{policies: ps, entities: entities}, nil
}

// LoadCode nests child teams under parents so a parent-team grant covers child members.
func LoadCode(w domains.CodeWorld) (*Engine, error) {
	var b strings.Builder
	entities := cedar.EntityMap{}

	userParents := map[string][]cedar.EntityUID{}
	teamParents := map[string][]cedar.EntityUID{}
	for _, org := range w.Orgs {
		entities[uid("Org", org.ID)] = entity("Org", org.ID)
		for _, owner := range org.Owners {
			fmt.Fprintf(&b, "permit (principal == User::%q, action in [Action::\"read\", Action::\"write\", Action::\"admin\"], resource in Org::%q);\n", owner, org.ID)
		}
	}
	for _, team := range w.Teams {
		parents := []cedar.EntityUID{uid("Org", team.Org)}
		if team.Parent != "" {
			parents = append(parents, uid("Team", team.Parent))
		}
		teamParents[team.ID] = parents
		for _, m := range team.Members {
			userParents[m] = append(userParents[m], uid("Team", team.ID))
		}
	}
	for _, team := range w.Teams {
		entities[uid("Team", team.ID)] = entity("Team", team.ID, teamParents[team.ID]...)
	}
	for _, u := range w.Users {
		entities[uid("User", u)] = entity("User", u, userParents[u]...)
	}
	for _, repo := range w.Repos {
		entities[uid("Repo", repo.ID)] = entity("Repo", repo.ID, uid("Org", repo.Org))
	}
	for _, g := range w.Grants {
		principal := fmt.Sprintf("User::%q", g.Subject)
		if tid, ok := strings.CutPrefix(g.Subject, "team:"); ok {
			principal = fmt.Sprintf("Team::%q", tid)
			principal = "principal in " + principal
		} else {
			principal = "principal == " + principal
		}
		var actions string
		switch g.Role {
		case "admin":
			actions = `Action::"read", Action::"write", Action::"admin"`
		case "write":
			actions = `Action::"read", Action::"write"`
		default:
			actions = `Action::"read"`
		}
		fmt.Fprintf(&b, "permit (%s, action in [%s], resource == Repo::%q);\n", principal, actions, g.Repo)
	}

	ps, err := parsePolicies(b.String())
	if err != nil {
		return nil, err
	}
	return &Engine{policies: ps, entities: entities}, nil
}

// Load builds the Cedar engine for one domain.
func Load(w domains.World, domain string) (*Engine, error) {
	switch domain {
	case domains.Drive:
		return LoadDrive(w.Drive)
	case domains.SaaS:
		return LoadSaaS(w.SaaS)
	case domains.Codehost:
		return LoadCode(w.Codehost)
	default:
		return nil, fmt.Errorf("unknown domain %q", domain)
	}
}
