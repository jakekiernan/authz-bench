package domains

import "math/rand/v2"

// Queries returns a deterministic mix of checks across the three domains.
func Queries(w World, n int, seed uint64) []Query {
	r := rand.New(rand.NewPCG(seed, 17))
	out := make([]Query, 0, n)
	for i := 0; i < n; i++ {
		switch i % 3 {
		case 0:
			out = append(out, driveQuery(w.Drive, r))
		case 1:
			out = append(out, saasQuery(w.SaaS, r))
		default:
			out = append(out, codeQuery(w.Codehost, r))
		}
	}
	return out
}

func driveQuery(w DriveWorld, r *rand.Rand) Query {
	q := Query{Domain: Drive, Principal: pick(r, w.Users), Action: "view"}
	if r.IntN(2) == 0 {
		q.Action = "edit"
	}
	if r.IntN(2) == 0 && len(w.Folders) > 0 {
		q.Resource = "folder:" + pick(r, w.Folders).ID
	} else if len(w.Documents) > 0 {
		q.Resource = "document:" + pick(r, w.Documents).ID
	} else {
		q.Resource = "folder:" + pick(r, w.Folders).ID
	}
	return q
}

func saasQuery(w SaaSWorld, r *rand.Rand) Query {
	u := pick(r, w.Users)
	p := pick(r, w.Projects)
	action := "view"
	if r.IntN(2) == 0 {
		action = "edit"
	}
	return Query{Domain: SaaS, Principal: u.ID, Action: action, Resource: p.ID}
}

func codeQuery(w CodeWorld, r *rand.Rand) Query {
	actions := []string{"read", "write", "admin"}
	return Query{
		Domain:    Codehost,
		Principal: pick(r, w.Users),
		Action:    actions[r.IntN(len(actions))],
		Resource:  pick(r, w.Repos).ID,
	}
}

// PropertyQueries are checks whose answers follow from the model, not from an engine.
func PropertyQueries(w World) []struct {
	Query Query
	Want  bool
	Why   string
} {
	var out []struct {
		Query Query
		Want  bool
		Why   string
	}

	if len(w.Drive.Documents) > 0 && len(w.Drive.Users) > 0 {
		d := w.Drive.Documents[0]
		out = append(out, struct {
			Query Query
			Want  bool
			Why   string
		}{
			Query: Query{Domain: Drive, Principal: d.Owner, Action: "edit", Resource: "document:" + d.ID},
			Want:  true,
			Why:   "document owner can edit",
		})
		stranger := w.Drive.Users[len(w.Drive.Users)-1]
		if stranger != d.Owner && !DriveOracle(w.Drive, stranger, "edit", "document:"+d.ID) {
			out = append(out, struct {
				Query Query
				Want  bool
				Why   string
			}{
				Query: Query{Domain: Drive, Principal: stranger, Action: "edit", Resource: "document:" + d.ID},
				Want:  false,
				Why:   "unrelated user cannot edit document",
			})
		}
	}

	for _, u := range w.SaaS.Users {
		for _, p := range w.SaaS.Projects {
			if u.Tenant != p.Tenant {
				out = append(out, struct {
					Query Query
					Want  bool
					Why   string
				}{
					Query: Query{Domain: SaaS, Principal: u.ID, Action: "view", Resource: p.ID},
					Want:  false,
					Why:   "cross-tenant view denied",
				})
				break
			}
		}
	}

	for _, org := range w.Codehost.Orgs {
		if len(org.Owners) == 0 {
			continue
		}
		for _, repo := range w.Codehost.Repos {
			if repo.Org == org.ID {
				out = append(out, struct {
					Query Query
					Want  bool
					Why   string
				}{
					Query: Query{Domain: Codehost, Principal: org.Owners[0], Action: "admin", Resource: repo.ID},
					Want:  true,
					Why:   "org owner administers org repo",
				})
				break
			}
		}
	}
	return out
}
