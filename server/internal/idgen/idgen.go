// Package idgen produces externally visible identifiers.
package idgen

import (
	"crypto/rand"
	"encoding/base32"
	"fmt"
	"strings"
	"time"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// TaskID returns a public task id like "t_01JQ8Z3F7K".
func TaskID() string {
	return "t_" + randomToken(10)
}

// UserID returns a public user id like "u_7K3M9Q".
func UserID() string { return "u_" + randomToken(8) }

// KeyID returns a public key id like "k_9F2C1A".
func KeyID() string { return "k_" + randomToken(6) }

// MaxItemIDLen bounds the derived id so it always fits items.public_item_id
// (varchar(64)).
const MaxItemIDLen = 64

// ItemID derives the public item id from the business identifiers so users can
// recognize it (B1): it_<user>_<task_id>_<fact_id> for the current version, with
// a history suffix for older ones (02 §2.3).
//
// The user segment is what keeps uk_items_public_item_id satisfiable (Q17). The
// platform's task_id is shared across accounts — that is why item uniqueness is
// scoped by user in the first place — so without it two users working the same
// platform task would collide on the global unique key.
//
// attempt = 0 is the current version and keeps the plain form. Every other value
// is history and gets `_h<version>_<random>`. The random part is what makes the
// suffix safe: a deleted or re-checked row is pushed to `max + 1`, so the same
// version number is reused across a fact's lifetime and would collide on
// uk_items_public_item_id if the suffix were the version alone.
func ItemID(userPublicID, taskID, factID string, attempt int) string {
	base := "it_" + sanitize(userPublicID) + "_" + sanitize(taskID) + "_" + sanitize(factID)
	if attempt <= 0 {
		return truncate(base, MaxItemIDLen)
	}
	return truncate(fmt.Sprintf("%s_h%d_%s", base, attempt, randomToken(6)), MaxItemIDLen)
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if len(out) > 48 {
		out = out[:48]
	}
	return out
}

// truncate keeps the tail's uniqueness when an id would exceed the column: the
// random suffix of a history id must survive a cut, so the front is trimmed.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func randomToken(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		// Fall back to time-based entropy; ids need uniqueness, not secrecy.
		ts := time.Now().UnixNano()
		for i := range buf {
			buf[i] = byte(ts >> (uint(i%8) * 8))
		}
	}
	s := b32.EncodeToString(buf)
	if len(s) > n {
		s = s[:n]
	}
	return s
}
