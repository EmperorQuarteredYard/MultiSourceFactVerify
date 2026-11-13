// Billing contract runner (D1).
//
// The four `billing/*.json` fixtures describe outcomes of the verification
// chain — balance changes, blocked items, budget-exhausted items that are not
// billed, retries that do not double-charge. Nothing loaded them before; the
// behaviour was only covered by hand-written scenarios in orchestrator_test.go.
//
// This runner reads the fixtures as the source of truth and drives the real
// orchestrator, asserting the terminal state they describe.
package contracttest

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts"
)

// billingFixture is the subset of a billing contract this runner understands.
type billingFixture struct {
	ID       string `json:"id"`
	Fixtures struct {
		Users []struct {
			Credits *int `json:"credits"`
		} `json:"users"`
		Items []struct {
			Status string `json:"status"`
			Rigor  string `json:"rigor"`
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
			ConsumeRecords  *int   `json:"consume_records"`
		} `json:"body"`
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
			env := Start(t)
			env.Reset(t)

			credits := 100
			if len(bf.Fixtures.Users) > 0 && bf.Fixtures.Users[0].Credits != nil {
				credits = *bf.Fixtures.Users[0].Credits
			}
			it := seedOneItem(t, env, credits)
			// The fixture's `status` describes the scenario, not a precondition
			// the chain can start from: ProcessItem only picks up queued or
			// retry_wait items (04 §3.3). So the item always starts queued and
			// the fixture status is what the run is expected to *reach*.
			_ = bf.Fixtures.Items

			// Each fixture needs a different driver because it describes a
			// different point in the chain.
			switch bf.ID {
			case "billing.not_charged_on_budget":
				// Token cap reached with no parseable result → failed, not billed.
				env.processItemWithEmptyModel(t, it.ID)
			case "billing.retry_free":
				// Charge once, then retry; the ledger must not move again.
				env.processItem(t, it.ID)
				for i := 0; i < 3; i++ {
					if err := env.Server.Service.RetryItem(context.Background(), it.UserID, it.PublicID); err != nil {
						break
					}
					env.processItem(t, it.ID)
				}
			default:
				// insufficient / charged_on_ready: one ordinary pass.
				env.processItem(t, it.ID)
			}

			fresh, err := env.DB.ItemByID(context.Background(), it.ID)
			if err != nil {
				t.Fatalf("reload item: %v", err)
			}
			if want := bf.Expected.Status; want != "" && fresh.Status != want {
				t.Errorf("item status = %q, want %q (body: %+v)", fresh.Status, want, bf.Expected.Body)
			}
			if want := bf.Expected.Body.ErrorCode; want != "" && fresh.LastErrorCode != want {
				t.Errorf("last_error_code = %q, want %q", fresh.LastErrorCode, want)
			}
			if want := bf.Expected.Body.BudgetExhausted; want != nil && fresh.BudgetExhausted != *want {
				t.Errorf("budget_exhausted = %v, want %v", fresh.BudgetExhausted, *want)
			}
			if want := bf.Expected.Body.BalanceAfter; want != nil {
				balance, err := env.DB.Balance(context.Background(), fresh.UserID)
				if err != nil {
					t.Fatalf("balance: %v", err)
				}
				if balance != *want {
					t.Errorf("balance = %d, want %d", balance, *want)
				}
			}
			if want := bf.Expected.Body.ModelCalls; want != nil {
				var calls int
				if err := env.DB.QueryRowContext(context.Background(),
					`SELECT COUNT(1) FROM model_call_logs WHERE item_id = ?`, fresh.ID).Scan(&calls); err != nil {
					t.Fatalf("count model calls: %v", err)
				}
				if calls != *want {
					t.Errorf("model calls = %d, want %d", calls, *want)
				}
			}
			if want := bf.Expected.Body.ConsumeRecords; want != nil {
				var n int
				if err := env.DB.QueryRowContext(context.Background(),
					`SELECT COUNT(1) FROM consume_records WHERE item_id = ?`, fresh.ID).Scan(&n); err != nil {
					t.Fatalf("count consume records: %v", err)
				}
				if n != *want {
					t.Errorf("consume_records = %d, want %d", n, *want)
				}
			}
			if want := bf.Expected.Body.TaskStatus; want != "" {
				task, err := env.DB.TaskByID(context.Background(), fresh.TaskID)
				if err != nil {
					t.Fatalf("reload task: %v", err)
				}
				if task.Status != want {
					t.Errorf("task status = %q, want %q", task.Status, want)
				}
			}
		})
	}
}

func loadBillingFixtures(t *testing.T) []billingFixture {
	t.Helper()
	cs, err := contracts.LoadAll(filepath.Join(contracts.Dir(), "billing"))
	if err != nil {
		t.Fatalf("load billing contracts: %v", err)
	}
	out := make([]billingFixture, 0, len(cs))
	for _, c := range cs {
		var bf billingFixture
		if err := c.Decode(&bf); err != nil {
			t.Fatalf("decode billing fixture %s: %v", c.ID, err)
		}
		if bf.ID == "" {
			bf.ID = c.ID
		}
		out = append(out, bf)
	}
	return out
}

// TestBillingFixturesAllLoadable guards against a fixture silently dropping out.
func TestBillingFixturesAllLoadable(t *testing.T) {
	ids := map[string]bool{}
	for _, f := range loadBillingFixtures(t) {
		ids[f.ID] = true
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
