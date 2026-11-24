package mail

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAttachment(t *testing.T) {
	dir := t.TempDir()
	path, err := SaveAttachment(Attachment{Filename: "notes.txt", Data: []byte("hello")}, dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "hello" || filepath.Base(path) != "notes.txt" {
		t.Fatalf("%s %q %v", path, got, err)
	}
	again, err := SaveAttachment(Attachment{Filename: "notes.txt", Data: []byte("two")}, dir)
	if err != nil || again == path {
		t.Fatalf("second %s %v", again, err)
	}
	if _, err := SaveAttachment(Attachment{Filename: "empty.txt"}, dir); err == nil {
		t.Fatal("expected empty attachment to fail")
	}
}
