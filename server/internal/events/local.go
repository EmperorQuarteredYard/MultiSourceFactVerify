package events

import (
	"sync"
)

// localHub fans out events to WebSocket sessions in this process. Cross-process
// fan-out is out of MVP scope; the replay window covers reconnects.
type localHub struct {
	mu   sync.RWMutex
	subs map[int64]map[chan *Envelope]struct{}
}

func newLocalHub() *localHub {
	return &localHub{subs: make(map[int64]map[chan *Envelope]struct{})}
}

// Subscribe registers a buffered channel for one user.
func (h *localHub) Subscribe(userID int64) chan *Envelope {
	ch := make(chan *Envelope, 64)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs[userID] == nil {
		h.subs[userID] = make(map[chan *Envelope]struct{})
	}
	h.subs[userID][ch] = struct{}{}
	return ch
}

// Unsubscribe removes and closes a subscriber channel.
func (h *localHub) Unsubscribe(userID int64, ch chan *Envelope) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if m := h.subs[userID]; m != nil {
		if _, ok := m[ch]; ok {
			delete(m, ch)
			close(ch)
		}
		if len(m) == 0 {
			delete(h.subs, userID)
		}
	}
}

func (h *localHub) publish(userID int64, env *Envelope) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subs[userID] {
		select {
		case ch <- env:
		default:
			// Slow consumer: drop rather than block the publisher. Clients
			// recover via replay or a full resync.
		}
	}
}
