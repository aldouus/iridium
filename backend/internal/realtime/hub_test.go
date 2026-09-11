package realtime

import (
	"testing"
	"time"

	"mail/internal/domain"
)

func TestPublishDeliversToSubscriber(t *testing.T) {
	h := NewHub()
	ch, unsub := h.Subscribe("a@x.com")
	defer unsub()

	h.Publish(domain.NewEvent(domain.EventMailHistory, "a@x.com", "t1", map[string]string{"history_id": "9"}))

	select {
	case ev := <-ch:
		if ev.Type != domain.EventMailHistory || ev.ThreadID != "t1" {
			t.Fatalf("got %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event")
	}
}

func TestPublishIgnoresOtherAccounts(t *testing.T) {
	h := NewHub()
	ch, unsub := h.Subscribe("a@x.com")
	defer unsub()

	h.Publish(domain.NewEvent(domain.EventMailHistory, "b@x.com", "", nil))

	select {
	case ev := <-ch:
		t.Fatalf("unexpected event %+v", ev)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestUnsubscribeStopsDelivery(t *testing.T) {
	h := NewHub()
	_, unsub := h.Subscribe("a@x.com")
	unsub()

	if h.SubscriberCount("a@x.com") != 0 {
		t.Fatal("subscriber leaked")
	}
}

func TestSubscribeManyMergesAccounts(t *testing.T) {
	h := NewHub()
	ch, unsub := h.SubscribeMany([]string{"a@x.com", "b@x.com"})
	defer unsub()

	h.Publish(domain.NewEvent(domain.EventMailHistory, "b@x.com", "tb", nil))
	select {
	case ev := <-ch:
		if ev.AccountID != "b@x.com" {
			t.Fatalf("got %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout")
	}
}
