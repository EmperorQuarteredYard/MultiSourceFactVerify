package parse

import (
	"encoding/json"
	"testing"
)

func TestRepairInsertMissingCloser(t *testing.T) {
	cases := map[string]string{
		// The section's closing brace is gone; the array comma survives.
		"missing section closer": `{"content":[{"fact_point":"a","verification_note":{"head":"h1","content":[],"tail":"t1"},{"fact_point":"b","verification_note":{"head":"h2","content":[],"tail":"t2"}}],"tail":"overall"}`,
	}
	for name, broken := range cases {
		t.Run(name, func(t *testing.T) {
			if json.Valid([]byte(broken)) {
				t.Fatal("input is already valid; pick a broken sample")
			}
			fixed, ok := repairJSON(broken)
			if !ok {
				t.Fatalf("repair refused")
			}
			if !json.Valid([]byte(fixed)) {
				t.Fatalf("still invalid: %s", fixed)
			}
		})
	}
}

func TestRepairTruncatedTail(t *testing.T) {
	broken := `{"a":{"b":[{"c":1}`
	fixed, ok := repairJSON(broken)
	if !ok || !json.Valid([]byte(fixed)) {
		t.Fatalf("repair failed: %q", fixed)
	}
}

func TestRepairDropsTrailingComma(t *testing.T) {
	broken := `{"a":1,"b":[1,2,],}`
	fixed, ok := repairJSON(broken)
	if !ok || !json.Valid([]byte(fixed)) {
		t.Fatalf("repair failed: %q", fixed)
	}
}

func TestRepairRefusesAmbiguousDamage(t *testing.T) {
	cases := map[string]string{
		"unmatched closer":    `{"a":1}}`,
		"unterminated string": `{"a":"unterminated`,
	}
	for name, broken := range cases {
		t.Run(name, func(t *testing.T) {
			if fixed, ok := repairJSON(broken); ok {
				t.Errorf("repair accepted an ambiguous case: %q -> %q", broken, fixed)
			}
		})
	}
}

func TestRepairLeavesValidJSONAlone(t *testing.T) {
	valid := `{"a":{"b":[1,2]}}`
	got, ok := repairJSON(valid)
	if !ok || got != valid {
		t.Errorf("repair changed valid JSON: %q", got)
	}
}

func TestRepairDoesNotTouchStrings(t *testing.T) {
	broken := `{"a":"}}}{,,,[[","b":[1]}`
	got, ok := repairJSON(broken)
	if !ok {
		t.Fatalf("repair failed on %s", broken)
	}
	if !json.Valid([]byte(got)) {
		t.Fatalf("result invalid: %s", got)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(got), &v); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if v["a"] != "}}}{,,,[[" {
		t.Errorf("string content altered: %q", v["a"])
	}
}

// The exact shape observed on the 2026-10-23 replay: a sub-fact object left
// open before the next one begins.
func TestRepairHandlesObservedDefect(t *testing.T) {
	broken := `{"adoption_status":"采纳","rewritten_claim":"","illusion":{"head":"x","content":[` +
		`{"fact_point":"a","verification_note":{"head":"h1","content":[{"link":"l1","argument":"g1","raw_key_text":["k"],"authority":false}],"tail":"t1"},` +
		`{"fact_point":"b","verification_note":{"head":"h2","content":[{"link":"l2","argument":"g2","raw_key_text":["k2"],"authority":true}],"tail":"t2"}}` +
		`],"tail":"overall"}}`

	res, err := Parse(broken, "full", "claim")
	if err != nil {
		t.Fatalf("Parse rejected the repairable output: %v", err)
	}
	if len(res.Illusion.Content) != 2 {
		t.Fatalf("sections = %d, want 2", len(res.Illusion.Content))
	}
	if res.Illusion.Tail != "overall" {
		t.Errorf("tail = %q", res.Illusion.Tail)
	}
	if res.Illusion.Content[1].VerificationNote.Head != "h2" {
		t.Errorf("second section head = %q", res.Illusion.Content[1].VerificationNote.Head)
	}
}

// A repair must not paper over a genuinely invalid structure.
func TestRepairStillEnforcesRules(t *testing.T) {
	broken := `{"adoption_status":"结论不明","rewritten_claim":"","illusion":{"head":"x","content":[{"fact_point":"a","verification_note":{"head":"h","content":[],"tail":""}}],"tail":""}`
	if _, err := Parse(broken, "full", "claim"); err == nil {
		t.Fatal("Parse accepted an invalid adoption_status after repair")
	}
}
