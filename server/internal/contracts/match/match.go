// Package match compares an actual JSON document against an expected one that may
// contain placeholders (12 §3.2). It never relaxes a concrete expectation.
package match

import (
	"fmt"
	"regexp"
	"strings"

	"encoding/json"
)

var placeholder = regexp.MustCompile(`^<[a-z0-9_]+>$`)

// Placeholder types.
const (
	anyString = "string"
	uuidLike  = "uuid"
	iso8601   = "iso8601"
)

// Compare verifies that actual satisfies expected. Returns a list of failures.
//
// Rules:
//   - a placeholder "<name>" matches any non-empty value of the corresponding
//     type; concrete values must match exactly;
//   - expected arrays must have the same length as actual, element-wise;
//   - extra keys in actual are reported as failures ONLY for the "forbidden
//     keys" checks, which callers perform separately.
func Compare(path string, expected, actual any, failures *[]string) {
	switch exp := expected.(type) {
	case map[string]any:
		act, ok := actual.(map[string]any)
		if !ok {
			*failures = append(*failures, fmt.Sprintf("%s: expected object, got %T", path, actual))
			return
		}
		for k, v := range exp {
			av, exists := act[k]
			if !exists {
				*failures = append(*failures, fmt.Sprintf("%s.%s: missing key", path, k))
				continue
			}
			Compare(path+"."+k, v, av, failures)
		}
	case []any:
		act, ok := actual.([]any)
		if !ok {
			*failures = append(*failures, fmt.Sprintf("%s: expected array, got %T", path, actual))
			return
		}
		if len(exp) != len(act) {
			*failures = append(*failures, fmt.Sprintf("%s: expected %d elements, got %d", path, len(exp), len(act)))
			return
		}
		for i := range exp {
			Compare(fmt.Sprintf("%s[%d]", path, i), exp[i], act[i], failures)
		}
	case string:
		if m := placeholder.FindStringSubmatch(exp); m != nil {
			checkPlaceholder(path, exp, actual, failures)
			return
		}
		act, ok := actual.(string)
		if !ok || act != exp {
			*failures = append(*failures, fmt.Sprintf("%s: expected %q, got %v", path, exp, actual))
		}
	default:
		if !jsonEqual(expected, actual) {
			*failures = append(*failures, fmt.Sprintf("%s: expected %v, got %v", path, expected, actual))
		}
	}
}

func checkPlaceholder(path, ph string, actual any, failures *[]string) {
	name := strings.Trim(ph, "<>")
	str, ok := actual.(string)
	switch name {
	case "uuid", "user_id", "task_id", "key_id", "api_key", "refresh_token", "session_id", "trace_id", "jwt", "api_key_prefix", "item_id", "task_suffix", "event_id", "date", "iso8601":
	case "number":
		// Type-only placeholder; the switch below checks it.
	default:
		// Unknown placeholders still require a non-empty value, kept permissive
		// on purpose so new fixtures do not need code changes.
	}
	switch name {
	case "iso8601":
		if !ok || len(str) < 20 || !strings.Contains(str, "T") {
			*failures = append(*failures, fmt.Sprintf("%s: expected ISO 8601 string, got %v", path, actual))
		}
	case "number":
		// Opaque numeric cursor/id: only the type is fixed (12 §3.2).
		if _, isNum := actual.(float64); !isNum {
			*failures = append(*failures, fmt.Sprintf("%s: expected a number, got %v", path, actual))
		}
	case "event_id":
		if _, isNum := actual.(float64); !isNum {
			*failures = append(*failures, fmt.Sprintf("%s: expected numeric event id, got %v", path, actual))
		}
	default:
		if !ok || str == "" {
			*failures = append(*failures, fmt.Sprintf("%s: expected non-empty placeholder %s, got %v", path, ph, actual))
		}
	}
}

func jsonEqual(a, b any) bool {
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return string(ab) == string(bb)
}

// ForbiddenKeys walks the document and reports any occurrence of a forbidden key
// at any depth. This is how the information-boundary tests work (06 §5, B5).
func ForbiddenKeys(v any, forbidden []string, path string, failures *[]string) {
	switch node := v.(type) {
	case map[string]any:
		for k, child := range node {
			for _, f := range forbidden {
				if k == f {
					*failures = append(*failures, fmt.Sprintf("%s.%s: forbidden key present", path, k))
				}
			}
			ForbiddenKeys(child, forbidden, path+"."+k, failures)
		}
	case []any:
		for i, child := range node {
			ForbiddenKeys(child, forbidden, fmt.Sprintf("%s[%d]", path, i), failures)
		}
	}
}

// TopLevelKeys returns the top-level keys of a JSON object body.
func TopLevelKeys(v any) []string {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
