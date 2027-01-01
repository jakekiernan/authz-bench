package saas

import rego.v1

default allow := false

allow if {
	input.action == "view"
	can_view(input.user, input.resource)
}

allow if {
	input.action == "edit"
	can_edit(input.user, input.resource)
}

active_member(user, tenant) if {
	u := data.saas.users[user]
	u.tenant == tenant
	not u.suspended
}

can_edit(user, project) if {
	p := data.saas.projects[project]
	active_member(user, p.tenant)
	data.saas.users[user].org_admin
}

can_edit(user, project) if {
	p := data.saas.projects[project]
	active_member(user, p.tenant)
	some b in data.saas.bindings
	b.user == user
	b.project == project
	b.permission == "edit"
}

can_view(user, project) if can_edit(user, project)

can_view(user, project) if {
	p := data.saas.projects[project]
	active_member(user, p.tenant)
	some b in data.saas.bindings
	b.user == user
	b.project == project
	b.permission == "view"
}
