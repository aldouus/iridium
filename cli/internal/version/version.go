package version

import "fmt"

// Stamped via -ldflags at release time. Dev / go run builds keep these defaults.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// Info is the identity of this binary.
type Info struct {
	Version string
	Commit  string
	Date    string
}

func Current() Info {
	return Info{Version: version, Commit: commit, Date: date}
}

func (i Info) String() string {
	return fmt.Sprintf("iridium %s\ncommit: %s\nbuilt: %s", i.Version, i.Commit, i.Date)
}
