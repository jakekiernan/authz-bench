package drive

import rego.v1

# Recursion does not compile. Inheritance uses graph.reachable.

default allow := false

allow if {
	input.action == "view"
	can_view(input.user, input.resource)
}

allow if {
	input.action == "edit"
	can_edit(input.user, input.resource)
}

can_edit(user, resource) if {
	some node in reachable(resource)
	data.drive.owners[node] == user
}

can_edit(user, resource) if {
	some node in reachable(resource)
	grant_edit(user, node)
}

can_view(user, resource) if can_edit(user, resource)

can_view(user, resource) if {
	some node in reachable(resource)
	grant_view(user, node)
}

reachable(resource) := graph.reachable(data.drive.parents, {resource})

grant_view(user, resource) if {
	some g in data.drive.grants
	g.object == resource
	g.relation == "viewer"
	subject_matches(user, g.subject)
}

grant_view(user, resource) if grant_edit(user, resource)

grant_edit(user, resource) if {
	some g in data.drive.grants
	g.object == resource
	g.relation == "editor"
	subject_matches(user, g.subject)
}

subject_matches(user, subject) if user == subject

subject_matches(user, subject) if {
	startswith(subject, "group:")
	subject in reachable_groups(user)
}

reachable_groups(user) := {g |
	some g in graph.reachable(data.drive.group_graph, {user})
	startswith(g, "group:")
}
