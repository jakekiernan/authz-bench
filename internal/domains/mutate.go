package domains

import "math/rand/v2"

// Mutate applies one random model change. Cross-tenant SaaS bindings are
// allowed in the mutated world so engines must still deny them.
func Mutate(w World, r *rand.Rand) World {
	out := Clone(w)
	switch r.IntN(8) {
	case 0:
		mutateDriveGrant(&out.Drive, r)
	case 1:
		dropDriveGrant(&out.Drive, r)
	case 2:
		toggleSuspend(&out.SaaS, r)
	case 3:
		addSaaSBinding(&out.SaaS, r, false)
	case 4:
		addSaaSBinding(&out.SaaS, r, true)
	case 5:
		dropSaaSBinding(&out.SaaS, r)
	case 6:
		mutateCodeGrant(&out.Codehost, r)
	default:
		dropCodeGrant(&out.Codehost, r)
	}
	return out
}

func mutateDriveGrant(w *DriveWorld, r *rand.Rand) {
	if len(w.Users) == 0 || (len(w.Folders) == 0 && len(w.Documents) == 0) {
		return
	}
	g := DriveGrant{Relation: "viewer", Subject: pick(r, w.Users)}
	if r.IntN(2) == 0 {
		g.Relation = "editor"
	}
	if len(w.Documents) > 0 && (len(w.Folders) == 0 || r.IntN(2) == 0) {
		g.Object = "document:" + pick(r, w.Documents).ID
	} else {
		g.Object = "folder:" + pick(r, w.Folders).ID
	}
	w.Grants = append(w.Grants, g)
}

func dropDriveGrant(w *DriveWorld, r *rand.Rand) {
	if len(w.Grants) == 0 {
		return
	}
	i := r.IntN(len(w.Grants))
	w.Grants = append(w.Grants[:i], w.Grants[i+1:]...)
}

func toggleSuspend(w *SaaSWorld, r *rand.Rand) {
	if len(w.Users) == 0 {
		return
	}
	i := r.IntN(len(w.Users))
	w.Users[i].Suspended = !w.Users[i].Suspended
}

func addSaaSBinding(w *SaaSWorld, r *rand.Rand, crossTenant bool) {
	if len(w.Users) == 0 || len(w.Projects) == 0 {
		return
	}
	u := pick(r, w.Users)
	var candidates []SaaSProject
	for _, p := range w.Projects {
		same := u.Tenant == p.Tenant
		if crossTenant && !same {
			candidates = append(candidates, p)
		}
		if !crossTenant && same {
			candidates = append(candidates, p)
		}
	}
	if len(candidates) == 0 {
		return
	}
	perm := "view"
	if r.IntN(2) == 0 {
		perm = "edit"
	}
	w.Bindings = append(w.Bindings, SaaSBinding{User: u.ID, Project: pick(r, candidates).ID, Permission: perm})
}

func dropSaaSBinding(w *SaaSWorld, r *rand.Rand) {
	if len(w.Bindings) == 0 {
		return
	}
	i := r.IntN(len(w.Bindings))
	w.Bindings = append(w.Bindings[:i], w.Bindings[i+1:]...)
}

func mutateCodeGrant(w *CodeWorld, r *rand.Rand) {
	if len(w.Repos) == 0 || len(w.Users) == 0 {
		return
	}
	roles := []string{"read", "write", "admin"}
	w.Grants = append(w.Grants, CodeGrant{
		Repo:    pick(r, w.Repos).ID,
		Role:    roles[r.IntN(len(roles))],
		Subject: pick(r, w.Users),
	})
}

func dropCodeGrant(w *CodeWorld, r *rand.Rand) {
	if len(w.Grants) == 0 {
		return
	}
	i := r.IntN(len(w.Grants))
	w.Grants = append(w.Grants[:i], w.Grants[i+1:]...)
}

// IsolationQueries are SaaS checks that must deny: cross-tenant pairs and
// suspended users, including after a cross-tenant binding is present.
func IsolationQueries(w World) []Query {
	var out []Query
	for _, u := range w.SaaS.Users {
		for _, p := range w.SaaS.Projects {
			if u.Tenant != p.Tenant {
				out = append(out, Query{Domain: SaaS, Principal: u.ID, Action: "view", Resource: p.ID})
				out = append(out, Query{Domain: SaaS, Principal: u.ID, Action: "edit", Resource: p.ID})
			}
		}
		if u.Suspended {
			for _, p := range w.SaaS.Projects {
				if u.Tenant == p.Tenant {
					out = append(out, Query{Domain: SaaS, Principal: u.ID, Action: "edit", Resource: p.ID})
					break
				}
			}
		}
	}
	return out
}
