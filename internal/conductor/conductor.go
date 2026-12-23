// Package conductor is bash's conductor_name and conduct_epic (bin/lib/build.sh): a conductor's agent
// name, and the epic a conductor's agent name is for.
package conductor

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/review"
)

const (
	// Backlog is the epic name that stands for the backlog: its conductor and the epic Epic gives it.
	Backlog = "backlog"
	// prefix starts every conductor's name and brief: conduct-<epic>.
	prefix = "conduct-"
	// nameMax is bash's AGENT_NAME_MAX, the length agent_name cuts a name to.
	nameMax = 32
	// briefsDir is where conduct's start (internal/conduct's Start) writes each conductor's brief, under the project's .swarm.
	briefsDir = "briefs"
	// briefGlob and briefExt are the briefs' file names: conduct-<epic>.md.
	briefGlob = prefix + "*.md"
	briefExt  = ".md"
	// epicsDir is the board's epics folder, and readme its README, which `board epics` leaves out.
	epicsDir = "epics"
	readme   = "README.md"
)

// Name is conductor_name <epic>|backlog for the project at project: the backlog's
// (drive.BacklogConductor), or conduct-<epic> cut as agent_name cuts it (next.FrontConductor).
func Name(project, epic string) string {
	if epic == Backlog {
		return drive.BacklogConductor(project)
	}
	return next.FrontConductor(epic)
}

// Epic is conduct_epic <name>: the epic the conductor named name (maybe cut at 32 characters) is for,
// in the project at project with its board at board. It is Backlog for the backlog conductor's name,
// even with no brief; else the epic of the newest brief (.swarm/briefs/conduct-<epic>.md, by mtime,
// a tie by file name) whose conductor's name it is, as two long epics can share a cut name; else the
// one board epic whose conductor's name it is (review.NameSlug); else the name less conduct-.
// A folder that cannot be read counts as empty.
func Epic(st iface.Store, project, board, name string) string {
	want := agentnames.Cut(name, nameMax)
	if want == Name(project, Backlog) {
		return Backlog
	}
	for _, e := range briefEpics(st, project) {
		if Name(project, e) == want {
			return e
		}
	}
	if e, ok := review.NameSlug(want, prefix, boardEpics(st, board)); ok {
		return e
	}
	return strings.TrimPrefix(want, prefix)
}

// briefEpics is the epic of each conductor's brief, newest first, as `ls -t` lists them.
func briefEpics(st iface.Store, project string) []string {
	found, _ := st.Glob(filepath.Join(project, ".swarm", briefsDir), briefGlob)
	times := make(map[string]time.Time, len(found))
	var files []string
	for _, f := range found {
		if info, err := st.Stat(f); err == nil { // one gone since the glob, ls leaves out too
			files = append(files, f)
			times[f] = info.ModTime()
		}
	}
	sort.SliceStable(files, func(i, j int) bool { return times[files[i]].After(times[files[j]]) })
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, strings.TrimPrefix(strings.TrimSuffix(filepath.Base(f), briefExt), prefix))
	}
	return out
}

// boardEpics is the slug of each epic file on the board, as `board epics` lists them, its README aside.
func boardEpics(st iface.Store, board string) []string {
	if board == "" {
		return nil
	}
	files, _ := st.Glob(filepath.Join(board, epicsDir), "*"+briefExt)
	var out []string
	for _, f := range files {
		if base := filepath.Base(f); base != readme {
			out = append(out, strings.TrimSuffix(base, briefExt))
		}
	}
	return out
}
