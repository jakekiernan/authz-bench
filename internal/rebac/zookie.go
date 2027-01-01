package rebac

import (
	"fmt"
	"strconv"
)

// Revision is a snapshot id. 0 is the empty store.
type Revision uint64

// Zookie is a snapshot token. Zanzibar §2.4 uses an opaque cookie; here the
// revision is encoded in decimal because the store is in-process.
type Zookie string

// ZookieAt encodes revision r as a decimal token.
func ZookieAt(r Revision) Zookie {
	return Zookie(strconv.FormatUint(uint64(r), 10))
}

// ParseZookie decodes a token from ZookieAt.
func ParseZookie(z Zookie) (Revision, error) {
	if z == "" {
		return 0, fmt.Errorf("empty zookie")
	}
	n, err := strconv.ParseUint(string(z), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid zookie %q", z)
	}
	return Revision(n), nil
}
