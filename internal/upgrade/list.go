// Package upgrade holds the rules of swarm.sh upgrade (bin/lib/lifecycle.sh), moved to Go file by
// file. The upgrade entry (cmd/swarm/upgrade.go) wires them, and bin/ported/upgrade runs it.
//
// This file is the run's list of agents and its rereads: upgrade_want, upgrade_list, upgrade_open,
// upgrade_epic, upgrade_reviewer, upgrade_reread, upgrade_skip_gone, upgrade_will_move and
// upgrade_whats_new_once. What bash keeps in the run's folder comes in through ListRecord, and every
// read and every other part of the run through ListDeps' funcs, which cmd/swarm/upgrade.go fills.
package upgrade

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/agentslog"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/upgraderound"
)

// The marks list.go reads and makes in the run's record, as bash's files in UPGRADE_DIR are named:
// per agent name, done- (moved), left- (left on its old version), kept- (already on the version),
// closed- (skipped as closed), storygone- (skipped as its story left the board), hand- (paused for
// its handover) and gone- (a paused conductor that left herdr's list); and, with no name, the run's
// checked (the first read that worked, or failed, is past) and whatsnew (the what-changed block ran).
const (
	ListMarkDone      = "done"
	ListMarkLeft      = "left"
	ListMarkKept      = "kept"
	ListMarkClosed    = "closed"
	ListMarkStoryGone = "storygone"
	ListMarkHand      = "hand"
	ListMarkGone      = "gone"
	ListMarkChecked   = "checked"
	ListMarkWhatsNew  = "whatsnew"
)

// The other two marks of a conductor asked for its handover, which internal/upgradehand's AskHandovers
// keeps in the record beside its hand- file: asked- (how it was asked, prompt or note) and ready- (idle
// with its handover in, this round). The closed check's reopen drops all three.
const (
	ListMarkAsked = "asked"
	ListMarkReady = "ready"
)

// The values Epic and Reviewer keep in the record for the run, per agent name.
const (
	ListKeepEpic     = "epic"
	ListKeepReviewer = "reviewer"
)

// ListRecord is the run's record as list.go reads and marks it (upg-record-go's Record fills it). A
// run mark is a mark with an empty name.
type ListRecord interface {
	Marked(mark, name string) bool
	Mark(mark, name string)
	// Kept is the value Keep last kept under key for name, and whether one was.
	Kept(key, name string) (string, bool)
	Keep(key, name, value string)
	// Summary adds a line to what the run prints at its end.
	Summary(line string)
	// Left is upgrade_left: the run is done with name, left on its old version for why.
	Left(name, why string)
}

// ErrListCut is what ListDeps.ReadHerdr gives when its bound (UPGRADE_READ_MS) cut the read off.
var ErrListCut = errors.New("herdr agent list did not answer in time")

// ErrListStories is upgrade_reread's die when the round's table of the board's stories cannot be read.
var ErrListStories = errors.New("upgrade: the binary could not read the board's stories, so which story each agent builds is not known")

// ListDeps is what the list reads and calls. Out and Err take what bash printed on stdout and stderr.
type ListDeps struct {
	Record   ListRecord
	Out, Err io.Writer
	// Agents is agents.tsv's text, "" when it cannot be read.
	Agents func() string
	// ReadHerdr reads `herdr agent list` within ReadMs milliseconds, giving ErrListCut when cut off.
	ReadHerdr func() ([]byte, error)
	ReadMs    int
	// OwnPanes is own_panes: the panes recorded for this project. LeadPane is HERDR_PANE_ID.
	OwnPanes func() []string
	LeadPane string
	// Version is agent_version: the version name last started on, "unknown" when not known.
	Version func(name string) string
	// Stories is the round's table of the board's stories (upgraderound.Rows).
	Stories func() ([]upgraderound.Row, error)
	// Gone names the agents of list whose story or epic left the board (upgraderound's Board.Gone).
	Gone func(list []ListLine, rows []upgraderound.Row) ([]string, error)
	// ConductEpic is conduct_epic: the epic of the conductor called name.
	ConductEpic  func(name string) string
	BuilderRoles []string
	// SkipClosed is upgrade_skip_closed, the closed check, over the first read that worked; Reopen is
	// upgrade_reopen, on each later read (upg-closed-go's).
	SkipClosed func(want string, herdr []byte, list []ListLine)
	Reopen     func(list []ListLine)
	// Unpause removes a paused conductor's pause marker (upgrade_paused's file).
	Unpause func(name string)
	// WhatsNew is the _whats-new block from old to version for this plugin's repo, its last line end
	// cut, "" when the repo is unknown or the block cannot be made. ScarReview is _scar-review's
	// output over the block as printed, ending in a line end: its report, or "" for none.
	WhatsNew   func(old, version string) string
	ScarReview func(block string) string
}

// ListLine is one line of the run's list (upgrade_list): an agent's name, its pane, its role, and
// whether it is on a version older than the run's.
type ListLine struct {
	Name, Pane, Role string
	Old              bool
}

// The words upgrade_list's fourth field holds.
const (
	listOld = "old"
	listNew = "new"
)

// String is the line as upgrade_list prints it: its four fields, tab-separated.
func (l ListLine) String() string {
	v := listNew
	if l.Old {
		v = listOld
	}
	return l.Name + "\t" + l.Pane + "\t" + l.Role + "\t" + v
}

// List is the run's list and its rereads. Lines is bash's list file, Read whether it exists, Rows its
// stories file, and Herdr the round's read of herdr's list (UPGRADE_HERDR).
type List struct {
	ListDeps
	Lines []ListLine
	Read  bool
	Rows  []upgraderound.Row
	Herdr []byte
}

// The lines the rereads print and log.
const (
	listNotKnownSummary = "herdr's agent list could not be read before the first round, so the closed check did not run"
	listNotKnown        = "will move: not known, as herdr's agent list could not be read before the first round"
	listCut             = "herdr agent list did not answer within %s, so this read of it failed"
	listLeftPaused      = "it left herdr's agent list while paused for its handover"
	listLeftOld         = "it left herdr's agent list before it was moved"
	listGoneUnknown     = "swarm: the binary could not tell which agents' stories have left the board, so none is skipped for that"
	listSkipped         = "skipped (story gone): "
	listWillMove        = "will move:"
	listNone            = " none (no agent in its scope is on a version older than %s)"
)

// listClaude is the kind of a Claude Code agent's agents.tsv line, the only kind upgrade moves.
const listClaude = "claude"

// listNoEpic is what Epic gives an agent with no story.
const listNoEpic = "-"

// listReviewPrefix starts a review agent's slug: review-<slug>.
const listReviewPrefix = "review-"

// Want is upgrade_want <epic>|backlog: the agent names the run moves, space-separated with a space
// each side: epic's conductor, called conductor (conductor.Name's), and, for each of stories, the
// board's in its order, with that epic (backlog: none), its builder and review agent. It is "" for no
// epic: every agent.
func Want(epic, conductor string, stories []upgraderound.Story) string {
	if epic == "" {
		return ""
	}
	e := epic
	if e == upgraderound.BacklogEpic {
		e = ""
	}
	var b strings.Builder
	b.WriteString(" " + conductor + " ")
	for _, s := range stories {
		if s.Epic == e {
			b.WriteString(agentnames.Cut(s.Slug, report.AgentNameMax) + " " + agentnames.Cut(listReviewPrefix+s.Slug, report.AgentNameMax) + " ")
		}
	}
	return b.String()
}

// List is upgrade_list <want> <version> over herdr's list: each agent named in want (empty: any)
// whose newest 7-field agents.tsv line is a Claude one, that herdr holds in one of this project's
// panes, and not the lead's, in the order agents.tsv first names it; old unless on version.
func (l *List) List(want, version string, herdr []byte) []ListLine {
	at := listPanes(herdr, l.OwnPanes())
	var out []ListLine
	for _, r := range agentslog.Newest(l.Agents()) {
		if r.Kind != listClaude || (want != "" && !strings.Contains(want, " "+r.Name+" ")) {
			continue
		}
		pane := at[r.Name]
		if pane == "" || pane == l.LeadPane {
			continue
		}
		out = append(out, ListLine{Name: r.Name, Pane: pane, Role: r.Role, Old: l.Version(r.Name) != version})
	}
	return out
}

// listPanes is upgrade_list's python over herdr's list: the first pane in own of each agent with a
// name, by its name. A list Python could not loop over, or an agent that is no object, gives none.
func listPanes(herdr []byte, own []string) map[string]string {
	agents, err := panes.Agents(herdr)
	if err != nil {
		return nil
	}
	at := map[string]string{}
	for _, a := range agents {
		o, ok := a.(pyjson.Object)
		if !ok {
			return nil // .get on it raised, and Python printed nothing
		}
		name, _ := o.Get("name")
		if !panes.Truthy(name) {
			continue
		}
		pane, _ := o.Get("pane_id")
		p, ok := pane.(string)
		if !ok || !slices.Contains(own, p) {
			continue
		}
		if n := panes.Str(name); at[n] == "" {
			at[n] = p
		}
	}
	return at
}

// Open is upgrade_open: lines less the agents the run already moved, left, kept, skipped as closed,
// or skipped as their story left the board.
func (l *List) Open(lines []ListLine) []ListLine {
	var out []ListLine
	for _, x := range lines {
		if !l.listDoneWith(x.Name) {
			out = append(out, x)
		}
	}
	return out
}

// listDoneWith says whether the record holds any mark Open leaves name out for.
func (l *List) listDoneWith(name string) bool {
	for _, m := range []string{ListMarkDone, ListMarkLeft, ListMarkKept, ListMarkClosed, ListMarkStoryGone} {
		if l.Record.Marked(m, name) {
			return true
		}
	}
	return false
}

// Epic is upgrade_epic <name> <role>: the epic whose conductor name answers to, kept for the run: a
// conductor's own (ConductEpic), a builder's or review agent's story's from the round's table
// (backlog for none), - for one with no story.
func (l *List) Epic(name, role string) string {
	if e, ok := l.Record.Kept(ListKeepEpic, name); ok && e != "" {
		return e
	}
	e := listNoEpic
	if role == upgraderound.ConductRole {
		e = l.ConductEpic(name)
	} else if r, ok := l.listStory(name, true); ok {
		e = r.Epic
	}
	l.Record.Keep(ListKeepEpic, name, e)
	return e
}

// Reviewer is upgrade_reviewer <name> <role>: the review agent's name of the story whose builder is
// name, from the round's table, kept for the run; "" for an agent in no builder role or with no story.
func (l *List) Reviewer(name, role string) string {
	if !slices.Contains(l.BuilderRoles, role) {
		return ""
	}
	if r, ok := l.Record.Kept(ListKeepReviewer, name); ok {
		return r
	}
	r := ""
	if row, ok := l.listStory(name, false); ok {
		r = row.Review
	}
	l.Record.Keep(ListKeepReviewer, name, r)
	return r
}

// listStory is upgrade_stories' first row: the first of the round's table whose builder is name, or
// with either whose builder or review agent is.
func (l *List) listStory(name string, either bool) (upgraderound.Row, bool) {
	for _, r := range l.Rows {
		if r.Builder == name || (either && r.Review == name) {
			return r, true
		}
	}
	return upgraderound.Row{}, false
}

// Reread is upgrade_reread <want> <version>: read herdr's list again, and the run's list from it.
// ok is false for a list that cannot be read, which on the first read says so once. The first read
// that works prints the `will move:` line and then runs the closed check; each later one reopens.
// An agent the last list held that still waited, and this one does not, is left. The error is
// ErrListStories, which upgrade dies with.
func (l *List) Reread(want, version string) (ok bool, err error) {
	if !l.listReadHerdr() {
		if !l.Record.Marked(ListMarkChecked, "") {
			l.Record.Mark(ListMarkChecked, "")
			l.Record.Summary(listNotKnownSummary)
			listPrint(l.Out, listNotKnown)
		}
		return false, nil
	}
	var prev []ListLine
	if l.Read {
		prev = l.Open(l.Lines)
	}
	// The table before the list, so no agent of the list is looked up in a table older than it.
	rows, err := l.Stories()
	if err != nil {
		return false, ErrListStories
	}
	l.Rows = rows
	l.Lines, l.Read = l.List(want, version, l.Herdr), true
	l.SkipGone() // before the `will move:` line, so it names no agent whose story is gone
	if l.Record.Marked(ListMarkChecked, "") {
		l.WhatsNewOnce(version)
		l.Reopen(l.Lines)
	} else {
		l.Record.Mark(ListMarkChecked, "")
		l.WillMove(version)
		l.SkipClosed(want, l.Herdr, l.Lines)
	}
	l.listLeaveGone(prev)
	return true, nil
}

// listLeaveGone leaves each agent of prev that still waited, on its old version or paused for its
// handover, and that the run's list no longer holds; a paused one's pause marker goes, and it is
// marked gone, so its builders no longer wait on it.
func (l *List) listLeaveGone(prev []ListLine) {
	for _, p := range prev {
		hand := l.Record.Marked(ListMarkHand, p.Name)
		if p.Name == "" || (!p.Old && !hand) || l.listHas(p.Name) {
			continue
		}
		if !hand {
			l.Record.Left(p.Name, listLeftOld)
			continue
		}
		l.Unpause(p.Name)
		l.Record.Mark(ListMarkGone, p.Name)
		l.Record.Left(p.Name, listLeftPaused)
	}
}

// listHas says whether the run's list has a line for name.
func (l *List) listHas(name string) bool {
	return slices.ContainsFunc(l.Lines, func(x ListLine) bool { return x.Name == name })
}

// listReadHerdr is upgrade_read_herdr: read herdr's list into Herdr, and say whether it is one whose
// result.agents Python's len counts. A read the bound cut says so; a failed one keeps no list.
func (l *List) listReadHerdr() bool {
	out, err := l.ReadHerdr()
	if err == nil && listCounts(out) {
		l.Herdr = out
		return true
	}
	if errors.Is(err, ErrListCut) {
		listPrint(l.Out, fmt.Sprintf(listCut, listReadSaid(l.ReadMs)))
	}
	l.Herdr = nil
	return false
}

// listCounts says whether len(d["result"]["agents"]) gives a count for list: an object whose result
// is an object with an agents list, object or string.
func listCounts(list []byte) bool {
	v, err := pyjson.Decode(list)
	if err != nil {
		return false
	}
	top, _ := v.(pyjson.Object)
	result, _ := top.Get("result")
	r, _ := result.(pyjson.Object)
	agents, ok := r.Get("agents")
	if !ok {
		return false
	}
	switch agents.(type) {
	case []any, pyjson.Object, string:
		return true
	}
	return false
}

// listPrint prints line on w: a line upgrade's log takes, whose write it never fails for.
func listPrint(w io.Writer, line string) { _, _ = io.WriteString(w, line+"\n") }

// listMsPerSecond turns ReadMs into seconds.
const listMsPerSecond = 1000

// listReadSaid is upgrade_read_said: ms as a line says it, 20s or 2.500s.
func listReadSaid(ms int) string {
	s := fmt.Sprintf("%d.%03d", ms/listMsPerSecond, ms%listMsPerSecond)
	return strings.TrimSuffix(s, ".000") + "s"
}

// SkipGone is upgrade_skip_gone: skip each agent of the run's list whose story or epic left the
// board (Gone), logging it once and marking it so Open leaves it out of every later read. One
// already paused for its handover is left to the round. A Gone that cannot answer skips none.
func (l *List) SkipGone() {
	names, err := l.Gone(l.Lines, l.Rows)
	if err != nil {
		listPrint(l.Err, listGoneUnknown)
		return
	}
	for _, n := range names {
		if n == "" || l.listSkipNot(n) {
			continue
		}
		l.Record.Mark(ListMarkStoryGone, n)
		listPrint(l.Out, listSkipped+n)
	}
}

// listSkipNot says whether SkipGone leaves name be: skipped already, moved, left, or paused.
func (l *List) listSkipNot(name string) bool {
	for _, m := range []string{ListMarkStoryGone, ListMarkDone, ListMarkLeft, ListMarkHand} {
		if l.Record.Marked(m, name) {
			return true
		}
	}
	return false
}

// WillMove is upgrade_will_move <version>: what changed (WhatsNewOnce), then the `will move:` line
// with the open agents of the run's list not on version, or none and why.
func (l *List) WillMove(version string) {
	l.WhatsNewOnce(version)
	names := l.listOldNames()
	if names == "" {
		names = fmt.Sprintf(listNone, version)
	}
	listPrint(l.Out, listWillMove+names)
}

// listOldNames is the open old agents of the run's list, each after a space.
func (l *List) listOldNames() string {
	var b strings.Builder
	for _, x := range l.Open(l.Lines) {
		if x.Old {
			b.WriteString(" " + x.Name)
		}
	}
	return b.String()
}

// WhatsNewOnce is upgrade_whats_new_once <version>: once a run, what changed since the oldest version
// among the open old agents of the run's list (upgrade_whats_new).
func (l *List) WhatsNewOnce(version string) {
	if l.Record.Marked(ListMarkWhatsNew, "") {
		return
	}
	l.Record.Mark(ListMarkWhatsNew, "")
	var names []string
	for _, x := range l.Open(l.Lines) {
		if x.Old {
			names = append(names, x.Name)
		}
	}
	l.listWhatsNew(names, version)
}

// listWhatsNew is upgrade_whats_new <names> <version>: when the oldest x.y.z version the agents in
// names run is older than version, the WhatsNew block and then ScarReview's report over it. It
// prints nothing when no agent is older or there is no block.
func (l *List) listWhatsNew(names []string, version string) {
	old := listOldest(l.listVersions(names, version))
	if old == "" || old == version {
		return
	}
	block := l.WhatsNew(old, version)
	if block == "" {
		return
	}
	listPrint(l.Out, block)
	_, _ = io.WriteString(l.Out, l.ScarReview(block+"\n"))
}

// listVersions is each line of the names' versions, then version, as bash's loop echoed them.
func (l *List) listVersions(names []string, version string) []string {
	var out []string
	for _, n := range names {
		out = append(out, strings.Split(l.Version(n), "\n")...)
	}
	return append(out, version)
}

// listOldest is the first of vs that grep -E '^[0-9]+[.][0-9]+[.][0-9]+$' keeps, as sort -t. -k1,1n
// -k2,2n -k3,3n puts them, a tie by the whole line; "" for none.
func listOldest(vs []string) string {
	old := ""
	for _, v := range vs {
		if listXYZ(v) != nil && (old == "" || listBefore(v, old)) {
			old = v
		}
	}
	return old
}

// listBefore says whether sort puts a before b: by each part's number, then by the bytes.
func listBefore(a, b string) bool {
	pa, pb := listXYZ(a), listXYZ(b)
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return a < b
}

// listXYZ is v's three numbers when v is x.y.z in digits, else nil.
func listXYZ(v string) []int {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return nil
	}
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			return nil
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}
