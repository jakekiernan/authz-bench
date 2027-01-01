package domains

import "testing"

func TestGenerateDeterministic(t *testing.T) {
	a := Generate(7, DemoSize())
	b := Generate(7, DemoSize())
	if len(a.Drive.Folders) != len(b.Drive.Folders) || a.Drive.Folders[0] != b.Drive.Folders[0] {
		t.Fatal("seed 7 diverged")
	}
}

func TestOracleOwnerAndTenant(t *testing.T) {
	w := Generate(11, DemoSize())
	d := w.Drive.Documents[0]
	if !DriveOracle(w.Drive, d.Owner, "edit", "document:"+d.ID) {
		t.Fatal("owner edit denied")
	}
	if DriveOracle(w.Drive, d.Owner, "delete", "document:"+d.ID) {
		t.Fatal("delete allowed")
	}

	var cross bool
	for _, u := range w.SaaS.Users {
		for _, p := range w.SaaS.Projects {
			if u.Tenant != p.Tenant {
				if SaaSOracle(w.SaaS, u.ID, "view", p.ID) {
					t.Fatal("cross-tenant allow")
				}
				cross = true
			}
		}
	}
	if !cross {
		t.Fatal("no cross-tenant pair")
	}

	org := w.Codehost.Orgs[0]
	for _, repo := range w.Codehost.Repos {
		if repo.Org == org.ID {
			if !CodeOracle(w.Codehost, org.Owners[0], "admin", repo.ID) {
				t.Fatal("org owner admin denied")
			}
			break
		}
	}
}

func TestTupleMapping(t *testing.T) {
	w := Generate(5, DemoSize())
	dt, err := DriveTuples(w.Drive)
	if err != nil || len(dt) == 0 {
		t.Fatalf("drive tuples: %v %d", err, len(dt))
	}
	st, err := SaaSTuples(w.SaaS)
	if err != nil || len(st) == 0 {
		t.Fatalf("saas tuples: %v %d", err, len(st))
	}
	ct, err := CodeTuples(w.Codehost)
	if err != nil || len(ct) == 0 {
		t.Fatalf("code tuples: %v %d", err, len(ct))
	}
	if err := DriveSchema().Validate(); err != nil {
		t.Fatal(err)
	}
	if err := SaaSSchema().Validate(); err != nil {
		t.Fatal(err)
	}
	if err := CodeSchema().Validate(); err != nil {
		t.Fatal(err)
	}
}
