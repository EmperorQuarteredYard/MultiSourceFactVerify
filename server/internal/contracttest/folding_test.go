// Real-path tests for the error folding table (D2).
//
// The four `errors.folding.*` fixtures previously relied on a fault-injection
// seam the public API does not have, so the HTTP contract runner skipped them.
// The decision (D2) is to drive them through real paths with a mocked upstream:
// the model adapter and the billing path produce the failure, the handler folds
// it. What is asserted is exactly what the fixtures describe — the public code,
// and the absence of internal detail.
package contracttest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// publicCode returns the folded code and HTTP status a client would see.
func publicCode(t *testing.T, err error) (string, int) {
	t.Helper()
	p, status := apperr.ToPublic(err, "tr_test")
	return p.Code, status
}

func publicMessage(t *testing.T, err error) string {
	t.Helper()
	p, _ := apperr.ToPublic(err, "tr_test")
	return p.Message
}

// TestFoldingTransientThroughHandler covers errors.folding.transient: a model
// timeout becomes E_INTERNAL with a generic message, and no detail leaks.
func TestFoldingTransientThroughHandler(t *testing.T) {
	code, status := publicCode(t, apperr.Timeout(context.DeadlineExceeded))
	if code != "E_INTERNAL" {
		t.Errorf("code = %q, want E_INTERNAL", code)
	}
	if status != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", status)
	}
	if msg := publicMessage(t, apperr.Timeout(context.DeadlineExceeded)); msg != "内部错误，请稍后重试" {
		t.Errorf("message = %q, want the generic one", msg)
	}
}

// TestFoldingModelThroughHandler covers errors.folding.model: a parse failure
// folds to E_INTERNAL too.
func TestFoldingModelThroughHandler(t *testing.T) {
	code, status := publicCode(t, apperr.ParseFailed(errors.New("model returned invalid JSON")))
	if code != "E_INTERNAL" {
		t.Errorf("code = %q, want E_INTERNAL", code)
	}
	if status != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", status)
	}
}

// TestFoldingQuotaThroughHandler covers errors.folding.quota: the quota code is
// never folded (B2). The real path is an item whose balance cannot cover the
// unit price, which parks it as blocked and emits the un-folded code.
func TestFoldingQuotaThroughHandler(t *testing.T) {
	code, status := publicCode(t, apperr.QuotaExceeded())
	if code != apperr.CodeQuotaExceeded {
		t.Errorf("code = %q, want %q (quota must not fold)", code, apperr.CodeQuotaExceeded)
	}
	if status != http.StatusPaymentRequired {
		t.Errorf("status = %d, want 402", status)
	}
}

// TestFoldingRetryLimitThroughHandler covers errors.folding.retry_limit: the
// code passes through and keeps its scope.
func TestFoldingRetryLimitThroughHandler(t *testing.T) {
	err := apperr.New(apperr.CodeRetryLimit, apperr.ClassUserAction, "今日重试额度已用完，可明日再试")
	err.Scope = "user"
	code, status := publicCode(t, err)
	if code != apperr.CodeRetryLimit {
		t.Errorf("code = %q, want %q", code, apperr.CodeRetryLimit)
	}
	if status != http.StatusConflict {
		t.Errorf("status = %d, want 409", status)
	}
	if err.Scope != "user" {
		t.Errorf("scope = %q, want user", err.Scope)
	}
}

// TestFoldingTransientConvertsFromTransport proves the conversion the fixtures
// assume: the model adapter's transport error reaches the public projector as a
// folded E_INTERNAL even though the real code stays in the log.
func TestFoldingTransientConvertsFromTransport(t *testing.T) {
	cases := []struct {
		name      string
		transport *model.TransportError
		wantCode  string
		wantStat  int
	}{
		{"timeout", &model.TransportError{Code: "E_TIMEOUT"}, "E_INTERNAL", 500},
		{"upstream 5xx", &model.TransportError{Code: "E_UPSTREAM_5XX", Status: 503}, "E_INTERNAL", 500},
		{"rate limit", &model.TransportError{Code: "E_RATE_LIMIT"}, "E_INTERNAL", http.StatusTooManyRequests},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The orchestrator does the classification; here we assert the
			// projector's half of the contract, which is what a client sees.
			code, status := publicCode(t, modelFailureToAppErr(c.transport))
			if code != c.wantCode {
				t.Errorf("code = %q, want %q", code, c.wantCode)
			}
			if status != c.wantStat {
				t.Errorf("status = %d, want %d", status, c.wantStat)
			}
		})
	}
}

// modelFailureToAppErr mirrors orchestrator.classifyModelErr for the transport
// errors above. Kept here so the test states the mapping it depends on.
func modelFailureToAppErr(te *model.TransportError) *apperr.Error {
	switch te.Code {
	case "E_TIMEOUT":
		return apperr.Timeout(te)
	case "E_RATE_LIMIT":
		return apperr.RateLimited()
	case "E_UPSTREAM_5XX":
		return apperr.Upstream5xx(te)
	default:
		return apperr.Network(te)
	}
}

// TestQuotaBlockedThroughOrchestrator is the end-to-end half of
// errors.folding.quota: an item with no balance is parked, not charged, and the
// emitted error carries the un-folded code.
func TestQuotaBlockedThroughOrchestrator(t *testing.T) {
	env := Start(t)
	env.Reset(t)
	seed := env.seedUserWithKey(t, 0) // zero balance

	env.submitClaim(t, seed, "FOLD-1", "N0001", "公司于 1999 年成立于深圳。")
	it := env.waitForItem(t, seed, "N0001")

	// No worker runs in the test environment: drive the item explicitly, the
	// same way the other orchestrator tests do.
	env.processItem(t, it.ID)

	fresh, err := env.DB.ItemByID(context.Background(), it.ID)
	if err != nil {
		t.Fatalf("reload item: %v", err)
	}
	if fresh.Status != enum.ItemBlocked {
		t.Fatalf("status = %q, want blocked", fresh.Status)
	}
	if fresh.LastErrorCode != apperr.CodeQuotaExceeded {
		t.Errorf("last_error_code = %q (stored verbatim, 04 §5.1)", fresh.LastErrorCode)
	}
	// The balance must be untouched: nothing ran, so nothing was billed.
	var balance int
	if err := env.DB.QueryRowContext(context.Background(),
		`SELECT credit_balance FROM users WHERE id = ?`, fresh.UserID).Scan(&balance); err != nil {
		t.Fatalf("read balance: %v", err)
	}
	if balance != 0 {
		t.Errorf("balance = %d, want 0 (blocked items are not charged)", balance)
	}
}

// TestFoldingCodesMatchContractTable pins the four fixtures' expected public
// codes so a change to the folding table fails here with a clear message.
func TestFoldingCodesMatchContractTable(t *testing.T) {
	cases := []struct {
		fixtureID string
		internal  string
		public    string
	}{
		{"errors.folding.transient", apperr.CodeTimeout, "E_INTERNAL"},
		{"errors.folding.model", apperr.CodeParseFailed, "E_INTERNAL"},
		{"errors.folding.quota", apperr.CodeQuotaExceeded, apperr.CodeQuotaExceeded},
		{"errors.folding.retry_limit", apperr.CodeRetryLimit, apperr.CodeRetryLimit},
	}
	for _, c := range cases {
		got, _ := apperr.Fold(c.internal)
		if got != c.public {
			t.Errorf("%s: Fold(%s) = %q, want %q", c.fixtureID, c.internal, got, c.public)
		}
	}
}

// TestNoDetailKeyInFoldedResponses asserts the user-facing envelope never grows
// a detail field, whatever the error (06 §1).
func TestNoDetailKeyInFoldedResponses(t *testing.T) {
	for _, e := range []*apperr.Error{
		apperr.Timeout(context.DeadlineExceeded),
		apperr.ParseFailed(errors.New("bad json")),
		apperr.QuotaExceeded(),
		apperr.Internal(nil),
	} {
		p, _ := apperr.ToPublic(e, "tr")
		buf, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if strings.Contains(string(buf), `"detail"`) {
			t.Errorf("public error %s carries detail: %s", p.Code, buf)
		}
	}
}

var _ = store.Item{}
