// Shared helpers for the acceptance scenarios: seeding a user with a key,
// submitting through the real WS path, and small HTTP/DB accessors.
package contracttest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/auth"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/budget"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/pricing"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/prompt"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/events"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idgen"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/orchestrator"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/tools"
	"github.com/coder/websocket"
)

// acceptanceSeed is the minimal principal an acceptance scenario needs.
type acceptanceSeed struct {
	User  *store.User
	Key   string
	JWT   string
	Email string
}

func (s *acceptanceSeed) primaryKey() string    { return s.Key }
func (s *acceptanceSeed) primaryJWT() string    { return s.JWT }
func (s *acceptanceSeed) primaryUserID() string { return s.User.PublicID }

// seedUserWithKey creates an active cobuilder account with one API key.
func (e *Env) seedUserWithKey(t *testing.T, credits int) *acceptanceSeed {
	t.Helper()
	return e.seedWithAuthority(t, credits, enum.AuthorityCobuilder)
}

// seedBasicUserWithKey creates a publicly registered `basic` account, which may
// not use the lite rigor (B7).
func (e *Env) seedBasicUserWithKey(t *testing.T, credits int) *acceptanceSeed {
	t.Helper()
	return e.seedWithAuthority(t, credits, enum.AuthorityBasic)
}

func (e *Env) seedWithAuthority(t *testing.T, credits int, authority string) *acceptanceSeed {
	t.Helper()
	ctx := context.Background()
	email := fmt.Sprintf("acc_%d@example.com", time.Now().UnixNano())
	hash, err := auth.HashPassword("Passw0rd!2026")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	u := &store.User{
		PublicID: idgen.UserID(), Email: email, PasswordHash: hash,
		Authority: authority, Status: enum.UserActive,
		CreditBalance: credits, RegisteredVia: enum.ViaPublic,
	}
	if authority == enum.AuthorityCobuilder {
		u.RegisteredVia = enum.ViaInvite
	}
	if err := e.DB.CreateUser(ctx, u); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	full, prefix, keyHash, publicID, err := auth.NewAPIKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	if err := e.DB.CreateAPIKey(ctx, &store.APIKey{
		UserID: u.ID, PublicID: publicID, KeyPrefix: prefix, KeyHash: keyHash,
		Note: "acceptance", Status: "active",
	}); err != nil {
		t.Fatalf("seed key: %v", err)
	}
	tok, err := e.Auth.Issue(ctx, u)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	return &acceptanceSeed{User: u, Key: full, JWT: tok.AccessToken, Email: email}
}

// submitClaim sends one claim through the real WS gateway (page mode), which is
// the path the browser extension uses.
func (e *Env) submitClaim(t *testing.T, seed *acceptanceSeed, taskID, factID, text string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, wsURL(e.BaseURL)+"/ws", nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	defer conn.CloseNow()

	write := func(v any) {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal ws frame: %v", err)
		}
		if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
			t.Fatalf("write ws frame: %v", err)
		}
	}
	write(map[string]any{"v": 1, "type": "hello", "payload": map[string]any{
		"app_key": seed.Key, "client_version": "acceptance", "last_event_id": 0,
	}})
	if _, _, err := conn.Read(ctx); err != nil {
		t.Fatalf("read hello_ack: %v", err)
	}
	write(map[string]any{"v": 1, "type": "claim.submit", "payload": map[string]any{
		"client_msg_id": fmt.Sprintf("cm_%d", time.Now().UnixNano()),
		"source":        "page",
		"claims": []map[string]any{{
			"task_id": taskID, "fact_id": factID, "text": text, "rigor": "full",
		}},
	}})
	// The server emits item.created; reading it proves the claim was accepted.
	if _, _, err := conn.Read(ctx); err != nil {
		t.Fatalf("read item event: %v", err)
	}
}

// waitForItem polls until the fact id exists for the seed's user.
func (e *Env) waitForItem(t *testing.T, seed *acceptanceSeed, factID string) *store.Item {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		it, err := e.itemByFact(t, seed.User.ID, factID)
		if err == nil {
			return it
		}
		if err != store.ErrNotFound {
			t.Fatalf("load item: %v", err)
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("item %s was not created", factID)
	return nil
}

// itemByFact finds the current item of a user by fact id, across tasks.
func (e *Env) itemByFact(t *testing.T, userID int64, factID string) (*store.Item, error) {
	t.Helper()
	var id int64
	err := e.DB.QueryRowContext(context.Background(),
		`SELECT id FROM items WHERE user_id = ? AND fact_id = ? AND attempt = 0 AND deleted_at IS NULL`,
		userID, factID).Scan(&id)
	if err != nil {
		if isNoRows(err) {
			return nil, store.ErrNotFound
		}
		return nil, err
	}
	return e.DB.ItemByID(context.Background(), id)
}

func (e *Env) itemByID(t *testing.T, id int64) *store.Item {
	t.Helper()
	it, err := e.DB.ItemByID(context.Background(), id)
	if err != nil {
		t.Fatalf("load item %d: %v", id, err)
	}
	return it
}

func (e *Env) balance(t *testing.T, seed *acceptanceSeed) int {
	t.Helper()
	b, err := e.DB.Balance(context.Background(), seed.User.ID)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	return b
}

// processItem runs the stub chain synchronously.
func (e *Env) processItem(t *testing.T, itemID int64) {
	t.Helper()
	e.processItemWith(t, itemID, model.NewStubClient(""), budget.DefaultLimits())
}

// processItemWithEmptyModel drives the token-cap path.
func (e *Env) processItemWithEmptyModel(t *testing.T, itemID int64) {
	t.Helper()
	limits := budget.DefaultLimits()
	limits.MaxTokens = 100
	e.processItemWith(t, itemID, emptyClient{tokens: 500}, limits)
}

func (e *Env) processItemWith(t *testing.T, itemID int64, client model.Client, limits budget.Limits) {
	t.Helper()
	stub := tools.NewStubTools()
	orch := orchestrator.New(orchestrator.Options{
		DB: e.DB, Bus: e.Bus, Router: model.NewRouter(client, nil),
		Tools: stub, Fetcher: stub, Blocks: prompt.DefaultBlocks(),
		Limits: limits, Prices: pricing.Default(),
		ItemTimeout: 30 * time.Second,
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err := orch.ProcessItem(context.Background(), itemID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
}

// doJSON performs an authenticated request and decodes the response.
func (e *Env) doJSON(t *testing.T, seed *acceptanceSeed, method, path string, idemKey string, body any, out any) int {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.BaseURL+path, rdr)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("X-Api-Key", seed.Key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	resp, err := e.Client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if out != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("%s %s: decode %q: %v", method, path, truncateForLog(string(raw)), err)
		}
	}
	return resp.StatusCode
}

func (e *Env) getJSON(t *testing.T, seed *acceptanceSeed, path string, out any) int {
	t.Helper()
	return e.doJSON(t, seed, http.MethodGet, path, "", nil, out)
}

func (e *Env) postJSON(t *testing.T, seed *acceptanceSeed, path, idemKey string, body, out any) int {
	t.Helper()
	return e.doJSON(t, seed, http.MethodPost, path, idemKey, body, out)
}

// itemPublicIDs resolves the user-facing ids of a stored item.
type itemPublicIDs struct {
	TaskID string
	ItemID string
}

func (e *Env) itemView(t *testing.T, seed *acceptanceSeed, it *store.Item) itemPublicIDs {
	t.Helper()
	task, err := e.DB.TaskByID(context.Background(), it.TaskID)
	if err != nil {
		t.Fatalf("load task: %v", err)
	}
	return itemPublicIDs{TaskID: task.PublicID, ItemID: it.PublicID}
}

func isNoRows(err error) bool {
	return err != nil && err.Error() == "sql: no rows in result set"
}

// replayWindow returns every retained event for a user, newest last.
func (e *Env) replayWindow(t *testing.T, userID int64) []*events.Envelope {
	t.Helper()
	raw, err := e.Redis.LRange(context.Background(), fmt.Sprintf("events:%d", userID), 0, -1).Result()
	if err != nil {
		t.Fatalf("read replay window: %v", err)
	}
	out := make([]*events.Envelope, 0, len(raw))
	for _, item := range raw {
		var env events.Envelope
		if err := json.Unmarshal([]byte(item), &env); err != nil {
			t.Fatalf("decode event: %v", err)
		}
		out = append(out, &env)
	}
	return out
}
