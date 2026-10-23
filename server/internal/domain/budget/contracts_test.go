// Contract tests for the per-item resource budget (B10). Limits and step
// sequences come from testdata/contracts/budget.
package budget_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/budget"
)

type budgetFixture struct {
	Limits struct {
		MaxSearch         int `json:"max_search"`
		MaxFetch          int `json:"max_fetch"`
		FetchTextMaxChars int `json:"fetch_text_max_chars"`
		MaxTokens         int `json:"max_tokens"`
	} `json:"limits"`
	Steps []struct {
		AddTokens      int  `json:"add_tokens"`
		ExhaustedAfter bool `json:"exhausted_after"`
	} `json:"steps"`
	Expected struct {
		Status string `json:"status"`
		Body   struct {
			Allow1To3       bool   `json:"allow_1_2_3"`
			Allow4          bool   `json:"allow_4"`
			MessageContains string `json:"message_contains"`
			BudgetExhausted bool   `json:"budget_exhausted"`
			Charged         bool   `json:"charged"`
		} `json:"body"`
	} `json:"expected"`
}

func (f budgetFixture) limits() budget.Limits {
	return budget.Limits{
		MaxSearch: f.Limits.MaxSearch,
		MaxFetch:  f.Limits.MaxFetch,
		MaxChars:  f.Limits.FetchTextMaxChars,
		MaxTokens: f.Limits.MaxTokens,
	}
}

func TestBudgetContracts(t *testing.T) {
	cs, err := contracts.LoadAll(filepath.Join(contracts.Dir(), "budget"))
	if err != nil {
		t.Fatalf("load contracts: %v", err)
	}
	if len(cs) == 0 {
		t.Fatal("no budget contracts found")
	}

	for _, c := range cs {
		c := c
		t.Run(c.ID, func(t *testing.T) {
			var fx budgetFixture
			if err := c.Decode(&fx); err != nil {
				t.Fatalf("decode fixture: %v", err)
			}
			if fx.Limits.MaxSearch > 0 {
				testSearchCap(t, fx)
			}
			if len(fx.Steps) > 0 {
				testTokenSteps(t, fx)
			}
		})
	}
}

// TestDefaultLimitsMatchContract pins the B10 defaults to the contract's limits
// so the two cannot drift apart.
func TestDefaultLimitsMatchContract(t *testing.T) {
	cs, err := contracts.LoadAll(filepath.Join(contracts.Dir(), "budget"))
	if err != nil {
		t.Fatalf("load contracts: %v", err)
	}
	for _, c := range cs {
		var fx budgetFixture
		if err := c.Decode(&fx); err != nil {
			t.Fatalf("%s: decode fixture: %v", c.ID, err)
		}
		if fx.Limits.MaxSearch == 0 {
			continue
		}
		want := fx.limits()
		got := budget.DefaultLimits()
		if got != want {
			t.Errorf("%s: DefaultLimits() = %+v, want %+v", c.ID, got, want)
		}
	}
}

func testSearchCap(t *testing.T, fx budgetFixture) {
	t.Helper()
	m := budget.NewMeter(fx.limits())
	for i := 0; i < fx.Limits.MaxSearch; i++ {
		if !m.AllowSearch() {
			t.Fatalf("search %d denied before the contract limit", i+1)
		}
		m.RecordSearch()
	}
	// The N+1-th call is denied and reports a message, not an error.
	if m.AllowSearch() {
		t.Errorf("search %d allowed, want denied", fx.Limits.MaxSearch+1)
	}
	if fx.Expected.Body.MessageContains != "" {
		msg := m.SearchDeniedMessage()
		if !strings.Contains(msg, fx.Expected.Body.MessageContains) {
			t.Errorf("denied message %q does not contain %q", msg, fx.Expected.Body.MessageContains)
		}
	}
	// Fetch shares the same shape.
	for i := 0; i < fx.Limits.MaxFetch; i++ {
		if !m.AllowFetch() {
			t.Fatalf("fetch %d denied before the contract limit", i+1)
		}
		m.RecordFetch()
	}
	if m.AllowFetch() {
		t.Errorf("fetch %d allowed, want denied", fx.Limits.MaxFetch+1)
	}
}

func testTokenSteps(t *testing.T, fx budgetFixture) {
	t.Helper()
	m := budget.NewMeter(fx.limits())
	cumulative := 0
	for i, step := range fx.Steps {
		cumulative += step.AddTokens
		m.AddTokens(step.AddTokens)
		if m.Exhausted != step.ExhaustedAfter {
			t.Errorf("step %d: exhausted = %v, want %v", i+1, m.Exhausted, step.ExhaustedAfter)
		}
		if m.Tokens != cumulative {
			t.Errorf("step %d: tokens = %d, want %d (input + output)", i+1, m.Tokens, cumulative)
		}
	}
	if fx.Expected.Body.BudgetExhausted && !m.Exhausted {
		t.Error("contract expects budget_exhausted = true")
	}
	// "charged" is billing behavior verified by the billing/orchestrator suite;
	// the meter only decides exhaustion.
}
