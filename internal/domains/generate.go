package domains

import (
	"fmt"
	"math/rand/v2"
)

// Generate is deterministic for a given seed and size.
func Generate(seed uint64, size Size) World {
	r := rng(seed)
	return World{
		Seed:     seed,
		Drive:    generateDrive(r, size),
		SaaS:     generateSaaS(r, size),
		Codehost: generateCode(r, size),
	}
}

func generateDrive(r *rand.Rand, size Size) DriveWorld {
	users := ids("user", size.DriveUsers)
	groups := make([]DriveGroup, size.DriveGroups)
	for i := range groups {
		groups[i].ID = fmt.Sprintf("g%d", i)
		n := 1 + r.IntN(3)
		for j := 0; j < n; j++ {
			groups[i].Members = append(groups[i].Members, pick(r, users))
		}
		if i > 0 && r.IntN(2) == 0 {
			groups[i].Members = append(groups[i].Members, "group:"+groups[r.IntN(i)].ID)
		}
	}

	folders := make([]DriveFolder, size.DriveFolders)
	for i := range folders {
		folders[i].ID = fmt.Sprintf("f%d", i)
		folders[i].Owner = pick(r, users)
		if i == 0 {
			continue
		}
		window := size.DriveDepth
		if window < 1 {
			window = 1
		}
		lo := i - window
		if lo < 0 {
			lo = 0
		}
		folders[i].Parent = folders[lo+r.IntN(i-lo)].ID
	}

	docs := make([]DriveDocument, size.DriveDocs)
	for i := range docs {
		docs[i].ID = fmt.Sprintf("d%d", i)
		docs[i].Owner = pick(r, users)
		docs[i].Parent = pick(r, folders).ID
	}

	var grants []DriveGrant
	nGrants := size.DriveFolders/2 + size.DriveDocs/3
	for i := 0; i < nGrants; i++ {
		g := DriveGrant{Relation: "viewer"}
		if r.IntN(3) == 0 {
			g.Relation = "editor"
		}
		if r.IntN(2) == 0 {
			g.Object = "folder:" + pick(r, folders).ID
		} else {
			g.Object = "document:" + pick(r, docs).ID
		}
		if len(groups) > 0 && r.IntN(3) == 0 {
			g.Subject = "group:" + pick(r, groups).ID
		} else {
			g.Subject = pick(r, users)
		}
		grants = append(grants, g)
	}

	return DriveWorld{Users: users, Groups: groups, Folders: folders, Documents: docs, Grants: grants}
}

func generateSaaS(r *rand.Rand, size Size) SaaSWorld {
	tenants := ids("t", size.SaaSTenants)
	users := make([]SaaSUser, size.SaaSUsers)
	for i := range users {
		users[i] = SaaSUser{
			ID:        fmt.Sprintf("u%d", i),
			Tenant:    pick(r, tenants),
			OrgAdmin:  r.IntN(8) == 0,
			Suspended: r.IntN(12) == 0,
		}
	}
	for _, tenant := range tenants {
		found := false
		for _, u := range users {
			if u.Tenant == tenant && u.OrgAdmin && !u.Suspended {
				found = true
				break
			}
		}
		if !found {
			for i := range users {
				if users[i].Tenant == tenant {
					users[i].OrgAdmin = true
					users[i].Suspended = false
					found = true
					break
				}
			}
		}
		if !found {
			users = append(users, SaaSUser{ID: "admin-" + tenant, Tenant: tenant, OrgAdmin: true})
		}
	}

	projects := make([]SaaSProject, size.SaaSProjects)
	for i := range projects {
		projects[i] = SaaSProject{ID: fmt.Sprintf("p%d", i), Tenant: pick(r, tenants)}
	}

	var bindings []SaaSBinding
	for i := 0; i < size.SaaSProjects; i++ {
		u := pick(r, users)
		p := projects[i]
		if u.Tenant != p.Tenant {
			continue
		}
		perm := "view"
		if r.IntN(2) == 0 {
			perm = "edit"
		}
		bindings = append(bindings, SaaSBinding{User: u.ID, Project: p.ID, Permission: perm})
	}

	return SaaSWorld{Tenants: tenants, Users: users, Projects: projects, Bindings: bindings}
}

func generateCode(r *rand.Rand, size Size) CodeWorld {
	users := ids("dev", size.CodeUsers)
	orgs := make([]CodeOrg, size.CodeOrgs)
	for i := range orgs {
		orgs[i].ID = fmt.Sprintf("org%d", i)
		orgs[i].Owners = []string{pick(r, users)}
	}
	teams := make([]CodeTeam, size.CodeTeams)
	for i := range teams {
		org := pick(r, orgs)
		teams[i] = CodeTeam{ID: fmt.Sprintf("team%d", i), Org: org.ID}
		n := 1 + r.IntN(3)
		for j := 0; j < n; j++ {
			teams[i].Members = append(teams[i].Members, pick(r, users))
		}
		if i > 0 && r.IntN(2) == 0 {
			parent := teams[r.IntN(i)]
			if parent.Org == org.ID {
				teams[i].Parent = parent.ID
			}
		}
	}
	repos := make([]CodeRepo, size.CodeRepos)
	for i := range repos {
		org := pick(r, orgs)
		repos[i] = CodeRepo{ID: fmt.Sprintf("%s/repo%d", org.ID, i), Org: org.ID}
	}
	var grants []CodeGrant
	roles := []string{"read", "write", "admin"}
	for i := 0; i < size.CodeRepos; i++ {
		g := CodeGrant{Repo: repos[i].ID, Role: roles[r.IntN(len(roles))]}
		if len(teams) > 0 && r.IntN(2) == 0 {
			g.Subject = "team:" + pick(r, teams).ID
		} else {
			g.Subject = pick(r, users)
		}
		grants = append(grants, g)
	}
	return CodeWorld{Users: users, Orgs: orgs, Teams: teams, Repos: repos, Grants: grants}
}

func ids(prefix string, n int) []string {
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = fmt.Sprintf("%s%d", prefix, i)
	}
	return out
}
