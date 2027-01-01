package domains

import "strings"

// DriveOracle is independent of the three engines so a shared mapping bug
// cannot hide behind three-way agreement.
func DriveOracle(w DriveWorld, user, action, resource string) bool {
	needEdit := action == "edit"
	if action != "view" && action != "edit" {
		return false
	}

	groups := userGroups(w, user)
	folderParent := map[string]string{}
	folderOwner := map[string]string{}
	for _, f := range w.Folders {
		folderParent[f.ID] = f.Parent
		folderOwner[f.ID] = f.Owner
	}
	docParent := map[string]string{}
	docOwner := map[string]string{}
	for _, d := range w.Documents {
		docParent[d.ID] = d.Parent
		docOwner[d.ID] = d.Owner
	}

	var walkFolder func(id string, edit bool) bool
	walkFolder = func(id string, edit bool) bool {
		if id == "" {
			return false
		}
		if folderOwner[id] == user {
			return true
		}
		rel := "viewer"
		if edit {
			rel = "editor"
		}
		if granted(w.Grants, "folder:"+id, rel, user, groups) {
			return true
		}
		if !edit && granted(w.Grants, "folder:"+id, "editor", user, groups) {
			return true
		}
		return walkFolder(folderParent[id], edit)
	}

	kind, id, ok := strings.Cut(resource, ":")
	if !ok {
		return false
	}
	switch kind {
	case "folder":
		return walkFolder(id, needEdit)
	case "document":
		if docOwner[id] == user {
			return true
		}
		rel := "viewer"
		if needEdit {
			rel = "editor"
		}
		if granted(w.Grants, resource, rel, user, groups) {
			return true
		}
		if !needEdit && granted(w.Grants, resource, "editor", user, groups) {
			return true
		}
		return walkFolder(docParent[id], needEdit)
	default:
		return false
	}
}

func granted(grants []DriveGrant, object, relation, user string, groups map[string]struct{}) bool {
	for _, g := range grants {
		if g.Object != object || g.Relation != relation {
			continue
		}
		if g.Subject == user {
			return true
		}
		if gid, ok := strings.CutPrefix(g.Subject, "group:"); ok {
			if _, member := groups[gid]; member {
				return true
			}
		}
	}
	return false
}

func userGroups(w DriveWorld, user string) map[string]struct{} {
	memberOf := map[string][]string{}
	for _, g := range w.Groups {
		for _, m := range g.Members {
			memberOf[m] = append(memberOf[m], g.ID)
		}
	}
	out := map[string]struct{}{}
	var walk func(key string)
	walk = func(key string) {
		for _, gid := range memberOf[key] {
			if _, seen := out[gid]; seen {
				continue
			}
			out[gid] = struct{}{}
			walk("group:" + gid)
		}
	}
	walk(user)
	return out
}

// SaaSOracle decides from the world, including tenant isolation and suspension.
func SaaSOracle(w SaaSWorld, userID, action, projectID string) bool {
	if action != "view" && action != "edit" {
		return false
	}
	var user *SaaSUser
	for i := range w.Users {
		if w.Users[i].ID == userID {
			user = &w.Users[i]
			break
		}
	}
	if user == nil || user.Suspended {
		return false
	}
	var project *SaaSProject
	for i := range w.Projects {
		if w.Projects[i].ID == projectID {
			project = &w.Projects[i]
			break
		}
	}
	if project == nil || project.Tenant != user.Tenant {
		return false
	}
	if user.OrgAdmin {
		return true
	}
	for _, b := range w.Bindings {
		if b.User != userID || b.Project != projectID {
			continue
		}
		if b.Permission == "edit" {
			return true
		}
		if b.Permission == "view" && action == "view" {
			return true
		}
	}
	return false
}

// CodeOracle decides from the world. Child team members inherit parent grants.
func CodeOracle(w CodeWorld, user, action, repoID string) bool {
	rank := map[string]int{"read": 1, "write": 2, "admin": 3}
	need, ok := rank[action]
	if !ok {
		return false
	}
	var repo *CodeRepo
	for i := range w.Repos {
		if w.Repos[i].ID == repoID {
			repo = &w.Repos[i]
			break
		}
	}
	if repo == nil {
		return false
	}
	for _, org := range w.Orgs {
		if org.ID != repo.Org {
			continue
		}
		for _, owner := range org.Owners {
			if owner == user {
				return true
			}
		}
	}

	teams := userTeams(w, user)
	best := 0
	for _, g := range w.Grants {
		if g.Repo != repoID {
			continue
		}
		hit := g.Subject == user
		if tid, ok := strings.CutPrefix(g.Subject, "team:"); ok {
			_, hit = teams[tid]
		}
		if hit && rank[g.Role] > best {
			best = rank[g.Role]
		}
	}
	return best >= need
}

func userTeams(w CodeWorld, user string) map[string]struct{} {
	children := map[string][]string{}
	direct := map[string][]string{}
	for _, t := range w.Teams {
		direct[t.ID] = t.Members
		if t.Parent != "" {
			children[t.Parent] = append(children[t.Parent], t.ID)
		}
	}
	var members func(team string, seen map[string]struct{}) map[string]struct{}
	members = func(team string, seen map[string]struct{}) map[string]struct{} {
		out := map[string]struct{}{}
		if _, ok := seen[team]; ok {
			return out
		}
		seen[team] = struct{}{}
		for _, m := range direct[team] {
			out[m] = struct{}{}
		}
		for _, child := range children[team] {
			for m := range members(child, seen) {
				out[m] = struct{}{}
			}
		}
		return out
	}
	out := map[string]struct{}{}
	for _, t := range w.Teams {
		if _, ok := members(t.ID, map[string]struct{}{})[user]; ok {
			out[t.ID] = struct{}{}
		}
	}
	return out
}

// Oracle dispatches by domain. Unknown domains deny.
func Oracle(w World, q Query) bool {
	switch q.Domain {
	case Drive:
		return DriveOracle(w.Drive, q.Principal, q.Action, q.Resource)
	case SaaS:
		return SaaSOracle(w.SaaS, q.Principal, q.Action, q.Resource)
	case Codehost:
		return CodeOracle(w.Codehost, q.Principal, q.Action, q.Resource)
	default:
		return false
	}
}
