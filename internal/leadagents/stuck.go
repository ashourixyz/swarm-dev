package leadagents

// stuck.go is wait --lead's stuck: lines, ported from stuck_lines and stuck_seen in
// bin/lib/lifecycle.sh: a builder that sits idle on findings it was told, or on a conflict, while its
// PR's head stays the same. The _stuck-lines entry (cmd/swarm/lead_stuck.go) runs it, and the lead
// queue's _lead-queue runs that entry's wiring in-process; the bash is gone.

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// stuckReadWait is bash's STUCK_READ_WAIT: how long the claude agents read and each herdr process-info read
// may take.
const stuckReadWait = 10 * time.Second

// The words of the rows, the events and the line.
const (
	stuckPrefix      = "stuck: "
	stuckWord        = "stuck:"
	stuckNoPR        = "-" // a story_pr_rows URL for a repo the heads pass could not read; a conflict time for none
	stuckUnknown     = "UNKNOWN"
	stuckConflicting = "CONFLICTING"
	stuckKindConf    = "conflict"
	stuckKindFind    = "findings"
	stuckLineMid     = " pending "
	stuckLineTail    = " min), exit: swarm.sh tell "
	stuckLineExit    = " resume <file>"
	stuckBrief       = "herdr sent it the brief"
	stuckOK          = "ok"
	// The fold's keys: a findings tell to a target, a story's build start, an agent's start.
	stuckTold    = "T"
	stuckStarted = "S"
	stuckAgent   = "A"
	// The events the fold reads.
	stuckTell     = "tell"
	stuckTellFind = "tell:findings"
	stuckStory    = "story"
	stuckEscalate = "escalate"
	stuckAgentEv  = "agent"
	stuckDate     = "2006-01-02T15:04:05Z"
	stuckDateLen  = len(stuckDate)
)

// The builder states session_state and herdr give that stuckLines reads.
const (
	stuckIdle       = "idle"
	stuckHerdr      = "herdr"
	stuckHerdrIdle  = "herdr:idle"
	stuckHerdrDone  = "herdr:done"
	stuckNoState    = "unknown"
	stuckHerdrNoSt  = "herdr:unknown"
	stuckHerdrState = "herdr:"
)

// StuckDeps is what StuckLines reads.
type StuckDeps struct {
	Store     iface.Store
	EventsLog string // events.tsv
	LeadPRs   string // LEAD_PRS: the last heads pass's PR list; an empty or missing one means no line
	PRHeads   string // .swarm/lead/pr-heads (bash's LEAD_PR_HEADS): `<slug> <head> <first seen> <conflict first seen, or ->` per open story PR
	LeadSeen  string // LEAD_SEEN: the queue wait --lead's last poll read
	Now       int64  // the poll's time, epoch seconds
	Minutes   int    // the threshold, which the wiring reads from the environment (60 by default)
	PRsAt     int64  // LEAD_PRS_AT: the epoch second the run's last good heads pass started; 0 when none ran
	AgentsOK  bool   // LEAD_AGENTS_OK: the poll read herdr's agent list
	// Rows is story_pr_rows' lines: `<slug> <PR URL> <head> <mergeable> <checks> <opened> <kept>`, or
	// `<slug> -` for a story of a repo the heads pass could not read.
	Rows func() []string
	// ReviewPass is review_pass: whether a review passed slug's PR on head.
	ReviewPass func(slug, head string) bool
	// Name is no_agent_name: the agent name a builder of slug runs under.
	Name func(slug string) string
	// Pane is `list_field <name> pane_id` over the poll's list: the agent's pane, "" for none.
	Pane func(name string) string
	// ClaudeAgents is `claude agents --json`, cut off once bound passes; an error reads as no output.
	ClaudeAgents func(bound time.Duration) (string, error)
	// State is session_state: the builder's state from its session and the claude read, or "herdr"
	// when herdr's state is the one to read.
	State func(name, claude string) string
	// AgentStatus is the agent's state in the poll's herdr list (list_field <name> agent_status).
	AgentStatus func(name string) string
	// BgRunning is bg_running: whether the agent has a background task still running.
	BgRunning func(name string) bool
	// TestRun is stuck_test_run: whether a test suite runs under the pane's shell, with herdr's process
	// info read within bound; a read that fails or hangs sees no run.
	TestRun func(pane string, bound time.Duration) bool
}

// Stuck is what StuckLines gives: the lines, and the PR URLs they name for the PR lines to skip
// (STUCK_PRS), those of the lines kept from LEAD_SEEN included. Unsettled is stuckUnsettled's set over
// the pr-heads it wrote: the CONFLICTING PRs no earlier heads pass read, whose conflict: line the PR
// lines hold back.
type Stuck struct {
	Lines     []string
	PRs       []string
	Unsettled []string
}

// stuckRun is one poll's state: its deps, the fold of events.tsv, LEAD_SEEN's lines, the claude read
// once made, and what it gives.
type stuckRun struct {
	d      StuckDeps
	told   [][]string
	seen   []string
	claude string
	read   bool
	out    Stuck
}

// StuckLines gives one line for each open story PR whose builder sits idle on a pending item:
//
//	stuck: <slug> <PR URL> (<findings|conflict> pending <N> min), exit: swarm.sh tell <slug> resume <file>
//
// N is Minutes, never the minutes elapsed: LEAD_SEEN dedupes whole lines, so a count would wake the
// lead every poll. The item is a findings tell, newest at least N minutes ago, made since the build
// started and no older than when a poll first saw the head, on a head no review has passed; or a
// CONFLICTING mergeable first seen on this head at least N minutes ago. A conflict wins. The builder
// must be in the poll's herdr list, idle, with no background task and no test run: the cheap checks
// come first. A PR of a repo the heads pass could not read, a mergeable UNKNOWN on the same head, no
// herdr list and no state for the builder keep the stuck: line LEAD_SEEN has. It rewrites PRHeads
// with each open PR's head, first-seen time and conflict time, so a PR no longer open drops out.
// It names in Unsettled each CONFLICTING PR whose conflict was first seen at or after PRsAt.
// With no PR list it gives nothing and leaves PRHeads as it was.
func StuckLines(d StuckDeps) Stuck {
	if info, err := d.Store.Stat(d.LeadPRs); err != nil || info.Size() == 0 {
		return Stuck{}
	}
	r := &stuckRun{d: d, told: stuckFold(d.Store, d.EventsLog), seen: signLines(d.Store, d.LeadSeen)}
	old := signLines(d.Store, d.PRHeads)
	var rec strings.Builder
	rows := d.Rows()
	for _, row := range rows {
		f := stuckFields(row)
		if len(f) == 0 {
			continue
		}
		f = append(f, "", "", "", "")
		slug, url, head, mg := f[0], f[1], f[2], f[3]
		o := append(stuckOld(old, slug), "", "", "")
		oh, of, oc := o[0], o[1], o[2]
		if url == stuckNoPR {
			if oh != "" {
				rec.WriteString(slug + " " + oh + " " + of + " " + oc + "\n")
			}
			r.keep(slug, "")
			continue
		}
		first, conf := strconv.FormatInt(d.Now, 10), stuckNoPR
		if head == oh {
			first, conf = of, oc
			if conf == "" {
				conf = stuckNoPR
			}
		}
		if mg == stuckUnknown {
			rec.WriteString(slug + " " + head + " " + first + " " + conf + "\n")
			// A new head is no longer the one the line was about.
			if head == oh {
				r.keep(slug, url)
			}
			continue
		}
		if mg != stuckConflicting {
			conf = stuckNoPR
		} else if conf == stuckNoPR {
			conf = strconv.FormatInt(d.Now, 10)
		}
		rec.WriteString(slug + " " + head + " " + first + " " + conf + "\n")
		r.check(slug, url, head, first, conf)
	}
	if d.Store.MkdirAll(filepath.Dir(d.PRHeads)) == nil {
		_ = d.Store.WriteAtomic(d.PRHeads, []byte(rec.String()))
	}
	r.out.Unsettled = stuckUnsettled(strings.Split(rec.String(), "\n"), rows, d.PRsAt)
	return r.out
}

// check gives slug's line when its pending item has sat Minutes and its builder is idle and free.
func (r *stuckRun) check(slug, url, head, first, conf string) {
	d, due := r.d, int64(r.d.Minutes)*60
	kind, name := "", ""
	if conf != stuckNoPR && d.Now-stuckNum(conf) >= due {
		kind = stuckKindConf
	} else {
		// A tell before this build started reached an earlier builder.
		name = d.Name(slug)
		if st, ok := stuckTellAt(r.told, slug, name); ok && st >= stuckNum(first) && d.Now-st >= due {
			kind = stuckKindFind
		}
		// A review that passed on this head leaves the builder no findings to act on.
		if kind == stuckKindFind && d.ReviewPass(slug, head) {
			kind = ""
		}
	}
	if kind == "" {
		return
	}
	if !d.AgentsOK {
		r.keep(slug, url)
		return
	}
	if name == "" {
		name = d.Name(slug)
	}
	pane := d.Pane(name)
	if pane == "" {
		return
	}
	if !r.read {
		r.read = true
		if out, err := d.ClaudeAgents(stuckReadWait); err == nil {
			r.claude = strings.TrimRight(out, "\n")
		}
	}
	st := d.State(name, r.claude)
	if st == stuckHerdr {
		st = stuckHerdrState + d.AgentStatus(name)
	}
	switch st {
	case stuckIdle, stuckHerdrIdle, stuckHerdrDone:
	case stuckNoState, stuckHerdrNoSt:
		r.keep(slug, url)
		return
	default:
		return
	}
	if d.BgRunning(name) || d.TestRun(pane, stuckReadWait) {
		return
	}
	r.out.PRs = append(r.out.PRs, url)
	r.out.Lines = append(r.out.Lines, stuckPrefix+slug+" "+url+" ("+kind+stuckLineMid+strconv.Itoa(d.Minutes)+
		stuckLineTail+slug+stuckLineExit)
}

// keep is stuck_seen: LEAD_SEEN's stuck: lines for slug, and for url when it is not "", with their
// PR URLs, for a PR this poll cannot check.
func (r *stuckRun) keep(slug, url string) {
	for _, l := range r.seen {
		f := stuckFields(l)
		if len(f) < 2 || f[0] != stuckWord || f[1] != slug || (url != "" && (len(f) < 3 || f[2] != url)) {
			continue
		}
		u := strings.TrimPrefix(l, stuckPrefix+slug+" ")
		u, _, _ = strings.Cut(u, " ")
		r.out.PRs = append(r.out.PRs, u)
		r.out.Lines = append(r.out.Lines, l)
	}
}

// stuckOld is the fields after the slug of PRHeads' first row for slug, as awk prints $2, $3, $4 and
// read splits them: none when no row names it.
func stuckOld(old []string, slug string) []string {
	for _, l := range old {
		f := stuckFields(l)
		if len(f) > 0 && f[0] == slug {
			f = append(f[1:], "", "", "")
			return stuckFields(strings.Join(f[:3], " "))
		}
	}
	return nil
}

// stuckFold is the one read of events.tsv, as the bash's perl folds it: for each key, the epoch of
// its last row in the file, `<key> <epoch>` sorted by key and split as awk splits a line. The keys
// are `T <target>` for a findings tell (tell or tell:findings, whose outcome is ok or says herdr sent
// it the brief), `S <slug>` for an ok story or escalate start, `A <name>` for an ok agent start. The
// outcome is cut at its tail. A row whose time is no date skips; one whose date timegm rejects (a
// month 13, a 31 April) ends the read, as perl's die does, and so does a file it cannot read: no keys.
func stuckFold(store iface.Store, events string) [][]string {
	data, err := store.ReadFile(events)
	if err != nil {
		return nil
	}
	t := map[string]int64{}
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		row := strings.Split(l, "\t")
		e, ok, bad := stuckEpoch(row[0])
		if bad {
			return nil
		}
		if !ok {
			continue
		}
		o := eventsoutcome.Outcome(row)
		row = append(row, "", "")
		ev, target := row[1], row[2]
		switch {
		case (ev == stuckTell || ev == stuckTellFind) && (o == stuckOK || strings.Contains(o, stuckBrief)):
			t[stuckTold+" "+target] = e
		case strings.HasPrefix(o, stuckOK) && (ev == stuckStory || ev == stuckEscalate):
			t[stuckStarted+" "+target] = e
		case strings.HasPrefix(o, stuckOK) && ev == stuckAgentEv:
			t[stuckAgent+" "+target] = e
		}
	}
	keys := make([]string, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	fold := make([][]string, 0, len(keys))
	for _, k := range keys {
		fold = append(fold, stuckFields(k+" "+strconv.FormatInt(t[k], 10)))
	}
	return fold
}

// stuckEpoch reads an events.tsv time, YYYY-MM-DDTHH:MM:SSZ in ASCII digits, as timegm does: its
// epoch and true; false for a field of another form; and bad for a date timegm rejects.
func stuckEpoch(s string) (e int64, ok, bad bool) {
	if len(s) != stuckDateLen {
		return 0, false, false
	}
	for i := range len(s) {
		if want := stuckDate[i]; want >= '0' && want <= '9' {
			if s[i] < '0' || s[i] > '9' {
				return 0, false, false
			}
		} else if s[i] != want {
			return 0, false, false
		}
	}
	n := func(i, j int) int { v, _ := strconv.Atoi(s[i:j]); return v }
	y, mo, dd, h, mi, se := n(0, 4), n(5, 7), n(8, 10), n(11, 13), n(14, 16), n(17, 19)
	at := time.Date(y, time.Month(mo), dd, h, mi, se, 0, time.UTC)
	if mo < 1 || mo > 12 || h > 23 || mi > 59 || se > 59 || at.Day() != dd || at.Month() != time.Month(mo) {
		return 0, false, true
	}
	return at.Unix(), true, false
}

// stuckTellAt is the awk over the fold: slug's last findings tell, when there is one and it is no
// older than the newest start of slug's build or of name's agent. b starts unset, as awk's does.
func stuckTellAt(fold [][]string, slug, name string) (int64, bool) {
	t, b, hasB := "", "", false
	for _, f := range fold {
		f = append(f, "", "")
		switch {
		case f[0] == stuckTold && f[1] == slug:
			t = f[2]
		case (f[0] == stuckStarted && f[1] == slug) || (f[0] == stuckAgent && f[1] == name):
			if stuckAwkLess(b, hasB, f[2], true) {
				b, hasB = f[2], true
			}
		}
	}
	if t == "" || stuckAwkLess(t, true, b, hasB) {
		return 0, false
	}
	return stuckNum(t), true
}

// stuckAwkLess is awk's a < b, each value unset when its set is false: as numbers when both read as
// numbers, else as strings. An unset value is 0 as a number and "" as a string, so it reads as either.
func stuckAwkLess(a string, aSet bool, b string, bSet bool) bool {
	if (!aSet || stuckIsNum(a)) && (!bSet || stuckIsNum(b)) {
		// An unset value is "", which reads as 0.
		return stuckNum(a) < stuckNum(b)
	}
	return a < b
}

// stuckIsNum is whether awk reads a field as a number: an optional sign, then digits.
func stuckIsNum(s string) bool {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "-"), "+")
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// stuckNum is a field as bash's arithmetic reads a number: 0 for one that is empty or no number.
func stuckNum(s string) int64 {
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}

// stuckFields splits a line on blanks, as awk's default field split and read's default IFS do.
func stuckFields(l string) []string {
	return strings.FieldsFunc(l, func(r rune) bool { return r == ' ' || r == '\t' })
}
