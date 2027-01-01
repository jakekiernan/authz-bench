// Package domains generates the three synthetic worlds and an independent oracle.
package domains

import (
	"fmt"
	"math/rand/v2"
)

// Domain ids used in queries and result files.
const (
	Drive    = "drive"
	SaaS     = "saas"
	Codehost = "codehost"
)

// Query is a domain check. Drive and SaaS use view/edit; Codehost uses read/write/admin.
type Query struct {
	Domain    string `json:"domain"`
	Principal string `json:"principal"`
	Action    string `json:"action"`
	Resource  string `json:"resource"`
}

func (q Query) String() string {
	return fmt.Sprintf("%s %s %s %s", q.Domain, q.Principal, q.Action, q.Resource)
}

// DriveWorld is nested folders plus sharing grants.
type DriveWorld struct {
	Users     []string
	Groups    []DriveGroup
	Folders   []DriveFolder
	Documents []DriveDocument
	Grants    []DriveGrant
}

// DriveGroup members are user ids or "group:<id>".
type DriveGroup struct {
	ID      string
	Members []string // user ids or "group:<id>"
}

// DriveFolder parent is empty at the root.
type DriveFolder struct {
	ID     string
	Parent string
	Owner  string
}

// DriveDocument lives in one folder.
type DriveDocument struct {
	ID     string
	Parent string
	Owner  string
}

// DriveGrant shares a folder or document with a user or group.
type DriveGrant struct {
	Object   string
	Relation string
	Subject  string
}

// SaaSWorld is multi-tenant RBAC. Suspended users lose access even if bound.
type SaaSWorld struct {
	Tenants  []string
	Users    []SaaSUser
	Projects []SaaSProject
	Bindings []SaaSBinding
}

// SaaSUser belongs to one tenant.
type SaaSUser struct {
	ID        string
	Tenant    string
	OrgAdmin  bool
	Suspended bool
}

// SaaSProject belongs to one tenant.
type SaaSProject struct {
	ID     string
	Tenant string
}

// SaaSBinding is a same-tenant view or edit grant.
type SaaSBinding struct {
	User       string
	Project    string
	Permission string // view or edit
}

// CodeWorld is org, nested team, and repo permissions.
type CodeWorld struct {
	Users  []string
	Orgs   []CodeOrg
	Teams  []CodeTeam
	Repos  []CodeRepo
	Grants []CodeGrant
}

// CodeOrg owners administer every repo in the org.
type CodeOrg struct {
	ID     string
	Owners []string
}

// CodeTeam members of a child team inherit the parent team's repo grants.
type CodeTeam struct {
	ID      string
	Org     string
	Parent  string
	Members []string
}

// CodeRepo id is "<org>/repoN".
type CodeRepo struct {
	ID  string
	Org string
}

// CodeGrant subject is a user id or "team:<id>".
type CodeGrant struct {
	Repo    string
	Role    string
	Subject string
}

// World is one generated instance of every domain.
type World struct {
	Seed     uint64
	Drive    DriveWorld
	SaaS     SaaSWorld
	Codehost CodeWorld
}

// Size is generator scale.
type Size struct {
	DriveUsers   int
	DriveFolders int
	DriveDocs    int
	DriveGroups  int
	DriveDepth   int
	SaaSTenants  int
	SaaSUsers    int
	SaaSProjects int
	CodeUsers    int
	CodeOrgs     int
	CodeTeams    int
	CodeRepos    int
}

// DemoSize is the make demo corpus.
func DemoSize() Size {
	return Size{
		DriveUsers: 8, DriveFolders: 10, DriveDocs: 12, DriveGroups: 3, DriveDepth: 3,
		SaaSTenants: 2, SaaSUsers: 8, SaaSProjects: 6,
		CodeUsers: 8, CodeOrgs: 2, CodeTeams: 5, CodeRepos: 6,
	}
}

// BenchSize is the default measurement corpus.
func BenchSize() Size {
	return Size{
		DriveUsers: 40, DriveFolders: 80, DriveDocs: 120, DriveGroups: 12, DriveDepth: 6,
		SaaSTenants: 4, SaaSUsers: 40, SaaSProjects: 40,
		CodeUsers: 40, CodeOrgs: 3, CodeTeams: 18, CodeRepos: 36,
	}
}

func rng(seed uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
}

func pick[T any](r *rand.Rand, xs []T) T {
	return xs[r.IntN(len(xs))]
}
