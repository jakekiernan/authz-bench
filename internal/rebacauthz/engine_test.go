package rebacauthz

import (
	"context"
	"testing"

	"github.com/jakekiernan/authz-bench/internal/authz"
	"github.com/jakekiernan/authz-bench/internal/domains"
)

func TestRebacOwnerAndUnknownAction(t *testing.T) {
	w := domains.Generate(42, domains.DemoSize())
	eng, err := Load(w, domains.Drive)
	if err != nil {
		t.Fatal(err)
	}
	if eng.Name() != "rebac" || eng.Store() == nil {
		t.Fatal("engine not loaded")
	}
	d := w.Drive.Documents[0]
	ok, err := eng.Check(context.Background(), authz.Query{
		Domain: domains.Drive, Principal: d.Owner, Action: "edit", Resource: "document:" + d.ID,
	})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	ok, err = eng.Check(context.Background(), authz.Query{
		Domain: domains.Drive, Principal: d.Owner, Action: "delete", Resource: "document:" + d.ID,
	})
	if err != nil || ok {
		t.Fatalf("delete: ok=%v err=%v", ok, err)
	}
}
