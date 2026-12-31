package leadstart

// fixrun.go is main_red_fix (bin/lib/lifecycle.sh), rule for rule: for each base head the last heads
// pass read red (LEAD_BASES) that no live main-red names, it starts `swarm.sh _fix-main <name> <base>
// <sha>` (cmd/swarm/fix_main.go), which writes the head's fix-main story, and keeps each head's runs in
// LEAD_FIXES for the main-red: lines.
//
// <name> is the board's name for the repo (LEAD_REPOS, `.` for the project's own). The run is detached
// in a session of its own, pinned to the project (SWARM_PROJECT), its log reads cut to FixLogSeconds
// (SWARM_FIX_MAIN_LOG_SECONDS), its output appended to fix-main-<short sha>.log beside LEAD_FIXES.
// None starts while a run for that head is alive, while the process list shows a `swarm.sh merge` of a
// PR in that repo, while the process list cannot be read, or while the run has not named the repo. A
// run that is gone with the red still not logged failed, and a later poll starts the next, up to
// FixTries a head; one alive past FixSeconds gets TERM to its group on every poll while it lives, and
// its log one stop line. A run whose log ends `stale: `, `rerun: ` or `not required: ` counts as none, and
// one that ends `absent: ` counts; a stale, rerun (state stale too) or absent head waits until LEAD_BASES
// is newer than its log, and a not required head starts no run again (state skip).

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The bash's settings for the runs (bin/lib/lifecycle.sh).
const (
	FixTries      = 2   // LEAD_FIX_TRIES: runs a red head gets before its main-red: line names the lead's check
	FixSeconds    = 600 // LEAD_FIX_SECONDS: how long a run may live before it is stopped
	FixLogSeconds = 60  // LEAD_FIX_LOG_SECONDS: the run's SWARM_FIX_MAIN_LOG_SECONDS
)

// The states a LEAD_FIXES row holds.
const (
	fixrunWait   = "wait"
	fixrunRun    = "run"
	fixrunStale  = "stale"
	fixrunSkip   = "skip"
	fixrunAbsent = "absent"
	fixrunFailed = "failed"
)

const (
	fixrunColumns  = "pid=,command="       // the process list's columns, as ps -o takes them
	fixrunFixMain  = "swarm.sh _fix-main " // a live run's command line holds it
	fixrunMerge    = "swarm.sh merge"      // a live merge's command line holds it
	fixrunPRs      = "https://github.com/" // a PR URL starts with it, then <nwo>/pull/
	fixrunRed      = "red"                 // a LEAD_BASES row's verdict for a red head
	fixrunNoPid    = "-"                   // a row's pid before any run
	fixrunShortLen = 7                     // the short sha in the log's name
	fixrunUTC      = "2006-01-02T15:04:05Z"
	fixrunWords    = 5 // a LEAD_BASES row's words: <nwo> <base> <sha> <verdict> <at>
	fixrunPrior    = 8 // a LEAD_FIXES row's words
)

// fixrunSHA is a whole commit sha, the one form a head is started for.
var fixrunSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// FixStart is one detached start: Argv run with Env added to the run's environment, stdin on
// /dev/null, stdout and stderr appended to Log, in a session of its own.
type FixStart struct {
	Argv []string
	Env  []string
	Log  string
}

// FixRun is one poll's main_red_fix.
type FixRun struct {
	Store   iface.Store
	LeadDir string // .swarm/lead: LEAD_BASES, LEAD_FIXES and the runs' logs
	Project string // PROJECT_DIR, the run's SWARM_PROJECT
	Home    string // SWARM_HOME, whose bin/swarm.sh the run starts
	Repos   string // LEAD_REPOS: `<name> <owner/repo>` lines (prqueue's Memory.Repos)
	Now     time.Time
	// KeyReds is internal/fixmain's Reds.KeyReds; it is called with live. One that fails names no red.
	KeyReds func(key string, live bool) ([]string, error)
	// Processes is `ps -A -ww -o <columns>`'s stdout.
	Processes func(columns string) (string, error)
	// SignalGroup is iface.Procs' SignalGroup.
	SignalGroup func(pgid int, sig iface.ProcSignal) error
	// Start starts a detached run and gives its pid, which is its group's too.
	Start func(FixStart) (int, error)
}

// fixrunRow is one LEAD_FIXES row.
type fixrunRow struct {
	nwo, base, sha, at string
	runs               int
	pid                string
	started            int64
	state              string
}

func (r fixrunRow) String() string {
	return fmt.Sprintf("%s %s %s %s %d %s %d %s", r.nwo, r.base, r.sha, r.at, r.runs, r.pid, r.started, r.state)
}

// fixrunPoll is one poll's state: LEAD_FIXES as it was, and the one process read.
type fixrunPoll struct {
	FixRun
	old  string
	read bool
	ps   string
	psOK bool
}

func (f FixRun) fixrunPath(name string) string { return f.LeadDir + "/" + name }

// Run is one poll. With no LEAD_BASES rows it removes LEAD_FIXES. Otherwise it writes LEAD_FIXES afresh,
// through a .new file renamed over it, one row a red head; when the .new file cannot be made it does
// nothing at all. Every other failure is the bash's: a write that fails is dropped.
// The caller runs one poll at a time, as wait --lead's one loop runs main_red_fix: two at once share
// the .new file and may each start a run for one head. Processes and Start carry their own bounds.
func (f FixRun) Run() {
	bases, fixes := f.fixrunPath("bases"), f.fixrunPath("fixes")
	data, err := f.Store.ReadFile(bases)
	rows := strings.TrimRight(string(data), "\n")
	if err != nil || rows == "" {
		_ = f.Store.Remove(fixes)
		return
	}
	next := fixes + ".new"
	if f.Store.WriteFile(next, nil) != nil {
		return
	}
	old, _ := f.Store.ReadFile(fixes)
	p := &fixrunPoll{FixRun: f, old: string(old)}
	var out strings.Builder
	for line := range strings.SplitSeq(rows, "\n") {
		w := fixrunFields(line, fixrunWords)
		if w[3] != fixrunRed || !fixrunSHA.MatchString(w[2]) || f.fixrunLive(w[0]+" "+w[1], w[2]) {
			continue
		}
		out.WriteString(p.fixrunHead(w[0], w[1], w[2], w[4]).String() + "\n") // outcome-scan: ok LEAD_BASES, whose fifth word is the read's at
	}
	_ = f.Store.WriteFile(next, []byte(out.String()))
	_ = f.Store.Rename(next, fixes)
}

// fixrunLive is whether a live main-red of key names sha; a read that fails names none.
func (f FixRun) fixrunLive(key, sha string) bool {
	reds, err := f.KeyReds(key, true)
	return err == nil && slices.Contains(reds, sha)
}

// fixrunHead is the head's row for this poll, after any stop or start it makes.
func (p *fixrunPoll) fixrunHead(nwo, base, sha, at string) fixrunRow {
	r := p.fixrunPrior(nwo, base, sha, at)
	log := p.fixrunPath("fix-main-" + sha[:fixrunShortLen] + ".log")
	ps, ok := p.fixrunProcesses()
	switch {
	case ok && fixrunAlive(ps, r.pid, sha):
		r.state = fixrunRun
		if p.Now.Unix()-r.started >= FixSeconds {
			p.fixrunStop(r, log)
		}
	case ok && r.state == fixrunRun:
		p.fixrunGone(&r, log)
	}
	switch {
	case !ok || r.state == fixrunRun || r.state == fixrunSkip:
		// alive, red only on checks the base does not require, or what is alive is not known: the row stays
	case r.runs >= FixTries:
		r.state = fixrunFailed
	case (r.state == fixrunStale || r.state == fixrunAbsent) && !p.fixrunNewer(p.fixrunPath("bases"), log):
		// until a heads pass reads the base again
	default:
		p.fixrunStart(&r, ps, log)
	}
	return r
}

// fixrunPrior is the head's LEAD_FIXES row, as the bash's awk finds it, or a new head's.
func (p *fixrunPoll) fixrunPrior(nwo, base, sha, at string) fixrunRow {
	r := fixrunRow{nwo: nwo, base: base, sha: sha, at: at, pid: fixrunNoPid, state: fixrunWait}
	key := nwo + " " + base + " " + sha + " " + at
	for line := range strings.SplitSeq(p.old, "\n") {
		w := fixrunFields(line, fixrunPrior)
		if strings.Join(w[:4], " ") != key {
			continue
		}
		r.runs, _ = strconv.Atoi(w[4]) // outcome-scan: ok LEAD_FIXES, whose fifth word is the runs
		r.pid = w[5]
		r.started, _ = strconv.ParseInt(w[6], 10, 64)
		r.state = w[7]
		break
	}
	return r
}

// fixrunProcesses is the poll's one process read, made the first time a head needs it.
func (p *fixrunPoll) fixrunProcesses() (string, bool) {
	if !p.read {
		p.read = true
		out, err := p.Processes(fixrunColumns)
		p.ps, p.psOK = out, err == nil
	}
	return p.ps, p.psOK
}

// fixrunStop sends a run past its time TERM to its group, and logs the stop once.
func (p *fixrunPoll) fixrunStop(r fixrunRow, log string) {
	if pgid, err := strconv.Atoi(r.pid); err == nil {
		_ = p.SignalGroup(pgid, iface.ProcTerm)
	}
	line := fmt.Sprintf("wait --lead: stopped run %d of %d after %d s", r.runs, FixTries, FixSeconds)
	if p.fixrunLast(log) != line {
		_ = p.Store.AppendLine(log, line)
	}
}

// fixrunGone reads a run gone since the last poll from its log's last line.
func (p *fixrunPoll) fixrunGone(r *fixrunRow, log string) {
	last := p.fixrunLast(log)
	switch {
	case strings.HasPrefix(last, "stale: "), strings.HasPrefix(last, "rerun: "):
		r.runs, r.state = r.runs-1, fixrunStale
	case strings.HasPrefix(last, "not required: "):
		r.runs, r.state = r.runs-1, fixrunSkip
	case strings.HasPrefix(last, "absent: "):
		r.state = fixrunAbsent // counted: the log says which required check never ran
	default:
		r.state = fixrunWait
		_ = p.Store.AppendLine(log, fmt.Sprintf("wait --lead: run %d of %d ended with no main-red logged: it failed", r.runs, FixTries))
	}
}

// fixrunStart starts the head's next run, unless the repo has no name this run (the row keeps this
// poll's state) or a merge of one of its PRs runs (wait).
func (p *fixrunPoll) fixrunStart(r *fixrunRow, ps, log string) {
	name := fixrunName(p.Repos, r.nwo)
	if name == "" {
		return
	}
	if fixrunMerging(ps, r.nwo) {
		r.state = fixrunWait
		return
	}
	r.runs, r.started, r.state = r.runs+1, p.Now.Unix(), fixrunRun
	_ = p.Store.AppendLine(log, fmt.Sprintf("run %d of %d, %s: swarm.sh _fix-main %s %s %s",
		r.runs, FixTries, p.Now.UTC().Format(fixrunUTC), name, r.base, r.sha))
	pid, err := p.Start(FixStart{
		Argv: []string{"bash", p.Home + "/bin/swarm.sh", "_fix-main", name, r.base, r.sha},
		Env:  []string{"SWARM_PROJECT=" + p.Project, "SWARM_FIX_MAIN_LOG_SECONDS=" + strconv.Itoa(FixLogSeconds)},
		Log:  log,
	})
	if err != nil {
		// The bash's & never fails; here the next poll finds no run and counts this one failed.
		r.pid = fixrunNoPid
		_ = p.Store.AppendLine(log, fmt.Sprintf("wait --lead: run %d of %d did not start: %v", r.runs, FixTries, err))
		return
	}
	r.pid = strconv.Itoa(pid)
}

// fixrunNewer is test's `a -nt b`: a is there and b is not, or a's mtime is after b's, to the
// nanosecond as bash 5's test compares them (bash 3.2 compares whole seconds).
func (p *fixrunPoll) fixrunNewer(a, b string) bool {
	ai, err := p.Store.Stat(a)
	if err != nil {
		return false
	}
	bi, err := p.Store.Stat(b)
	return err != nil || ai.ModTime().After(bi.ModTime())
}

// fixrunLast is `tail -n 1`'s line of path, "" for a file that is not there.
func (p *fixrunPoll) fixrunLast(path string) string {
	data, err := p.Store.ReadFile(path)
	if err != nil {
		return ""
	}
	s := strings.TrimSuffix(string(data), "\n")
	return s[strings.LastIndexByte(s, '\n')+1:]
}

// fixrunAlive is whether a process-list line is pid, running `swarm.sh _fix-main ` for sha.
func fixrunAlive(ps, pid, sha string) bool {
	for line := range strings.SplitSeq(ps, "\n") {
		if fixrunFields(line, 1)[0] == pid && strings.Contains(line, fixrunFixMain) && strings.Contains(line, sha) {
			return true
		}
	}
	return false
}

// fixrunMerging is whether a process-list line runs `swarm.sh merge` with a word that starts, lowered,
// with the URL of a PR in nwo.
func fixrunMerging(ps, nwo string) bool {
	url := fixrunPRs + nwo + "/pull/"
	for line := range strings.SplitSeq(ps, "\n") {
		if !strings.Contains(line, fixrunMerge) {
			continue
		}
		for _, w := range fixrunFields(line, 0) {
			if strings.HasPrefix(strings.ToLower(w), url) {
				return true
			}
		}
	}
	return false
}

// fixrunName is the board's name for nwo in LEAD_REPOS: `.` when a row for it says so, else the first.
func fixrunName(repos, nwo string) string {
	name := ""
	for line := range strings.SplitSeq(repos, "\n") {
		w := fixrunFields(line, 2)
		if strings.ToLower(w[1]) == nwo && (name == "" || w[0] == ".") {
			name = w[0]
		}
	}
	return name
}

// fixrunFields is line's words split on spaces and tabs, as awk and read split them, with "" for each
// of the first n it lacks.
func fixrunFields(line string, n int) []string {
	w := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
	for len(w) < n {
		w = append(w, "")
	}
	return w
}
