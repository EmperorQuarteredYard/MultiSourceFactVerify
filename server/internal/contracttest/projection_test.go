// User-visible item projection on the read paths that are not the REST handler.
//
// Two defects were reproducible only end-to-end against a real model, so the
// REST fixtures never saw them:
//
//   - the orchestrator's `item.result` / `item.updated` payload carried an empty
//     `task_id` and `claim_text`, while `item.created` (built by the service)
//     carried both. The side panel keys its workbench off those two fields, so
//     every real result rendered with a blank task and a blank claim.
//   - evidence feedback lived only in `evidence_links`; the projected illusion
//     was read from `illusion_json`, where the parser froze `unreviewed` at
//     parse time. A user who judged a row still saw "未反馈" on every read
//     (gap 40).
package contracttest

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/budget"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/item"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/idgen"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/service"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
	"github.com/coder/websocket"
)

// TestResultEventCarriesTaskAndClaim reads the event stream the panel consumes
// and asserts the two fields it renders from are present.
func TestResultEventCarriesTaskAndClaim(t *testing.T) {
	env := Start(t)
	// A user with an API key: the gateway authenticates `hello` by key, so the
	// seeded item has to belong to that same user.
	seed := env.seedUserWithKey(t, 100)
	task := &store.Task{
		PublicID: idgen.TaskID(), UserID: seed.User.ID, Source: enum.SourcePage, ExternalTaskID: "208272",
		Status: enum.TaskRunning, Rigor: enum.RigorFull, PromptVersion: "pv_test",
	}
	if err := env.DB.CreateTask(context.Background(), task); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	it := &store.Item{
		PublicID: idgen.ItemID(seed.User.PublicID, task.ExternalTaskID, "N0021", 0), UserID: seed.User.ID, TaskID: task.ID,
		FactID: "N0021", Attempt: 0, RowSeq: 1, ClaimText: "公司于 1999 年成立于深圳",
		Workflow: "pending", Status: enum.ItemQueued, PromptVersion: "pv_test", Rigor: enum.RigorFull, Version: 1,
	}
	if err := env.DB.CreateItem(context.Background(), it); err != nil {
		t.Fatalf("seed item: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, wsURL(env.BaseURL)+"/ws", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.CloseNow()
	hello, _ := json.Marshal(map[string]any{
		"v": 1, "type": "hello",
		"payload": map[string]any{"app_key": seed.Key, "client_version": "contracttest", "last_event_id": 0},
	})
	if err := conn.Write(ctx, websocket.MessageText, hello); err != nil {
		t.Fatalf("hello: %v", err)
	}
	if ack := readEvent(t, ctx, conn); ack["type"] != "hello_ack" {
		t.Fatalf("handshake failed: %v", ack)
	}

	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		readCtx, cancel := context.WithDeadline(ctx, deadline)
		_, data, err := conn.Read(readCtx)
		cancel()
		if err != nil {
			break
		}
		var frame map[string]any
		if json.Unmarshal(data, &frame) != nil {
			continue
		}
		if frame["type"] != "item.result" {
			continue
		}
		payload, _ := frame["payload"].(map[string]any)
		got, _ := payload["item"].(map[string]any)
		if got == nil {
			t.Fatalf("item.result without item payload: %v", frame)
		}
		// The platform's id, not the internal one (B1 / 02 §1.6).
		if v, _ := got["task_id"].(string); v != "208272" {
			t.Fatalf("item.result task_id = %q, want the external id 208272", v)
		}
		if v, _ := got["claim_text"].(string); v != it.ClaimText {
			t.Fatalf("item.result claim_text = %q, want %q", v, it.ClaimText)
		}
		return
	}
	t.Fatal("no item.result event within 5s")
}

// TestIllusionFeedbackFollowsEvidenceLinks covers gap 40. The projection is
// what every read path returns: REST itemView, service.UserView (the WS
// events), and the orchestrator's own view all delegate to it.
func TestIllusionFeedbackFollowsEvidenceLinks(t *testing.T) {
	env := Start(t)
	it := seedOneItem(t, env, 100)
	ctx := context.Background()

	orch := newOrch(env, model.NewStubClient(""), budget.DefaultLimits())
	if err := orch.ProcessItem(ctx, it.ID); err != nil {
		t.Fatalf("ProcessItem: %v", err)
	}

	rows, err := env.DB.ListEvidence(ctx, it.ID)
	if err != nil {
		t.Fatalf("list evidence: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("stub result produced no evidence rows")
	}
	target := rows[0]
	ok, err := env.DB.UpdateFeedback(ctx, it.ID, target.ContentID, enum.FeedbackUnrelated, "manual", "u_orch")
	if err != nil || !ok {
		t.Fatalf("update feedback: ok=%v err=%v", ok, err)
	}
	// Re-read: `rows` still holds the pre-update values.
	rows, err = env.DB.ListEvidence(ctx, it.ID)
	if err != nil {
		t.Fatalf("relist evidence: %v", err)
	}

	fresh, err := env.DB.ItemByID(ctx, it.ID)
	if err != nil {
		t.Fatalf("reload item: %v", err)
	}
	// illusion_json is the model output and must not be rewritten; only the
	// projection changes. Assert the stored copy is still in its original shape.
	var stored item.Illusion
	if err := json.Unmarshal([]byte(fresh.IllusionJSON), &stored); err != nil {
		t.Fatalf("stored illusion is not JSON: %v", err)
	}

	var feedbackOf = map[string]string{}
	for _, r := range rows {
		feedbackOf[r.ContentID] = r.Feedback
	}
	projected := item.ProjectIllusionWithFeedback(&stored, func(cid, link string) (string, bool) {
		v, ok := feedbackOf[cid]
		return v, ok
	})

	found := false
	for _, sec := range projected.Content {
		for _, ev := range sec.VerificationNote.Content {
			if ev.ContentID != target.ContentID {
				continue
			}
			found = true
			if ev.Feedback != enum.FeedbackUnrelated {
				t.Fatalf("projected feedback for %s = %q, want %q (gap 40)",
					target.ContentID, ev.Feedback, enum.FeedbackUnrelated)
			}
		}
	}
	if !found {
		t.Fatalf("content_id %s missing from the projected illusion", target.ContentID)
	}

	// The same projection backs the service view, so check it there too. A nil
	// publisher and logger are enough: UserView performs neither.
	svc := service.New(env.DB, env.Bus, nil, nil)
	view, err := svc.UserView(ctx, fresh)
	if err != nil {
		t.Fatalf("UserView: %v", err)
	}
	for _, sec := range view.Illusion.Content {
		for _, ev := range sec.VerificationNote.Content {
			if ev.ContentID == target.ContentID && ev.Feedback != enum.FeedbackUnrelated {
				t.Fatalf("service view feedback = %q, want %q", ev.Feedback, enum.FeedbackUnrelated)
			}
		}
	}
	for _, link := range view.EvidenceLinks {
		if strings.EqualFold(strings.TrimRight(link.URL, "/"), strings.TrimRight(target.URL, "/")) {
			t.Fatalf("unrelated link %s still in evidence_links", link.URL)
		}
	}
}
