// P8 acceptance scenarios (MVP-PLAN §4). These exercise the product-level
// behaviors the contract fixtures do not express, and they run against the same
// dedicated database as the contract suite.
package contracttest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// TestAcceptancePageModeAndStats covers MVP-PLAN §4.3: submit through the WS
// path, see the item land in the database, and see the task stats count it.
func TestAcceptancePageModeAndStats(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)

	// The extension submits claims over WS; use claim.submit to create the item.
	env.submitClaim(t, seed, "ACCEPT-1", "N0001", "长城全长约 21196 千米。")

	it := env.waitForItem(t, seed, "N0001")
	item := env.itemView(t, seed, it)
	if it.Status != "queued" {
		t.Errorf("status = %q, want queued", it.Status)
	}

	var stats struct {
		TaskID         string `json:"task_id"`
		SubmittedToday int    `json:"submitted_today"`
		TotalItems     int    `json:"total_items"`
	}
	code := env.getJSON(t, seed, "/api/v1/tasks/"+item.TaskID+"/stats", &stats)
	if code != http.StatusOK {
		t.Fatalf("stats status = %d", code)
	}
	if stats.SubmittedToday != 1 {
		t.Errorf("submitted_today = %d, want 1", stats.SubmittedToday)
	}
	if stats.TotalItems != 1 {
		t.Errorf("total_items = %d, want 1", stats.TotalItems)
	}
	if stats.TaskID == "" {
		t.Error("stats.task_id is empty")
	}
}

// TestAcceptanceXlsxHundredRows covers MVP-PLAN §4.4. The plan's wording
// ("上传 100 行（含 3 行非法），accepted_rows = 97") and the serving contract
// disagree on one point: 06 §2.3 says rejected rows never become items, so their
// row_seq positions are absent and seq_ok must be false. That reading is what
// this test enforces; the plan's phrase about a complete export structure is
// satisfied by the 97 rows being complete and ordered.
func TestAcceptanceXlsxHundredRows(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)

	mapping := map[string]string{
		"factId": "Fact ID", "claim": "陈述", "adoptionStatus": "采纳情况",
		"explanation": "查证说明", "rewrittenClaim": "改写后陈述",
		"evidenceLinks": "证据链接", "workflow": "作业流程",
	}
	type row struct {
		RowSeq int    `json:"row_seq"`
		FactID string `json:"fact_id"`
		Claim  string `json:"claim"`
	}
	rows := make([]row, 0, 100)
	for i := 1; i <= 100; i++ {
		r := row{RowSeq: i, FactID: fmt.Sprintf("N%04d", i), Claim: fmt.Sprintf("第 %d 条待核验陈述。", i)}
		switch i {
		case 10:
			r.FactID = "" // missing fact_id
		case 50:
			r.Claim = strings.Repeat("长", 2001) // over MaxClaimLen (2000)
		case 90:
			r.FactID = "N0009" // duplicate fact_id within the batch
		}
		rows = append(rows, r)
	}
	body := map[string]any{"query_id": "ACC-2026-001", "column_mapping": mapping, "rows": rows}

	var res struct {
		TaskID         string `json:"task_id"`
		InternalTaskID string `json:"internal_task_id"`
		AcceptedRows   int    `json:"accepted_rows"`
		SkippedRows    int    `json:"skipped_rows"`
		RejectedRows   []struct {
			RowSeq int    `json:"row_seq"`
			Reason string `json:"reason"`
			Field  string `json:"field"`
		} `json:"rejected_rows"`
	}
	code := env.postJSON(t, seed, "/api/v1/upload/xlsx", "acc-upload-1", body, &res)
	if code != http.StatusAccepted {
		t.Fatalf("upload status = %d, want 202", code)
	}
	if res.AcceptedRows != 97 {
		t.Errorf("accepted_rows = %d, want 97", res.AcceptedRows)
	}
	if len(res.RejectedRows) != 3 {
		t.Errorf("rejected_rows = %d, want 3 (%+v)", len(res.RejectedRows), res.RejectedRows)
	}

	var export struct {
		Total  int              `json:"total"`
		SeqOK  bool             `json:"seq_ok"`
		Rows   []map[string]any `json:"rows"`
		Cursor any              `json:"next_cursor"`
	}
	// The upload response carries the caller's query_id in task_id and the
	// public id in internal_task_id; export-data addresses the public id.
	code = env.getJSON(t, seed, "/api/v1/tasks/"+res.InternalTaskID+"/export-data?cursor=0&limit=2000", &export)
	if code != http.StatusOK {
		t.Fatalf("export status = %d", code)
	}
	if export.Total != 97 || len(export.Rows) != 97 {
		t.Errorf("export total = %d, rows = %d, want 97", export.Total, len(export.Rows))
	}
	// Rejected rows never become items, so their row_seq values are absent from
	// the export by design (06 §2.3). seq_ok must report that gap, and the gap
	// must match the rejected rows exactly.
	if export.SeqOK {
		t.Error("seq_ok = true although three rows were rejected and their seq positions are missing")
	}
	got := map[int]bool{}
	for _, r := range export.Rows {
		seq, ok := r["row_seq"].(float64)
		if !ok {
			t.Fatalf("row_seq missing/wrong type: %v", r["row_seq"])
		}
		got[int(seq)] = true
	}
	for i := 1; i <= 100; i++ {
		want := i != 10 && i != 50 && i != 90
		if got[i] != want {
			t.Errorf("row_seq %d present = %v, want %v", i, got[i], want)
		}
	}
	if export.Cursor != nil {
		t.Errorf("next_cursor = %v, want null on the final page", export.Cursor)
	}
	for _, r := range export.Rows {
		for _, k := range []string{"argument", "provider", "prompt_version", "tokens_total"} {
			if _, bad := r[k]; bad {
				t.Errorf("export row %v leaks %q", r["row_seq"], k)
			}
		}
	}
}

// TestAcceptanceForbiddenKeysEverywhere covers MVP-PLAN §4.5 across the main
// user-facing read endpoints in one pass.
func TestAcceptanceForbiddenKeysEverywhere(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)
	env.submitClaim(t, seed, "ACCEPT-2", "N0001", "公司于 1999 年成立于深圳。")
	raw := env.waitForItem(t, seed, "N0001")
	item := env.itemView(t, seed, raw)

	paths := []string{
		"/api/v1/me",
		"/api/v1/keys",
		"/api/v1/credits/balance",
		"/api/v1/tasks",
		"/api/v1/tasks/" + item.TaskID,
		"/api/v1/tasks/" + item.TaskID + "/items",
		"/api/v1/tasks/" + item.TaskID + "/stats",
		"/api/v1/tasks/" + item.TaskID + "/export-data",
		"/api/v1/items/" + item.ItemID,
	}
	for _, p := range paths {
		var doc any
		code := env.getJSON(t, seed, p, &doc)
		if code != http.StatusOK {
			t.Errorf("%s: status %d", p, code)
			continue
		}
		raw, _ := json.Marshal(doc)
		for _, k := range []string{`"argument"`, `"provider"`, `"prompt_version"`} {
			if strings.Contains(string(raw), k) {
				t.Errorf("%s leaks %s: %s", p, k, truncateForLog(string(raw)))
			}
		}
	}
}

// TestAcceptanceQuotaNotFolded covers MVP-PLAN §4.6: the insufficient-credit
// code reaches the client verbatim.
func TestAcceptanceQuotaNotFolded(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 0)

	env.submitClaim(t, seed, "ACCEPT-3", "N0001", "公司于 1999 年成立于深圳。")
	raw := env.waitForItem(t, seed, "N0001")
	item := env.itemView(t, seed, raw)

	// Drain the queue; the pre-check blocks the item before any model call.
	env.processItem(t, raw.ID)

	fresh := env.itemByID(t, raw.ID)
	if fresh.Status != "blocked" {
		t.Fatalf("status = %q, want blocked", fresh.Status)
	}
	var doc map[string]any
	code := env.getJSON(t, seed, "/api/v1/items/"+item.ItemID, &doc)
	if code != http.StatusOK {
		t.Fatalf("item status = %d", code)
	}
	if got := doc["status"]; got != "blocked" {
		t.Errorf("item status = %v, want blocked", got)
	}
	// The client learns the cause from the WS error event; the code must be the
	// business code, never the folded E_INTERNAL (B2). Events are read from the
	// replay window because Replay(since=0) intentionally returns nothing.
	found := false
	for _, ev := range env.replayWindow(t, seed.User.ID) {
		if ev.Type != "error" {
			continue
		}
		var payload struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(ev.Payload, &payload)
		found = true
		if payload.Code != "E_QUOTA_EXCEEDED" {
			t.Errorf("error event code = %q, want E_QUOTA_EXCEEDED", payload.Code)
		}
	}
	if !found {
		t.Error("no error event was published for the blocked item")
	}
}

// TestAcceptanceBudgetExhaustedNotCharged covers MVP-PLAN §4.7.
func TestAcceptanceBudgetExhaustedNotCharged(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)
	env.submitClaim(t, seed, "ACCEPT-4", "N0001", "公司于 1999 年成立于深圳。")
	raw := env.waitForItem(t, seed, "N0001")
	env.processItemWithEmptyModel(t, raw.ID)

	fresh := env.itemByID(t, raw.ID)
	if fresh.Status != "failed" {
		t.Fatalf("status = %q, want failed", fresh.Status)
	}
	if !fresh.BudgetExhausted {
		t.Error("budget_exhausted = false, want true")
	}
	if bal := env.balance(t, seed); bal != 100 {
		t.Errorf("balance = %d, want 100 (budget-exhausted items are not charged)", bal)
	}
}

// TestAcceptanceConcurrentDuplicatesSubmitOnce guards the WS idempotency path
// under parallel submissions of the same fact_id.
func TestAcceptanceConcurrentDuplicatesSubmitOnce(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)

	const n = 5
	done := make(chan string, n)
	for i := 0; i < n; i++ {
		go func() {
			var res struct {
				TaskID string `json:"task_id"`
			}
			body := map[string]any{"source": "page", "external_task_id": "ACCEPT-5", "rigor": "full"}
			code := env.postJSON(t, seed, "/api/v1/tasks", fmt.Sprintf("acc-dup-%d", i), body, &res)
			if code != http.StatusOK {
				done <- fmt.Sprintf("status %d", code)
				return
			}
			done <- res.TaskID
		}()
	}
	seen := map[string]bool{}
	for i := 0; i < n; i++ {
		v := <-done
		if strings.HasPrefix(v, "status ") {
			t.Fatalf("parallel create failed: %s", v)
		}
		seen[v] = true
	}
	if len(seen) != 1 {
		t.Errorf("parallel task creation produced %d distinct task ids, want 1", len(seen))
	}
}

func truncateForLog(s string) string {
	r := []rune(s)
	if len(r) <= 300 {
		return s
	}
	return string(r[:300]) + "…"
}

var _ = context.Background
var _ = io.Discard
