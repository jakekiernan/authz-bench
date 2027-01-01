package rebac

import (
	"context"
	"fmt"
)

const defaultMaxDepth = 128

// CheckRequest names a userset membership test. Empty At means latest.
type CheckRequest struct {
	Object   Object
	Relation string
	Subject  Subject
	At       Zookie
}

type checkKey struct {
	object   Object
	relation string
	subject  Subject
}

type evalState struct {
	store    *Store
	at       Revision
	maxDepth int
	memo     map[checkKey]bool
	visiting map[checkKey]struct{}
}

// Check fails closed on unknown names, bad zookies, and depth exhaustion.
// A well-formed miss returns false, nil.
func (s *Store) Check(ctx context.Context, req CheckRequest) (bool, error) {
	if err := req.Object.valid(); err != nil {
		return false, err
	}
	if err := req.Subject.valid(); err != nil {
		return false, err
	}
	if !validIdent(req.Relation) {
		return false, fmt.Errorf("invalid relation %q", req.Relation)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	at, err := s.resolveAt(req.At)
	if err != nil {
		return false, err
	}
	if _, err := s.schema.lookup(req.Object.Namespace, req.Relation); err != nil {
		return false, err
	}

	st := &evalState{
		store:    s,
		at:       at,
		maxDepth: defaultMaxDepth,
		memo:     make(map[checkKey]bool),
		visiting: make(map[checkKey]struct{}),
	}
	return st.checkRelation(ctx, req.Object, req.Relation, req.Subject, 0)
}

func (st *evalState) checkRelation(ctx context.Context, object Object, relation string, subject Subject, depth int) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if depth > st.maxDepth {
		return false, fmt.Errorf("check depth exceeded %d at %s#%s", st.maxDepth, object, relation)
	}

	key := checkKey{object: object, relation: relation, subject: subject}
	if allowed, ok := st.memo[key]; ok {
		return allowed, nil
	}
	if _, looping := st.visiting[key]; looping {
		// Cycle: this path adds no grant that another path has not already
		// considered. Treat it as empty so evaluation terminates.
		return false, nil
	}

	rw, err := st.store.schema.lookup(object.Namespace, relation)
	if err != nil {
		return false, err
	}

	st.visiting[key] = struct{}{}
	allowed, err := st.eval(ctx, object, relation, rw, subject, depth+1)
	delete(st.visiting, key)
	if err != nil {
		return false, err
	}
	st.memo[key] = allowed
	return allowed, nil
}

func (st *evalState) eval(ctx context.Context, object Object, relation string, rw Rewrite, subject Subject, depth int) (bool, error) {
	switch r := rw.(type) {
	case This:
		return st.evalThis(ctx, object, relation, subject, depth)
	case ComputedUserset:
		return st.checkRelation(ctx, object, r.Relation, subject, depth)
	case TupleToUserset:
		return st.evalTTU(ctx, object, r, subject, depth)
	case Union:
		for _, child := range r.Children {
			ok, err := st.eval(ctx, object, relation, child, subject, depth)
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return false, nil
	case Intersection:
		if len(r.Children) == 0 {
			return false, nil
		}
		for _, child := range r.Children {
			ok, err := st.eval(ctx, object, relation, child, subject, depth)
			if err != nil {
				return false, err
			}
			if !ok {
				return false, nil
			}
		}
		return true, nil
	case Exclusion:
		base, err := st.eval(ctx, object, relation, r.Base, subject, depth)
		if err != nil {
			return false, err
		}
		if !base {
			return false, nil
		}
		sub, err := st.eval(ctx, object, relation, r.Subtract, subject, depth)
		if err != nil {
			return false, err
		}
		return !sub, nil
	default:
		return false, fmt.Errorf("unknown rewrite %T", rw)
	}
}

func (st *evalState) evalThis(ctx context.Context, object Object, relation string, subject Subject, depth int) (bool, error) {
	tuples := st.store.tuplesAt(object, relation, st.at)
	for _, t := range tuples {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if !t.Subject.isUserset() {
			if t.Subject == subject {
				return true, nil
			}
			continue
		}
		ok, err := st.checkRelation(ctx, t.Subject.Object, t.Subject.Relation, subject, depth)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

func (st *evalState) evalTTU(ctx context.Context, object Object, r TupleToUserset, subject Subject, depth int) (bool, error) {
	tuples := st.store.tuplesAt(object, r.Tupleset, st.at)
	for _, t := range tuples {
		ok, err := st.checkRelation(ctx, t.Subject.Object, r.Computed, subject, depth)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}
