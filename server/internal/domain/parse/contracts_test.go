// Contract tests for the model-output parser. Expectations come exclusively from
// testdata/contracts/parse (12 §1, §6): no values are inlined here.
package parse_test

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts/match"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/item"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/parse"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/orchestrator"
)

type parseFixture struct {
	Rigor       string `json:"rigor"`
	Claim       string `json:"claim"`
	ModelOutput string `json:"model_output"`
	Expected    struct {
		Status string            `json:"status"`
		Body   parseExpectedBody `json:"body"`
	} `json:"expected"`
}

type parseExpectedBody struct {
	AdoptionStatus      string   `json:"adoption_status"`
	RewrittenClaim      *string  `json:"rewritten_claim"`
	ContentIDs          []string `json:"content_ids"`
	FactPoint           *string  `json:"fact_point"`
	ExplanationContains []string `json:"explanation_contains"`
	MissingRawKeyText   *bool    `json:"missing_raw_key_text"`
	Authority           *bool    `json:"authority"`
	AuthorityBasis      string   `json:"authority_basis"`
	Code                string   `json:"code"`
	Class               string   `json:"class"`
}

func TestParseContracts(t *testing.T) {
	cs, err := contracts.LoadAll(filepath.Join(contracts.Dir(), "parse"))
	if err != nil {
		t.Fatalf("load contracts: %v", err)
	}
	if len(cs) == 0 {
		t.Fatal("no parse contracts found")
	}

	for _, c := range cs {
		c := c
		t.Run(c.ID, func(t *testing.T) {
			var fx parseFixture
			if err := c.Decode(&fx); err != nil {
				t.Fatalf("decode fixture: %v", err)
			}
			res, err := parse.Parse(fx.ModelOutput, fx.Rigor, fx.Claim)

			if fx.Expected.Status == "error" {
				assertParseError(t, err, fx.Expected.Body)
				return
			}
			if err != nil {
				t.Fatalf("unexpected parse error: %v", err)
			}

			body := fx.Expected.Body
			if res.AdoptionStatus != body.AdoptionStatus {
				t.Errorf("adoption_status = %q, want %q", res.AdoptionStatus, body.AdoptionStatus)
			}
			if body.RewrittenClaim != nil && res.RewrittenClaim != *body.RewrittenClaim {
				t.Errorf("rewritten_claim = %q, want %q", res.RewrittenClaim, *body.RewrittenClaim)
			}

			orchestrator.AssignContentIDs(&res.Illusion)
			gotIDs := collectContentIDs(&res.Illusion)
			if len(body.ContentIDs) > 0 && !equalStrings(gotIDs, body.ContentIDs) {
				t.Errorf("content_ids = %v, want %v", gotIDs, body.ContentIDs)
			}

			if body.FactPoint != nil {
				if len(res.Illusion.Content) != 1 {
					t.Fatalf("sections = %d, want 1", len(res.Illusion.Content))
				}
				if got := res.Illusion.Content[0].FactPoint; got != *body.FactPoint {
					t.Errorf("fact_point = %q, want %q", got, *body.FactPoint)
				}
			}

			explanation := item.BuildExplanation(&res.Illusion, nil)
			for _, want := range body.ExplanationContains {
				if !strings.Contains(explanation, want) {
					t.Errorf("explanation %q does not contain %q", explanation, want)
				}
			}

			if body.MissingRawKeyText != nil && res.MissingRawKeyText != *body.MissingRawKeyText {
				t.Errorf("missing_raw_key_text = %v, want %v", res.MissingRawKeyText, *body.MissingRawKeyText)
			}

			if body.Authority != nil {
				checkAuthority(t, &res.Illusion, *body.Authority, body.AuthorityBasis)
			}

			// B5 boundary: the illusion projected to clients must not carry
			// "argument" at any depth, even though the explanation is built from it.
			projected, err := json.Marshal(item.ProjectIllusion(&res.Illusion))
			if err != nil {
				t.Fatalf("marshal projection: %v", err)
			}
			var doc any
			if err := json.Unmarshal(projected, &doc); err != nil {
				t.Fatalf("unmarshal projection: %v", err)
			}
			var failures []string
			match.ForbiddenKeys(doc, []string{"argument"}, "projection", &failures)
			for _, f := range failures {
				t.Errorf("B5 boundary violated: %s", f)
			}
			if len(body.ExplanationContains) > 0 && explanation == "" {
				t.Error("explanation is empty although arguments were supplied")
			}
		})
	}
}

func assertParseError(t *testing.T, err error, want parseExpectedBody) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s, got success", want.Code)
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("expected apperr.Error, got %T: %v", err, err)
	}
	if want.Code != "" && ae.Code != want.Code {
		t.Errorf("code = %q, want %q", ae.Code, want.Code)
	}
	if want.Class != "" && string(ae.Class) != want.Class {
		t.Errorf("class = %q, want %q", ae.Class, want.Class)
	}
}

func collectContentIDs(ill *item.Illusion) []string {
	var out []string
	for _, s := range ill.Content {
		for _, e := range s.VerificationNote.Content {
			out = append(out, e.ContentID)
		}
	}
	return out
}

func checkAuthority(t *testing.T, ill *item.Illusion, want bool, wantBasis string) {
	t.Helper()
	found := false
	for _, s := range ill.Content {
		for _, e := range s.VerificationNote.Content {
			found = true
			if e.Authority != want {
				t.Errorf("authority = %v, want %v", e.Authority, want)
			}
			if wantBasis != "" && e.AuthorityBasis != wantBasis {
				t.Errorf("authority_basis = %q, want %q", e.AuthorityBasis, wantBasis)
			}
		}
	}
	if !found {
		t.Error("fixture expected an evidence line, got none")
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
