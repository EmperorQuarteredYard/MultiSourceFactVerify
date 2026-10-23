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

// ItemID derives the public item id from the business identifiers so users can
// recognize it (B1): it_<task_id>_<fact_id>, with an attempt suffix for
// rechecks. Special characters are replaced so the id stays URL-safe.
func ItemID(taskID, factID string, attempt int) string {
	base := "it_" + sanitize(taskID) + "_" + sanitize(factID)
	if attempt > 1 {
		return fmt.Sprintf("%s_a%d", base, attempt)
	}
	return base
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
