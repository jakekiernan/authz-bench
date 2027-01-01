package opaauthz

import (
	"context"
	"testing"

	"github.com/jakekiernan/authz-bench/internal/authz"
	"github.com/jakekiernan/authz-bench/internal/domains"
)

func TestOPAOwnerAllow(t *testing.T) {
	w := domains.Generate(42, domains.DemoSize())
	eng, err := Load(context.Background(), w, domains.Drive, "../../policies")
	if err != nil {
		t.Fatal(err)
	}
	d := w.Drive.Documents[0]
	ok, err := eng.Check(context.Background(), authz.Query{
		Domain: domains.Drive, Principal: d.Owner, Action: "edit", Resource: "document:" + d.ID,
	})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}
