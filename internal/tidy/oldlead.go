package tidy

// oldlead.go is plain tidy's last section: what still runs under each superseded lead session's Claude
// process. The sessions come from the lead file (internal/leadfile), the processes from one ps read.
// OldLeads prints it; oldleadSessions is the rule, which signals nothing and prints nothing.

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// oldleadPsBound bounds the section's one ps read. A read cut at it lists nothing.
const oldleadPsBound = 10 * time.Second

// oldleadPsColumns are the ps columns oldleadParse reads.
const oldleadPsColumns = "pid=,ppid=,lstart=,command="

// oldleadStartWords is how many words lstart prints, after the pid and the ppid.
const oldleadStartWords = 5

// oldleadLayouts are the forms lstart takes: the month first (the C locale), or the day first (en_GB).
var oldleadLayouts = []string{"Mon Jan 2 15:04:05 2006", "Mon 2 Jan 15:04:05 2006"}

// oldleadSwarm is the name swarm.sh runs under, and oldleadShells are the shells that may be given it.
const oldleadSwarm = "swarm.sh"

var oldleadShells = []string{"bash", "sh", "zsh"}

// The kinds of process the section names, never by command line.
const (
	oldleadWait  = "wait --lead"
	oldleadWatch = "watch"
	oldleadMerge = "merge"
	oldleadOther = "other"
)

// Why a process under a root is kept.
const (
	oldleadKeepMerge = "a running merge"
	oldleadKeepOver  = "a merge runs under it"
	oldleadKeepOther = "not a wait --lead or watch"
	oldleadKeepStart = "its start is unknown or before the session's"
)

// Why nothing is listed under a session.
const (
	oldleadNoPid   = "its pid was not recorded, so nothing is listed"
	oldleadNoStart = "its recorded start could not be read, so nothing is listed"
	oldleadGone    = "its process is gone"
)

// Why a live root counts as shared.
const (
	oldleadLeadUnknown = "where the current lead runs was not recorded"
	oldleadLeadGone    = "the current lead's recorded process is gone, so where it runs now is unknown"
	oldleadLeadPid     = "the current lead has the same pid"
	oldleadLeadTree    = "the current lead runs under it or over it"
	oldleadOtherRow    = "another session was recorded with the same pid"
	oldleadOtherClaude = "another claude runs under it"
	oldleadNoClaude    = "it is not a claude process"
)

// The section's lines.
const (
	oldleadHead   = "superseded leads' processes (listed only: tidy stops none):\n"
	oldleadNoFile = "superseded leads: the lead file could not be read, so none of their processes are listed\n"
	oldleadNoPs   = "superseded leads: ps could not be read, so none of their processes are listed\n"
)

// oldleadProc is one line of ps. start is the zero time, before any process's, when it could not be parsed.
type oldleadProc struct {
	pid, ppid int
	start     time.Time
	command   string
}

// oldleadListed is one process under a root: a target, or kept and why. kind is what it runs, or, for
// a process in a target's or a merge's subtree, what that one runs. A target's why is "" until
// oldstop.go puts what it did with the target there.
type oldleadListed struct {
	oldleadProc
	kind   string
	target bool
	why    string
}

// oldleadSession is what the rule says of one superseded session: its root's pid (0 when not recorded),
// and either why nothing is listed under it, with shared set when the root is shared, or every process
// under it, children first.
type oldleadSession struct {
	id     string
	root   int
	why    string
	shared bool
	procs  []oldleadListed
}

// OldLeads prints the section to d.Out: each superseded session in the lead file with the processes
// under its root, or why none are listed. Sessions whose process is gone are only counted. With no
// superseded session it reads no ps and prints nothing. A lead file or a ps that cannot be read is one
// line. It prints pids, session ids (which leadfile.ValidID holds to letters, digits and dashes) and
// this file's own words, never a command line.
func OldLeads(d Deps) {
	rows, err := leadfile.File{Store: d.Store, Path: leadfile.Path(d.Project)}.Read()
	if err != nil {
		tidySay(d.Out, oldleadNoFile)
		return
	}
	if len(oldleadRoots(rows)) == 0 {
		return
	}
	ps, err := d.ProcessesWide(oldleadPsColumns, oldleadPsBound)
	procs := oldleadParse(ps)
	if err != nil || len(procs) == 0 {
		tidySay(d.Out, oldleadNoPs)
		return
	}
	tidySay(d.Out, oldleadHead+oldleadText(oldleadSessions(rows, procs)))
}

// oldleadText is the sessions' lines, those whose process is gone as one count at the end.
func oldleadText(sessions []oldleadSession) string {
	var b strings.Builder
	gone := 0
	for _, s := range sessions {
		if s.why == oldleadGone {
			gone++
			continue
		}
		b.WriteString(s.text())
	}
	if gone > 0 {
		b.WriteString("  sessions whose process is gone: " + strconv.Itoa(gone) + "\n")
	}
	return b.String()
}

// text is the session's lines.
func (s oldleadSession) text() string {
	head := "  session " + s.id
	if s.root != 0 {
		head += ", pid " + strconv.Itoa(s.root)
	}
	switch {
	case s.shared:
		return head + ": shared, so nothing under it is listed (" + s.why + ")\n"
	case s.why != "":
		return head + ": " + s.why + "\n"
	case len(s.procs) == 0:
		return head + ": nothing runs under it\n"
	}
	var b strings.Builder
	b.WriteString(head + ":\n")
	for _, p := range s.procs {
		line := "    keep    "
		if p.target {
			line = "    target  "
		}
		line += strconv.Itoa(p.pid) + "  " + p.kind
		if p.why != "" {
			line += "  " + p.why
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// oldleadRoots is the last row of each superseded session, in the order the sessions first appear.
func oldleadRoots(rows []leadfile.Row) []leadfile.Row {
	state := leadfile.Replay(rows)
	at := map[string]int{}
	var out []leadfile.Row
	for _, r := range rows {
		if _, gone := state.Superseded(r.Session); !gone {
			continue
		}
		i, seen := at[r.Session]
		if !seen {
			at[r.Session] = len(out)
			out = append(out, r)
			continue
		}
		out[i] = r
	}
	return out
}

// oldleadSessions is the rule: for each superseded session in rows, the processes under its root and
// which of them are targets, a `wait --lead` or watch of its own with everything under it. The root,
// a merge, everything under a merge and everything over one are never targets, and a session with no
// recorded root, a root that is gone and a shared root (table.shared) have none.
func oldleadSessions(rows []leadfile.Row, procs []oldleadProc) []oldleadSession {
	t := oldleadTabled(procs)
	var out []oldleadSession
	for _, r := range oldleadRoots(rows) {
		s := oldleadSession{id: r.Session}
		start, ok := oldleadStart(r.Start)
		switch {
		case r.Pid == 0 || r.Start == leadfile.NoStart:
			s.why = oldleadNoPid
		case !ok:
			s.root, s.why = r.Pid, oldleadNoStart
		case !t.runs(r.Pid, start):
			s.root, s.why = r.Pid, oldleadGone
		default:
			s.root = r.Pid
			if s.why = t.shared(rows, r); s.why != "" {
				s.shared = true
			} else {
				s.procs = t.under(r.Pid)
			}
		}
		out = append(out, s)
	}
	return out
}

// oldleadTable is ps's lines by pid, and each pid's children in ps's order.
type oldleadTable struct {
	procs map[int]oldleadProc
	kids  map[int][]int
}

// oldleadTabled is the table of ps's lines.
func oldleadTabled(procs []oldleadProc) oldleadTable {
	t := oldleadTable{procs: map[int]oldleadProc{}, kids: map[int][]int{}}
	for _, p := range procs {
		t.procs[p.pid] = p
		t.kids[p.ppid] = append(t.kids[p.ppid], p.pid)
	}
	return t
}

// runs reports whether the process that started at start, a time oldleadStart read, still runs as pid.
func (t oldleadTable) runs(pid int, start time.Time) bool {
	p, ok := t.procs[pid]
	return ok && p.start.Equal(start)
}

// tree is pid and every process under it, children first and each once, as internal/codexreview's Tree.
func (t oldleadTable) tree(pid int) []int {
	var out []int
	seen := map[int]bool{}
	var walk func(int)
	walk = func(p int) {
		if seen[p] {
			return
		}
		seen[p] = true
		for _, k := range t.kids[p] {
			walk(k)
		}
		out = append(out, p)
	}
	walk(pid)
	return out
}

// shared is why the live root of row r may serve a session other than r's, "" when nothing says it
// does. It fails closed: a current lead whose process is not known, or no longer runs, shares every
// root, as a resumed lead's row names its old process until its next swarm.sh lead adds the new one.
func (t oldleadTable) shared(rows []leadfile.Row, r leadfile.Row) string {
	lead := leadfile.Replay(rows).LeadRow
	leadStart, ok := oldleadStart(lead.Start)
	tree := t.tree(r.Pid)
	switch {
	case lead.Pid == 0 || !ok:
		return oldleadLeadUnknown
	case lead.Pid == r.Pid:
		return oldleadLeadPid
	case oldleadNamed(rows, r):
		return oldleadOtherRow
	case !t.runs(lead.Pid, leadStart):
		return oldleadLeadGone
	case slices.Contains(tree, lead.Pid) || slices.Contains(t.tree(lead.Pid), r.Pid):
		return oldleadLeadTree
	case !oldleadClaude(t.procs[r.Pid].command):
		return oldleadNoClaude
	case slices.ContainsFunc(tree[:len(tree)-1], func(p int) bool { return oldleadClaude(t.procs[p].command) }):
		return oldleadOtherClaude
	}
	return ""
}

// oldleadNamed reports whether a row of another session names r's process: r's pid, with r's start or
// with one that cannot be read, which may be the same.
func oldleadNamed(rows []leadfile.Row, r leadfile.Row) bool {
	start, _ := oldleadStart(r.Start)
	return slices.ContainsFunc(rows, func(o leadfile.Row) bool {
		if o.Session == r.Session || o.Pid != r.Pid {
			return false
		}
		got, ok := oldleadStart(o.Start)
		return !ok || got.Equal(start)
	})
}

// under is every process under root, children first, each a target or kept.
func (t oldleadTable) under(root int) []oldleadListed {
	tree := t.tree(root)
	tree = tree[:len(tree)-1] // the root itself is last
	over := map[int]bool{}    // a merge, or a process with one under it
	for _, pid := range tree {
		p := t.procs[pid]
		if over[pid] || oldleadKind(p.command) == oldleadMerge {
			over[pid], over[p.ppid] = true, true
		}
	}
	got := map[int]oldleadListed{}
	for _, pid := range slices.Backward(tree) { // parents first
		p := t.procs[pid]
		up := got[p.ppid]
		l := oldleadListed{oldleadProc: p, kind: oldleadKind(p.command)}
		switch {
		case l.kind == oldleadMerge || up.kind == oldleadMerge:
			l.kind, l.why = oldleadMerge, oldleadKeepMerge
		case l.kind == oldleadOther && !up.target:
			l.why = oldleadKeepOther
		case over[pid]:
			l.why = oldleadKeepOver
		case p.start.Before(t.procs[root].start): // so is a start ps gave in no known form, the zero time
			l.why = oldleadKeepStart
		default:
			l.target = true
			if l.kind == oldleadOther {
				l.kind = up.kind
			}
		}
		got[pid] = l
	}
	out := make([]oldleadListed, len(tree))
	for i, pid := range tree {
		out[i] = got[pid]
	}
	return out
}

// oldleadParse is ps's lines of oldleadPsColumns. A line with no whole-number pid and ppid, or too few
// words, is skipped.
func oldleadParse(ps string) []oldleadProc {
	var out []oldleadProc
	for line := range strings.SplitSeq(ps, "\n") {
		f := strings.Fields(line)
		if len(f) < 2+oldleadStartWords {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		if err != nil || err2 != nil || pid <= 0 || ppid < 0 {
			continue
		}
		f = f[2:]
		start, _ := oldleadStart(strings.Join(f[:oldleadStartWords], " "))
		out = append(out, oldleadProc{pid, ppid, start, strings.Join(f[oldleadStartWords:], " ")})
	}
	return out
}

// oldleadStart is lstart's text as a time, in no zone of its own, and whether it could be parsed. The
// lead file's rows hold the same text, so two starts are one when their times are.
func oldleadStart(s string) (time.Time, bool) {
	s = strings.Join(strings.Fields(s), " ")
	for _, layout := range oldleadLayouts {
		if at, err := time.Parse(layout, s); err == nil {
			return at, true
		}
	}
	return time.Time{}, false
}

// oldleadKind is what a command line runs. A merge is swarm.sh then merge anywhere in it, as a match too
// many only keeps a process. A wait --lead or watch, which makes a target, is one only where swarm.sh is
// the program, or the script a shell was given: so a grep for one, a prompt that quotes one and a
// `zsh -c` that starts one are other.
func oldleadKind(command string) string {
	w := strings.Fields(command)
	for i := 0; i+1 < len(w); i++ {
		if tidyBase(w[i]) == oldleadSwarm && w[i+1] == "merge" {
			return oldleadMerge
		}
	}
	if len(w) > 0 && slices.Contains(oldleadShells, tidyBase(w[0])) {
		w = w[1:]
	}
	switch {
	case len(w) < 2 || tidyBase(w[0]) != oldleadSwarm:
		return oldleadOther
	case w[1] == "watch":
		return oldleadWatch
	case w[1] == "wait" && len(w) > 2 && w[2] == "--lead":
		return oldleadWait
	}
	return oldleadOther
}

// oldleadClaude reports whether a command line is a claude's: argv[0]'s base name is claude, or it runs
// the npm package, or its binary is inside a Claude.app folder, in any case (the desktop app's own CLI
// is in claude.app, on a path with a space). The binary is the text before the first option or
// absolute-path argument, as ps does not mark where argv[0] ends.
func oldleadClaude(command string) bool {
	first, _, _ := strings.Cut(command, " ")
	bin, _, _ := strings.Cut(command, " -")
	bin, _, _ = strings.Cut(bin, " /")
	return tidyBase(first) == "claude" ||
		strings.Contains(command, "@anthropic-ai/claude-code") ||
		strings.Contains(command, "claude-code/cli.js") ||
		strings.Contains(strings.ToLower(bin), "/claude.app/")
}
