package rebac

import (
	"context"
	"fmt"
)

// ExpandNode is one node of a userset tree.
type ExpandNode struct {
	// Kind is "leaf", "union", "intersection", or "exclusion".
	Kind     string        `json:"kind"`
	Subject  *Subject      `json:"subject,omitempty"`
	Children []*ExpandNode `json:"children,omitempty"`
}

// ExpandRequest names the userset to expand.
type ExpandRequest struct {
	Object   Object
	Relation string
	At       Zookie
}

// Expand returns the userset tree at the requested snapshot. Cycles are omitted.
func (s *Store) Expand(ctx context.Context, req ExpandRequest) (*ExpandNode, error) {
	if err := req.Object.valid(); err != nil {
		return nil, err
	}
	if !validIdent(req.Relation) {
		return nil, fmt.Errorf("invalid relation %q", req.Relation)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	at, err := s.resolveAt(req.At)
	if err != nil {
		return nil, err
	}
	if _, err := s.schema.lookup(req.Object.Namespace, req.Relation); err != nil {
		return nil, err
	}

	st := &expandState{
		store:    s,
		at:       at,
		maxDepth: defaultMaxDepth,
		visiting: make(map[checkKey]struct{}),
	}
	return st.expandRelation(ctx, req.Object, req.Relation, 0)
}

type expandState struct {
	store    *Store
	at       Revision
	maxDepth int
	visiting map[checkKey]struct{}
}

func (st *expandState) expandRelation(ctx context.Context, object Object, relation string, depth int) (*ExpandNode, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if depth > st.maxDepth {
		return nil, fmt.Errorf("expand depth exceeded %d at %s#%s", st.maxDepth, object, relation)
	}
	key := checkKey{object: object, relation: relation}
	if _, looping := st.visiting[key]; looping {
		return &ExpandNode{Kind: "union"}, nil
	}
	rw, err := st.store.schema.lookup(object.Namespace, relation)
	if err != nil {
		return nil, err
	}
	st.visiting[key] = struct{}{}
	node, err := st.expandRewrite(ctx, object, relation, rw, depth)
	delete(st.visiting, key)
	return node, err
}

func (st *expandState) expandRewrite(ctx context.Context, object Object, relation string, rw Rewrite, depth int) (*ExpandNode, error) {
	switch r := rw.(type) {
	case This:
		return st.expandThis(ctx, object, relation, depth)
	case ComputedUserset:
		return st.expandRelation(ctx, object, r.Relation, depth+1)
	case TupleToUserset:
		tuples := st.store.tuplesAt(object, r.Tupleset, st.at)
		children := make([]*ExpandNode, 0, len(tuples))
		for _, t := range tuples {
			child, err := st.expandRelation(ctx, t.Subject.Object, r.Computed, depth+1)
			if err != nil {
				return nil, err
			}
			children = append(children, child)
		}
		return &ExpandNode{Kind: "union", Children: children}, nil
	case Union:
		children := make([]*ExpandNode, 0, len(r.Children))
		for _, child := range r.Children {
			n, err := st.expandRewrite(ctx, object, relation, child, depth+1)
			if err != nil {
				return nil, err
			}
			children = append(children, n)
		}
		return &ExpandNode{Kind: "union", Children: children}, nil
	case Intersection:
		children := make([]*ExpandNode, 0, len(r.Children))
		for _, child := range r.Children {
			n, err := st.expandRewrite(ctx, object, relation, child, depth+1)
			if err != nil {
				return nil, err
			}
			children = append(children, n)
		}
		return &ExpandNode{Kind: "intersection", Children: children}, nil
	case Exclusion:
		base, err := st.expandRewrite(ctx, object, relation, r.Base, depth+1)
		if err != nil {
			return nil, err
		}
		sub, err := st.expandRewrite(ctx, object, relation, r.Subtract, depth+1)
		if err != nil {
			return nil, err
		}
		return &ExpandNode{Kind: "exclusion", Children: []*ExpandNode{base, sub}}, nil
	default:
		return nil, fmt.Errorf("unknown rewrite %T", rw)
	}
}

func (st *expandState) expandThis(ctx context.Context, object Object, relation string, depth int) (*ExpandNode, error) {
	tuples := st.store.tuplesAt(object, relation, st.at)
	children := make([]*ExpandNode, 0, len(tuples))
	for _, t := range tuples {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !t.Subject.isUserset() {
			sub := t.Subject
			children = append(children, &ExpandNode{Kind: "leaf", Subject: &sub})
			continue
		}
		n, err := st.expandRelation(ctx, t.Subject.Object, t.Subject.Relation, depth+1)
		if err != nil {
			return nil, err
		}
		children = append(children, n)
	}
	return &ExpandNode{Kind: "union", Children: children}, nil
}

// LeafSubjects collects direct subjects from an expand tree.
func LeafSubjects(n *ExpandNode) []Subject {
	if n == nil {
		return nil
	}
	set := leafSet(n)
	out := make([]Subject, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	return out
}

func leafSet(n *ExpandNode) map[Subject]struct{} {
	out := make(map[Subject]struct{})
	if n == nil {
		return out
	}
	switch n.Kind {
	case "leaf":
		if n.Subject != nil {
			out[*n.Subject] = struct{}{}
		}
	case "union":
		for _, c := range n.Children {
			for s := range leafSet(c) {
				out[s] = struct{}{}
			}
		}
	case "intersection":
		if len(n.Children) == 0 {
			return out
		}
		out = leafSet(n.Children[0])
		for _, c := range n.Children[1:] {
			next := leafSet(c)
			for s := range out {
				if _, ok := next[s]; !ok {
					delete(out, s)
				}
			}
		}
	case "exclusion":
		if len(n.Children) != 2 {
			return out
		}
		out = leafSet(n.Children[0])
		for s := range leafSet(n.Children[1]) {
			delete(out, s)
		}
	}
	return out
}
