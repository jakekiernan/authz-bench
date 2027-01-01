// Package rebac is an in-memory Zanzibar-style engine: tuples, userset
// rewrites, Check, Expand, and revision snapshot tokens.
//
// Rewrite semantics follow the Zanzibar paper (USENIX ATC 2019), §2.3:
// userset rewrite rules for _this, computed usersets, and tuple-to-userset.
package rebac

import (
	"fmt"
	"regexp"
	"strings"
)

// Slash is allowed so repository ids such as acme/api stay intact.
var identRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,191}$`)

// Object is namespace:id.
type Object struct {
	Namespace string
	ID        string
}

func (o Object) String() string {
	return o.Namespace + ":" + o.ID
}

func (o Object) valid() error {
	if !identRE.MatchString(o.Namespace) {
		return fmt.Errorf("invalid object namespace %q", o.Namespace)
	}
	if !identRE.MatchString(o.ID) {
		return fmt.Errorf("invalid object id %q", o.ID)
	}
	return nil
}

// Subject is a direct object, or a userset when Relation is set.
type Subject struct {
	Object   Object
	Relation string
}

func (s Subject) String() string {
	if s.Relation == "" {
		return s.Object.String()
	}
	return s.Object.String() + "#" + s.Relation
}

func (s Subject) valid() error {
	if err := s.Object.valid(); err != nil {
		return err
	}
	if s.Relation != "" && !identRE.MatchString(s.Relation) {
		return fmt.Errorf("invalid subject relation %q", s.Relation)
	}
	return nil
}

func (s Subject) isUserset() bool {
	return s.Relation != ""
}

// Tuple is object#relation@subject.
type Tuple struct {
	Object   Object
	Relation string
	Subject  Subject
}

func (t Tuple) String() string {
	return t.Object.String() + "#" + t.Relation + "@" + t.Subject.String()
}

// Validate rejects tuples that would make parsing or lookup ambiguous.
func (t Tuple) Validate() error {
	if err := t.Object.valid(); err != nil {
		return err
	}
	if !identRE.MatchString(t.Relation) {
		return fmt.Errorf("invalid relation %q", t.Relation)
	}
	return t.Subject.valid()
}

// ParseObject splits on the first colon so ids may contain further colons
// only if they also match identRE (they currently cannot).
func ParseObject(s string) (Object, error) {
	ns, id, ok := strings.Cut(s, ":")
	if !ok {
		return Object{}, fmt.Errorf("object %q: missing ':'", s)
	}
	o := Object{Namespace: ns, ID: id}
	if err := o.valid(); err != nil {
		return Object{}, err
	}
	return o, nil
}

// ParseSubject parses object or object#relation.
func ParseSubject(s string) (Subject, error) {
	objPart, rel, isUserset := strings.Cut(s, "#")
	obj, err := ParseObject(objPart)
	if err != nil {
		return Subject{}, err
	}
	sub := Subject{Object: obj}
	if isUserset {
		if !identRE.MatchString(rel) {
			return Subject{}, fmt.Errorf("invalid subject relation %q", rel)
		}
		sub.Relation = rel
	}
	return sub, nil
}

// ParseTuple parses object#relation@subject.
func ParseTuple(s string) (Tuple, error) {
	left, sub, ok := strings.Cut(s, "@")
	if !ok {
		return Tuple{}, fmt.Errorf("tuple %q: missing '@'", s)
	}
	objPart, rel, ok := strings.Cut(left, "#")
	if !ok {
		return Tuple{}, fmt.Errorf("tuple %q: missing '#'", s)
	}
	obj, err := ParseObject(objPart)
	if err != nil {
		return Tuple{}, err
	}
	subject, err := ParseSubject(sub)
	if err != nil {
		return Tuple{}, err
	}
	t := Tuple{Object: obj, Relation: rel, Subject: subject}
	if err := t.Validate(); err != nil {
		return Tuple{}, err
	}
	return t, nil
}

// MustParseTuple panics if s is not a valid tuple. Fixtures and tests only.
func MustParseTuple(s string) Tuple {
	t, err := ParseTuple(s)
	if err != nil {
		panic(err)
	}
	return t
}

func validIdent(s string) bool {
	return identRE.MatchString(s)
}
