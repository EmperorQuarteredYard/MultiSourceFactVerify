// WebSocket conformance tests. Each fixture opens a fresh connection, performs
// its hello/send, and compares the event it describes with the real frame.
package contracttest

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts/match"
	"github.com/coder/websocket"
)

type wsExpected struct {
	Status     string          `json:"status"`
	Body       json.RawMessage `json:"body"`
	Assertions []string        `json:"assertions"`
	// Events describes a multi-event fixture (12 §4.2). Order is not fixed:
	// the gateway fans out bus events and direct replies on separate channels,
	// so each expected event is matched by type, not by arrival position.
	Events []wsExpectedEvent `json:"events"`
}

type wsExpectedEvent struct {
	Type string          `json:"type"`
	Body json.RawMessage `json:"body"`
}

type wsShape struct {
	Fixtures fixtureBlock `json:"fixtures"`
	Expected wsExpected   `json:"expected"`
}

func TestWSContracts(t *testing.T) {
	env := Start(t)
	cs, err := contracts.LoadAll(filepath.Join(contracts.Dir(), "ws"))
	if err != nil {
		t.Fatalf("load ws contracts: %v", err)
	}
	if len(cs) == 0 {
		t.Fatal("no ws contracts found")
	}

	for _, c := range cs {
		c := c
		t.Run(c.ID, func(t *testing.T) {
			if c.IsPending() {
				t.Skip("fixture marked pending")
			}
			var shape wsShape
			if err := c.Decode(&shape); err != nil {
				t.Fatalf("decode fixture: %v", err)
			}
			reqDef, err := c.ParseRequest()
			if err != nil {
				t.Fatalf("parse request: %v", err)
			}
			if reqDef.Type != "ws" {
				t.Skip("not a WebSocket fixture")
			}

			env.Reset(t)
			seed := env.SeedData(t, c, &contractShape{Fixtures: shape.Fixtures, Expected: expectedHTTP{Body: shape.Expected.Body}})

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			conn, _, err := websocket.Dial(ctx, wsURL(env.BaseURL)+"/ws", nil)
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			defer conn.CloseNow()

			// Every connection starts with hello. Fixtures that describe a later
			// message assume a live session, so the runner performs the handshake.
			if frameType(reqDef.Send) != "hello" {
				handshake := map[string]any{
					"v": 1, "type": "hello",
					"payload": map[string]any{
						"app_key": seed.primaryKey(), "client_version": "contracttest", "last_event_id": 0,
					},
				}
				buf, err := json.Marshal(handshake)
				if err != nil {
					t.Fatalf("encode handshake: %v", err)
				}
				if err := conn.Write(ctx, websocket.MessageText, buf); err != nil {
					t.Fatalf("write handshake: %v", err)
				}
				ack := readEvent(t, ctx, conn)
				if typ, _ := ack["type"].(string); typ != "hello_ack" {
					t.Fatalf("handshake failed: %v", ack)
				}
			}

			sendWS(t, ctx, seed, conn, reqDef.Send)
			lastID := lastEventID(reqDef.Send)

			// A multi-event fixture describes every frame the batch produces.
			if len(shape.Expected.Events) > 0 {
				checkEventSet(t, c, shape, ctx, conn)
				return
			}

			expectedType := shape.Expected.Status
			if expectedType == "error" {
				actual := readEvent(t, ctx, conn)
				checkEvent(t, c, shape, actual)
				// The gateway closes the connection after rejecting hello.
				closeCtx, closeCancel := context.WithTimeout(ctx, 3*time.Second)
				defer closeCancel()
				if _, _, err := conn.Read(closeCtx); err == nil {
					t.Error("connection stayed open after error")
				}
				return
			}

			// Skip hello_ack when the fixture describes a later event.
			var actual, helloAck map[string]any
			for {
				actual = readEvent(t, ctx, conn)
				typ, _ := actual["type"].(string)
				if typ == "hello_ack" {
					helloAck = actual
				}
				if typ == expectedType {
					break
				}
				if typ == "hello_ack" && expectedType != "hello_ack" {
					continue
				}
				t.Fatalf("unexpected event %q, want %q (%v)", typ, expectedType, actual)
			}
			checkEvent(t, c, shape, actual)

			if shape.Fixtures.ExistingEvents > 0 {
				checkReplay(t, ctx, conn, lastID, replayTruncated(helloAck), shape.Fixtures.ExistingEvents)
			}
		})
	}
}

func sendWS(t *testing.T, ctx context.Context, seed *Seed, conn *websocket.Conn, raw json.RawMessage) {
	t.Helper()
	if len(raw) == 0 {
		t.Fatal("ws fixture has no send payload")
	}
	var msg any
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatalf("decode send payload: %v", err)
	}
	resolved, err := seed.Resolve(msg)
	if err != nil {
		t.Fatalf("resolve send payload: %v", err)
	}
	buf, err := json.Marshal(resolved)
	if err != nil {
		t.Fatalf("encode send payload: %v", err)
	}
	if err := conn.Write(ctx, websocket.MessageText, buf); err != nil {
		t.Fatalf("write frame: %v", err)
	}
}

func readEvent(t *testing.T, ctx context.Context, conn *websocket.Conn) map[string]any {
	t.Helper()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}
	var actual map[string]any
	if err := json.Unmarshal(data, &actual); err != nil {
		t.Fatalf("frame is not JSON: %v (%s)", err, data)
	}
	return actual
}

// checkEventSet matches a multi-event fixture. The gateway writes bus events
// (item.created/updated) and direct replies (error) through separate channels,
// so ordering between them is not guaranteed and each expected event is matched
// by type instead. When a batch produces several events of the same type (e.g.
// two `error` frames), the first candidate whose body matches wins.
func checkEventSet(t *testing.T, c contracts.Contract, shape wsShape, ctx context.Context, conn *websocket.Conn) {
	t.Helper()
	pending := make([]wsExpectedEvent, len(shape.Expected.Events))
	copy(pending, shape.Expected.Events)

	for len(pending) > 0 {
		actual := readEvent(t, ctx, conn)
		typ, _ := actual["type"].(string)

		var firstFailures []string
		matched := -1
		for i, exp := range pending {
			if exp.Type != typ {
				continue
			}
			var expected any
			if err := json.Unmarshal(exp.Body, &expected); err != nil {
				t.Fatalf("decode expected event: %v", err)
			}
			var failures []string
			match.Compare("event", expected, actual, &failures)
			if len(failures) == 0 {
				matched = i
				break
			}
			if firstFailures == nil {
				firstFailures = failures
			}
		}
		if matched < 0 {
			if firstFailures != nil {
				for _, f := range firstFailures {
					t.Errorf("event mismatch: %s", f)
				}
			} else {
				t.Errorf("unexpected event %q, still waiting for %v", typ, expectedTypes(pending))
			}
			return
		}

		var boundary []string
		match.ForbiddenKeys(actual, forbiddenInUserResponses, "event", &boundary)
		for _, f := range boundary {
			t.Errorf("information boundary: %s", f)
		}
		pending = append(pending[:matched], pending[matched+1:]...)
	}
	for _, a := range shape.Expected.Assertions {
		t.Logf("contract assertion (manual): %s", a)
	}
}

func expectedTypes(evs []wsExpectedEvent) []string {
	out := make([]string, 0, len(evs))
	for _, e := range evs {
		out = append(out, e.Type)
	}
	return out
}

func checkEvent(t *testing.T, c contracts.Contract, shape wsShape, actual map[string]any) {
	t.Helper()
	var expected any
	if err := json.Unmarshal(shape.Expected.Body, &expected); err != nil {
		t.Fatalf("decode expected body: %v", err)
	}
	var failures []string
	match.Compare("event", expected, actual, &failures)
	for _, f := range failures {
		t.Errorf("event mismatch: %s", f)
	}
	var boundary []string
	match.ForbiddenKeys(actual, forbiddenInUserResponses, "event", &boundary)
	for _, f := range boundary {
		t.Errorf("information boundary: %s", f)
	}
	for _, a := range shape.Expected.Assertions {
		t.Logf("contract assertion (manual): %s", a)
	}
}

// checkReplay verifies that every event after last_event_id is replayed in
// order. Truncated windows are handled by the client doing a full resync, so
// this only checks the non-truncated path.
func checkReplay(t *testing.T, ctx context.Context, conn *websocket.Conn, lastID int64, truncated bool, existing int) {
	t.Helper()
	if truncated {
		return
	}
	want := existing - int(lastID)
	for i := 0; i < want; i++ {
		ev := readEvent(t, ctx, conn)
		id, ok := ev["event_id"].(float64)
		if !ok {
			t.Errorf("replayed event %d has no numeric event_id: %v", i+1, ev)
			continue
		}
		if int64(id) != lastID+int64(i)+1 {
			t.Errorf("replayed event_id = %d, want %d", int64(id), lastID+int64(i)+1)
		}
	}
}

func replayTruncated(helloAck map[string]any) bool {
	if helloAck == nil {
		return false
	}
	payload, _ := helloAck["payload"].(map[string]any)
	v, _ := payload["replay_truncated"].(bool)
	return v
}

func lastEventID(raw json.RawMessage) int64 {
	var msg struct {
		Payload struct {
			LastEventID int64 `json:"last_event_id"`
		} `json:"payload"`
	}
	_ = json.Unmarshal(raw, &msg)
	return msg.Payload.LastEventID
}

func frameType(raw json.RawMessage) string {
	var msg struct {
		Type string `json:"type"`
	}
	_ = json.Unmarshal(raw, &msg)
	return msg.Type
}

func wsURL(base string) string {
	if len(base) > 4 && base[:4] == "http" {
		return "ws" + base[4:]
	}
	return base
}
