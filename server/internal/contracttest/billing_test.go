// Billing contract runner (D1, ADR-043).
//
// The four `billing/*.json` fixtures describe outcomes of the verification
// chain — balance changes, blocked items, budget-exhausted items that are not
// billed, retries that do not double-charge.
//
// Everything the run needs comes from the fixture: the user's credits, the
// item's rigor and attempt, which model stand-in to drive, and how many manual
// retries to perform. The runner holds no per-fixture `switch`: a new billing
// sample is a new JSON file, not a new case in this file.
package contracttest

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/testcase"
)

// billingFixture is the schema this runner imposes on a billing contract. The
// `run` block is the only addition to the 12 §3 shape: it names the model
// stand-in and the retry count, so the driver is data rather than code.
type billingFixture struct {
	ID    string `json:"id"`
	Doc   string `json:"doc"`
	Notes string `json:"notes"`
	Run   struct {
		// Model is "stub" (a successful turn) or "empty" (token cap hit with no
		// parseable result).
		Model string `json:"model"`
		// Retries is how many manual retries to perform after the first run.
		Retries int `json:"retries"`
	} `json:"run"`
	Fixtures struct {
		Users []struct {
			Credits *int `json:"credits"`
		} `json:"users"`
		Items []struct {
			Status  string `json:"status"`
			Rigor   string `json:"rigor"`
			Attempt int    `json:"attempt"`
		} `json:"items"`
	} `json:"fixtures"`
	Expected struct {
		Status string `json:"status"`
		Body   struct {
			ItemStatus      string `json:"item_status"`
			TaskStatus      string `json:"task_status"`
			ErrorCode       string `json:"error_code"`
			BudgetExhausted *bool  `json:"budget_exhausted"`
			ModelCalls      *int   `json:"model_calls"`
			BalanceAfter    *int   `json:"balance_after"`
			LedgerType      string `json:"ledger_type"`
			LedgerDelta     *int   `json:"ledger_delta"`
			ConsumeRecords  *int   `json:"consume_records"`
		} `json:"body"`
		Assertions []string `json:"assertions"`
	} `json:"expected"`
}

// TestBillingContracts runs every billing fixture against the real chain.
func TestBillingContracts(t *testing.T) {
	fixtures := loadBillingFixtures(t)
	if len(fixtures) == 0 {
		t.Fatal("no billing fixtures found; D1 requires them to be exercised")
	}
	for _, bf := range fixtures {
		bf := bf
		t.Run(bf.ID, func(t *testing.T) {
			runBillingFixture(t, bf)
		})
	}
}

func runBillingFixture(t *testing.T, bf billingFixture) {
	t.Helper()
	env := Start(t)
	env.Reset(t)

	credits := 100
	if len(bf.Fixtures.Users) > 0 && bf.Fixtures.Users[0].Credits != nil {
		credits = *bf.Fixtures.Users[0].Credits
	}
	rigor, attempt := enum.RigorFull, 0
	if len(bf.Fixtures.Items) > 0 {
		if r := bf.Fixtures.Items[0].Rigor; r != "" {
			rigor = r
		}
		attempt = bf.Fixtures.Items[0].Attempt
	}
	// The fixture's `status` names the scenario outcome, not the start state:
	// ProcessItem only picks up queued / retry_wait items (04 §3.3), so the
	// seed always starts queued and the expected status is what the run reaches.
	it := seedItemWith(t, env, credits, rigor, attempt, enum.ItemQueued)

	switch bf.Run.Model {
	case "", "stub":
		env.processItem(t, it.ID)
	case "empty":
		env.processItemWithEmptyModel(t, it.ID)
	default:
		t.Fatalf("unknown run.model %q", bf.Run.Model)
	}

	// Manual retries: each one requeues the item and runs the chain again. The
	// charge is per (item_id, attempt), so a retry must never move the balance.
	for i := 0; i < bf.Run.Retries; i++ {
		if err := env.Server.Service.RetryItem(context.Background(), it.UserID, it.PublicID); err != nil {
			// Quota exhaustion on a later retry is a legitimate stop; the
			// balance assertion below still has to hold.
			break
		}
		env.processItem(t, it.ID)
	}

	fresh, err := env.DB.ItemByID(context.Background(), it.ID)
	if err != nil {
		t.Fatalf("reload item: %v", err)
	}
	ctx := context.Background()
	want := bf.Expected.Body

	// Item status: `expected.status` is the terminal state; `body.item_status`
	// repeats it for fixtures that also describe task/ledger side effects.
	if want.ItemStatus != "" && fresh.Status != want.ItemStatus {
		t.Errorf("item status = %q, want %q", fresh.Status, want.ItemStatus)
	} else if want.ItemStatus == "" && bf.Expected.Status != "" && fresh.Status != bf.Expected.Status {
		t.Errorf("item status = %q, want %q", fresh.Status, bf.Expected.Status)
	}
	if want.ErrorCode != "" && fresh.LastErrorCode != want.ErrorCode {
		t.Errorf("last_error_code = %q, want %q", fresh.LastErrorCode, want.ErrorCode)
	}
	if want.BudgetExhausted != nil && fresh.BudgetExhausted != *want.BudgetExhausted {
		t.Errorf("budget_exhausted = %v, want %v", fresh.BudgetExhausted, *want.BudgetExhausted)
	}

	balance, err := env.DB.Balance(ctx, fresh.UserID)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if want.BalanceAfter != nil && balance != *want.BalanceAfter {
		t.Errorf("balance = %d, want %d", balance, *want.BalanceAfter)
	}

	if want.ModelCalls != nil {
		var calls int
		if err := env.DB.QueryRowContext(ctx,
			`SELECT COUNT(1) FROM model_call_logs WHERE item_id = ?`, fresh.ID).Scan(&calls); err != nil {
			t.Fatalf("count model calls: %v", err)
		}
		if calls != *want.ModelCalls {
			t.Errorf("model calls = %d, want %d", calls, *want.ModelCalls)
		}
	}
	if want.ConsumeRecords != nil {
		var n int
		if err := env.DB.QueryRowContext(ctx,
			`SELECT COUNT(1) FROM consume_records WHERE item_id = ?`, fresh.ID).Scan(&n); err != nil {
			t.Fatalf("count consume records: %v", err)
		}
		if n != *want.ConsumeRecords {
			t.Errorf("consume_records = %d, want %d", n, *want.ConsumeRecords)
		}
	}

	// The ledger row is the user-visible side of a charge (05 §1.5): its type and
	// delta are pinned by the fixture, so a charge that writes the right balance
	// under the wrong type would be caught here.
	if want.LedgerType != "" || want.LedgerDelta != nil {
		entries, err := env.DB.Ledger(ctx, fresh.UserID, want.LedgerType, store.LedgerWindow{}, 0, 10)
		if err != nil {
			t.Fatalf("read ledger: %v", err)
		}
		if want.LedgerType != "" && len(entries) == 0 {
			t.Errorf("no %q ledger row for the item", want.LedgerType)
		}
		if want.LedgerDelta != nil && len(entries) > 0 && entries[0].Delta != *want.LedgerDelta {
			t.Errorf("ledger delta = %d, want %d", entries[0].Delta, *want.LedgerDelta)
		}
	}

	if want.TaskStatus != "" {
		task, err := env.DB.TaskByID(ctx, fresh.TaskID)
		if err != nil {
			t.Fatalf("reload task: %v", err)
		}
		if task.Status != want.TaskStatus {
			t.Errorf("task status = %q, want %q", task.Status, want.TaskStatus)
		}
	}

	// The assertions are human-readable by design (12 §3.1); surface them so a
	// reviewer sees which behaviour the fixture intends.
	for _, a := range bf.Expected.Assertions {
		t.Logf("contract assertion (manual): %s", a)
	}
}

// loadBillingFixtures reads the group through internal/testcase, the only
// loader tests are allowed to use (ADR-043).
func loadBillingFixtures(t *testing.T) []billingFixture {
	t.Helper()
	dir := filepath.Join(contracts.Dir(), "billing")
	var out []billingFixture
	// LoadDir decodes into the pointer the callback returns; growing the slice
	// first keeps the target stable across the walk.
	err := testcase.LoadDir(dir, func(c *testcase.Case) (any, error) {
		out = append(out, billingFixture{})
		return &out[len(out)-1], nil
	})
	if err != nil {
		t.Fatalf("load billing contracts: %v", err)
	}
	for i := range out {
		if out[i].ID == "" || out[i].Doc == "" {
			t.Errorf("billing fixture %d missing id/doc (12 §3.1)", i)
		}
	}
	return out
}

// TestBillingFixturesAllLoadable guards against a fixture silently dropping out,
// and against a fixture that names a model stand-in the runner cannot drive.
func TestBillingFixturesAllLoadable(t *testing.T) {
	ids := map[string]bool{}
	for _, f := range loadBillingFixtures(t) {
		ids[f.ID] = true
		switch f.Run.Model {
		case "", "stub", "empty":
		default:
			t.Errorf("%s: run.model %q is not a known stand-in", f.ID, f.Run.Model)
		}
		if strings.TrimSpace(f.Notes) == "" {
			t.Errorf("%s: billing fixtures must explain what they verify (notes)", f.ID)
		}
	}
	for _, want := range []string{
		"billing.insufficient", "billing.charged_on_ready",
		"billing.not_charged_on_budget", "billing.retry_free",
	} {
		if !ids[want] {
			t.Errorf("billing fixture %s missing", want)
		}
	}
}
