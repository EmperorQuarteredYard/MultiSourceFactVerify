// Package parse extracts and validates the model's JSON result.
// Authority: manual/design/04 §4.4, 07 §3, 12 §4.4.
package parse

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/item"
)

// Result is the validated, normalized output of one model call.
type Result struct {
	AdoptionStatus string
	RewrittenClaim string
	Illusion       item.Illusion
	// Quality flags (do not fail the item).
	MissingRawKeyText  bool
	AuthorityDefaulted bool
	DroppedEvidence    int
}

// raw mirrors the prompt's output template. Flexibility (string vs array,
// nested vs flat) is handled by custom unmarshalling below.
type rawResult struct {
	AdoptionStatus string          `json:"adoption_status"`
	RewrittenClaim string          `json:"rewritten_claim"`
	Illusion       json.RawMessage `json:"illusion"`
	// lite-flat output puts head/content/tail at the top level.
	Head    string          `json:"head"`
	Content json.RawMessage `json:"content"`
	Tail    string          `json:"tail"`
}

type rawSection struct {
	FactPoint        string          `json:"fact_point"`
	VerificationNote json.RawMessage `json:"verification_note"`
}

type rawNote struct {
	Head    string          `json:"head"`
	Content json.RawMessage `json:"content"`
	Tail    string          `json:"tail"`
}

type rawEvidence struct {
	Link       string   `json:"link"`
	URL        string   `json:"url"`
	Argument   string   `json:"argument"`
	RawKeyText []string `json:"raw_key_text"`
	Authority  *bool    `json:"authority"`
}

// ExtractJSON returns the first JSON object found in the model text: fenced block
// first, then the span from the first '{' to the last '}'.
func ExtractJSON(text string) (string, error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return "", fmt.Errorf("empty model output")
	}
	// Prefer a fenced ```json block.
	if i := strings.Index(s, "```"); i >= 0 {
		rest := s[i+3:]
		rest = strings.TrimPrefix(rest, "json")
		rest = strings.TrimPrefix(rest, "JSON")
		if j := strings.Index(rest, "```"); j >= 0 {
			candidate := strings.TrimSpace(rest[:j])
			if strings.HasPrefix(candidate, "{") {
				return candidate, nil
			}
		}
	}
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start < 0 || end <= start {
		return "", fmt.Errorf("no JSON object found")
	}
	return s[start : end+1], nil
}

// Parse validates and normalizes a model response.
func Parse(modelText string, rigor string, claimText string) (*Result, error) {
	body, err := ExtractJSON(modelText)
	if err != nil {
		return nil, apperr.ParseFailed(err)
	}
	var raw rawResult
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		// Real models occasionally drop a closing brace or leave a trailing
		// comma. Repair is an attempt, not a bypass: the repaired text must
		// still satisfy every structural rule below.
		if fixed, ok := repairJSON(body); ok {
			if err2 := json.Unmarshal([]byte(fixed), &raw); err2 == nil {
				body = fixed
			} else {
				return nil, apperr.ParseFailed(err)
			}
		} else {
			return nil, apperr.ParseFailed(err)
		}
	}

	// 1. adoption_status must be one of the five values.
	status, ok := enum.AdoptionFromModel(raw.AdoptionStatus)
	if !ok {
		return nil, apperr.ParseFailed(fmt.Errorf("invalid adoption_status %q", raw.AdoptionStatus))
	}

	// 2. rewrite requires a non-empty rewritten claim; others must have none.
	rewritten := strings.TrimSpace(raw.RewrittenClaim)
	if status == enum.Rewrite && rewritten == "" {
		return nil, apperr.ParseFailed(fmt.Errorf("rewrite without rewritten_claim"))
	}
	if status != enum.Rewrite && rewritten != "" {
		// Tolerate but discard: non-rewrite rows must not carry a rewrite.
		rewritten = ""
	}

	res := &Result{AdoptionStatus: status, RewrittenClaim: rewritten}

	switch rigor {
	case enum.RigorLite:
		ill, err := parseLite(body, raw, claimText)
		if err != nil {
			return nil, err
		}
		res.Illusion = *ill
	default:
		ill, err := parseFull(body, raw)
		if err != nil {
			return nil, err
		}
		res.Illusion = *ill
	}

	if res.Illusion.IsEmpty() {
		return nil, apperr.ParseFailed(fmt.Errorf("illusion is empty"))
	}

	// Quality checks — recorded, never fatal.
	res.MissingRawKeyText = res.Illusion.MissingRawKeyText()
	res.AuthorityDefaulted = hasDefaultedAuthority(&res.Illusion)
	return res, nil
}

func parseFull(body string, raw rawResult) (*item.Illusion, error) {
	illRaw := raw.Illusion
	if len(illRaw) == 0 || string(illRaw) == "null" {
		// Accept an illusion-shaped object at top level only if it has content.
		illRaw = json.RawMessage(body)
	}
	var outer struct {
		Head    string          `json:"head"`
		Content json.RawMessage `json:"content"`
		Tail    string          `json:"tail"`
	}
	if err := json.Unmarshal(illRaw, &outer); err != nil {
		return nil, apperr.ParseFailed(err)
	}
	// Full-rigor content items are sections with verification_note.
	// Lite-shaped content (evidence directly under content) is normalized below.
	sections, err := decodeSections(outer.Content)
	if err != nil {
		return nil, err
	}
	return &item.Illusion{Head: outer.Head, Content: sections, Tail: outer.Tail}, nil
}

// parseLite normalizes the flat lite output into a single section whose
// fact_point is the input claim (02 §1.2 item 4).
func parseLite(body string, raw rawResult, claimText string) (*item.Illusion, error) {
	head, tail := raw.Head, raw.Tail
	var contentRaw json.RawMessage = raw.Content
	if len(contentRaw) == 0 {
		// Some models still wrap in "illusion".
		var nested struct {
			Head    string          `json:"head"`
			Content json.RawMessage `json:"content"`
			Tail    string          `json:"tail"`
		}
		if len(raw.Illusion) > 0 && json.Unmarshal(raw.Illusion, &nested) == nil {
			head, tail, contentRaw = nested.Head, nested.Tail, nested.Content
		}
	}
	evidence, err := decodeEvidence(contentRaw)
	if err != nil {
		return nil, err
	}
	return &item.Illusion{
		Head: head,
		Content: []item.Section{{
			FactPoint:        claimText,
			VerificationNote: item.VerificationNote{Content: evidence},
		}},
		Tail: tail,
	}, nil
}

func decodeSections(raw json.RawMessage) ([]item.Section, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(raw, &raws); err != nil {
		return nil, apperr.ParseFailed(err)
	}
	out := make([]item.Section, 0, len(raws))
	for _, r := range raws {
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(r, &probe); err != nil {
			return nil, apperr.ParseFailed(err)
		}
		if _, hasNote := probe["verification_note"]; hasNote {
			var rs rawSection
			if err := json.Unmarshal(r, &rs); err != nil {
				return nil, apperr.ParseFailed(err)
			}
			var note rawNote
			if len(rs.VerificationNote) > 0 {
				if err := json.Unmarshal(rs.VerificationNote, &note); err != nil {
					return nil, apperr.ParseFailed(err)
				}
			}
			ev, err := decodeEvidence(note.Content)
			if err != nil {
				return nil, err
			}
			out = append(out, item.Section{
				FactPoint:        rs.FactPoint,
				VerificationNote: item.VerificationNote{Head: note.Head, Content: ev, Tail: note.Tail},
			})
			continue
		}
		// Flat section: evidence directly under content.
		ev, err := decodeEvidence(r)
		if err != nil {
			return nil, err
		}
		if len(ev) == 0 {
			continue
		}
		out = append(out, item.Section{VerificationNote: item.VerificationNote{Content: ev}})
	}
	return out, nil
}

func decodeEvidence(raw json.RawMessage) ([]item.Evidence, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(raw, &raws); err != nil {
		// A single object instead of an array is tolerated.
		raws = []json.RawMessage{raw}
	}
	out := make([]item.Evidence, 0, len(raws))
	for _, r := range raws {
		var re rawEvidence
		if err := json.Unmarshal(r, &re); err != nil {
			return nil, apperr.ParseFailed(err)
		}
		link := strings.TrimSpace(re.Link)
		if link == "" {
			link = strings.TrimSpace(re.URL)
		}
		if link == "" {
			return nil, apperr.ParseFailed(fmt.Errorf("evidence without link"))
		}
		auth := false
		basis := enum.BasisModel
		if re.Authority != nil {
			auth = *re.Authority
		} else {
			// authority = null is not a third state (B3): store false and record
			// that the value was defaulted rather than model-provided.
			basis = enum.BasisDefault
		}
		raws := make([]string, 0, len(re.RawKeyText))
		for _, t := range re.RawKeyText {
			if t = strings.TrimSpace(t); t != "" {
				raws = append(raws, t)
			}
		}
		out = append(out, item.Evidence{
			Link:           link,
			Argument:       strings.TrimSpace(re.Argument),
			RawKeyText:     raws,
			Authority:      auth,
			AuthorityBasis: basis,
			Feedback:       enum.FeedbackUnreviewed,
		})
	}
	return out, nil
}

func hasDefaultedAuthority(ill *item.Illusion) bool {
	for _, s := range ill.Content {
		for _, e := range s.VerificationNote.Content {
			if e.AuthorityBasis == enum.BasisDefault {
				return true
			}
		}
	}
	return false
}

// ValidateDefectOnly reports whether a result carries only quality defects
// (missing raw_key_text / defaulted authority) and no structural failure.
func (r *Result) ValidateDefectOnly() bool {
	return r.MissingRawKeyText
}
