package domains

// Clone copies a world so a mutation cannot alias the generator output.
func Clone(w World) World {
	return World{
		Seed:     w.Seed,
		Drive:    cloneDrive(w.Drive),
		SaaS:     cloneSaaS(w.SaaS),
		Codehost: cloneCode(w.Codehost),
	}
}

func cloneDrive(w DriveWorld) DriveWorld {
	out := DriveWorld{
		Users:     append([]string(nil), w.Users...),
		Groups:    make([]DriveGroup, len(w.Groups)),
		Folders:   append([]DriveFolder(nil), w.Folders...),
		Documents: append([]DriveDocument(nil), w.Documents...),
		Grants:    append([]DriveGrant(nil), w.Grants...),
	}
	for i, g := range w.Groups {
		out.Groups[i] = DriveGroup{ID: g.ID, Members: append([]string(nil), g.Members...)}
	}
	return out
}

func cloneSaaS(w SaaSWorld) SaaSWorld {
	return SaaSWorld{
		Tenants:  append([]string(nil), w.Tenants...),
		Users:    append([]SaaSUser(nil), w.Users...),
		Projects: append([]SaaSProject(nil), w.Projects...),
		Bindings: append([]SaaSBinding(nil), w.Bindings...),
	}
}

func cloneCode(w CodeWorld) CodeWorld {
	out := CodeWorld{
		Users:  append([]string(nil), w.Users...),
		Orgs:   make([]CodeOrg, len(w.Orgs)),
		Teams:  make([]CodeTeam, len(w.Teams)),
		Repos:  append([]CodeRepo(nil), w.Repos...),
		Grants: append([]CodeGrant(nil), w.Grants...),
	}
	for i, o := range w.Orgs {
		out.Orgs[i] = CodeOrg{ID: o.ID, Owners: append([]string(nil), o.Owners...)}
	}
	for i, t := range w.Teams {
		out.Teams[i] = CodeTeam{ID: t.ID, Org: t.Org, Parent: t.Parent, Members: append([]string(nil), t.Members...)}
	}
	return out
}
