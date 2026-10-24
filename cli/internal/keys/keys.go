package keys

const (
	Command       = "ctrl+k"
	Open          = "enter"
	ReplyAll      = "enter"
	Reply         = "r"
	Forward       = "f"
	Done          = "e"
	NotDone       = "shift+e"
	Remind        = "h"
	Star          = "s"
	ReadUnread    = "u"
	Trash         = "#"
	Spam          = "!"
	Mute          = "shift+m"
	Unsubscribe   = "ctrl+u"
	Label         = "l"
	RemoveLabel   = "y"
	RemoveNext    = "["
	RemovePrev    = "]"
	RemoveAll     = "shift+y"
	Move          = "v"
	Compose       = "c"
	Undo          = "z"
	Search        = "/"
	Help          = "?"
	Back          = "esc"
	Select        = "x"
	SelectDown    = "shift+j"
	SelectUp      = "shift+k"
	SelectAll     = "ctrl+a"
	Next          = "j"
	Prev          = "k"
	NextSplit     = "tab"
	PrevSplit     = "shift+tab"
	Expand        = "o"
	ExpandAll     = "shift+o"
	NextMsg       = "n"
	PrevMsg       = "p"
	Go            = "g"
	GoInbox       = "i"
	GoOther       = "o"
	GoStarred     = "s"
	GoDrafts      = "d"
	GoSent        = "t"
	GoDone        = "e"
	GoReminders   = "h"
	GoMuted       = "m"
	GoAll         = "a"
	GoSpam        = "!"
	GoTrash       = "#"
	FilterUnread  = "shift+u"
	FilterStarred = "shift+s"
	FilterImp     = "shift+i"
	FilterNoReply = "shift+r"
	Quit          = "ctrl+c"
	Send          = "ctrl+enter"
	SendDone      = "ctrl+shift+enter"

	ScrollDown = "j"
	ScrollUp   = "k"
	PageDown   = "ctrl+f"
	PageUp     = "ctrl+b"
	HalfDown   = "ctrl+d"
	HalfUp     = "ctrl+u"
	Top        = "g"
	Bottom     = "G"
	SpaceDown  = " "
	SpaceUp    = "shift+space"
)

// shiftLetter maps a Bubble Tea v1 Shift+letter rune ("J") to the shift+letter
// binding. The raw "shift+j" string is still accepted when a host sends it.
var shiftLetter = map[string]string{
	"E": NotDone,
	"I": FilterImp,
	"J": SelectDown,
	"K": SelectUp,
	"M": Mute,
	"O": ExpandAll,
	"R": FilterNoReply,
	"S": FilterStarred,
	"U": FilterUnread,
	"Y": RemoveAll,
}

func Normalize(s string) string {
	switch s {
	case "enter", "return":
		return Open
	case "escape":
		return Back
	case "ctrl+c":
		return Quit
	}
	if k, ok := shiftLetter[s]; ok {
		return k
	}
	return s
}
