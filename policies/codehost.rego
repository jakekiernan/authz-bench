package codehost

import rego.v1

# Nested teams use graph.reachable; recursive rules do not compile.

default allow := false

allow if {
	input.action == "read"
	role_at_least(input.user, input.resource, 1)
}

allow if {
	input.action == "write"
	role_at_least(input.user, input.resource, 2)
}

allow if {
	input.action == "admin"
	role_at_least(input.user, input.resource, 3)
}

role_at_least(user, repo, need) if {
	org_owner(user, repo)
	need <= 3
}

role_at_least(user, repo, need) if {
	best := max_grant(user, repo)
	best >= need
}

org_owner(user, repo) if {
	r := data.codehost.repos[repo]
	some owner in data.codehost.orgs[r.org].owners
	owner == user
}

max_grant(user, repo) := best if {
	ranks := [rank |
		some g in data.codehost.grants
		g.repo == repo
		grant_hits(user, g.subject)
		rank := role_rank(g.role)
	]
	count(ranks) > 0
	best := max(ranks)
}

max_grant(user, repo) := 0 if {
	count([g | some g in data.codehost.grants; g.repo == repo; grant_hits(user, g.subject)]) == 0
}

role_rank(role) := 1 if role == "read"

role_rank(role) := 2 if role == "write"

role_rank(role) := 3 if role == "admin"

grant_hits(user, subject) if user == subject

grant_hits(user, subject) if {
	startswith(subject, "team:")
	subject in reachable_teams(user)
}

reachable_teams(user) := {t |
	some t in graph.reachable(data.codehost.team_graph, {user})
	startswith(t, "team:")
}
