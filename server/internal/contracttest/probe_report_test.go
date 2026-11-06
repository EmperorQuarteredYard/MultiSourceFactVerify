// `probe.report` is the uplink for the extension's three-layer evidence probe
// (03 §4.2–4.4). Before it existed, evidence_links.page_state / hit_result were
// written as `unchecked` / `n/a` at parse time and never touched again: the
// extension computed reachability and raw_key_text hits for every row it showed,
// then threw them away, so the domain statistics the cache and blacklist work
// depends on had no data source (Q21 / A13).
package contracttest

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/budget"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/coder/websocket"
)

// wsSession opens a hello'd connection for the seed's key.
func wsSession(t *testing.T, env *Env, key string) (context.Context, *websocket.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, wsURL(env.BaseURL)+"/ws", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	hello, _ := json.Marshal(map[string]any{
		"v": 1, "type": "hello",
		"payload": map[string]any{"app_key": key, "client_version": "contracttest", "last_event_id": 0},
	})
	if err := conn.Write(ctx, websocket.MessageText, hello); err != nil {
		t.Fatalf("hello: %v", err)
	}
	if ack := readEvent(t, ctx, conn); ack["type"] != "hello_ack" {
		t.Fatalf("handshake failed: %v", ack)
	}
	return ctx, conn
}

// sendFrame writes one client frame.
func sendFrame(t *testing.T, ctx context.Context, conn *websocket.Conn, typ string, payload any) {
	t.Helper()
	b, err := json.Marshal(map[string]any{"v": 1, "type": typ, "payload": payload})
	if err != nil {
		t.Fatalf("marshal frame: %v", err)
	}
	if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
		t.Fatalf("write %s: %v", typ, err)
	}
}

// TestProbeReportStoresPageState walks a real item through the orchestrator (so
// it has evidence rows), then reports probe results for two of them.
func TestProbeReportStoresPageState(t *testing.T) {
	env := Start(t)
	ctx := context.Background()
	seed := env.seedUserWithKey(t, 100)
	// The stub result yields one evidence row per item, so two items give two
	// independent rows to report on.
	first := env.createKeyedItem(t, seed.User.ID, 0)
	second := env.createKeyedItem(t, seed.User.ID, 0)
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	for _, target := range []*store.Item{first, second} {
		if err := orch.ProcessItem(ctx, target.ID); err != nil {
			t.Fatalf("ProcessItem: %v", err)
		}
	}
	rowsA, err := env.DB.ListEvidence(ctx, first.ID)
	if err != nil || len(rowsA) == 0 {
		t.Fatalf("first item has no evidence rows (%v)", err)
	}
	rowsB, err := env.DB.ListEvidence(ctx, second.ID)
	if err != nil || len(rowsB) == 0 {
		t.Fatalf("second item has no evidence rows (%v)", err)
	}
	rows := []store.EvidenceRow{rowsA[0], rowsB[0]}
	// Both start at the parse-time defaults; that is the state the report must
	// replace.
	for _, r := range rows {
		if r.PageState != enum.PageUnchecked || r.HitResult != enum.HitNA {
			t.Fatalf("seeded row is %s/%s, want unchecked/n-a", r.PageState, r.HitResult)
		}
	}

	wctx, conn := wsSession(t, env, seed.Key)
	for _, report := range []struct {
		item  *store.Item
		page  string
		hit   string
		msgID string
	}{
		{first, enum.PageOK, enum.HitAll, "cm_probe_1"},
		{second, enum.PageError, enum.HitNone, "cm_probe_2"},
	} {
		sendFrame(t, wctx, conn, "probe.report", map[string]any{
			"client_msg_id": report.msgID,
			"item_id":       report.item.PublicID,
			"results": []map[string]any{
				{"content_id": rows[0].ContentID, "page_state": report.page, "hit_result": report.hit},
			},
		})
		reply := readEvent(t, wctx, conn)
		if reply["type"] != "probe.reviewed" {
			t.Fatalf("reply = %v, want probe.reviewed", reply)
		}
		payload, _ := reply["payload"].(map[string]any)
		if n, _ := payload["stored"].(float64); n != 1 {
			t.Fatalf("stored = %v, want 1", payload["stored"])
		}
	}

	for _, check := range []struct {
		item *store.Item
		row  store.EvidenceRow
		want [2]string
	}{
		{first, rows[0], [2]string{enum.PageOK, enum.HitAll}},
		{second, rows[1], [2]string{enum.PageError, enum.HitNone}},
	} {
		fresh, err := env.DB.ListEvidence(ctx, check.item.ID)
		if err != nil {
			t.Fatalf("relist evidence: %v", err)
		}
		var got [2]string
		for _, r := range fresh {
			if r.ContentID == check.row.ContentID {
				got = [2]string{r.PageState, r.HitResult}
			}
		}
		if got != check.want {
			t.Errorf("item %s row = %v, want %v", check.item.PublicID, got, check.want)
		}
	}
}

// TestProbeReportPartialFields: a probe that only learned reachability must not
// clobber the hit result, and vice versa.
func TestProbeReportPartialFields(t *testing.T) {
	env := Start(t)
	ctx := context.Background()
	seed := env.seedUserWithKey(t, 100)
	it := env.createKeyedItem(t, seed.User.ID, 0)
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	rows, _ := env.DB.ListEvidence(ctx, it.ID)
	target := rows[0]

	wctx, conn := wsSession(t, env, seed.Key)
	sendFrame(t, wctx, conn, "probe.report", map[string]any{
		"item_id": it.PublicID,
		// page_state only.
		"results": []map[string]any{{"content_id": target.ContentID, "page_state": enum.PageLoginNeeded}},
	})
	if reply := readEvent(t, wctx, conn); reply["type"] != "probe.reviewed" {
		t.Fatalf("reply = %v", reply)
	}
	after, _ := env.DB.ListEvidence(ctx, it.ID)
	for _, r := range after {
		if r.ContentID != target.ContentID {
			continue
		}
		if r.PageState != enum.PageLoginNeeded {
			t.Errorf("page_state = %q, want login_required", r.PageState)
		}
		if r.HitResult != enum.HitNA {
			t.Errorf("hit_result = %q, want n/a left untouched", r.HitResult)
		}
	}
}

// TestProbeReportRejectsBadValues: an unknown enum or a foreign item id is
// skipped or refused, never written.
func TestProbeReportRejectsBadValues(t *testing.T) {
	env := Start(t)
	ctx := context.Background()
	seed := env.seedUserWithKey(t, 100)
	other := env.seedUserWithKey(t, 100)
	it := env.createKeyedItem(t, seed.User.ID, 0)
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	rows, _ := env.DB.ListEvidence(ctx, it.ID)

	wctx, conn := wsSession(t, env, seed.Key)
	// Unknown enum values are skipped; the valid sibling still lands.
	sendFrame(t, wctx, conn, "probe.report", map[string]any{
		"item_id": it.PublicID,
		"results": []map[string]any{
			{"content_id": rows[0].ContentID, "page_state": "make-believe"},
			{"content_id": "ct_does_not_exist", "page_state": enum.PageOK},
			{"content_id": rows[0].ContentID, "page_state": enum.PageOK},
		},
	})
	reply := readEvent(t, wctx, conn)
	payload, _ := reply["payload"].(map[string]any)
	if n, _ := payload["stored"].(float64); n != 1 {
		t.Fatalf("stored = %v, want 1", payload["stored"])
	}
	if n, _ := payload["skipped"].(float64); n != 2 {
		t.Fatalf("skipped = %v, want 2", payload["skipped"])
	}
	// The first result was invalid, so the final value for that row comes from
	// the third (valid) result, not from the rejected one.
	after, _ := env.DB.ListEvidence(ctx, it.ID)
	for _, r := range after {
		if r.ContentID == rows[0].ContentID && r.PageState != enum.PageOK {
			t.Errorf("page_state = %q; want the valid result to win", r.PageState)
		}
	}

	// Another user cannot report on this item at all.
	octx, oconn := wsSession(t, env, other.Key)
	sendFrame(t, octx, oconn, "probe.report", map[string]any{
		"item_id": it.PublicID,
		"results": []map[string]any{{"content_id": rows[0].ContentID, "page_state": enum.PageError}},
	})
	if frame := readEvent(t, octx, oconn); frame["type"] != "error" {
		t.Fatalf("foreign report = %v, want an error", frame)
	}
}

// TestProbeReportIsIdempotent: a resend after a reconnect replays the first
// reply instead of reporting a second set of writes.
func TestProbeReportIsIdempotent(t *testing.T) {
	env := Start(t)
	ctx := context.Background()
	seed := env.seedUserWithKey(t, 100)
	it := env.createKeyedItem(t, seed.User.ID, 0)
	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}
	rows, _ := env.DB.ListEvidence(ctx, it.ID)

	wctx, conn := wsSession(t, env, seed.Key)
	body := map[string]any{
		"client_msg_id": "cm_probe_idem",
		"item_id":       it.PublicID,
		"results":       []map[string]any{{"content_id": rows[0].ContentID, "page_state": enum.PageOK}},
	}
	sendFrame(t, wctx, conn, "probe.report", body)
	first := readEvent(t, wctx, conn)
	sendFrame(t, wctx, conn, "probe.report", body)
	second := readEvent(t, wctx, conn)
	if first["type"] != "probe.reviewed" || second["type"] != "probe.reviewed" {
		t.Fatalf("replies = %v / %v", first["type"], second["type"])
	}
	// The replay carries the recorded outcome verbatim.
	fp, _ := first["payload"].(map[string]any)
	sp, _ := second["payload"].(map[string]any)
	if fp["stored"] != sp["stored"] || fp["item_id"] != sp["item_id"] {
		t.Errorf("replay differs from the first reply: %v vs %v", fp, sp)
	}
}
