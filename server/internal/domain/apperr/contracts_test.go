// Contract tests for the error folding table (B2). Expectations come from
// testdata/contracts/errors, not from this file.
package apperr_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
)

type errorFixture struct {
	Fixtures struct {
		SimulateError string `json:"simulate_error"`
		Scope         string `json:"scope"`
	} `json:"fixtures"`
	Expected struct {
		Status int `json:"status"`
		Body   struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Scope   string `json:"scope"`
		} `json:"body"`
	} `json:"expected"`
}

// TestErrorContracts exercises the public projection (fold + HTTP status) for
// every error fixture. Endpoint-level samples (which exercise the same table
// through a handler) are covered by the HTTP contract suite.
func TestErrorContracts(t *testing.T) {
	cs, err := contracts.LoadAll(filepath.Join(contracts.Dir(), "errors"))
	if err != nil {
		t.Fatalf("load contracts: %v", err)
	}
	if len(cs) == 0 {
		t.Fatal("no error contracts found")
	}

	for _, c := range cs {
		c := c
		t.Run(c.ID, func(t *testing.T) {
			if c.IsPending() {
				t.Skip("fixture marked pending in contracts")
			}
			// admin_present describes a successful admin response, not an error
			// projection; it is exercised end to end by the HTTP contract suite
			// (ADR-039, contracttest/admin_test.go).
			if c.ID == "errors.detail.admin_present" {
				t.Skip("admin response shape, covered by contracttest")
			}
			var fx errorFixture
			if err := c.Decode(&fx); err != nil {
				t.Fatalf("decode fixture: %v", err)
			}

			simulated := fx.Fixtures.SimulateError
			if simulated == "" {
				// Cases that observe a handler response rather than an injected
				// fault simulate the documented code directly.
				simulated = fx.Expected.Body.Code
			}
			inner := errorFor(simulated, fx.Fixtures.Scope)

			pub, status := apperr.ToPublic(inner, "tr_contract")
			if status != fx.Expected.Status {
				t.Errorf("status = %d, want %d", status, fx.Expected.Status)
			}
			if pub.Code != fx.Expected.Body.Code {
				t.Errorf("code = %q, want %q", pub.Code, fx.Expected.Body.Code)
			}
			if pub.Message != fx.Expected.Body.Message {
				t.Errorf("message = %q, want %q", pub.Message, fx.Expected.Body.Message)
			}
			if fx.Expected.Body.Scope != "" && pub.Scope != fx.Expected.Body.Scope {
				t.Errorf("scope = %q, want %q", pub.Scope, fx.Expected.Body.Scope)
			}

			// Folding rule (B2): only transient/model/internal fold into E_INTERNAL.
			_, folded := apperr.Fold(simulated)
			wantFolded := fx.Expected.Body.Code == apperr.CodeInternal
			if folded != wantFolded {
				t.Errorf("Fold(%q) folded = %v, want %v", simulated, folded, wantFolded)
			}

			// User-facing bodies must never carry the admin-only detail field.
			b, err := json.Marshal(pub)
			if err != nil {
				t.Fatalf("marshal public error: %v", err)
			}
			var top map[string]json.RawMessage
			if err := json.Unmarshal(b, &top); err != nil {
				t.Fatalf("unmarshal public error: %v", err)
			}
			if _, ok := top["detail"]; ok {
				t.Error("user-facing error body contains forbidden key 'detail'")
			}
		})
	}
}

// errorFor builds the internal error a fixture asks for. This is wiring, not an
// expectation: the expected public shape still comes from the contract.
func errorFor(code, scope string) *apperr.Error {
	switch code {
	case apperr.CodeTimeout:
		return apperr.Timeout(nil)
	case apperr.CodeNetwork:
		return apperr.Network(nil)
	case apperr.CodeUpstream5xx:
		return apperr.Upstream5xx(nil)
	case apperr.CodeParseFailed:
		return apperr.ParseFailed(nil)
	case apperr.CodeBudgetExhausted:
		return apperr.BudgetExhausted(nil)
	case apperr.CodeQuotaExceeded:
		return apperr.QuotaExceeded()
	case apperr.CodeRetryLimit:
		return apperr.RetryLimit(scope)
	case apperr.CodeNotFound:
		return apperr.NotFound()
	case apperr.CodePaymentUnavailable:
		return apperr.PaymentUnavailable()
	case apperr.CodeInternal:
		return apperr.Internal(nil)
	default:
		return apperr.New(code, apperr.ClassOf(code), "")
	}
}
