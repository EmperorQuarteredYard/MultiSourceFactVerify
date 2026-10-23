// Package idem provides short-lived idempotency records for WebSocket message
// batches (D7, 06 §3.3).
//
// The HTTP transport already has a response-cache middleware keyed by
// Idempotency-Key. WS is different: the "response" is a set of events, and the
// decision (A) is that a repeated client_msg_id replays the first result rather
// than staying silent. So the record stores what was emitted, and the caller
// re-emits it.
package idem

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Store keeps the first outcome of a client message batch.
type Store struct {
	rdb    *redis.Client
	ttl    time.Duration
	prefix string
}

func New(rdb *redis.Client, ttl time.Duration) *Store {
	return &Store{rdb: rdb, ttl: ttl, prefix: "wsmsg:"}
}

func (s *Store) key(userID int64, clientMsgID string) string {
	return fmt.Sprintf("%s%d:%s", s.prefix, userID, clientMsgID)
}

// Get returns the recorded outcome and whether it exists.
func (s *Store) Get(ctx context.Context, userID int64, clientMsgID string) (json.RawMessage, bool) {
	if s == nil || s.rdb == nil || clientMsgID == "" {
		return nil, false
	}
	raw, err := s.rdb.Get(ctx, s.key(userID, clientMsgID)).Bytes()
	if err != nil {
		return nil, false
	}
	return raw, true
}

// Save records the outcome of a batch. Called once, after the first pass.
func (s *Store) Save(ctx context.Context, userID int64, clientMsgID string, outcome any) error {
	if s == nil || s.rdb == nil || clientMsgID == "" {
		return nil
	}
	raw, err := json.Marshal(outcome)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, s.key(userID, clientMsgID), raw, s.ttl).Err()
}

// Claim atomically reserves a client message id. Returns (true, nil) when this
// call owns the id and should process the batch, or (false, recorded) when
// another delivery already did.
//
// This both prevents two concurrent submissions of the same batch and gives the
// replay path its data in one round trip.
func (s *Store) Claim(ctx context.Context, userID int64, clientMsgID string) (bool, json.RawMessage) {
	if s == nil || s.rdb == nil || clientMsgID == "" {
		return true, nil
	}
	key := s.key(userID, clientMsgID)
	// Placeholder until the batch finishes; overwritten by Save.
	ok, err := s.rdb.SetNX(ctx, key, "[]", s.ttl).Result()
	if err != nil {
		// Redis down: fail open. Duplicate work is better than losing the batch.
		return true, nil
	}
	if ok {
		return true, nil
	}
	raw, _ := s.rdb.Get(ctx, key).Bytes()
	return false, json.RawMessage(raw)
}
