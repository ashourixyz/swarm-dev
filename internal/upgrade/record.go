package upgrade

// This file is the run's record and its tally: what bash keeps in the run's folder (UPGRADE_DIR), held
// in memory, and upgrade_moved, upgrade_left, upgrade_pending, upgrade_hint, upgrade_about,
// upgrade_tally, upgrade_rc and agent_version over it.

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The marks and kept values record.go names beside list.go's, as bash's files in UPGRADE_DIR are
// named. Per agent name: fresh- and freshrun- (its fresh start begun, and not yet finished), rheld-
// and mheld- (the review-agent hold and the merge that held it last round), busy- (busy when its
// restart came), closing- (its session gone by the idle check), hint- (how to resume it), unanswered-
// (when its state first read unknown, and how many reads since) and noanswer- (left for that). For
// the run: closed (the names skipped as closed, each after a space), list (the run's list was read),
// limit (the rounds reached their wait) and ended (the rounds ran to their end).
const (
	RecordMarkFresh      = "fresh"
	RecordMarkFreshRun   = "freshrun"
	RecordMarkRHeld      = "rheld"
	RecordMarkMHeld      = "mheld"
	RecordMarkBusy       = "busy"
	RecordMarkClosing    = "closing"
	RecordKeepHint       = "hint"
	RecordKeepUnanswered = "unanswered"
	RecordMarkNoAnswer   = "noanswer"
	RecordKeepClosed     = "closed"
	RecordMarkList       = "list"
	RecordMarkLimit      = "limit"
	RecordMarkEnded      = "ended"
)

// The label Tally gives a run that ran to its end, and the words it and Left print.
const (
	RecordDone        = "done"
	recordUnknown     = "unknown"
	recordFreshLine   = "%s: not moved, its fresh start did not finish: %s"
	recordKeptLine    = "%s: already on %s: %s"
	recordLeftLine    = "%s: left on %s: %s"
	recordMovedArrow  = " -> "
	recordMovedSaid   = " to "
	recordClosedLine  = "skipped (closed):"
	recordDoneLine    = "upgrade done: %d moved, %d left (exit %d)"
	recordStopLine    = "upgrade %s: %d moved, %d left (exit %d); not moved:%s"
	recordNoneLeft    = " none"
	recordNotKnown    = " not known, as herdr's agent list was never read"
	recordAboutLine   = "Builders restarted on swarm-dev %s:%s. Left on their old version:%s.%s"
	recordAboutClosed = " Skipped as closed:%s."
)

// RecordDeps is what the record reads. Project is the project's folder, for its conductors' names
// (conductor.Name); New is the run's version (UPGRADE_NEW); Out takes what bash printed on stdout;
// Version is agent_version (Version over the project's store).
type RecordDeps struct {
	Project string
	New     string
	Out     io.Writer
	Version func(name string) string
}

// recordKey is one of bash's files in the run's folder: <mark>-<name>, or <mark> for an empty name.
type recordKey struct{ mark, name string }

// Record is the run's record. A mark is a file with no text; a kept value is its text, which Kept
// gives without bash's cat dropping a line end, as Keep takes it with none.
type Record struct {
	RecordDeps
	files   map[recordKey]string
	summary strings.Builder
}

var _ ListRecord = (*Record)(nil)

// NewRecord is an empty run's record.
func NewRecord(d RecordDeps) *Record {
	return &Record{RecordDeps: d, files: map[recordKey]string{}}
}

// Marked says whether the record holds mark for name, a mark or a kept value.
func (r *Record) Marked(mark, name string) bool {
	_, ok := r.files[recordKey{mark, name}]
	return ok
}

// Mark makes mark for name, with no text, as `: >` does.
func (r *Record) Mark(mark, name string) { r.files[recordKey{mark, name}] = "" }

// Unmark drops mark for name, as rm -f does.
func (r *Record) Unmark(mark, name string) { delete(r.files, recordKey{mark, name}) }

// Kept is the value kept under key for name, and whether one was.
func (r *Record) Kept(key, name string) (string, bool) {
	v, ok := r.files[recordKey{key, name}]
	return v, ok
}

// Keep keeps value under key for name, in place of any it held.
func (r *Record) Keep(key, name, value string) { r.files[recordKey{key, name}] = value }

// Summary adds line to what the run prints at its end.
func (r *Record) Summary(line string) { r.summary.WriteString(line + "\n") }

// SummaryText is the summary's lines, each ending in a line end, as bash's summary file holds them.
func (r *Record) SummaryText() string { return r.summary.String() }

// Moved is upgrade_moved <name> <line>: the run moved name. Its line goes in the summary, and is
// printed at once as `moved: <line>`, its first ` -> ` written as ` to `.
func (r *Record) Moved(name, line string) {
	r.Mark(ListMarkDone, name)
	r.Summary(line)
	_, _ = io.WriteString(r.Out, "moved: "+strings.Replace(line, recordMovedArrow, recordMovedSaid, 1)+"\n")
}

// Left is upgrade_left <name> <why>: the run is done with name, left on its old version for why. One
// whose fresh start had not finished (its freshrun- mark) is left whatever version it is on, the mark
// cleared; else one already on the run's version is kept, which fails nothing.
func (r *Record) Left(name, why string) {
	if r.Marked(RecordMarkFreshRun, name) {
		r.Unmark(RecordMarkFreshRun, name)
		r.Mark(ListMarkLeft, name)
		r.Summary(fmt.Sprintf(recordFreshLine, name, why))
		return
	}
	v := r.Version(name)
	if v == r.New {
		r.Mark(ListMarkKept, name)
		r.Summary(fmt.Sprintf(recordKeptLine, name, r.New, why))
		return
	}
	r.Mark(ListMarkLeft, name)
	r.Summary(fmt.Sprintf(recordLeftLine, name, v, why))
}

// Pending is upgrade_pending <name>: the run has neither moved, left, kept nor skipped name, as closed
// or as its story left the board.
func (r *Record) Pending(name string) bool {
	for _, m := range []string{ListMarkDone, ListMarkLeft, ListMarkKept, ListMarkClosed, ListMarkStoryGone} {
		if r.Marked(m, name) {
			return false
		}
	}
	return true
}

// Hint is upgrade_hint <name>: `; <how to resume it>` while name's hint- value holds any text, else "".
func (r *Record) Hint(name string) string {
	h, _ := r.Kept(RecordKeepHint, name)
	if h == "" {
		return ""
	}
	return "; " + strings.TrimRight(h, "\n")
}

// About is upgrade_about <epic> <version>: the line that tells epic's conductor which of its builders
// (each agent whose kept epic is epic, but the conductor) the run moved, which it left and, when any,
// which it skipped as closed, each list in name order.
func (r *Record) About(epic, version string) string {
	c := conductor.Name(r.Project, epic)
	var moved, left, closed string
	for _, n := range r.recordNames(ListKeepEpic) {
		if e, _ := r.Kept(ListKeepEpic, n); n == c || strings.TrimRight(e, "\n") != epic {
			continue
		}
		moved += r.recordIf(ListMarkDone, n)
		left += r.recordIf(ListMarkLeft, n)
		closed += r.recordIf(ListMarkClosed, n)
	}
	if closed != "" {
		closed = fmt.Sprintf(recordAboutClosed, closed)
	}
	return fmt.Sprintf(recordAboutLine, version, recordOrNone(moved), recordOrNone(left), closed)
}

// recordIf is " <name>" when the record holds mark for name, else "".
func (r *Record) recordIf(mark, name string) string {
	if r.Marked(mark, name) {
		return " " + name
	}
	return ""
}

// recordOrNone is names, or " none" for none.
func recordOrNone(names string) string {
	if names == "" {
		return recordNoneLeft
	}
	return names
}

// recordNames is the names the record holds mark for, in the byte order bash's glob gives under
// LC_ALL=C.
func (r *Record) recordNames(mark string) []string {
	var out []string
	for k := range r.files {
		if k.mark == mark && k.name != "" {
			out = append(out, k.name)
		}
	}
	sort.Strings(out)
	return out
}

// Tally is upgrade_tally <label> <rc>: the `skipped (closed):` line when any was skipped as closed,
// then `upgrade done: <n> moved, <m> left (exit <rc>)`, n the summary's lines that hold ` -> `. Any
// other label (a stop) adds `; not moved:` and the names left, ` none` for none, or the not-known
// words when herdr's list was never read.
func (r *Record) Tally(label string, rc int) {
	if c, _ := r.Kept(RecordKeepClosed, ""); c != "" {
		_, _ = io.WriteString(r.Out, recordClosedLine+strings.TrimRight(c, "\n")+"\n")
	}
	moved := 0
	for l := range strings.SplitSeq(r.summary.String(), "\n") {
		if strings.Contains(l, recordMovedArrow) {
			moved++
		}
	}
	names := r.recordNames(ListMarkLeft)
	if label == RecordDone {
		_, _ = fmt.Fprintf(r.Out, recordDoneLine+"\n", moved, len(names), rc)
		return
	}
	unmoved := ""
	for _, n := range names {
		unmoved += " " + n
	}
	switch {
	case unmoved == "" && r.Marked(RecordMarkList, ""):
		unmoved = recordNoneLeft
	case unmoved == "":
		unmoved = recordNotKnown
	}
	_, _ = fmt.Fprintf(r.Out, recordStopLine+"\n", label, moved, len(names), rc, unmoved)
}

// Rc is upgrade_rc: the run's exit code, 1 when it left an agent on its old version or never read
// herdr's list, else 0.
func (r *Record) Rc() int {
	if !r.Marked(RecordMarkList, "") || len(r.recordNames(ListMarkLeft)) > 0 {
		return 1
	}
	return 0
}

// Version is agent_version <name>: the version the agent called name started on, the text of its file
// under dir (.swarm/versions) less its line ends, or unknown when that is missing, unread or empty.
func Version(st iface.Store, dir, name string) string {
	b, err := st.ReadFile(dir + "/" + name)
	if v := strings.TrimRight(string(b), "\n"); err == nil && v != "" {
		return v
	}
	return recordUnknown
}
