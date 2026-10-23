package auth

import "testing"

// TestRefreshTokenRoundTrip covers the encoding bug where small user ids
// (1, 2, …) produced an odd-length hex segment and failed to parse.
func TestRefreshTokenRoundTrip(t *testing.T) {
	for _, id := range []int64{1, 7, 42, 1 << 20, 1<<62 - 1} {
		raw, hash, err := newRefreshToken(id)
		if err != nil {
			t.Fatalf("newRefreshToken(%d): %v", id, err)
		}
		gotID, gotHash, ok := parseRefreshToken(raw)
		if !ok {
			t.Fatalf("parseRefreshToken(%q) failed for id %d", raw, id)
		}
		if gotID != id {
			t.Errorf("user id = %d, want %d", gotID, id)
		}
		if gotHash != hash {
			t.Errorf("hash mismatch for id %d", id)
		}
	}
}

func TestRefreshTokenRejectsMalformed(t *testing.T) {
	for _, raw := range []string{"", "rf", "rf.zz.abc", "nope.01.abc", "rf.0102"} {
		if _, _, ok := parseRefreshToken(raw); ok {
			t.Errorf("parseRefreshToken(%q) accepted a malformed token", raw)
		}
	}
}
