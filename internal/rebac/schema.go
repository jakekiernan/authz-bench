package rebac

import "fmt"

// Rewrite is a userset rewrite. See Zanzibar §2.3.
type Rewrite interface {
	rewrite()
}

// This is _this: the direct tuples of the relation being evaluated.
type This struct{}

func (This) rewrite() {}

// ComputedUserset evaluates another relation on the same object.
type ComputedUserset struct {
	Relation string
}

func (ComputedUserset) rewrite() {}

// TupleToUserset follows Tupleset, then evaluates Computed on each reached object.
type TupleToUserset struct {
	Tupleset string
	Computed string
}

func (TupleToUserset) rewrite() {}

// Union is the set union of Children.
type Union struct {
	Children []Rewrite
}

func (Union) rewrite() {}

// Intersection is the set intersection of Children. Empty means deny, not
// the universal set.
type Intersection struct {
	Children []Rewrite
}

func (Intersection) rewrite() {}

// Exclusion is Base minus Subtract.
type Exclusion struct {
	Base     Rewrite
	Subtract Rewrite
}

func (Exclusion) rewrite() {}

// Namespace is the rewrite config for one object type.
type Namespace struct {
	Name      string
	Relations map[string]Rewrite
}

// Schema is a set of namespaces.
type Schema struct {
	Namespaces map[string]Namespace
}

// Validate checks rewrite references on the same namespace. Tuple-to-userset
// computed names are shape-checked only; the target namespace is data-dependent.
func (s Schema) Validate() error {
	if len(s.Namespaces) == 0 {
		return fmt.Errorf("schema has no namespaces")
	}
	for name, ns := range s.Namespaces {
		if !validIdent(name) {
			return fmt.Errorf("invalid namespace %q", name)
		}
		if ns.Name != "" && ns.Name != name {
			return fmt.Errorf("namespace key %q does not match name %q", name, ns.Name)
		}
		if len(ns.Relations) == 0 {
			return fmt.Errorf("namespace %q has no relations", name)
		}
		for rel, rw := range ns.Relations {
			if !validIdent(rel) {
				return fmt.Errorf("namespace %q: invalid relation %q", name, rel)
			}
			if rw == nil {
				return fmt.Errorf("namespace %q relation %q: nil rewrite", name, rel)
			}
			if err := validateRewrite(name, ns, rw); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateRewrite(nsName string, ns Namespace, rw Rewrite) error {
	switch r := rw.(type) {
	case This:
		return nil
	case ComputedUserset:
		if _, ok := ns.Relations[r.Relation]; !ok {
			return fmt.Errorf("namespace %q: computed userset references unknown relation %q", nsName, r.Relation)
		}
		return nil
	case TupleToUserset:
		if _, ok := ns.Relations[r.Tupleset]; !ok {
			return fmt.Errorf("namespace %q: tupleset references unknown relation %q", nsName, r.Tupleset)
		}
		if !validIdent(r.Computed) {
			return fmt.Errorf("namespace %q: invalid computed relation %q", nsName, r.Computed)
		}
		return nil
	case Union:
		if len(r.Children) == 0 {
			return fmt.Errorf("namespace %q: empty union", nsName)
		}
		for _, c := range r.Children {
			if err := validateRewrite(nsName, ns, c); err != nil {
				return err
			}
		}
		return nil
	case Intersection:
		if len(r.Children) == 0 {
			return fmt.Errorf("namespace %q: empty intersection", nsName)
		}
		for _, c := range r.Children {
			if err := validateRewrite(nsName, ns, c); err != nil {
				return err
			}
		}
		return nil
	case Exclusion:
		if r.Base == nil || r.Subtract == nil {
			return fmt.Errorf("namespace %q: exclusion missing base or subtract", nsName)
		}
		if err := validateRewrite(nsName, ns, r.Base); err != nil {
			return err
		}
		return validateRewrite(nsName, ns, r.Subtract)
	default:
		return fmt.Errorf("namespace %q: unknown rewrite type %T", nsName, rw)
	}
}

func (s Schema) lookup(namespace, relation string) (Rewrite, error) {
	ns, ok := s.Namespaces[namespace]
	if !ok {
		return nil, fmt.Errorf("unknown namespace %q", namespace)
	}
	rw, ok := ns.Relations[relation]
	if !ok {
		return nil, fmt.Errorf("unknown relation %q on namespace %q", relation, namespace)
	}
	return rw, nil
}
