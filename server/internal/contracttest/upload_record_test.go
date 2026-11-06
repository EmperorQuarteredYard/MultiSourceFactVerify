// xlsx_uploads was defined in 0001 and referenced by 02 §4 / 06 §2.3, but never
// written: nothing recorded which file a batch came from, which seven columns
// were mapped, or how many rows survived filtering. After a bad upload there was
// no way to answer "what did we actually receive?" (gap 43).
package contracttest

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
)

// TestXlsxUploadIsRecorded: a successful upload leaves one metadata row whose
// counts match the response.
func TestXlsxUploadIsRecorded(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)
	mapping := map[string]string{
		"factId": "Fact ID", "claim": "待改写事实点", "adoptionStatus": "采纳情况",
		"explanation": "查证说明", "rewrittenClaim": "改写后陈述",
		"evidenceLinks": "证据链接", "workflow": "作业流程",
	}
	body := map[string]any{
		"query_id":        "Q-RECORD-1",
		"file_name":       "example.xlsx",
		"sheet_name":      "Sheet1",
		"headers_json":    `["Fact ID","待改写事实点","作业流程"]`,
		"column_mapping":  mapping,
		"rigor":           "full",
		"rows": []map[string]any{
			{"row_seq": 1, "fact_id": "N0001", "claim": "公司于 1999 年成立于深圳", "workflow_raw": "pending"},
			{"row_seq": 2, "fact_id": "N0002", "claim": "", "workflow_raw": "pending"},
			{"row_seq": 3, "fact_id": "", "claim": "缺 fact_id", "workflow_raw": "pending"},
		},
	}
	var res struct {
		AcceptedRows int `json:"accepted_rows"`
		SkippedRows  int `json:"skipped_rows"`
		RejectedRows []struct {
			Reason string `json:"reason"`
		} `json:"rejected_rows"`
	}
	if code := env.doJSON(t, seed, "POST", "/api/v1/upload/xlsx", "idem-rec-1", body, &res); code != 202 {
		t.Fatalf("status = %d, want 202", code)
	}
	if res.AcceptedRows != 2 || res.SkippedRows != 1 || len(res.RejectedRows) != 1 {
		t.Fatalf("unexpected response %+v", res)
	}

	var (
		fileName, sheetName, headersJSON, mappingJSON string
		totalRows, keptRows                           int
	)
	err := env.DB.QueryRowContext(context.Background(),
		`SELECT file_name, sheet_name, headers_json, mapping_json, total_rows, kept_rows
		   FROM xlsx_uploads ORDER BY id DESC LIMIT 1`).
		Scan(&fileName, &sheetName, &headersJSON, &mappingJSON, &totalRows, &keptRows)
	if err != nil {
		t.Fatalf("read xlsx_uploads: %v (gap 43: the row is not written)", err)
	}
	if fileName != "example.xlsx" || sheetName != "Sheet1" {
		t.Errorf("file = %q/%q, want example.xlsx/Sheet1", fileName, sheetName)
	}
	if totalRows != 3 {
		t.Errorf("total_rows = %d, want 3 (every row in the request)", totalRows)
	}
	if keptRows != res.AcceptedRows {
		t.Errorf("kept_rows = %d, want accepted_rows %d (06 §2.3)", keptRows, res.AcceptedRows)
	}
	var gotMapping map[string]string
	if err := json.Unmarshal([]byte(mappingJSON), &gotMapping); err != nil {
		t.Fatalf("mapping_json is not JSON: %v", err)
	}
	if gotMapping["claim"] != "待改写事实点" {
		t.Errorf("mapping_json lost the claim column: %v", gotMapping)
	}
	var gotHeaders []string
	if err := json.Unmarshal([]byte(headersJSON), &gotHeaders); err != nil {
		t.Fatalf("headers_json is not JSON: %v", err)
	}
	if len(gotHeaders) != 3 {
		t.Errorf("headers_json = %v, want the three headers", gotHeaders)
	}
}

// TestXlsxUploadDefaultsWhenCLientOmitsFileInfo: the three file fields are
// optional; a client that sends only rows must still produce a usable row rather
// than a NULL-violating failure.
func TestXlsxUploadDefaultsWhenClientOmitsFileInfo(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)
	body := map[string]any{
		"query_id": "Q-RECORD-2",
		"column_mapping": map[string]string{
			"factId": "a", "claim": "b", "adoptionStatus": "c", "explanation": "d",
			"rewrittenClaim": "e", "evidenceLinks": "f", "workflow": "g",
		},
		"rigor": "full",
		"rows": []map[string]any{
			{"row_seq": 1, "fact_id": "N0001", "claim": "陈述", "workflow_raw": "pending"},
		},
	}
	var res struct{ AcceptedRows int `json:"accepted_rows"` }
	if code := env.doJSON(t, seed, "POST", "/api/v1/upload/xlsx", "idem-rec-2", body, &res); code != 202 {
		t.Fatalf("status = %d, want 202", code)
	}
	var (
		fileName, headersJSON string
		keptRows              int
	)
	err := env.DB.QueryRowContext(context.Background(),
		`SELECT file_name, headers_json, kept_rows FROM xlsx_uploads ORDER BY id DESC LIMIT 1`).
		Scan(&fileName, &headersJSON, &keptRows)
	if err != nil {
		t.Fatalf("read xlsx_uploads: %v", err)
	}
	if fileName != "" {
		t.Errorf("file_name = %q, want empty", fileName)
	}
	if headersJSON != "[]" {
		t.Errorf("headers_json = %q, want []", headersJSON)
	}
	if keptRows != 1 {
		t.Errorf("kept_rows = %d, want 1", keptRows)
	}
}

// TestXlsxUploadRecordsOneRowPerBatch: a second upload of the same query_id
// reuses the task but is a new batch, so it gets its own metadata row.
func TestXlsxUploadRecordsOneRowPerBatch(t *testing.T) {
	env := Start(t)
	seed := env.seedUserWithKey(t, 100)
	mapping := map[string]string{
		"factId": "a", "claim": "b", "adoptionStatus": "c", "explanation": "d",
		"rewrittenClaim": "e", "evidenceLinks": "f", "workflow": "g",
	}
	for i, fact := range []string{"N0001", "N0002"} {
		body := map[string]any{
			"query_id": "Q-RECORD-3", "file_name": "batch" + fact + ".xlsx",
			"column_mapping": mapping, "rigor": "full",
			"rows": []map[string]any{{"row_seq": 1, "fact_id": fact, "claim": "陈述", "workflow_raw": "pending"}},
		}
		var res map[string]any
		if code := env.doJSON(t, seed, "POST", "/api/v1/upload/xlsx", "idem-rec-3-"+fact, body, &res); code != 202 {
			t.Fatalf("upload %d: status %d", i, code)
		}
	}
	var n int
	if err := env.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(1) FROM xlsx_uploads`).Scan(&n); err != nil {
		t.Fatalf("count uploads: %v", err)
	}
	if n != 2 {
		t.Errorf("xlsx_uploads rows = %d, want 2 (one per batch)", n)
	}
	var nullable sql.NullString
	if err := env.DB.QueryRowContext(context.Background(),
		`SELECT object_key FROM xlsx_uploads LIMIT 1`).Scan(&nullable); err != nil {
		t.Fatalf("object_key is not nullable as designed: %v", err)
	}
}
