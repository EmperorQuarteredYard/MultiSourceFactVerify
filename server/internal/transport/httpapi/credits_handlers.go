// Package httpapi — credits endpoints (06 §2.2) and xlsx upload (06 §2.3).
package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"strings"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/service"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

func (s *Server) handleBalance(c *gin.Context) {
	u := mustUser(c)
	balance, err := s.Store.Balance(c.Request.Context(), u.ID)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	prefs := s.loadPreferences(c.Request.Context(), u)
	warn := s.Settings.CreditLowWarn
	if prefs.LowCreditWarn != nil {
		warn = *prefs.LowCreditWarn
	}
	price := s.price(s.Settings.DefaultRigor)
	level := lowLevel(balance, warn, price)
	// A user who turned the reminder off still gets the number; only the level
	// is suppressed, so the client can honour the setting without hiding data.
	if prefs.LowCreditNotify != nil && !*prefs.LowCreditNotify {
		level = "none"
	}
	writeJSON(c, http.StatusOK, map[string]any{
		"balance":                   balance,
		"low_level":                 level,
		"estimated_remaining_items": balance / price,
		"thresholds": map[string]int{
			"warn":               warn,
			"critical_estimated": price,
		},
	})
}

// lowLevel classifies the balance per 05 §1.5:
//
//	warn     — balance < the configured reminder threshold;
//	critical — balance < the unit price, i.e. not even one more item can run.
//
// The task-specific critical rule ("balance < remaining items × price") needs a
// task id the balance endpoint does not take, so it is left to the client's task
// context; this endpoint never invents a task count.
func lowLevel(balance, warn, unitPrice int) string {
	if unitPrice > 0 && balance < unitPrice {
		return "critical"
	}
	if warn > 0 && balance < warn {
		return "warn"
	}
	return "none"
}

func (s *Server) handleLedger(c *gin.Context) {
	u := mustUser(c)
	limit := queryInt(c, "limit", 50, 1, 200)
	cursor := int64(queryInt(c, "cursor", 0, 0, 1<<30))
	// from / to are the documented filters in 06 §2.2 (D-4). `from` is
	// inclusive and `to` exclusive, matching the day bounds used elsewhere.
	var win store.LedgerWindow
	for _, bound := range []struct {
		name string
		dst  **time.Time
	}{{"from", &win.From}, {"to", &win.To}} {
		v := c.Query(bound.name)
		if v == "" {
			continue
		}
		t, ok := parseLedgerTime(v)
		if !ok {
			writeErr(c, apperr.Validation(bound.name+" 需为 RFC3339 或 YYYY-MM-DD"))
			return
		}
		*bound.dst = &t
	}
	if win.From != nil && win.To != nil && !win.From.Before(*win.To) {
		writeErr(c, apperr.Validation("from 必须早于 to"))
		return
	}
	// `type` is one of the four ledger types; an unknown value must not fall
	// through as "no filter" and quietly return everything.
	kind := c.Query("type")
	if kind != "" && !store.IsLedgerType(kind) {
		writeErr(c, apperr.Validation("type 取值必须是 "+strings.Join(store.LedgerTypes, " / ")))
		return
	}
	entries, err := s.Store.Ledger(c.Request.Context(), u.ID, kind, win, cursor, limit)
	if err != nil {
		writeErr(c, apperr.Internal(err))
		return
	}
	var next any
	if len(entries) > 0 {
		next = entries[len(entries)-1].ID
	}
	writeJSON(c, http.StatusOK, map[string]any{"entries": entries, "next_cursor": next})
}

// parseLedgerTime accepts a full RFC3339 timestamp or a plain date, which is the
// form a date picker sends. A bare date covers that whole UTC day.
func parseLedgerTime(v string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC(), true
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}

// handleRecharge is a placeholder: payments are out of MVP scope. It records the
// intent so clients get a deterministic response.
func (s *Server) handleRecharge(c *gin.Context) {
	writeErr(c, apperr.PaymentUnavailable())
}

func (s *Server) handleUploadXlsx(c *gin.Context) {
	var req struct {
		QueryID       string            `json:"query_id"`
		ColumnMapping map[string]string `json:"column_mapping"`
		Rows          []UploadRow       `json:"rows"`
		Rigor         string            `json:"rigor"`
		// FileName / SheetName / Headers describe the file the rows came from and
		// are stored in xlsx_uploads (gap 43). None of them affect validation.
		FileName    string `json:"file_name"`
		SheetName   string `json:"sheet_name"`
		HeadersJSON string `json:"headers_json"`
	}
	// Accept either JSON or multipart; MVP clients send JSON.
	if err := decodeJSON(c, &req); err != nil {
		writeErr(c, err)
		return
	}
	u := mustUser(c)
	rigor := req.Rigor
	if rigor == "" {
		rigor = s.Settings.DefaultRigor
	}
	if !enum.IsRigor(rigor) {
		writeErr(c, apperr.Validation("rigor 取值不合法"))
		return
	}
	if err := s.checkRigor(u.Authority, rigor); err != nil {
		writeErr(c, err)
		return
	}
	meta := &store.UploadMeta{FileName: req.FileName, SheetName: req.SheetName}
	rows := make([]service.UploadRow, 0, len(req.Rows))
	for _, row := range req.Rows {
		rows = append(rows, service.UploadRow{
			RowSeq: row.RowSeq, FactID: row.FactID, Claim: row.Claim, Workflow: row.Workflow,
		})
	}
	res, err := s.Service.UploadXlsx(c.Request.Context(), u.ID, callerKeyID(c), req.QueryID, rigor, req.ColumnMapping, meta, req.HeadersJSON, rows)
	if err != nil {
		writeErr(c, err)
		return
	}
	writeJSON(c, http.StatusAccepted, res)
}

// marshalIndent is used by the contract generator.
func marshalIndent(v any) []byte {
	b, _ := json.MarshalIndent(v, "", "  ")
	return b
}
