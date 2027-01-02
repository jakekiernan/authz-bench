package domains

import (
	"math/rand/v2"
	"testing"
)

func TestMutateCrossTenantBindingStaysDenied(t *testing.T) {
	w := Generate(3, DemoSize())
	r := rand.New(rand.NewPCG(3, 9))
	for i := 0; i < 20; i++ {
		w = Mutate(w, r)
	}
	found := false
	for _, b := range w.SaaS.Bindings {
		var user *SaaSUser
		var project *SaaSProject
		for i := range w.SaaS.Users {
			if w.SaaS.Users[i].ID == b.User {
				user = &w.SaaS.Users[i]
			}
		}
		for i := range w.SaaS.Projects {
			if w.SaaS.Projects[i].ID == b.Project {
				project = &w.SaaS.Projects[i]
			}
		}
		if user != nil && project != nil && user.Tenant != project.Tenant {
			found = true
			if SaaSOracle(w.SaaS, user.ID, "edit", project.ID) {
				t.Fatal("oracle allowed cross-tenant binding")
			}
		}
	}
	if !found {
		t.Fatal("mutations produced no cross-tenant binding")
	}
}

func TestScaleSizeGrowsDrive(t *testing.T) {
	small, err := DriveTuples(GenerateScale(1, 200).Drive)
	if err != nil {
		t.Fatal(err)
	}
	big, err := DriveTuples(GenerateScale(1, 800).Drive)
	if err != nil {
		t.Fatal(err)
	}
	if len(big) <= len(small) {
		t.Fatalf("tuples %d then %d", len(small), len(big))
	}
}
