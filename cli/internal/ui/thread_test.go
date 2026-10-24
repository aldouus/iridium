package ui

import (
	"strings"
	"testing"

	"iridium/internal/mail"
)

func TestThreadViewSetSizeClampsInner(t *testing.T) {
	v := newThreadView(mail.Thread{Messages: []mail.Message{
		{From: "Ada Lovelace <ada@local>", Date: "Oct 21", Body: strings.Repeat("wide line of text\n", 80)},
		{From: "You <you@local>", Date: "Oct 21", Body: "short"},
	}})
	v.sel = 0
	v.SetSize(72, 8)
	if v.inner != 0 {
		t.Fatalf("inner %d", v.inner)
	}
	v.scrollInner(1000)
	if v.inner == 0 {
		t.Fatal("expected inner scroll on a tall card")
	}
	high := v.inner
	v.SetSize(72, 40)
	if v.inner > high {
		t.Fatalf("inner grew on taller viewport %d > %d", v.inner, high)
	}
	v.SetSize(40, 6)
	before := v.inner
	v.scrollInner(2)
	if v.inner == before {
		t.Fatalf("first scroll after SetSize did not move (inner=%d)", v.inner)
	}
	got := strings.Count(v.View(), "\n") + 1
	if got != v.height {
		t.Fatalf("view lines %d want %d", got, v.height)
	}
}
