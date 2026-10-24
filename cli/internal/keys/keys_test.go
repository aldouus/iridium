package keys

import "testing"

func TestNormalize(t *testing.T) {
	if Normalize("return") != Open {
		t.Fatal(Normalize("return"))
	}
	if Normalize("escape") != Back {
		t.Fatal(Normalize("escape"))
	}
	if Normalize("J") != SelectDown || Normalize("shift+j") != SelectDown {
		t.Fatalf("J %q shift+j %q", Normalize("J"), Normalize("shift+j"))
	}
}

func TestHelpListsCoreMap(t *testing.T) {
	for _, s := range []string{"reply all", "done", "ctrl+k", "g i", "g o", "j k"} {
		if !contains(Cheatsheet, s) {
			t.Fatalf("help missing %q", s)
		}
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
