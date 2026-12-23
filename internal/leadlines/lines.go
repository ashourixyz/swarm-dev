// Package leadlines holds which of a wait --lead poll's lines print, and whether a poll reads the
// prompt lines at all: lead_wake's tail, lead_quiet, lead_line_slug, no_agent_name, line_holds,
// usage_warned and prompt_wanted (bin/lib/lifecycle.sh).
package leadlines

import (
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// linesKindEnd ends a line's kind: the text before it (lead_quiet's ${1%%: *}).
const linesKindEnd = ": "

// linesQuiet are the kinds of line (LEAD_QUIET) that another command already shows (status, next), so
// a first read with no seen file saves them without printing them.
var linesQuiet = []string{"held", "escalated", "kept", "merge", "idle"}

// The files Fold keeps in the lead's folder, .swarm/lead (LEAD_DIR).
const (
	linesSeen         = "/seen"          // the queue at the last read (LEAD_SEEN)
	linesTmp          = ".tmp"           // seen is written here first, then renamed over it
	linesUsagePending = "/usage-pending" // the usage estimate's time, which _usage-estimate writes
	linesUsageWarned  = "/usage-warned"  // the time of the estimate the last usage: line printed
)

// linesUsage starts the usage: line, which names no story.
const linesUsage = "usage: "

// linesWoken is the event Fold logs for each line it prints.
const linesWoken = "lead-woken"

// linesPlainName is an agent name as it is (no_agent_name's test).
var linesPlainName = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// Quiet is lead_quiet: whether line's kind, the text before its first ": ", is one of LEAD_QUIET's.
func Quiet(line string) bool {
	kind, _, _ := strings.Cut(line, linesKindEnd)
	return slices.Contains(linesQuiet, kind)
}

// Slug is lead_line_slug: the word a queue line names, after its first ": " (the whole line with
// none), up to a comma or a space.
func Slug(line string) string {
	if _, after, ok := strings.Cut(line, linesKindEnd); ok {
		line = after
	}
	if i := strings.IndexAny(line, ", "); i >= 0 {
		line = line[:i]
	}
	return line
}

// Name is no_agent_name: name as it is when it is already an agent name of at most limit bytes,
// else agentnames.Cut, bash's agent_name.
func Name(name string, limit int) string {
	if linesPlainName.MatchString(name) && len(name) <= limit {
		return name
	}
	return agentnames.Cut(name, limit)
}

// Deps is what Fold reads and writes through.
type Deps struct {
	Store  iface.Store
	Lead   string // the lead's folder, .swarm/lead (LEAD_DIR)
	Stdout io.Writer
	Events *events.Appender
	Now    func() time.Time
	// Merged is lead_merged: of slugs, those whose story merged.
	Merged func(slugs []string) []string
	// Holds is line_holds for this poll; Fold uses a copy, so its second read is made once a poll.
	Holds Holds
}

// Fold is lead_wake's tail (bin/lib/lifecycle.sh) over lines, the poll's queue: drop every line whose
// word (Slug) is a merged story's, never a usage: line; drop a line about to print that Holds does
// not keep; save the rest as seen through a temp file and a rename. A line is new when seen does not
// hold it, Holds keeps it, and, on a quiet first read, it is not Quiet: Fold prints each new line,
// marks the usage warning for a usage: line (usage_warned) and logs one lead-woken event for each,
// outcome `ok (<kind>)`. It is true when a line was new.
func Fold(d Deps, lines string, quiet bool) bool {
	now := linesUnmerged(d.Merged, strings.Split(lines, "\n"))
	seen := linesSeenSet(d.Store, d.Lead+linesSeen)
	holds := d.Holds
	var kept, fresh []string
	for _, line := range now {
		if line == "" {
			continue
		}
		if !seen[line] && !(quiet && Quiet(line)) {
			if !holds.Keep(line) {
				continue
			}
			fresh = append(fresh, line)
		}
		kept = append(kept, line)
	}
	tmp := d.Lead + linesSeen + linesTmp
	if d.Store.WriteFile(tmp, []byte(strings.Join(kept, "\n")+"\n")) == nil {
		_ = d.Store.Rename(tmp, d.Lead+linesSeen)
	}
	for _, line := range fresh {
		_, _ = io.WriteString(d.Stdout, line+"\n")
		if strings.HasPrefix(line, linesUsage) {
			linesWarned(d)
		}
		kind, _, _ := strings.Cut(line, linesKindEnd)
		_ = d.Events.Append(d.Now(), linesWoken, Slug(line), "ok ("+kind+")")
	}
	return len(fresh) > 0
}

// linesUnmerged is lines without those whose word is a merged story's; a usage: line always stays.
func linesUnmerged(merged func([]string) []string, lines []string) []string {
	var slugs []string
	for _, l := range lines {
		if !strings.HasPrefix(l, linesUsage) {
			slugs = append(slugs, Slug(l))
		}
	}
	gone := merged(slugs)
	if len(gone) == 0 {
		return lines
	}
	var kept []string
	for _, l := range lines {
		if strings.HasPrefix(l, linesUsage) || !slices.Contains(gone, Slug(l)) {
			kept = append(kept, l)
		}
	}
	return kept
}

// linesSeenSet is each line of the seen file at path; a file it cannot read holds none.
func linesSeenSet(st iface.Store, path string) map[string]bool {
	set := map[string]bool{}
	data, err := st.ReadFile(path)
	if err != nil {
		return set
	}
	for l := range strings.SplitSeq(string(data), "\n") {
		set[l] = true
	}
	return set
}

// linesWarned is usage_warned: usage-pending renamed to usage-warned, else the time now written there.
func linesWarned(d Deps) {
	if d.Store.Rename(d.Lead+linesUsagePending, d.Lead+linesUsageWarned) == nil {
		return
	}
	_ = d.Store.WriteFile(d.Lead+linesUsageWarned, []byte(strconv.FormatInt(d.Now().Unix(), 10)+"\n"))
}
