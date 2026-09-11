package secret

import "testing"

func TestBoxRoundTrip(t *testing.T) {
	b, err := New("dev-key")
	if err != nil || b == nil {
		t.Fatal(err)
	}
	sealed := b.Seal("refresh-token")
	if sealed == "refresh-token" || sealed[:4] != "enc:" {
		t.Fatalf("seal: %s", sealed)
	}
	got, err := b.Open(sealed)
	if err != nil || got != "refresh-token" {
		t.Fatalf("open: %s %v", got, err)
	}
}

func TestNilBoxPassthrough(t *testing.T) {
	var b *Box
	if b.Seal("x") != "x" {
		t.Fatal("seal")
	}
	got, err := b.Open("x")
	if err != nil || got != "x" {
		t.Fatal(got, err)
	}
}
