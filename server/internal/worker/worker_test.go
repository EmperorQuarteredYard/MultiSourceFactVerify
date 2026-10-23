package worker

import (
	"testing"
	"time"
)

func TestRetryBackoff(t *testing.T) {
	cases := []struct {
		class string
		count int
		want  time.Duration
	}{
		{"transient", 1, 2 * time.Second},
		{"transient", 2, 8 * time.Second},
		{"transient", 3, 30 * time.Second},
		// A fourth attempt cannot happen (cap is 3) but the table must not panic.
		{"transient", 4, 30 * time.Second},
		{"model", 1, 500 * time.Millisecond},
		{"model", 2, 2 * time.Second},
		{"model", 9, 2 * time.Second},
		{"permanent", 1, 0},
		{"internal", 2, 0},
		{"user_action", 1, 0},
		{"", 1, 0},
	}
	for _, c := range cases {
		if got := RetryBackoff(c.class, c.count); got != c.want {
			t.Errorf("RetryBackoff(%q, %d) = %v, want %v", c.class, c.count, got, c.want)
		}
	}
}

// TestRetryBackoffClampsBelowOne guards against a zero-delay hot loop when the
// retry counter has not been bumped yet.
func TestRetryBackoffClampsBelowOne(t *testing.T) {
	if got := RetryBackoff("transient", 0); got != 2*time.Second {
		t.Errorf("RetryBackoff(transient, 0) = %v, want 2s", got)
	}
}

func TestJitterStaysWithinTwentyPercent(t *testing.T) {
	for _, d := range []time.Duration{time.Second, 500 * time.Millisecond, 30 * time.Second} {
		low := d - d/5
		high := d + d/5
		for i := 0; i < 200; i++ {
			got := jitter(d)
			if got < low || got > high {
				t.Fatalf("jitter(%v) = %v, outside [%v, %v]", d, got, low, high)
			}
		}
	}
	if got := jitter(0); got != 0 {
		t.Errorf("jitter(0) = %v, want 0", got)
	}
}
