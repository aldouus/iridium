package version

import (
	"fmt"
	"runtime/debug"
)

const (
	defaultVersion = "dev"
	defaultCommit  = "none"
	defaultDate    = "unknown"
)

// Stamped via -ldflags at release time. Dev / go run builds keep these defaults
// until Current fills them from debug.ReadBuildInfo.
var (
	version = defaultVersion
	commit  = defaultCommit
	date    = defaultDate
)

// Info is the identity of this binary.
type Info struct {
	Version string
	Commit  string
	Date    string
}

func Current() Info {
	i := Info{Version: version, Commit: commit, Date: date}
	i.applyBuildInfo()
	return i
}

func (i Info) String() string {
	return fmt.Sprintf("iridium %s\ncommit: %s\nbuilt: %s", i.Version, i.Commit, i.Date)
}

func (i *Info) applyBuildInfo() {
	raw, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	st := buildStamp{info: raw}
	if i.Version == defaultVersion {
		if v := st.mainVersion(); v != "" {
			i.Version = v
		}
	}
	if i.Commit == defaultCommit {
		if rev := st.revision(); rev != "" {
			i.Commit = rev
		}
	}
	if i.Date == defaultDate {
		if t := st.time(); t != "" {
			i.Date = t
		}
	}
}

// buildStamp reads VCS identity out of a Go BuildInfo record.
type buildStamp struct {
	info *debug.BuildInfo
}

func (s buildStamp) mainVersion() string {
	if s.info == nil {
		return ""
	}
	v := s.info.Main.Version
	if v == "" || v == "(devel)" {
		return ""
	}
	return v
}

func (s buildStamp) revision() string {
	rev := s.setting("vcs.revision")
	if rev == "" {
		return ""
	}
	if s.setting("vcs.modified") == "true" {
		return rev + "-dirty"
	}
	return rev
}

func (s buildStamp) time() string {
	return s.setting("vcs.time")
}

func (s buildStamp) setting(key string) string {
	if s.info == nil {
		return ""
	}
	for _, x := range s.info.Settings {
		if x.Key == key {
			return x.Value
		}
	}
	return ""
}
