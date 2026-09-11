package realtime

import (
	"sync"

	"mail/internal/domain"
)

// Hub fans Events out to websocket subscribers, keyed by account.
// Slow clients are dropped rather than blocking publishers.
type Hub struct {
	mu   sync.RWMutex
	subs map[string]map[chan domain.Event]struct{}
}

func NewHub() *Hub {
	return &Hub{subs: make(map[string]map[chan domain.Event]struct{})}
}

func (h *Hub) Subscribe(accountID string) (<-chan domain.Event, func()) {
	ch := make(chan domain.Event, 32)

	h.mu.Lock()
	if h.subs[accountID] == nil {
		h.subs[accountID] = make(map[chan domain.Event]struct{})
	}
	h.subs[accountID][ch] = struct{}{}
	h.mu.Unlock()

	unsub := func() {
		h.mu.Lock()
		if set, ok := h.subs[accountID]; ok {
			if _, exists := set[ch]; exists {
				delete(set, ch)
				close(ch)
			}
			if len(set) == 0 {
				delete(h.subs, accountID)
			}
		}
		h.mu.Unlock()
	}
	return ch, unsub
}

func (h *Hub) Publish(ev domain.Event) {
	h.mu.RLock()
	set := h.subs[ev.AccountID]
	targets := make([]chan domain.Event, 0, len(set))
	for ch := range set {
		targets = append(targets, ch)
	}
	h.mu.RUnlock()

	for _, ch := range targets {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (h *Hub) SubscriberCount(accountID string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subs[accountID])
}

func (h *Hub) SubscribeMany(accountIDs []string) (<-chan domain.Event, func()) {
	if len(accountIDs) == 1 {
		return h.Subscribe(accountIDs[0])
	}
	out := make(chan domain.Event, 32)
	unsubs := make([]func(), 0, len(accountIDs))
	var wg sync.WaitGroup
	for _, id := range accountIDs {
		ch, unsub := h.Subscribe(id)
		unsubs = append(unsubs, unsub)
		wg.Add(1)
		go func(ch <-chan domain.Event) {
			defer wg.Done()
			for ev := range ch {
				select {
				case out <- ev:
				default:
				}
			}
		}(ch)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(out)
		close(done)
	}()
	return out, func() {
		for _, u := range unsubs {
			u()
		}
		<-done
	}
}
