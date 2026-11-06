// Command replay runs the 100-row reference set through the verification chain
// and records cost and latency (feat.md gap 21, MVP-PLAN P8).
//
// It is an observation tool, not a gate: output is written to
// testdata/samples/replay-report.json and the process exits 0 even when results
// disagree with the human reference. Differences are what the report is for.
//
// Usage:
//
//	go run ./cmd/replay -limit 20                  # first 20 rows
//	go run ./cmd/replay -all                       # all 100 rows (costly)
//	go run ./cmd/replay -limit 5 -stub             # dry run without model calls
//	go run ./cmd/replay -limit 20 -out report.json
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/channels"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/config"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/budget"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/pricing"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/prompt"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/events"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idgen"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/orchestrator"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/samples"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/redis/go-redis/v9"
)

// Report is the machine-readable output.
type Report struct {
	GeneratedAt    string       `json:"generated_at"`
	Source         string       `json:"source"`
	HasReference   bool         `json:"has_reference"`
	Provider       string       `json:"provider"`
	PromptVersion  string       `json:"prompt_version"`
	Rows           int          `json:"rows"`
	ElapsedSeconds float64      `json:"elapsed_seconds"`
	Summary        Summary      `json:"summary"`
	Items          []ItemResult `json:"items"`
	Errors         []string     `json:"errors,omitempty"`
}

// Summary aggregates the run.
type Summary struct {
	AdoptionMatch   int     `json:"adoption_match"` // same five-state result as the reference
	AdoptionTotal   int     `json:"adoption_total"` // rows that could be compared
	RewriteFilled   int     `json:"rewrite_filled"` // reference says rewrite and we produced text
	RewriteExpected int     `json:"rewrite_expected"`
	DomainOverlap   int     `json:"domain_overlap"` // rows whose evidence shares a domain with the reference
	Failed          int     `json:"failed"`
	TotalTokens     int     `json:"total_tokens"`
	TotalSearches   int     `json:"total_searches"`
	TotalFetches    int     `json:"total_fetches"`
	Credits         int     `json:"credits_charged"`
	AvgLatencyMS    int64   `json:"avg_latency_ms"`
	P50LatencyMS    int64   `json:"p50_latency_ms"`
	P95LatencyMS    int64   `json:"p95_latency_ms"`
	ExplanationLow  int     `json:"explanation_shorter_than_0_4x"`
	ExplanationHigh int     `json:"explanation_longer_than_2_5x"`
	ExplanationOK   int     `json:"explanation_within_range"`
	TokensPerItem   float64 `json:"tokens_per_item"`

	// Cost accounting. Cache hits are priced an order of magnitude below
	// misses, so the three token kinds are reported separately.
	CacheHitTokens  int     `json:"cache_hit_tokens"`
	CacheMissTokens int     `json:"cache_miss_tokens"`
	OutputTokens    int     `json:"output_tokens"`
	CacheHitRatio   float64 `json:"cache_hit_ratio"`
	ModelCalls      int     `json:"model_calls"`
	CostYuan        float64 `json:"cost_yuan"`
	CostPerItemYuan float64 `json:"cost_per_item_yuan"`
	PriceTier       string  `json:"price_tier"`
}

// ItemResult is one row's outcome.
type ItemResult struct {
	Line             int      `json:"line"`
	FactID           string   `json:"fact_id"`
	Status           string   `json:"status"`
	ExpectedAdoption string   `json:"expected_adoption"`
	ActualAdoption   string   `json:"actual_adoption"`
	AdoptionMatch    bool     `json:"adoption_match"`
	RewriteFilled    bool     `json:"rewrite_filled"`
	ExplanationLen   int      `json:"explanation_len"`
	ReferenceLen     int      `json:"reference_len"`
	EvidenceDomains  []string `json:"evidence_domains"`
	ReferenceDomains []string `json:"reference_domains"`
	DomainOverlap    bool     `json:"domain_overlap"`
	Tokens           int      `json:"tokens"`
	Searches         int      `json:"searches"`
	Fetches          int      `json:"fetches"`
	LatencyMS        int64    `json:"latency_ms"`
	Provider         string   `json:"provider"`
	ErrorCode        string   `json:"error_code,omitempty"`
}

func main() {
	var (
		limit   = flag.Int("limit", 20, "number of rows to run")
		all     = flag.Bool("all", false, "run every row in the source")
		stub    = flag.Bool("stub", false, "force the stub model and tools (no network)")
		outPath = flag.String("out", "", "report path (default testdata/samples/replay-report.json)")
		rigor   = flag.String("rigor", "full", "rigor tier")
		claims  = flag.String("claims", "", "read a plain-text claim list (one per line) instead of example.xlsx")
	)
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(2)
	}
	if *stub {
		cfg.ModelProvider = "stub"
		cfg.ToolProvider = "stub"
	}

	// Two sources: the business workbook (with reference answers) and a plain
	// claim list (no reference). Only the former can be scored against a human
	// answer, which the report marks explicitly.
	var (
		set    *samples.Set
		source string
	)
	if *claims != "" {
		set, err = samples.LoadClaims(*claims)
		source = *claims
	} else {
		set, err = samples.Load(samples.Path())
		source = samples.Path()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "load samples: %v\n", err)
		os.Exit(2)
	}
	if *all {
		*limit = len(set.Rows)
	}
	if *limit > len(set.Rows) {
		*limit = len(set.Rows)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres: %v\n", err)
		os.Exit(2)
	}
	defer db.Close()
	rdbOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "redis url: %v\n", err)
		os.Exit(2)
	}
	rdb := redis.NewClient(rdbOpts)
	defer rdb.Close()

	user, task := seedRun(ctx, db, *rigor, cfg.PromptVersion)

	router, searcher, fetcher := channels.Build(cfg, logger)
	orch := orchestrator.New(orchestrator.Options{
		DB:            db,
		Bus:           events.NewBus(rdb, cfg.EventReplayWindow, cfg.EventReplayTTL),
		Router:        router,
		Tools:         searcher,
		Fetcher:       fetcher,
		Blocks:        prompt.DefaultBlocks(),
		Limits:        budget.Limits{MaxSearch: cfg.MaxSearchPerItem, MaxFetch: cfg.MaxFetchPerItem, MaxChars: cfg.FetchTextMaxChars, MaxTokens: cfg.MaxTokensPerItem},
		Prices:        cfg.Prices(),
		ToolRates:     cfg.ToolRates(),
		ModelRates:    pricing.DefaultModelRates(),
		ServerVersion: cfg.ServerVersion,
		PromptVersion: cfg.PromptVersion,
		ItemTimeout:   time.Duration(cfg.ItemTimeoutSeconds) * time.Second,
		Logger:        logger,
	})

	rep := Report{
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Source:        source,
		HasReference:  *claims == "",
		Provider:      cfg.ModelProvider,
		PromptVersion: cfg.PromptVersion,
		Rows:          *limit,
	}
	started := time.Now()
	var latencies []int64
	balanceBefore, _ := db.Balance(ctx, user.ID)

	for i := 0; i < *limit; i++ {
		row := set.Rows[i]
		if err := ctx.Err(); err != nil {
			rep.Errors = append(rep.Errors, "interrupted")
			break
		}
		res := runOne(ctx, db, orch, user, task, row, *rigor)
		rep.Items = append(rep.Items, res)
		if res.LatencyMS > 0 {
			latencies = append(latencies, res.LatencyMS)
		}
		fmt.Fprintf(os.Stderr, "[%3d/%d] %s %s -> %s (%dms)\n",
			i+1, *limit, row.FactID, row.AdoptionDisplay, res.ActualAdoption, res.LatencyMS)
	}
	rep.ElapsedSeconds = time.Since(started).Seconds()
	balanceAfter, _ := db.Balance(ctx, user.ID)
	rep.Summary = summarize(rep.Items, latencies, balanceBefore-balanceAfter)
	// Token split and cost come from model_call_logs, which keeps the cache
	// accounting per call.
	if usage, err := loadUsage(ctx, db, task.ID); err == nil {
		applyCost(&rep.Summary, usage, *limit, time.Now())
	}

	if *outPath == "" {
		*outPath = defaultReportPath()
	}
	if err := writeReport(*outPath, rep); err != nil {
		fmt.Fprintf(os.Stderr, "write report: %v\n", err)
		os.Exit(2)
	}
	fmt.Printf("report written to %s\n", *outPath)
	printSummary(rep.Summary)
}

func seedRun(ctx context.Context, db *store.DB, rigor, promptVersion string) (*store.User, *store.Task) {
	u := &store.User{
		PublicID: idgen.UserID(), Email: fmt.Sprintf("replay_%d@local", time.Now().Unix()),
		PasswordHash: "x", Authority: enum.AuthorityCobuilder, Status: enum.UserActive,
		CreditBalance: 100000, RegisteredVia: enum.ViaInvite, Role: "user",
	}
	if err := db.CreateUser(ctx, u); err != nil {
		fatalf("create replay user: %v", err)
	}
	task := &store.Task{
		PublicID: idgen.TaskID(), UserID: u.ID, Source: enum.SourceXlsx,
		ExternalTaskID: fmt.Sprintf("REPLAY-%d", time.Now().Unix()), Status: enum.TaskRunning,
		Rigor: rigor, PromptVersion: promptVersion,
	}
	if err := db.CreateTask(ctx, task); err != nil {
		fatalf("create replay task: %v", err)
	}
	return u, task
}

// runOne creates an item for the row, drives it through the chain, and compares
// the outcome with the human reference.
func runOne(ctx context.Context, db *store.DB, orch *orchestrator.Orchestrator, u *store.User, task *store.Task, row samples.Row, rigor string) ItemResult {
	res := ItemResult{
		Line: row.Line, FactID: row.FactID,
		ExpectedAdoption: row.Adoption, ReferenceLen: len([]rune(row.Explanation)),
		ReferenceDomains: row.LinkDomains(),
	}
	it := &store.Item{
		PublicID: idgen.ItemID(u.PublicID, task.ExternalTaskID, row.FactID, 1), UserID: u.ID, TaskID: task.ID,
		FactID: row.FactID, Attempt: 0, RowSeq: row.Line, ClaimText: row.Claim, Workflow: "pending",
		Status: enum.ItemQueued, PromptVersion: task.PromptVersion, Rigor: rigor, Version: 1,
	}
	if err := db.CreateItem(ctx, it); err != nil {
		res.Status = enum.ItemFailed
		res.ErrorCode = "E_SEED"
		return res
	}

	started := time.Now()
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		res.ErrorCode = "E_RUN"
	}
	res.LatencyMS = time.Since(started).Milliseconds()

	fresh, err := db.ItemByID(ctx, it.ID)
	if err != nil {
		res.Status = enum.ItemFailed
		return res
	}
	res.Status = fresh.Status
	res.ActualAdoption = fresh.AdoptionStatus
	res.AdoptionMatch = fresh.AdoptionStatus == row.Adoption
	res.RewriteFilled = strings.TrimSpace(fresh.RewrittenClaim) != ""
	res.ExplanationLen = len([]rune(fresh.Explanation))
	res.Tokens = fresh.TokensTotal
	res.Searches = fresh.SearchCalls
	res.Fetches = fresh.FetchCalls
	res.Provider = fresh.Provider
	res.ErrorCode = fresh.LastErrorCode

	// Evidence domains: compare what we cited with what the human cited. The
	// sets need not match, but an overlap is a positive signal (README §5).
	rows, err := db.ListEvidence(ctx, fresh.ID)
	if err == nil {
		seen := map[string]bool{}
		for _, ev := range rows {
			d := store.DomainOf(ev.URL)
			if d != "" && !seen[d] {
				seen[d] = true
				res.EvidenceDomains = append(res.EvidenceDomains, d)
			}
		}
		sort.Strings(res.EvidenceDomains)
		res.DomainOverlap = intersects(res.EvidenceDomains, row.LinkDomains())
	}
	if fresh.Status == enum.ItemFailed {
		res.ErrorCode = fresh.LastErrorCode
	}
	return res
}

// usageTotals is the aggregate from model_call_logs for one replay task.
type usageTotals struct {
	Calls      int
	CacheHit   int
	CacheMiss  int
	Output     int
	InputTotal int
}

func loadUsage(ctx context.Context, db *store.DB, taskID int64) (usageTotals, error) {
	var u usageTotals
	err := db.QueryRowContext(ctx,
		`SELECT COUNT(1), COALESCE(SUM(l.cache_hit_tokens),0), COALESCE(SUM(l.cache_miss_tokens),0),
		        COALESCE(SUM(l.tokens_out),0), COALESCE(SUM(l.tokens_in),0)
		   FROM model_call_logs l JOIN items i ON i.id = l.item_id
		  WHERE i.task_id = ? AND l.status_code = 200`, taskID).
		Scan(&u.Calls, &u.CacheHit, &u.CacheMiss, &u.Output, &u.InputTotal)
	return u, err
}

// Price is the deepseek-v4-flash rate card, yuan per million tokens.
//
// Source: DeepSeek 官方定价页 (2026-09-10 生效). Idle and peak differ by 2x;
// peak is Mon–Fri 09:00–12:00 and 14:00–18:00 Beijing time.
type Price struct {
	Hit, Miss, Out float64
	Tier           string
}

func priceAt(t time.Time) Price {
	// Beijing time, no DST.
	bj := t.UTC().Add(8 * time.Hour)
	peak := false
	if wd := bj.Weekday(); wd != time.Saturday && wd != time.Sunday {
		h := bj.Hour()
		if (h >= 9 && h < 12) || (h >= 14 && h < 18) {
			peak = true
		}
	}
	if peak {
		return Price{Hit: 0.04, Miss: 2.0, Out: 8.0, Tier: "peak"}
	}
	return Price{Hit: 0.02, Miss: 1.0, Out: 4.0, Tier: "idle"}
}

// applyCost fills the cost fields. Rates are per million tokens, so the sums are
// divided by 1e6.
func applyCost(s *Summary, u usageTotals, rows int, at time.Time) {
	p := priceAt(at)
	s.ModelCalls = u.Calls
	s.CacheHitTokens = u.CacheHit
	s.CacheMissTokens = u.CacheMiss
	s.OutputTokens = u.Output
	if total := u.CacheHit + u.CacheMiss; total > 0 {
		s.CacheHitRatio = float64(u.CacheHit) / float64(total)
	}
	cost := (float64(u.CacheHit)*p.Hit + float64(u.CacheMiss)*p.Miss + float64(u.Output)*p.Out) / 1e6
	s.CostYuan = cost
	s.PriceTier = p.Tier
	if rows > 0 {
		s.CostPerItemYuan = cost / float64(rows)
	}
}

func summarize(items []ItemResult, latencies []int64, credits int) Summary {
	var s Summary
	s.Credits = credits
	for _, r := range items {
		if r.Status == enum.ItemFailed {
			s.Failed++
		}
		if r.ExpectedAdoption != "" {
			s.AdoptionTotal++
			if r.AdoptionMatch {
				s.AdoptionMatch++
			}
		}
		if r.ExpectedAdoption == enum.Rewrite {
			s.RewriteExpected++
			if r.RewriteFilled {
				s.RewriteFilled++
			}
		}
		if r.DomainOverlap {
			s.DomainOverlap++
		}
		s.TotalTokens += r.Tokens
		s.TotalSearches += r.Searches
		s.TotalFetches += r.Fetches
		if r.ReferenceLen > 0 {
			ratio := float64(r.ExplanationLen) / float64(r.ReferenceLen)
			switch {
			case ratio < 0.4:
				s.ExplanationLow++
			case ratio > 2.5:
				s.ExplanationHigh++
			default:
				s.ExplanationOK++
			}
		}
	}
	if len(items) > 0 {
		s.TokensPerItem = float64(s.TotalTokens) / float64(len(items))
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	if n := len(latencies); n > 0 {
		var sum int64
		for _, v := range latencies {
			sum += v
		}
		s.AvgLatencyMS = sum / int64(n)
		s.P50LatencyMS = latencies[n/2]
		idx := int(float64(n) * 0.95)
		if idx >= n {
			idx = n - 1
		}
		s.P95LatencyMS = latencies[idx]
	}
	return s
}

func intersects(a, b []string) bool {
	set := make(map[string]bool, len(b))
	for _, v := range b {
		set[v] = true
	}
	for _, v := range a {
		if set[v] {
			return true
		}
	}
	return false
}

func defaultReportPath() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "replay-report.json"
	}
	// server/cmd/replay/main.go → server/testdata/samples/
	serverDir := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	return filepath.Join(serverDir, "testdata", "samples", "replay-report.json")
}

func writeReport(path string, rep Report) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	buf, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(buf, '\n'), 0o644)
}

func printSummary(s Summary) {
	fmt.Printf("\n== summary ==\n")
	fmt.Printf("adoption match      %d / %d\n", s.AdoptionMatch, s.AdoptionTotal)
	fmt.Printf("rewrite filled      %d / %d\n", s.RewriteFilled, s.RewriteExpected)
	fmt.Printf("domain overlap      %d\n", s.DomainOverlap)
	fmt.Printf("failed              %d\n", s.Failed)
	fmt.Printf("explanation range   ok %d / low %d / high %d\n", s.ExplanationOK, s.ExplanationLow, s.ExplanationHigh)
	fmt.Printf("tokens              %d (%.1f/item)\n", s.TotalTokens, s.TokensPerItem)
	fmt.Printf("search/fetch        %d / %d\n", s.TotalSearches, s.TotalFetches)
	fmt.Printf("credits charged     %d\n", s.Credits)
	fmt.Printf("latency ms          avg %d / p50 %d / p95 %d\n", s.AvgLatencyMS, s.P50LatencyMS, s.P95LatencyMS)
	fmt.Printf("model calls         %d\n", s.ModelCalls)
	fmt.Printf("tokens              cache hit %d / miss %d / out %d  (hit ratio %.1f%%)\n",
		s.CacheHitTokens, s.CacheMissTokens, s.OutputTokens, s.CacheHitRatio*100)
	fmt.Printf("cost                %.4f CNY total / %.4f CNY per item  (%s tier, deepseek-v4-flash)\n",
		s.CostYuan, s.CostPerItemYuan, s.PriceTier)
}

// fatalf prints and exits; used where the run cannot continue.
func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(2)
}
