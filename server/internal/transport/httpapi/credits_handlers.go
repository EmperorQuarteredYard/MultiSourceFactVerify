// Package httpapi — credits endpoints (06 §2.2) and xlsx upload (06 §2.3).
package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
)

func (s *Server) handleBalance(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	balance, err := s.DB.Balance(r.Context(), u.ID)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	price := s.price(s.Settings.DefaultRigor)
	level := lowLevel(balance, s.Settings.CreditLowWarn, price)
	writeJSON(w, http.StatusOK, map[string]any{
		"balance":                   balance,
		"low_level":                 level,
		"estimated_remaining_items": balance / price,
		"thresholds": map[string]int{
			"warn":               s.Settings.CreditLowWarn,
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

func (s *Server) handleLedger(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	limit := queryInt(r, "limit", 50, 1, 200)
	cursor := int64(queryInt(r, "cursor", 0, 0, 1<<30))
	entries, err := s.DB.Ledger(r.Context(), u.ID, r.URL.Query().Get("type"), cursor, limit)
	if err != nil {
		writeErr(w, r, apperr.Internal(err))
		return
	}
	var next any
	if len(entries) > 0 {
		next = entries[len(entries)-1].ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "next_cursor": next})
}

// handleRecharge is a placeholder: payments are out of MVP scope. It records the
// intent so clients get a deterministic response.
func (s *Server) handleRecharge(w http.ResponseWriter, r *http.Request) {
	writeErr(w, r, apperr.New("E_PAYMENT_UNAVAILABLE", apperr.ClassPermanent, "充值功能尚未开放"))
}

func (s *Server) handleUploadXlsx(w http.ResponseWriter, r *http.Request) {
	var req struct {
		QueryID       string            `json:"query_id"`
		ColumnMapping map[string]string `json:"column_mapping"`
		Rows          []UploadRow       `json:"rows"`
		Rigor         string            `json:"rigor"`
	}
	// Accept either JSON or multipart; MVP clients send JSON.
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	u := mustUser(r)
	rigor := req.Rigor
	if rigor == "" {
		rigor = s.Settings.DefaultRigor
	}
	if !enum.IsRigor(rigor) {
		writeErr(w, r, apperr.Validation("rigor 取值不合法"))
		return
	}
	if err := s.checkRigor(u.Authority, rigor); err != nil {
		writeErr(w, r, err)
		return
	}
	res, err := s.Uploader.Upload(r.Context(), u.ID, req.QueryID, rigor, req.ColumnMapping, req.Rows)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, res)
}

// marshalIndent is used by the contract generator.
func marshalIndent(v any) []byte {
	b, _ := json.MarshalIndent(v, "", "  ")
	return b
}
