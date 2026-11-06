// Package model — stub adapter returning a fixed, valid full-rigor result.
// Used for P5a chain bring-up and for tests; selects a deterministic outcome
// based on the claim text so contract fixtures can drive different paths.
package model

import (
	"context"
	"strings"
	"time"
)

// StubClient returns canned JSON without touching the network.
type StubClient struct {
	// Mode selects a canned outcome: "" / "valid" (default), "missing_anchor",
	// "invalid", "tool_then_valid".
	Mode string
}

func NewStubClient(mode string) *StubClient { return &StubClient{Mode: mode} }

func (s *StubClient) Name() string     { return "stub" }
func (s *StubClient) Model() string    { return "stub-model" }
func (s *StubClient) Protocol() string { return "stub" }

// StubFullJSON is the canonical valid full-rigor output, shared by tests and the
// contract fixture parse.full.valid.
const StubFullJSON = `{
  "adoption_status": "改写",
  "rewritten_claim": "该公司于 2001 年成立于深圳，总部位于南山区。",
  "illusion": {
    "head": "该陈述基本正确，但成立时间有误。",
    "content": [
      {
        "fact_point": "公司于 1999 年成立于深圳",
        "verification_note": {
          "head": "关于成立时间",
          "content": [
            {
              "link": "https://example.gov.cn/about",
              "argument": "根据 XX 市政府网站指出：该公司成立于 2001 年。",
              "raw_key_text": ["2001"],
              "authority": true
            }
          ],
          "tail": "故成立时间需改写。"
        }
      }
    ],
    "tail": "综上所述，该公司成立时间应为 2001 年。"
  }
}`

// StubNoEvidenceJSON exercises the budget/parse boundary without evidence.
const StubNoEvidenceJSON = `{"adoption_status":"无法确定","rewritten_claim":"","illusion":{"head":"证据不足。","content":[],"tail":""}}`

func (s *StubClient) Complete(ctx context.Context, req *Request) (*Response, error) {
	started := time.Now()
	text := s.text()
	if s.Mode == StubPolishMode {
		text = lastUserMessage(req)
	}
	return &Response{
		Text:      text,
		Usage:     Usage{InputTokens: estimateTokens(req), OutputTokens: 320},
		Provider:  s.Name(),
		Model:     s.Model(),
		Protocol:  "stub",
		LatencyMS: int(time.Since(started).Milliseconds()),
	}, nil
}

// StubPolishMode makes the stub echo the user message instead of returning a
// verification result.
//
// Offline, the only honest answer to "polish this text" is "here is your text":
// a stub cannot improve prose, and returning the verification JSON here would
// overwrite a real user edit with an unrelated object.
const StubPolishMode = "polish"

func (s *StubClient) text() string {	switch s.Mode {
	case "invalid":
		return `{"adoption_status":"结论不明","rewritten_claim":"","illusion":{}}`
	case "missing_anchor":
		return strings.Replace(StubFullJSON, `"raw_key_text": ["2001"],`, `"raw_key_text": [],`, 1)
	case "no_evidence":
		return StubNoEvidenceJSON
	default:
		return StubFullJSON
	}
}

// lastUserMessage returns the concatenated user turns; the polish path sends
// exactly one.
func lastUserMessage(req *Request) string {
	var out []string
	for _, m := range req.Messages {
		if m.Role == RoleUser {
			out = append(out, m.Content)
		}
	}
	return strings.Join(out, "\n")
}

func estimateTokens(req *Request) int {
	n := len([]rune(req.System))
	for _, m := range req.Messages {
		n += len([]rune(m.Content))
	}
	return n/2 + 1
}
