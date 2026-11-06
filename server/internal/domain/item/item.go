// Package item models the item result structure and assembles the user-visible
// explanation. Authority: docs/design/02 §1.2–§1.5, 04 §4.4–4.5.
package item

import "strings"

// Illusion is the two-level nested verification result.
type Illusion struct {
	Head    string    `json:"head"`
	Content []Section `json:"content"`
	Tail    string    `json:"tail"`
}

// Section is one independently verifiable sub-fact-point.
type Section struct {
	FactPoint        string           `json:"fact_point"`
	VerificationNote VerificationNote `json:"verification_note"`
}

// VerificationNote holds a heading, the evidence lines, and a closing sentence.
type VerificationNote struct {
	Head    string     `json:"head"`
	Content []Evidence `json:"content"`
	Tail    string     `json:"tail"`
}

// Evidence is one link plus its model argument and page anchor.
type Evidence struct {
	ContentID      string   `json:"content_id,omitempty"` // assigned by the server
	Link           string   `json:"link"`
	Argument       string   `json:"argument"` // never serialized into user DTOs
	RawKeyText     []string `json:"raw_key_text"`
	Authority      bool     `json:"authority"`
	AuthorityBasis string   `json:"authority_basis,omitempty"` // model | whitelist | default
	Feedback       string   `json:"feedback,omitempty"`
}

// IsEmpty reports whether the illusion carries no usable content.
func (i *Illusion) IsEmpty() bool {
	if strings.TrimSpace(i.Head) != "" || strings.TrimSpace(i.Tail) != "" {
		return false
	}
	for _, s := range i.Content {
		if strings.TrimSpace(s.FactPoint) != "" ||
			strings.TrimSpace(s.VerificationNote.Head) != "" ||
			strings.TrimSpace(s.VerificationNote.Tail) != "" ||
			len(s.VerificationNote.Content) > 0 {
			return false
		}
	}
	return true
}

// HasEvidence reports whether any evidence exists at all.
func (i *Illusion) HasEvidence() bool {
	for _, s := range i.Content {
		if len(s.VerificationNote.Content) > 0 {
			return true
		}
	}
	return false
}

// MissingRawKeyText reports whether any evidence lacks a page anchor.
// This is a quality defect, not a parse failure (02 §1.2, 07 §3.3).
func (i *Illusion) MissingRawKeyText() bool {
	for _, s := range i.Content {
		for _, e := range s.VerificationNote.Content {
			anchored := false
			for _, t := range e.RawKeyText {
				if strings.TrimSpace(t) != "" {
					anchored = true
					break
				}
			}
			if !anchored {
				return true
			}
		}
	}
	return false
}

// BuildExplanation assembles the user-visible verification note from the
// illusion. Per B5 the argument text participates in this assembly even though
// the argument field itself is never sent to clients.
//
// Rules (02 §1.5):
//  1. take all non-unrelated evidence per sub-fact-point, in original order;
//  2. segment = note.head + "：" + arguments... + note.tail;
//  3. single section: head + " " + segment + " " + tail;
//     multiple sections: head, each segment, tail each on its own line;
//  4. unrelated evidence is dropped; a section left without evidence is omitted
//     entirely, and the tail notes that some sub-fact-points lack evidence;
//  5. empty head omits the prefix, empty tail omits the suffix, no stray punctuation.
func BuildExplanation(ill *Illusion, isUnrelated func(contentID, link string) bool) string {
	if ill == nil {
		return ""
	}
	segments := make([]string, 0, len(ill.Content))
	omitted := false

	for _, sec := range ill.Content {
		var args []string
		for _, ev := range sec.VerificationNote.Content {
			if isUnrelated != nil && isUnrelated(ev.ContentID, ev.Link) {
				continue
			}
			if a := strings.TrimSpace(ev.Argument); a != "" {
				args = append(args, a)
			}
		}
		if len(args) == 0 {
			// A section with no evidence contributes nothing; note the gap instead.
			if strings.TrimSpace(sec.FactPoint) != "" || strings.TrimSpace(sec.VerificationNote.Head) != "" ||
				strings.TrimSpace(sec.VerificationNote.Tail) != "" {
				omitted = true
			}
			continue
		}
		segments = append(segments, buildSegment(sec.VerificationNote, args))
	}

	head := strings.TrimSpace(ill.Head)
	tail := strings.TrimSpace(ill.Tail)
	if omitted {
		const gap = "部分子事实点证据不足"
		if tail == "" {
			tail = gap
		} else if !strings.Contains(tail, gap) {
			tail = tail + gap
		}
	}

	if len(ill.Content) <= 1 {
		// Single section: one paragraph, space-joined.
		parts := make([]string, 0, 3)
		if head != "" {
			parts = append(parts, head)
		}
		parts = append(parts, segments...)
		if tail != "" {
			parts = append(parts, tail)
		}
		return strings.Join(parts, " ")
	}

	// Multiple sections: head, one paragraph per section, tail.
	lines := make([]string, 0, len(segments)+2)
	if head != "" {
		lines = append(lines, head)
	}
	lines = append(lines, segments...)
	if tail != "" {
		lines = append(lines, tail)
	}
	return strings.Join(lines, "\n")
}

func buildSegment(note VerificationNote, args []string) string {
	var b strings.Builder
	if h := strings.TrimSpace(note.Head); h != "" {
		b.WriteString(h)
		b.WriteString("：")
	}
	b.WriteString(strings.Join(args, " "))
	if t := strings.TrimSpace(note.Tail); t != "" {
		b.WriteString(t)
	}
	return b.String()
}

// UserView is the client-facing projection of an item (02 §1.3). It is an
// explicit whitelist: argument, provider, prompt_version, attempt, and internal
// errors are structurally excluded.
type UserView struct {
	ItemID         string        `json:"item_id"`
	TaskID         string        `json:"task_id"`
	FactID         string        `json:"fact_id"`
	ClaimText      string        `json:"claim_text"`
	Status         string        `json:"status"`
	AdoptionStatus string        `json:"adoption_status"`
	RewrittenClaim string        `json:"rewritten_claim"`
	Illusion       *UserIllusion `json:"illusion"`
	Explanation    string        `json:"explanation,omitempty"`
	EvidenceLinks  []LinkView    `json:"evidence_links,omitempty"`
	Version        int           `json:"version"`
	UpdatedAt      string        `json:"updated_at,omitempty"`
}

// UserIllusion is the illusion with argument stripped out.
type UserIllusion struct {
	Head    string        `json:"head"`
	Content []UserSection `json:"content"`
	Tail    string        `json:"tail"`
}

type UserSection struct {
	FactPoint        string               `json:"fact_point"`
	VerificationNote UserVerificationNote `json:"verification_note"`
}

type UserVerificationNote struct {
	Head    string         `json:"head"`
	Content []EvidenceView `json:"content"`
	Tail    string         `json:"tail"`
}

// EvidenceView is the user-visible evidence line: no argument.
type EvidenceView struct {
	ContentID  string   `json:"content_id"`
	Link       string   `json:"link"`
	RawKeyText []string `json:"raw_key_text"`
	Authority  bool     `json:"authority"`
	Feedback   string   `json:"feedback"`
}

// LinkView is the flattened evidence pair used in results and exports.
type LinkView struct {
	URL        string   `json:"url"`
	RawKeyText []string `json:"raw_key_text"`
	Authority  bool     `json:"authority,omitempty"`
}

// ProjectIllusion converts an internal illusion into its user-visible form.
func ProjectIllusion(ill *Illusion) *UserIllusion {
	return ProjectIllusionWithFeedback(ill, nil)
}

// ProjectIllusionWithFeedback is ProjectIllusion with the evidence feedback
// taken from `evidence_links` — the single source of truth — instead of the
// value frozen into `illusion_json` at parse time.
//
// `illusion_json` is the model's output and is never rewritten when a user
// labels an evidence row, so every read path that showed it directly reported
// `unreviewed` for rows the user had already judged (gap 40). `feedback` maps
// content_id → feedback for the item; a missing key keeps the stored value.
func ProjectIllusionWithFeedback(ill *Illusion, feedback func(contentID, link string) (string, bool)) *UserIllusion {
	if ill == nil {
		return nil
	}
	out := &UserIllusion{Head: ill.Head, Tail: ill.Tail, Content: make([]UserSection, 0, len(ill.Content))}
	for _, sec := range ill.Content {
		us := UserSection{FactPoint: sec.FactPoint}
		us.VerificationNote.Head = sec.VerificationNote.Head
		us.VerificationNote.Tail = sec.VerificationNote.Tail
		for _, ev := range sec.VerificationNote.Content {
			raw := ev.RawKeyText
			if raw == nil {
				raw = []string{}
			}
			value := ev.Feedback
			if feedback != nil {
				if got, ok := feedback(ev.ContentID, ev.Link); ok {
					value = got
				}
			}
			us.VerificationNote.Content = append(us.VerificationNote.Content, EvidenceView{
				ContentID:  ev.ContentID,
				Link:       ev.Link,
				RawKeyText: raw,
				Authority:  ev.Authority,
				Feedback:   value,
			})
		}
		out.Content = append(out.Content, us)
	}
	return out
}

// FlattenLinks collects non-unrelated evidence into [{url, raw_key_text}].
func FlattenLinks(ill *Illusion, isUnrelated func(contentID, link string) bool) []LinkView {
	if ill == nil {
		return nil
	}
	var out []LinkView
	for _, sec := range ill.Content {
		for _, ev := range sec.VerificationNote.Content {
			if isUnrelated != nil && isUnrelated(ev.ContentID, ev.Link) {
				continue
			}
			raw := ev.RawKeyText
			if raw == nil {
				raw = []string{}
			}
			out = append(out, LinkView{URL: ev.Link, RawKeyText: raw})
		}
	}
	return out
}
