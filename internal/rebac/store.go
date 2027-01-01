package rebac

import (
	"fmt"
	"sync"
)

type tupleKey struct {
	object   Object
	relation string
	subject  Subject
}

type version struct {
	tuple   Tuple
	created Revision
	deleted Revision // 0 means still live
}

func (v version) visible(at Revision) bool {
	if v.created > at {
		return false
	}
	if v.deleted != 0 && v.deleted <= at {
		return false
	}
	return true
}

// Store is an MVCC tuple store. A read at revision R sees a tuple if it was
// created at or before R and not deleted at or before R.
type Store struct {
	mu       sync.RWMutex
	schema   Schema
	rev      Revision
	versions []version
	index    map[tupleKey]int // live tuple -> versions index
	byObjRel map[objRel][]int
}

type objRel struct {
	object   Object
	relation string
}

// NewStore validates schema and returns an empty store.
func NewStore(schema Schema) (*Store, error) {
	if err := schema.Validate(); err != nil {
		return nil, err
	}
	return &Store{
		schema:   schema,
		index:    make(map[tupleKey]int),
		byObjRel: make(map[objRel][]int),
	}, nil
}

// Revision is the latest committed snapshot id.
func (s *Store) Revision() Revision {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.rev
}

// LatestZookie returns a token for the current revision.
func (s *Store) LatestZookie() Zookie {
	return ZookieAt(s.Revision())
}

// Write inserts tuples at a new revision. Duplicate live tuples are ignored.
// Validation runs before the lock so a bad tuple cannot advance the revision.
func (s *Store) Write(tuples ...Tuple) (Revision, error) {
	for _, t := range tuples {
		if err := t.Validate(); err != nil {
			return 0, err
		}
		if _, err := s.schema.lookup(t.Object.Namespace, t.Relation); err != nil {
			return 0, err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.rev++
	at := s.rev
	for _, t := range tuples {
		k := tupleKey{object: t.Object, relation: t.Relation, subject: t.Subject}
		if _, exists := s.index[k]; exists {
			continue
		}
		s.versions = append(s.versions, version{tuple: t, created: at})
		idx := len(s.versions) - 1
		s.index[k] = idx
		or := objRel{object: t.Object, relation: t.Relation}
		s.byObjRel[or] = append(s.byObjRel[or], idx)
	}
	return at, nil
}

// Delete marks tuples deleted at a new revision. Missing tuples are ignored.
func (s *Store) Delete(tuples ...Tuple) (Revision, error) {
	for _, t := range tuples {
		if err := t.Validate(); err != nil {
			return 0, err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.rev++
	at := s.rev
	for _, t := range tuples {
		k := tupleKey{object: t.Object, relation: t.Relation, subject: t.Subject}
		idx, exists := s.index[k]
		if !exists {
			continue
		}
		s.versions[idx].deleted = at
		delete(s.index, k)
	}
	return at, nil
}

// Load replaces the store with tuples at revision 1. History is discarded.
// Used for bulk load, not for snapshot tests.
func (s *Store) Load(tuples []Tuple) (Revision, error) {
	for _, t := range tuples {
		if err := t.Validate(); err != nil {
			return 0, err
		}
		if _, err := s.schema.lookup(t.Object.Namespace, t.Relation); err != nil {
			return 0, err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.versions = s.versions[:0]
	s.index = make(map[tupleKey]int, len(tuples))
	s.byObjRel = make(map[objRel][]int)
	s.rev = 1
	for _, t := range tuples {
		k := tupleKey{object: t.Object, relation: t.Relation, subject: t.Subject}
		if _, exists := s.index[k]; exists {
			continue
		}
		s.versions = append(s.versions, version{tuple: t, created: 1})
		idx := len(s.versions) - 1
		s.index[k] = idx
		or := objRel{object: t.Object, relation: t.Relation}
		s.byObjRel[or] = append(s.byObjRel[or], idx)
	}
	return s.rev, nil
}

func (s *Store) resolveAt(z Zookie) (Revision, error) {
	latest := s.rev
	if z == "" {
		return latest, nil
	}
	at, err := ParseZookie(z)
	if err != nil {
		return 0, err
	}
	if at > latest {
		return 0, fmt.Errorf("zookie revision %d is ahead of latest %d", at, latest)
	}
	return at, nil
}

func (s *Store) tuplesAt(object Object, relation string, at Revision) []Tuple {
	idxs := s.byObjRel[objRel{object: object, relation: relation}]
	out := make([]Tuple, 0, len(idxs))
	for _, idx := range idxs {
		v := s.versions[idx]
		if v.visible(at) {
			out = append(out, v.tuple)
		}
	}
	return out
}
