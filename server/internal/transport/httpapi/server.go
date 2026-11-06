// Package httpapi contains the REST transport: routing, middleware, and DTOs.
// Authority: docs/design/06. Responses use explicit DTOs only; internal
// structs are never serialized directly (06 §5).
package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/apperr"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/pricing"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/ratelimit"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/rewrite"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// Server wires dependencies for HTTP handlers.
type Server struct {
	DB            *store.DB
	Auth          *AuthService
	Logger        *slog.Logger
	Settings      Settings
	Signup        *SignupService
	Idempotency   *IdempotencyStore
	Tasks         Tasks
	Uploader      Uploader
	PromptVersion string
	Version       string
	ReadyCheck    func(ctx context.Context) bool
	// Limiter throttles per-principal write traffic (D11). Nil disables it.
	Limiter *ratelimit.Limiter
	// Rewriter polishes a user-edited explanation (D8/Q2). Nil returns the text
	// unchanged.
	Rewriter *rewrite.Rewriter
	// CORS gates which origins the static front-ends may call from (H-2). The
	// zero value means "no allow-list", which ParseCORSOrigins turns into
	// allow-any.
	CORS    CORSConfig
	Handler http.Handler
}

// Uploader validates and creates an xlsx batch.
type Uploader interface {
	Upload(ctx context.Context, userID, apiKeyID int64, queryID, rigor string, mapping map[string]string, meta *UploadMeta, rows []UploadRow) (*UploadResult, error)
}

// UploadMeta is the file-level part of a batch upload (06 §2.3). The file body
// is optional and, when present, is archived for the record only — the export is
// generated client-side (B4).
type UploadMeta struct {
	FileName    string `json:"file_name"`
	SheetName   string `json:"sheet_name"`
	HeadersJSON string `json:"headers_json"`
}

// UploadRow is one row of a batch upload.
type UploadRow struct {
	RowSeq   int    `json:"row_seq"`
	FactID   string `json:"fact_id"`
	Claim    string `json:"claim"`
	Workflow string `json:"workflow_raw"`
}

// UploadResult mirrors the service result for the transport DTO.
type UploadResult struct {
	TaskID         string      `json:"task_id"`
	InternalTaskID string      `json:"internal_task_id"`
	AcceptedRows   int         `json:"accepted_rows"`
	SkippedRows    int         `json:"skipped_rows"`
	RejectedRows   []RejectRow `json:"rejected_rows"`
}

// RejectRow is one rejected upload row.
type RejectRow struct {
	RowSeq int    `json:"row_seq"`
	Reason string `json:"reason"`
	Field  string `json:"field"`
}

// Settings is the subset of config the transport needs.
type Settings struct {
	MaxRowsPerTask int
	MaxClaimLen    int
	ExportPageSize int
	DefaultRigor   string
	PublicSignup   bool
	CreditLowWarn  int
	Prices         pricing.Table
	// ToolRates prices search/fetch for cost attribution (09 §8). Observe-only.
	ToolRates pricing.ToolRates
	// QuotaPollSeconds is how often the B9 monitor refreshes provider usage; the
	// admin quota page marks a reading stale after two intervals.
	QuotaPollSeconds int
}

// price resolves the unit price for a rigor through the configured table, so the
// balance endpoint and the billing transaction cannot disagree (09 §2.1).
func (s *Server) price(rigor string) int {
	if !s.Settings.Prices.Valid() {
		return pricing.Default().Price(rigor)
	}
	return s.Settings.Prices.Price(rigor)
}

type ctxKey string

const (
	ctxPrincipal ctxKey = "principal"
	ctxTraceID   ctxKey = "trace_id"
)

// principalFrom returns the authenticated caller.
func principalFrom(ctx context.Context) *Principal {
	p, _ := ctx.Value(ctxPrincipal).(*Principal)
	return p
}

// traceFrom returns the request trace id.
func traceFrom(ctx context.Context) string {
	s, _ := ctx.Value(ctxTraceID).(string)
	return s
}

func newTraceID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "tr_" + hex.EncodeToString(b)
}

// WithTrace ensures every request has a trace id, echoing an inbound one.
func (s *Server) withTrace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Trace-Id")
		if id == "" {
			id = newTraceID()
		}
		w.Header().Set("X-Trace-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxTraceID, id)))
	})
}

// WithRecovery converts panics into E_INTERNAL responses.
func (s *Server) withRecovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.Logger.Error("panic", "trace_id", traceFrom(r.Context()), "panic", rec, "path", r.URL.Path)
				writeErr(w, r, apperr.Internal(nil))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// writeErr renders a business error using the folding table. Admin routes opt in
// to the detail field explicitly.
func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	pub, status := apperr.ToPublic(err, traceFrom(r.Context()))
	writeJSON(w, status, pub)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if body == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(body)
}

// decodeJSON reads a JSON body with a size cap.
func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return apperr.Validation("请求体格式不正确")
	}
	return nil
}

// itoa is a tiny helper for string building.
func itoa(n int) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = digits[n%10]
		n /= 10
	}
	return string(buf[i:])
}

// utcNow is the injectable clock seam used by handlers.
var utcNow = func() time.Time { return time.Now().UTC() }

// dayBounds returns the UTC day boundaries for a date, defaulting to today.
func dayBounds(date string) (time.Time, time.Time, bool) {
	now := utcNow()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if date != "" {
		t, err := time.Parse("2006-01-02", date)
		if err != nil {
			return time.Time{}, time.Time{}, false
		}
		start = t
	}
	// Range limit: the last 30 days (06 §2.3).
	if start.Before(start.AddDate(0, 0, -30)) || start.After(now.AddDate(0, 0, 1)) {
		return time.Time{}, time.Time{}, false
	}
	return start, start.AddDate(0, 0, 1), true
}

// queryInt reads an integer query parameter with a default and bounds.
func queryInt(r *http.Request, name string, def, min, max int) int {
	v := strings.TrimSpace(r.URL.Query().Get(name))
	if v == "" {
		return def
	}
	n := 0
	neg := false
	for i, c := range v {
		if i == 0 && c == '-' {
			neg = true
			continue
		}
		if c < '0' || c > '9' {
			return def
		}
		n = n*10 + int(c-'0')
	}
	if neg {
		n = -n
	}
	if n < min {
		return min
	}
	if n > max {
		return max
	}
	return n
}
