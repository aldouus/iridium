package keys

import "testing"

func TestNormalize(t *testing.T) {
	if Normalize("return") != Open {
		t.Fatal(Normalize("return"))
	}
	if Normalize("escape") != Back {
		t.Fatal(Normalize("escape"))
	}
	if Normalize("R") != ReplyAllKey {
		t.Fatal(Normalize("R"))
	}
	if Normalize("Y") != RemoveAll {
		t.Fatal(Normalize("Y"))
	}
}

func TestHelpListsCoreMap(t *testing.T) {
	for _, s := range []string{"reply all", "done", "ctrl+k", "g i", "g o", "j k", "ctrl+s", "shift+r", "alt+enter", "list new"} {
		if !contains(Cheatsheet, s) {
			t.Fatalf("help missing %q", s)
		}
	}
	if contains(Cheatsheet, "filter no reply") {
		t.Fatal("cheatsheet still advertises filter no reply")
	}
}

func contains(hay, needle string) bool {
	return len(hay) >= len(needle) && (hay == needle || len(hay) > 0 && (stringIndex(hay, needle) >= 0))
}

func stringIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
