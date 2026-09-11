package auth

// RequestedScopes is the consent set for every connected Google account.
// Write scopes are used instead of their readonly subsets.
var RequestedScopes = []string{
	"openid",
	"email",
	"profile",

	// Gmail. modify covers read, send, drafts, labels, and trash.
	// settings.* are not included in modify.
	"https://www.googleapis.com/auth/gmail.modify",
	"https://www.googleapis.com/auth/gmail.settings.basic",
	"https://www.googleapis.com/auth/gmail.settings.sharing",

	// Calendar: events, freebusy, calendar list, sharing.
	"https://www.googleapis.com/auth/calendar",

	// Chat (user, not bot/admin).
	"https://www.googleapis.com/auth/chat.spaces",
	"https://www.googleapis.com/auth/chat.spaces.create",
	"https://www.googleapis.com/auth/chat.messages",
	"https://www.googleapis.com/auth/chat.messages.reactions",
	"https://www.googleapis.com/auth/chat.memberships",
	"https://www.googleapis.com/auth/chat.users.readstate",
	"https://www.googleapis.com/auth/chat.users.spacesettings",
	"https://www.googleapis.com/auth/chat.delete",
}
