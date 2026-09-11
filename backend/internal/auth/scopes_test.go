package auth

import (
	"strings"
	"testing"
)

func TestRequestedScopesCoverMailCalendarChat(t *testing.T) {
	need := []string{
		"https://www.googleapis.com/auth/gmail.modify",
		"https://www.googleapis.com/auth/gmail.settings.basic",
		"https://www.googleapis.com/auth/gmail.settings.sharing",
		"https://www.googleapis.com/auth/calendar",
		"https://www.googleapis.com/auth/chat.messages",
		"https://www.googleapis.com/auth/chat.spaces",
	}
	have := strings.Join(RequestedScopes, " ")
	for _, s := range need {
		if !strings.Contains(have, s) {
			t.Fatalf("missing scope %s", s)
		}
	}
}
