package match

import (
	"encoding/json"
	"testing"
)

// j decodes JSON into the generic shape Compare works on.
func j(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("decode %s: %v", s, err)
	}
	return v
}

func compare(t *testing.T, expected, actual string) []string {
	t.Helper()
	var failures []string
	Compare("body", j(t, expected), j(t, actual), &failures)
	return failures
}

func TestConcreteValuesMustMatchExactly(t *testing.T) {
	if f := compare(t, `{"status":"ready","version":3}`, `{"status":"ready","version":3}`); len(f) != 0 {
		t.Fatalf("unexpected failures: %v", f)
	}
	if f := compare(t, `{"status":"ready"}`, `{"status":"queued"}`); len(f) != 1 {
		t.Fatalf("want 1 failure for a differing value, got %v", f)
	}
}

func TestMissingAndExtraKeys(t *testing.T) {
	// Extra keys in the response are allowed; only the information-boundary
	// check rejects them (see ForbiddenKeys).
	if f := compare(t, `{"a":1}`, `{"a":1,"b":2}`); len(f) != 0 {
		t.Fatalf("extra keys must not fail Compare: %v", f)
	}
	if f := compare(t, `{"a":1,"b":2}`, `{"a":1}`); len(f) != 1 {
		t.Fatalf("want a missing-key failure, got %v", f)
	}
}

func TestStringPlaceholderRequiresNonEmpty(t *testing.T) {
	if f := compare(t, `{"id":"<task_id>"}`, `{"id":"t_ABC"}`); len(f) != 0 {
		t.Fatalf("placeholder should accept any non-empty string: %v", f)
	}
	if f := compare(t, `{"id":"<task_id>"}`, `{"id":""}`); len(f) != 1 {
		t.Fatalf("placeholder should reject an empty string: %v", f)
	}
	if f := compare(t, `{"id":"<task_id>"}`, `{"id":42}`); len(f) != 1 {
		t.Fatalf("string placeholder should reject a number: %v", f)
	}
}

func TestNumberPlaceholderIsTypeOnly(t *testing.T) {
	if f := compare(t, `{"next_cursor":"<number>"}`, `{"next_cursor":917}`); len(f) != 0 {
		t.Fatalf("number placeholder should accept a number: %v", f)
	}
	if f := compare(t, `{"next_cursor":"<number>"}`, `{"next_cursor":"917"}`); len(f) != 1 {
		t.Fatalf("number placeholder should reject a string: %v", f)
	}
}

func TestISO8601Placeholder(t *testing.T) {
	if f := compare(t, `{"ts":"<iso8601>"}`, `{"ts":"2026-10-23T00:00:00Z"}`); len(f) != 0 {
		t.Fatalf("valid timestamp rejected: %v", f)
	}
	if f := compare(t, `{"ts":"<iso8601>"}`, `{"ts":"yesterday"}`); len(f) != 1 {
		t.Fatalf("invalid timestamp accepted: %v", f)
	}
}

func TestArraysMustMatchLength(t *testing.T) {
	if f := compare(t, `{"items":[{"a":1},{"a":2}]}`, `{"items":[{"a":1},{"a":2}]}`); len(f) != 0 {
		t.Fatalf("unexpected failures: %v", f)
	}
	if f := compare(t, `{"items":[{"a":1}]}`, `{"items":[{"a":1},{"a":2}]}`); len(f) != 1 {
		t.Fatalf("length mismatch must fail: %v", f)
	}
}

func TestForbiddenKeysWalksNestedValues(t *testing.T) {
	doc := j(t, `{"item":{"evidence":[{"argument":"x"}],"provider":"p"},"prompt_version":"pv"}`)
	var failures []string
	ForbiddenKeys(doc, []string{"argument", "provider", "prompt_version", "detail"}, "body", &failures)
	if len(failures) != 3 {
		t.Fatalf("want 3 forbidden-key failures, got %d: %v", len(failures), failures)
	}
}

func TestForbiddenKeysAcceptsCleanDocument(t *testing.T) {
	doc := j(t, `{"item":{"explanation":"论证内容在文本里，但不是 argument 字段"}}`)
	var failures []string
	ForbiddenKeys(doc, []string{"argument", "provider", "prompt_version"}, "body", &failures)
	if len(failures) != 0 {
		t.Fatalf("clean document flagged: %v", failures)
	}
}
