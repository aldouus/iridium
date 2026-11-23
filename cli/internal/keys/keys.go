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
	GoCalendar    = "c"
	GoChat        = "k"
	FilterUnread  = "shift+u"
	FilterStarred = "shift+s"
	FilterImp     = "shift+i"
	FilterNoReply = "shift+r"
	Quit          = "ctrl+c"
	Send          = "ctrl+enter"
	SendDone      = "ctrl+shift+enter"
	SaveDraft     = "ctrl+s"
	Schedule      = "ctrl+shift+s"
	Snippet       = "ctrl+t"
	CycleFrom     = "ctrl+f"
	PasteImage    = "ctrl+v"
	DropAttach    = "ctrl+x"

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

func Normalize(s string) string {
	switch s {
	case "enter", "return":
		return Open
	case "escape":
		return Back
	case "ctrl+c":
		return Quit
	default:
		return s
	}
}
