package rebac

import (
	"context"
	"testing"
)

func testSchema() Schema {
	return Schema{Namespaces: map[string]Namespace{
		"user": {Name: "user", Relations: map[string]Rewrite{
			"self": This{},
		}},
		"group": {Name: "group", Relations: map[string]Rewrite{
			"member": This{},
		}},
		"folder": {Name: "folder", Relations: map[string]Rewrite{
			"parent": This{},
			"owner":  This{},
			"editor": Union{Children: []Rewrite{This{}, ComputedUserset{Relation: "owner"}}},
			"viewer": Union{Children: []Rewrite{
				This{},
				ComputedUserset{Relation: "editor"},
				TupleToUserset{Tupleset: "parent", Computed: "viewer"},
			}},
			"banned": This{},
			"allowed": Exclusion{
				Base:     ComputedUserset{Relation: "viewer"},
				Subtract: ComputedUserset{Relation: "banned"},
			},
		}},
		"document": {Name: "document", Relations: map[string]Rewrite{
			"parent": This{},
			"owner":  This{},
			"editor": Union{Children: []Rewrite{
				This{},
				ComputedUserset{Relation: "owner"},
				TupleToUserset{Tupleset: "parent", Computed: "editor"},
			}},
			"viewer": Union{Children: []Rewrite{
				This{},
				ComputedUserset{Relation: "editor"},
				TupleToUserset{Tupleset: "parent", Computed: "viewer"},
			}},
		}},
	}}
}

func mustStore(t *testing.T, tuples ...string) *Store {
	t.Helper()
	s, err := NewStore(testSchema())
	if err != nil {
		t.Fatal(err)
	}
	parsed := make([]Tuple, len(tuples))
	for i, raw := range tuples {
		parsed[i] = MustParseTuple(raw)
	}
	if _, err := s.Load(parsed); err != nil {
		t.Fatal(err)
	}
	return s
}

func user(id string) Subject {
	return Subject{Object: Object{Namespace: "user", ID: id}}
}

func TestCheckTable(t *testing.T) {
	s := mustStore(t,
		"folder:root#owner@user:alice",
		"folder:child#parent@folder:root",
		"folder:child#viewer@group:eng#member",
		"group:eng#member@user:bob",
		"group:eng#member@group:ops#member",
		"group:ops#member@user:carol",
		"document:readme#parent@folder:child",
		"document:readme#owner@user:alice",
		"document:secret#parent@folder:child",
		"document:secret#viewer@user:dave",
		"folder:root#banned@user:bob",
	)

	cases := []struct {
		name     string
		object   string
		relation string
		subject  string
		want     bool
	}{
		{name: "owner views", object: "folder:root", relation: "viewer", subject: "user:alice", want: true},
		{name: "owner edits", object: "folder:root", relation: "editor", subject: "user:alice", want: true},
		{name: "stranger denied", object: "folder:root", relation: "viewer", subject: "user:erin", want: false},
		{name: "group viewer", object: "folder:child", relation: "viewer", subject: "user:bob", want: true},
		{name: "nested group", object: "folder:child", relation: "viewer", subject: "user:carol", want: true},
		{name: "inherited viewer", object: "folder:child", relation: "viewer", subject: "user:alice", want: true},
		{name: "doc inherits share", object: "document:readme", relation: "viewer", subject: "user:bob", want: true},
		{name: "doc owner edits", object: "document:readme", relation: "editor", subject: "user:alice", want: true},
		{name: "direct doc viewer", object: "document:secret", relation: "viewer", subject: "user:dave", want: true},
		{name: "viewer cannot edit", object: "document:secret", relation: "editor", subject: "user:dave", want: false},
		{name: "banned excluded", object: "folder:root", relation: "allowed", subject: "user:bob", want: false},
		{name: "owner not banned", object: "folder:root", relation: "allowed", subject: "user:alice", want: true},
	}

	ctx := context.Background()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			obj, err := ParseObject(tc.object)
			if err != nil {
				t.Fatal(err)
			}
			sub, err := ParseSubject(tc.subject)
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.Check(ctx, CheckRequest{Object: obj, Relation: tc.relation, Subject: sub})
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("Check(%s#%s@%s)=%v, want %v", tc.object, tc.relation, tc.subject, got, tc.want)
			}
		})
	}
}

func TestCheckDenyByDefault(t *testing.T) {
	s := mustStore(t)
	ok, err := s.Check(context.Background(), CheckRequest{
		Object:   Object{Namespace: "document", ID: "missing"},
		Relation: "viewer",
		Subject:  user("alice"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("empty store allowed")
	}
}

func TestCheckFailsClosedOnBadInput(t *testing.T) {
	s := mustStore(t, "folder:root#owner@user:alice")
	ctx := context.Background()

	_, err := s.Check(ctx, CheckRequest{
		Object:   Object{Namespace: "folder", ID: "root"},
		Relation: "nope",
		Subject:  user("alice"),
	})
	if err == nil {
		t.Fatal("unknown relation")
	}

	_, err = s.Check(ctx, CheckRequest{
		Object:   Object{Namespace: "widget", ID: "x"},
		Relation: "viewer",
		Subject:  user("alice"),
	})
	if err == nil {
		t.Fatal("unknown namespace")
	}

	_, err = s.Check(ctx, CheckRequest{
		Object:   Object{Namespace: "folder", ID: "root"},
		Relation: "viewer",
		Subject:  user("alice"),
		At:       "not-a-zookie",
	})
	if err == nil {
		t.Fatal("malformed zookie")
	}

	_, err = s.Check(ctx, CheckRequest{
		Object:   Object{Namespace: "folder", ID: "root"},
		Relation: "viewer",
		Subject:  user("alice"),
		At:       ZookieAt(99),
	})
	if err == nil {
		t.Fatal("future zookie")
	}
}

func TestCycleTerminates(t *testing.T) {
	s := mustStore(t,
		"group:a#member@group:b#member",
		"group:b#member@group:a#member",
		"folder:root#viewer@group:a#member",
	)
	ok, err := s.Check(context.Background(), CheckRequest{
		Object:   Object{Namespace: "folder", ID: "root"},
		Relation: "viewer",
		Subject:  user("alice"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("cycle granted access")
	}
}

func TestSnapshotIsolation(t *testing.T) {
	s, err := NewStore(testSchema())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write(MustParseTuple("folder:root#viewer@user:bob")); err != nil {
		t.Fatal(err)
	}
	z1 := s.LatestZookie()

	ok, err := s.Check(context.Background(), CheckRequest{
		Object: Object{Namespace: "folder", ID: "root"}, Relation: "viewer", Subject: user("bob"), At: z1,
	})
	if err != nil || !ok {
		t.Fatalf("z1: ok=%v err=%v", ok, err)
	}

	if _, err := s.Delete(MustParseTuple("folder:root#viewer@user:bob")); err != nil {
		t.Fatal(err)
	}
	z2 := s.LatestZookie()

	ok, err = s.Check(context.Background(), CheckRequest{
		Object: Object{Namespace: "folder", ID: "root"}, Relation: "viewer", Subject: user("bob"), At: z1,
	})
	if err != nil || !ok {
		t.Fatalf("stale z1: ok=%v err=%v", ok, err)
	}
	ok, err = s.Check(context.Background(), CheckRequest{
		Object: Object{Namespace: "folder", ID: "root"}, Relation: "viewer", Subject: user("bob"), At: z2,
	})
	if err != nil || ok {
		t.Fatalf("z2: ok=%v err=%v", ok, err)
	}
	ok, err = s.Check(context.Background(), CheckRequest{
		Object: Object{Namespace: "folder", ID: "root"}, Relation: "viewer", Subject: user("bob"),
	})
	if err != nil || ok {
		t.Fatalf("latest: ok=%v err=%v", ok, err)
	}
}

func TestExpandAgreesWithCheck(t *testing.T) {
	s := mustStore(t,
		"folder:root#owner@user:alice",
		"folder:root#viewer@user:bob",
		"folder:root#viewer@group:eng#member",
		"group:eng#member@user:carol",
	)
	tree, err := s.Expand(context.Background(), ExpandRequest{
		Object: Object{Namespace: "folder", ID: "root"}, Relation: "viewer",
	})
	if err != nil {
		t.Fatal(err)
	}
	leaves := LeafSubjects(tree)
	got := map[string]bool{}
	for _, sub := range leaves {
		got[sub.String()] = true
		ok, err := s.Check(context.Background(), CheckRequest{
			Object: Object{Namespace: "folder", ID: "root"}, Relation: "viewer", Subject: sub,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			t.Fatalf("expand leaf %s failed check", sub)
		}
	}
	for _, id := range []string{"user:alice", "user:bob", "user:carol"} {
		if !got[id] {
			t.Fatalf("expand missing %s; leaves=%v", id, leaves)
		}
	}
}

func TestRejectMalformedTuple(t *testing.T) {
	cases := []string{
		"",
		"folderroot#viewer@user:alice",
		"folder:root#viewer",
		"folder:root viewer@user:alice",
		"folder:root#viewer@user:al ice",
		"folder:../etc#viewer@user:alice",
		"folder:root#viewer@user:",
	}
	for _, raw := range cases {
		if _, err := ParseTuple(raw); err == nil {
			t.Fatalf("parsed %q", raw)
		}
	}
}

func TestWriteRejectsUnknownRelation(t *testing.T) {
	s, err := NewStore(testSchema())
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Write(MustParseTuple("folder:root#share@user:alice"))
	if err == nil {
		t.Fatal("unknown relation accepted")
	}
}
