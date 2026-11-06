// Package contracttest runs the hand-written conformance fixtures against a
// real API instance. It is a test-only package: the whole harness lives in
// _test.go files so it never ships in a server binary.
//
// Integration tests need a dedicated database and Redis database:
//
//	MSFV_CONTRACT_DSN='postgres://msfv:msfv_pass@127.0.0.1:15432/msfv_contract?sslmode=disable'
//	MSFV_CONTRACT_REDIS_URL='redis://127.0.0.1:16379/15'
//	go test ./internal/contracttest -run TestRESTContracts -v
//
// The database name must contain "contract" or "test", and the Redis database
// index must be non-zero. Both are wiped between fixtures; this guard keeps the
// suite from touching a development database.
package contracttest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/auth"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/config"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/item"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/pricing"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/events"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idem"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idgen"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/queue"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/service"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/transport/httpapi"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/transport/ws"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/migrations"
	"github.com/redis/go-redis/v9"
)

// logWriter discards the server's logs unless MSFV_CONTRACT_LOG points at a
// file, in which case it appends there. Diagnosing a failing fixture usually
// needs the handler's own error, which never reaches the HTTP response.
func logWriter() io.Writer {
	if path := os.Getenv("MSFV_CONTRACT_LOG"); path != "" {
		if f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			return f
		}
	}
	return io.Discard
}

// Env is a running API backed by the contract database and Redis instance.
type Env struct {
	DB      *store.DB
	Redis   *redis.Client
	Auth    *auth.Service
	// Svc is the same service instance the HTTP server and the WS gateway use,
	// so tests can drive a use-case directly when there is no endpoint for it.
	Svc     *service.Service
	Server  *httpapi.Server
	Bus     *events.Bus
	BaseURL string
	Client  *http.Client

	http *httptest.Server
}

// Start connects to the dedicated test resources and launches the API. It skips
// the test when the environment is not configured.
func Start(t *testing.T) *Env {
	t.Helper()
	dsn := os.Getenv("MSFV_CONTRACT_DSN")
	redisURL := os.Getenv("MSFV_CONTRACT_REDIS_URL")
	if dsn == "" || redisURL == "" {
		t.Skip("set MSFV_CONTRACT_DSN and MSFV_CONTRACT_REDIS_URL to run contract integration tests")
	}
	if name := dbName(dsn); !strings.Contains(name, "contract") && !strings.Contains(name, "test") {
		t.Fatalf("refusing to use database %q: name must contain contract or test", name)
	}
	ru, err := url.Parse(redisURL)
	if err != nil {
		t.Fatalf("parse MSFV_CONTRACT_REDIS_URL: %v", err)
	}
	if idx := strings.TrimPrefix(ru.Path, "/"); idx == "" || idx == "0" {
		t.Fatalf("refusing to use Redis database %q: choose a non-zero index", idx)
	}

	ctx := context.Background()
	db, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open contract database: %v", err)
	}
	if _, err := db.Migrate(ctx, migrations.FS); err != nil {
		t.Fatalf("migrate contract database: %v", err)
	}

	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatalf("parse redis url: %v", err)
	}
	rdb := redis.NewClient(opts)
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatalf("ping contract redis: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	cfg.PublicSignup = true // fixtures cover both invite and public registration

	logger := slog.New(slog.NewJSONHandler(logWriter(), &slog.HandlerOptions{Level: slog.LevelError}))
	bus := events.NewBus(rdb, cfg.EventReplayWindow, cfg.EventReplayTTL)
	authSvc := auth.New(db, rdb, cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	svc := service.New(db, bus, queue.New(rdb), logger)
	svc.MaxClaimLen = cfg.MaxClaimLen
	svc.MaxRows = cfg.MaxRowsPerTask
	svc.DefaultRigor = cfg.DefaultRigor
	svc.PromptVersion = cfg.PromptVersion

	srv := &httpapi.Server{
		DB:            db,
		Auth:          &httpapi.AuthService{Core: authSvc},
		Logger:        logger,
		Idempotency:   httpapi.NewIdempotencyStore(rdb, cfg.IdempotencyTTL),
		Tasks:         svc,
		Uploader:      uploaderAdapter{svc: svc},
		PromptVersion: cfg.PromptVersion,
		Version:       cfg.ServerVersion,
		ReadyCheck:    func(ctx context.Context) bool { return rdb.Ping(ctx).Err() == nil },
		Settings: httpapi.Settings{
			MaxRowsPerTask: cfg.MaxRowsPerTask,
			MaxClaimLen:    cfg.MaxClaimLen,
			ExportPageSize: cfg.ExportPageSize,
			DefaultRigor:   cfg.DefaultRigor,
			PublicSignup:   true,
			CreditLowWarn:  cfg.CreditLowWarn,
			Prices:           cfg.Prices(),
			ToolRates:        pricing.ToolRates{Search: 0.005, Fetch: 0.005},
			QuotaPollSeconds: cfg.QuotaPollSeconds,
		},
	}
	srv.Signup = &httpapi.SignupService{
		DB:            db,
		PublicSignup:  true,
		BlockedDomain: cfg.RiskBlockedDomain,
		IPLimit:       cfg.RiskIPLimit,
		RiskWindow:    cfg.RiskWindow,
		LiteAllowed:   func(a string) bool { return a == enum.AuthorityCobuilder },
	}

	gateway := &ws.Gateway{
		Auth: authSvc, DB: db, Bus: bus, Claims: svc, Logger: logger,
		LiteOK: func(a string) bool { return a == enum.AuthorityCobuilder }, MaxClaimLen: cfg.MaxClaimLen,
		Idem: idem.New(rdb, cfg.IdempotencyTTL),
	}
	mux := http.NewServeMux()
	mux.Handle("/ws", gateway)
	mux.Handle("/api/v1/ws", gateway)
	mux.Handle("/", srv.Routes())

	ts := httptest.NewServer(mux)
	t.Cleanup(func() {
		ts.Close()
		_ = rdb.Close()
		_ = db.Close()
	})

	e := &Env{DB: db, Redis: rdb, Auth: authSvc, Svc: svc, Server: srv, Bus: bus, BaseURL: ts.URL, Client: ts.Client(), http: ts}
	e.Reset(t)
	return e
}

func dbName(dsn string) string {
	i := strings.LastIndex(dsn, "/")
	if i < 0 {
		return ""
	}
	rest := dsn[i+1:]
	if j := strings.IndexByte(rest, '?'); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// Reset truncates every table except the migration ledger and flushes the
// dedicated Redis database.
func (e *Env) Reset(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	rows, err := e.DB.QueryContext(ctx,
		`SELECT table_name FROM information_schema.tables
		 WHERE table_schema = current_schema() AND table_name <> 'schema_migrations'`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatalf("scan table name: %v", err)
		}
		names = append(names, n)
	}
	if err := rows.Close(); err != nil {
		t.Fatalf("close table list: %v", err)
	}
	// One statement, RESTART IDENTITY so seeded ids start from 1 again, CASCADE
	// because PostgreSQL keeps the identity sequences owned by the columns.
	if len(names) > 0 {
		quoted := make([]string, 0, len(names))
		for _, n := range names {
			quoted = append(quoted, `"`+n+`"`)
		}
		if _, err := e.DB.ExecContext(ctx,
			"TRUNCATE TABLE "+strings.Join(quoted, ", ")+" RESTART IDENTITY CASCADE"); err != nil {
			t.Fatalf("truncate tables: %v", err)
		}
	}
	if err := e.Redis.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flush contract redis: %v", err)
	}
}

// uploaderAdapter bridges service.UploadRow to the transport DTO.
type uploaderAdapter struct{ svc *service.Service }

func (a uploaderAdapter) Upload(ctx context.Context, userID, apiKeyID int64, queryID, rigor string, mapping map[string]string, meta *httpapi.UploadMeta, rows []httpapi.UploadRow) (*httpapi.UploadResult, error) {
	in := make([]service.UploadRow, 0, len(rows))
	for _, r := range rows {
		in = append(in, service.UploadRow{RowSeq: r.RowSeq, FactID: r.FactID, Claim: r.Claim, Workflow: r.Workflow})
	}
		var sm *store.UploadMeta
	headers := ""
	if meta != nil {
		sm = &store.UploadMeta{FileName: meta.FileName, SheetName: meta.SheetName}
		headers = meta.HeadersJSON
	}
	res, err := a.svc.UploadXlsx(ctx, userID, apiKeyID, queryID, rigor, mapping, sm, headers, in)
	if err != nil {
		return nil, err
	}
	out := &httpapi.UploadResult{
		TaskID: res.TaskID, InternalTaskID: res.InternalTaskID,
		AcceptedRows: res.AcceptedRows, SkippedRows: res.SkippedRows,
	}
	for _, r := range res.RejectedRows {
		out.RejectedRows = append(out.RejectedRows, httpapi.RejectRow{RowSeq: r.RowSeq, Reason: r.Reason, Field: r.Field})
	}
	return out, nil
}

// ---- fixture model ----

type fixtureBlock struct {
	Users               []seedUser   `json:"users"`
	InviteCodes         []seedInvite `json:"invite_codes"`
	PublicSignupEnabled *bool        `json:"public_signup_enabled"`
	Tasks               []seedTask   `json:"tasks"`
	Items               []seedItem   `json:"items"`
	Credits             *int         `json:"credits"`
	RecentItems3D       *int         `json:"recent_items_3d"`
	RetryQuotaUsedToday *int         `json:"retry_quota_used_today"`
	ExistingEvents      int          `json:"existing_events"`
	RetainedEvents      int          `json:"retained_events"`
	SimulateError       string       `json:"simulate_error"`
}

type seedUser struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	Authority string `json:"authority"`
	Role      string `json:"role"`
	Credits   *int   `json:"credits"`
	Keys      *int   `json:"keys"`
}

type seedInvite struct {
	Code    string `json:"code"`
	MaxUses int    `json:"max_uses"`
}

type seedTask struct {
	ExternalTaskID string `json:"external_task_id"`
	Source         string `json:"source"`
	Items          int    `json:"items"`
}

type seedItem struct {
	TaskID           string `json:"task_id"`
	FactID           string `json:"fact_id"`
	Status           string `json:"status"`
	Attempt          int    `json:"attempt"`
	ManualRetryCount int    `json:"manual_retry_count"`
	Evidence         int    `json:"evidence"`
}

type expectedHTTP struct {
	Status     int             `json:"status"`
	Body       json.RawMessage `json:"body"`
	Assertions []string        `json:"assertions"`
}

type contractShape struct {
	Fixtures fixtureBlock `json:"fixtures"`
	Expected expectedHTTP `json:"expected"`
}

// Seed is the data a fixture's request can refer to.
type Seed struct {
	Users       []*store.User
	Keys        []string
	KeyPrefixes []string
	KeyIDs      []string
	Tokens      []*auth.Tokens
	InviteCode  string
	Tasks       map[string]*store.Task // by external_task_id
	Items       map[string]*store.Item // by fact_id
	PrimaryTask *store.Task
	PrimaryItem *store.Item
}

func (s *Seed) primaryKey() string {
	if len(s.Keys) > 0 {
		return s.Keys[0]
	}
	return ""
}

func (s *Seed) otherKey() string {
	if len(s.Keys) > 1 {
		return s.Keys[1]
	}
	return s.primaryKey()
}

func (s *Seed) primaryJWT() string {
	if len(s.Tokens) > 0 {
		return s.Tokens[0].AccessToken
	}
	return ""
}

func (s *Seed) primaryRefresh() string {
	if len(s.Tokens) > 0 {
		return s.Tokens[0].RefreshToken
	}
	return ""
}

func (s *Seed) primaryUserID() string {
	if len(s.Users) > 0 {
		return s.Users[0].PublicID
	}
	return ""
}

func (s *Seed) primaryTaskID() string {
	if s.PrimaryTask != nil {
		return s.PrimaryTask.PublicID
	}
	return ""
}

func (s *Seed) primaryItemID() string {
	if s.PrimaryItem != nil {
		return s.PrimaryItem.PublicID
	}
	return ""
}

// ---- seeding ----

const defaultPassword = "Passw0rd!2026"

// SeedData creates every prerequisite the fixture declares.
func (e *Env) SeedData(t *testing.T, c contracts.Contract, shape *contractShape) *Seed {
	t.Helper()
	ctx := context.Background()
	fx := shape.Fixtures
	s := &Seed{Tasks: map[string]*store.Task{}, Items: map[string]*store.Item{}}
	keyNote := expectedKeyNote(shape)

	for _, ic := range fx.InviteCodes {
		maxUses := ic.MaxUses
		if maxUses <= 0 {
			maxUses = 1
		}
		if err := e.DB.CreateInviteCode(ctx, ic.Code, maxUses, nil, "contract fixture"); err != nil {
			t.Fatalf("seed invite code: %v", err)
		}
		if s.InviteCode == "" {
			s.InviteCode = ic.Code
		}
	}

	for i, uf := range fx.Users {
		email := strings.ToLower(uf.Email)
		if email == "" {
			t.Fatalf("fixture user %d has no email", i)
		}
		pw := uf.Password
		if pw == "" {
			pw = defaultPassword
		}
		hash, err := auth.HashPassword(pw)
		if err != nil {
			t.Fatalf("hash password: %v", err)
		}
		authority := uf.Authority
		if authority == "" {
			authority = enum.AuthorityBasic
		}
		credits := 0
		if uf.Credits != nil {
			credits = *uf.Credits
		} else if i == 0 && fx.Credits != nil {
			credits = *fx.Credits
		}
		via := enum.ViaPublic
		if authority == enum.AuthorityCobuilder {
			via = enum.ViaInvite
		}
		u := &store.User{
			PublicID: idgen.UserID(), Email: email, PasswordHash: hash, Authority: authority,
			Status: enum.UserActive, CreditBalance: credits, RegisteredVia: via, Role: uf.Role,
		}
		if err := e.DB.CreateUser(ctx, u); err != nil {
			t.Fatalf("seed user: %v", err)
		}
		s.Users = append(s.Users, u)

		keys := 1
		if uf.Keys != nil {
			keys = *uf.Keys
		}
		for k := 0; k < keys; k++ {
			full, prefix, hash, publicID, err := auth.NewAPIKey()
			if err != nil {
				t.Fatalf("generate api key: %v", err)
			}
			if err := e.DB.CreateAPIKey(ctx, &store.APIKey{
				UserID: u.ID, PublicID: publicID, KeyPrefix: prefix, KeyHash: hash,
				Note: keyNote, Status: "active",
			}); err != nil {
				t.Fatalf("seed api key: %v", err)
			}
			s.Keys = append(s.Keys, full)
			s.KeyPrefixes = append(s.KeyPrefixes, prefix)
			s.KeyIDs = append(s.KeyIDs, publicID)
		}
		tok, err := e.Auth.Issue(ctx, u)
		if err != nil {
			t.Fatalf("issue tokens: %v", err)
		}
		s.Tokens = append(s.Tokens, tok)
	}

	if len(s.Users) == 0 {
		if len(fx.Tasks) > 0 || len(fx.Items) > 0 {
			t.Fatalf("fixture declares tasks/items but no user")
		}
		return s
	}

	if fx.ExistingEvents > 0 {
		e.seedEvents(t, s.Users[0].ID, fx.ExistingEvents, fx.RetainedEvents)
	}

	for _, tf := range fx.Tasks {
		source := tf.Source
		if source == "" {
			source = enum.SourcePage
		}
		task := &store.Task{
			PublicID: idgen.TaskID(), UserID: s.Users[0].ID, Source: source,
			ExternalTaskID: tf.ExternalTaskID, Status: enum.TaskRunning,
			Rigor: enum.RigorFull, PromptVersion: "pv_contract", TotalItems: tf.Items,
		}
		if err := e.DB.CreateTask(ctx, task); err != nil {
			t.Fatalf("seed task: %v", err)
		}
		s.Tasks[task.ExternalTaskID] = task
		if s.PrimaryTask == nil {
			s.PrimaryTask = task
		}
	}

	for _, itf := range fx.Items {
		task := s.taskFor(t, e, itf.TaskID)
		status := itf.Status
		if status == "" {
			status = enum.ItemQueued
		}
		attempt := itf.Attempt
		it := e.createItem(t, s, task, itemSpec{
			FactID: itf.FactID, Attempt: attempt, Status: status,
			ManualRetryCount: itf.ManualRetryCount, Evidence: itf.Evidence > 0 || status == enum.ItemReady,
		})
		s.Items[itf.FactID] = it
		if s.PrimaryItem == nil {
			s.PrimaryItem = it
		}
	}

	// Export fixtures describe rows through the expected body; seed them so the
	// response is driven by data, not by the handler's own defaults.
	if len(fx.Items) == 0 {
		seedFromExpectedRows(t, e, s, shape)
	}
	applyExpectedItem(t, e, s, shape)

	task := s.PrimaryTask
	if task != nil && len(fx.Items) == 0 && len(s.Items) == 0 && task.TotalItems > 0 {
		for i := 1; i <= task.TotalItems; i++ {
			it := e.createItem(t, s, task, itemSpec{
				FactID: fmt.Sprintf("N%04d", i), Attempt: 0, RowSeq: i, Status: enum.ItemQueued,
			})
			s.Items[it.FactID] = it
			if s.PrimaryItem == nil {
				s.PrimaryItem = it
			}
		}
	}

	if fx.RecentItems3D != nil {
		e.seedRecentItems(t, s, *fx.RecentItems3D)
	}
	if fx.RetryQuotaUsedToday != nil {
		day := time.Now().UTC().Format("2006-01-02")
		if _, err := e.DB.ExecContext(ctx,
			`INSERT INTO retry_quota_usage (user_id, usage_date, used_count) VALUES (?, ?, ?)
			 ON CONFLICT (user_id, usage_date) DO UPDATE SET used_count = EXCLUDED.used_count`,
			s.Users[0].ID, day, *fx.RetryQuotaUsedToday); err != nil {
			t.Fatalf("seed retry quota: %v", err)
		}
	}

	return s
}

func (s *Seed) taskFor(t *testing.T, e *Env, externalID string) *store.Task {
	t.Helper()
	if task, ok := s.Tasks[externalID]; ok {
		return task
	}
	task := &store.Task{
		PublicID: idgen.TaskID(), UserID: s.Users[0].ID, Source: enum.SourcePage,
		ExternalTaskID: externalID, Status: enum.TaskRunning, Rigor: enum.RigorFull,
		PromptVersion: "pv_contract",
	}
	if err := e.DB.CreateTask(context.Background(), task); err != nil {
		t.Fatalf("seed implicit task: %v", err)
	}
	s.Tasks[externalID] = task
	if s.PrimaryTask == nil {
		s.PrimaryTask = task
	}
	return task
}

type itemSpec struct {
	FactID           string
	Attempt          int
	RowSeq           int
	Status           string
	Claim            string
	Workflow         string
	AdoptionStatus   string
	RewrittenClaim   string
	Version          int
	ManualRetryCount int
	Evidence         bool
	RawKeyText       []string
	Link             string
	Explanation      string
}

const (
	seedClaim    = "公司于 1999 年成立于深圳"
	seedLink     = "https://example.gov.cn/about"
	seedArgument = "根据 XX 市政府网站指出：该公司成立于 2001 年。"
)

func (e *Env) createItem(t *testing.T, s *Seed, task *store.Task, spec itemSpec) *store.Item {
	t.Helper()
	ctx := context.Background()
	user, err := e.DB.UserByID(ctx, task.UserID)
	if err != nil {
		t.Fatalf("load task owner: %v", err)
	}
	if spec.RowSeq == 0 {
		spec.RowSeq = len(s.Items) + 1
	}
	if spec.Claim == "" {
		spec.Claim = seedClaim
	}
	if spec.Workflow == "" {
		spec.Workflow = "pending"
	}
	if spec.Version == 0 {
		spec.Version = 1
	}
	if spec.Link == "" {
		spec.Link = seedLink
	}
	if spec.RawKeyText == nil {
		spec.RawKeyText = []string{"2001"}
	}
	it := &store.Item{
		PublicID: idgen.ItemID(user.PublicID, task.ExternalTaskID, spec.FactID, spec.Attempt),
		UserID:   task.UserID, TaskID: task.ID, FactID: spec.FactID, Attempt: spec.Attempt,
		RowSeq: spec.RowSeq, ClaimText: spec.Claim, Workflow: spec.Workflow, Status: spec.Status,
		PromptVersion: "pv_contract", Rigor: enum.RigorFull, Version: spec.Version,
		Provider: "stub",
	}
	if err := e.DB.CreateItem(ctx, it); err != nil {
		t.Fatalf("seed item: %v", err)
	}

	ill := canonicalIllusion(spec.Link, spec.RawKeyText, spec.Evidence)
	explanation := item.BuildExplanation(ill, nil)
	if spec.Explanation != "" {
		explanation = spec.Explanation
	}
	if spec.AdoptionStatus == "" {
		spec.AdoptionStatus = enum.Adopt
	}
	illJSON, err := json.Marshal(ill)
	if err != nil {
		t.Fatalf("marshal illusion: %v", err)
	}
	if _, err := e.DB.ExecContext(ctx,
		`UPDATE items SET adoption_status = ?, rewritten_claim = ?, illusion_json = ?,
		 explanation_raw = ?, explanation = ?, version = ?, manual_retry_count = ?
		 WHERE id = ?`,
		spec.AdoptionStatus, spec.RewrittenClaim, string(illJSON), explanation, explanation,
		spec.Version, spec.ManualRetryCount, it.ID); err != nil {
		t.Fatalf("seed item result: %v", err)
	}

	if spec.Evidence {
		rows := []store.EvidenceRow{{
			ItemID: it.ID, FactPointSeq: 1, ContentSeq: 1, ContentID: "ct_1_01",
			URL: spec.Link, URLHash: store.HashURL(spec.Link), URLNorm: store.NormalizeURL(spec.Link),
			Domain: store.DomainOf(spec.Link), Argument: seedArgument,
			RawKeyTextJSON: mustJSON(spec.RawKeyText), Authority: true,
			AuthorityBasis: enum.BasisModel, Feedback: enum.FeedbackUnreviewed,
			PageState: enum.PageUnchecked, HitResult: enum.HitNA,
		}}
		if err := e.DB.ReplaceEvidence(ctx, it.ID, rows); err != nil {
			t.Fatalf("seed evidence: %v", err)
		}
	}
	return it
}

func canonicalIllusion(link string, raw []string, withEvidence bool) *item.Illusion {
	ill := &item.Illusion{
		Head: "该陈述基本正确，但成立时间有误。",
		Tail: "综上所述，该公司成立时间应为 2001 年。",
	}
	if !withEvidence {
		return ill
	}
	ill.Content = []item.Section{{
		FactPoint: seedClaim,
		VerificationNote: item.VerificationNote{
			Head: "关于成立时间",
			Content: []item.Evidence{{
				ContentID: "ct_1_01", Link: link, Argument: seedArgument,
				RawKeyText: raw, Authority: true, AuthorityBasis: enum.BasisModel,
				Feedback: enum.FeedbackUnreviewed,
			}},
			Tail: "故成立时间需改写。",
		},
	}}
	return ill
}

// seedFromExpectedRows seeds export rows exactly as the fixture describes them.
func seedFromExpectedRows(t *testing.T, e *Env, s *Seed, shape *contractShape) {
	t.Helper()
	var body struct {
		Rows []struct {
			RowSeq         int    `json:"row_seq"`
			FactID         string `json:"fact_id"`
			AdoptionStatus string `json:"adoption_status"`
			RewrittenClaim string `json:"rewritten_claim"`
			Workflow       string `json:"workflow"`
			EvidenceLinks  []struct {
				URL        string   `json:"url"`
				RawKeyText []string `json:"raw_key_text"`
			} `json:"evidence_links"`
		} `json:"rows"`
	}
	if len(shape.Expected.Body) == 0 || s.PrimaryTask == nil {
		return
	}
	if err := json.Unmarshal(shape.Expected.Body, &body); err != nil || len(body.Rows) == 0 {
		return
	}
	for _, row := range body.Rows {
		spec := itemSpec{
			FactID: row.FactID, Attempt: 0, RowSeq: row.RowSeq, Status: enum.ItemReady,
			AdoptionStatus: row.AdoptionStatus, RewrittenClaim: concreteText(row.RewrittenClaim),
			Workflow: row.Workflow, Evidence: len(row.EvidenceLinks) > 0,
		}
		if len(row.EvidenceLinks) > 0 {
			spec.Link = concreteSeedURL(row.EvidenceLinks[0].URL)
			spec.RawKeyText = row.EvidenceLinks[0].RawKeyText
		}
		it := e.createItem(t, s, s.PrimaryTask, spec)
		s.Items[it.FactID] = it
		if s.PrimaryItem == nil {
			s.PrimaryItem = it
		}
	}
}

func concreteSeedURL(u string) string {
	if strings.Contains(u, "<") {
		return seedLink
	}
	if u == "" {
		return seedLink
	}
	return u
}

// concreteText replaces a placeholder that is used only as seed data, so the
// database does not end up holding the literal "<string>".
func concreteText(v string) string {
	switch v {
	case "<string>", "<url>":
		return "公司于 2001 年成立于深圳，总部位于南山区"
	default:
		return v
	}
}

func expectedKeyNote(shape *contractShape) string {
	var body struct {
		Keys []struct {
			Note string `json:"note"`
		} `json:"keys"`
	}
	if len(shape.Expected.Body) > 0 && json.Unmarshal(shape.Expected.Body, &body) == nil &&
		len(body.Keys) > 0 && body.Keys[0].Note != "" {
		return body.Keys[0].Note
	}
	return "contract fixture"
}

// applyExpectedItem seeds result fields that a fixture declares only through its
// expected item body (adoption status, rewrite, version).
func applyExpectedItem(t *testing.T, e *Env, s *Seed, shape *contractShape) {
	t.Helper()
	if s.PrimaryItem == nil || len(shape.Expected.Body) == 0 {
		return
	}
	var body map[string]any
	if err := json.Unmarshal(shape.Expected.Body, &body); err != nil {
		return
	}
	sets := []string{}
	args := []any{}
	if v, ok := body["adoption_status"].(string); ok && v != "" {
		sets = append(sets, "adoption_status = ?")
		args = append(args, v)
	}
	if v, ok := body["rewritten_claim"].(string); ok {
		sets = append(sets, "rewritten_claim = ?")
		args = append(args, v)
	}
	if v, ok := body["version"].(float64); ok && v > 0 {
		sets = append(sets, "version = ?")
		args = append(args, int(v))
	}
	if len(sets) == 0 {
		return
	}
	args = append(args, s.PrimaryItem.ID)
	if _, err := e.DB.ExecContext(context.Background(),
		"UPDATE items SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
		t.Fatalf("seed expected item fields: %v", err)
	}
}

// seedEvents fills the per-user replay window. retained > 0 trims the list to
// simulate a client whose cursor fell outside the window.
func (e *Env) seedEvents(t *testing.T, userID int64, existing, retained int) {
	t.Helper()
	ctx := context.Background()
	key := fmt.Sprintf("events:%d", userID)
	seqKey := fmt.Sprintf("events:seq:%d", userID)
	vals := make([]any, 0, existing)
	for i := 1; i <= existing; i++ {
		env := map[string]any{
			"v": 1, "type": "item.updated", "event_id": i,
			"ts":      "2026-10-23T00:00:00Z",
			"payload": map[string]any{"item": map[string]any{"item_id": fmt.Sprintf("it_seed_%d", i)}},
		}
		b, err := json.Marshal(env)
		if err != nil {
			t.Fatalf("marshal seeded event: %v", err)
		}
		vals = append(vals, string(b))
	}
	if err := e.Redis.RPush(ctx, key, vals...).Err(); err != nil {
		t.Fatalf("seed events: %v", err)
	}
	if retained > 0 && retained < existing {
		if err := e.Redis.LTrim(ctx, key, int64(-retained), -1).Err(); err != nil {
			t.Fatalf("trim events: %v", err)
		}
	}
	if err := e.Redis.Expire(ctx, key, 24*time.Hour).Err(); err != nil {
		t.Fatalf("expire events: %v", err)
	}
	if err := e.Redis.Set(ctx, seqKey, existing, 24*time.Hour).Err(); err != nil {
		t.Fatalf("seed event seq: %v", err)
	}
}

func (e *Env) seedRecentItems(t *testing.T, s *Seed, want int) {
	t.Helper()
	ctx := context.Background()
	var have int
	if err := e.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM items WHERE user_id = ?`, s.Users[0].ID).Scan(&have); err != nil {
		t.Fatalf("count recent items: %v", err)
	}
	if have >= want {
		return
	}
	task := &store.Task{
		PublicID: idgen.TaskID(), UserID: s.Users[0].ID, Source: enum.SourcePage,
		ExternalTaskID: "__quota_fixture__", Status: enum.TaskRunning, Rigor: enum.RigorFull,
		PromptVersion: "pv_contract",
	}
	if err := e.DB.CreateTask(ctx, task); err != nil {
		t.Fatalf("seed quota task: %v", err)
	}
	for i := have; i < want; i++ {
		it := &store.Item{
			PublicID: idgen.ItemID(s.Users[0].PublicID, task.ExternalTaskID, fmt.Sprintf("Q%04d", i), 1),
			UserID:   s.Users[0].ID, TaskID: task.ID, FactID: fmt.Sprintf("Q%04d", i),
			Attempt: 0, RowSeq: i + 1, ClaimText: seedClaim, Workflow: "pending",
			Status: enum.ItemQueued, PromptVersion: "pv_contract", Rigor: enum.RigorFull, Version: 1,
		}
		if err := e.DB.CreateItem(ctx, it); err != nil {
			t.Fatalf("seed quota item: %v", err)
		}
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// ---- request resolution ----

// Resolve replaces fixture placeholders in a request value.
func (s *Seed) Resolve(v any) (any, error) {
	switch node := v.(type) {
	case string:
		return s.resolveString(node)
	case map[string]any:
		out := make(map[string]any, len(node))
		for k, child := range node {
			r, err := s.Resolve(child)
			if err != nil {
				return nil, err
			}
			out[k] = r
		}
		return out, nil
	case []any:
		out := make([]any, len(node))
		for i, child := range node {
			r, err := s.Resolve(child)
			if err != nil {
				return nil, err
			}
			out[i] = r
		}
		return out, nil
	default:
		return v, nil
	}
}

func (s *Seed) resolveString(v string) (string, error) {
	var firstErr error
	out := placeholderPattern.ReplaceAllStringFunc(v, func(m string) string {
		name := strings.Trim(m, "<>")
		if val, ok := s.valueOf(name); ok {
			return val
		}
		if firstErr == nil {
			firstErr = fmt.Errorf("fixture has no value for placeholder %s", m)
		}
		return m
	})
	return out, firstErr
}

func (s *Seed) valueOf(name string) (string, bool) {
	switch name {
	case "api_key":
		return s.primaryKey(), s.primaryKey() != ""
	case "api_key_of_other_user":
		return s.otherKey(), s.otherKey() != ""
	case "jwt":
		return s.primaryJWT(), s.primaryJWT() != ""
	case "refresh_token":
		return s.primaryRefresh(), s.primaryRefresh() != ""
	case "user_id":
		return s.primaryUserID(), s.primaryUserID() != ""
	case "task_id":
		return s.primaryTaskID(), s.primaryTaskID() != ""
	case "item_id":
		return s.primaryItemID(), s.primaryItemID() != ""
	case "key_id":
		if len(s.KeyIDs) > 0 {
			return s.KeyIDs[0], true
		}
		return "", false
	case "api_key_prefix":
		if len(s.KeyPrefixes) > 0 {
			return s.KeyPrefixes[0], true
		}
		return "", false
	case "key_prefix_masked":
		// GET /keys never returns the full key; it sends the prefix with an
		// ellipsis appended (06 §2.2).
		if len(s.KeyPrefixes) > 0 {
			return s.KeyPrefixes[0] + "…", true
		}
		return "", false
	case "date":
		return time.Now().UTC().Format("2006-01-02"), true
	}
	return "", false
}

var placeholderPattern = regexp.MustCompile(`<[a-z0-9_]+>`)

// ContractDir returns the absolute fixture directory.
func ContractDir() string { return contracts.Dir() }

// RestContracts loads the REST and error fixtures.
func RestContracts(t *testing.T) []contracts.Contract {
	t.Helper()
	var out []contracts.Contract
	for _, group := range []string{"rest", "errors"} {
		cs, err := contracts.LoadAll(filepath.Join(ContractDir(), group))
		if err != nil {
			t.Fatalf("load %s contracts: %v", group, err)
		}
		for _, c := range cs {
			// `simulate_error` fixtures describe a folding rule, not an HTTP
			// exchange. The public API has no fault-injection seam on purpose,
			// so they are not part of this runner's case set; folding_test.go
			// drives the same rules through real paths (D2).
			if hasSimulatedError(t, c) {
				continue
			}
			out = append(out, c)
		}
	}
	return out
}

// hasSimulatedError reports whether a fixture describes a folding rule rather
// than an HTTP exchange. The public API has no fault-injection seam on purpose,
// so these are driven through real paths in folding_test.go (D2).
func hasSimulatedError(t *testing.T, c contracts.Contract) bool {
	t.Helper()
	var shape struct {
		Fixtures struct {
			SimulateError string `json:"simulate_error"`
		} `json:"fixtures"`
	}
	if err := c.Decode(&shape); err != nil {
		return false
	}
	return shape.Fixtures.SimulateError != ""
}
