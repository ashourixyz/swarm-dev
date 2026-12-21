package next

// conduct.go is which conductors run and the start of one for ready work: bin/lib/board.sh's
// running_conductors and conductor_stop, and bin/lib/merge.sh's group_conductor, conduct_ready,
// report_collected and conduct_stop. Nothing runs it yet: next and merge move onto it when next is
// switched to the binary. group_of stays bash, as only merge's notes use it.
//
// The start is ConductDeps.Start, which the wiring fills by running `swarm.sh conduct <epic|--backlog>`
// as a command, never a copy of start_conductor. That command logs its own conduct event when it is
// dispatched, so ConductReady writes no event: one event per start.
//
// The reads bash takes from across bin/lib (agent_field, stop_kind, conductor_name, conduct_epic,
// board_ready --started, one_off_started, merge_rule_stop and report_cuts) come in as ConductDeps'
// funcs, so this file waits on no port of them. A session's state and its expired login are
// internal/sessions' rules, over the files ConductDeps names.

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// ConductorStop's answers: why a working conductor stopped, or conductNoStop when it did not.
const (
	ConductAuth  = "auth"
	ConductModel = "model"
	ConductStuck = "stuck"

	conductNoStop = ""
)

// The words the conduct rules read and compare against.
const (
	conductPrefix     = "conduct-"   // a conductor's agent name starts with it
	conductRetired    = "-done"      // a retired agent's name ends with it, then any digits
	conductDigits     = "0123456789" // the digits a retired name may end in (-done2)
	conductBacklog    = "backlog"    // conductor_name's argument for the backlog's conductor
	conductBacklogArg = "--backlog"  // swarm.sh conduct's argument for it
	conductFixMain    = "fix-main-"  // a fix-main story's slug starts with it
	conductModelError = "model-error"
	conductPaneField  = "pane_id"
	conductClose      = "close"           // events.tsv's command for swarm.sh close
	conductCloseIdle  = "close-when-idle" // its command for the idle waiter's line
	conductClosedBy   = "closed "         // close-when-idle's outcome when it closed the agent
	conductOK         = "ok"
	conductNotStarted = "not started: " // a backlog report's line for a build that never began
	conductStoriesDir = "/stories"      // under the board, and under its state dir
	conductEpicsDir   = "/epics"
	conductMD         = ".md"
	conductTimeLayout = "2006-01-02T15:04:05Z" // date -u +%Y-%m-%dT%H:%M:%SZ
	conductEventCols  = 3                      // events.tsv's columns up to the target: time, command, target
)

// ConductDeps is what the conduct rules read. Store reads the reports, the board's folders, the
// board's state files (StateDir, bash's BOARD_STATE_DIR) and EventsLog (events.tsv). Project is
// PROJECT_DIR, where the reports are. Sessions reads AgentsLog (agents.tsv) and the session logs under
// its Projects. HerdrEnv is HERDR_ENV = 1, and Agent is a set SWARM_AGENT: the caller is an agent,
// with only its allowlisted env.
//
// The funcs are the reads bash makes across bin/lib, and the start:
//   - Agents is `herdr agent list`'s output, the one agent listing next reads; an error when herdr
//     cannot list its agents;
//   - OwnPanes is own_panes: the panes this project opened;
//   - ClaudeAgents is claude_agents: `claude agents --json`'s output, an error when the call failed;
//   - AgentField is `agent_field <name> <field>`: herdr's <field> for this project's agent <name>, ""
//     for none;
//   - NameHeld is `[[ -n "$(agent_field <name> agent_status any)" ]]`: an agent of any project holds
//     <name> (list_field gives unknown for a status herdr leaves out, so any agent of the name counts).
//     It is a yes or no, so the rules here never read herdr's status word;
//   - StopKind is `stop_kind <name> <pane>`: api-error or model-error when the agent's turn ended on
//     that line, else "";
//   - ConductorName is `conductor_name <epic>|backlog`, and ConductEpic is `conduct_epic <agent>`;
//   - BoardReady is `board_ready --started` (ReadyDeps.BoardReady with ReadyStarted);
//   - ReviewStories is HoldsDeps.ReviewStories: the stories in review that a review agent has still
//     to act on, as "<slug> <epic>" lines;
//   - OneOffStarted is `one_off_started <slug>`;
//   - MergeRuleStop is merge_rule_stop (allowrule.Reader.Stop): the line, and true, when no
//     conductor may start under merge = agent;
//   - Cuts is report_cuts (reportwindow.Window.Cuts): how many reads the report's deadline has cut;
//   - Start runs `swarm.sh conduct <arg>` and gives its exit code and its output, stdout and stderr
//     together.
type ConductDeps struct {
	Store     iface.Store
	Project   string
	Board     string
	StateDir  string
	EventsLog string
	AgentsLog string
	Sessions  sessions.Sessions
	HerdrEnv  bool
	Agent     bool

	Agents        func() (string, error)
	OwnPanes      func() []string
	ClaudeAgents  func() (string, error)
	AgentField    func(name, field string) string
	NameHeld      func(name string) bool
	StopKind      func(name, pane string) string
	ConductorName func(epic string) string
	ConductEpic   func(agent string) string
	BoardReady    func() ([]string, error)
	ReviewStories func() ([]string, error)
	OneOffStarted func(slug string) (bool, error)
	MergeRuleStop func() (string, bool)
	Cuts          func() (int, error)
	Start         func(arg string) (code int, output string)
}

// RunningConductors is running_conductors over listing, `herdr agent list`'s output: this project's
// conductors, a name each, in herdr's order. A conductor is an agent whose name starts conduct-, is
// not retired (renamed <name>-done, -done2 ...) and is in one of ownPanes' panes, as herdr lists every
// project's agents. A listing Python's program could not read through (no JSON, no result.agents
// list, an agent that is no object or whose name is set and no text) gives none, as its failure did.
// The names are split into lines and each line trimmed of spaces and tabs, as bash's read -r of the
// program's output takes them, and an empty line is dropped.
func RunningConductors(listing string, ownPanes func() []string) []string {
	agents, ok := conductAgentList(listing)
	if !ok {
		return nil
	}
	panes := ownPanes()
	var names []string
	for _, a := range agents {
		o, isObj := a.(pyjson.Object)
		if !isObj {
			return nil
		}
		n, has := o.Get("name")
		name, isText := n.(string)
		if has && !isText {
			return nil
		}
		if !strings.HasPrefix(name, conductPrefix) || strings.HasSuffix(strings.TrimRight(name, conductDigits), conductRetired) {
			continue
		}
		p, _ := o.Get(conductPaneField)
		if pane, isPane := p.(string); isPane && slices.Contains(panes, pane) {
			names = append(names, name)
		}
	}
	var out []string
	for _, l := range strings.Split(strings.Join(names, "\n"), "\n") {
		if l = strings.Trim(l, " \t"); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// conductAgentList is d['result']['agents'] of listing as Python reads it: false where the program
// fails. An empty object or text there gives an empty list, as Python iterates over nothing.
func conductAgentList(listing string) ([]any, bool) {
	v, err := pyjson.Decode([]byte(listing))
	if err != nil {
		return nil, false
	}
	d, ok := v.(pyjson.Object)
	if !ok {
		return nil, false
	}
	r, has := d.Get("result")
	res, isObj := r.(pyjson.Object)
	if !has || !isObj {
		return nil, false
	}
	a, has := res.Get("agents")
	if !has {
		return nil, false
	}
	switch list := a.(type) {
	case []any:
		return list, true
	case pyjson.Object:
		return nil, len(list) == 0
	case string:
		return nil, list == ""
	}
	return nil, false
}

// GroupConductor is `group_conductor <epic>`: the conductor of board_ready's epic column, - being the
// backlog's.
func (d ConductDeps) GroupConductor(epic string) string {
	if epic == readyNoEpic {
		return d.ConductorName(conductBacklog)
	}
	return d.ConductorName(epic)
}

// conductReport is `conductor_report <agent>`: where the conductor writes its report.
func (d ConductDeps) conductReport(agent string) string {
	return boardstate.ConductorReport(d.Project, d.ConductEpic, agent)
}

// ConductorStop is `conductor_stop <conductor>`: ConductAuth when it stopped on an expired login (as
// in wait, only an idle session, or one whose turn ended on an API error, is auth), ConductModel when
// its turn ended on a model error (StopKind's model-error, which wait never resumes), ConductStuck
// when it ended on any other API error, else "". The error is a session log LoginExpired could not
// read through, which reads as a login that did not expire, as the binary's exit does in bash.
func (d ConductDeps) ConductorStop(name string) (string, error) {
	k := d.StopKind(name, d.AgentField(name, conductPaneField))
	if k == "" && !d.conductIdle(name) {
		return conductStopOf(k), nil
	}
	expired, err := d.Sessions.LoginExpired(d.Sessions.SessionID(d.AgentsLog, name))
	if expired && err == nil {
		return ConductAuth, nil
	}
	return conductStopOf(k), err
}

// conductStopOf is conductor_stop's answer past the login: ConductModel, ConductStuck or none.
func conductStopOf(kind string) string {
	switch kind {
	case conductNoStop:
		return conductNoStop
	case conductModelError:
		return ConductModel
	}
	return ConductStuck
}

// conductIdle is `[[ "$(session_state <name>)" == idle ]]`: the agent has a Claude session recorded
// in AgentsLog, and ClaudeAgents' listing says it is idle. A failed listing reads as none, so the
// state is unknown.
func (d ConductDeps) conductIdle(name string) bool {
	sid := d.Sessions.SessionID(d.AgentsLog, name)
	if sid == "" {
		return false
	}
	listing, err := d.ClaudeAgents()
	if err != nil {
		listing = ""
	}
	st, ok := sessions.SessionState(sid, listing)
	return ok && st.Status == sessions.StateIdle
}

// ReportCollected is `report_collected <conductor> <report> [tried]`: the lead collected <report>.
// EventsLog has, at or after the report's time (its modification time in UTC, to the second), a row
// for <conductor> that is an ok close (swarm.sh close, collect's last step: close or close:<...>, its
// outcome ok without its key=value tail), or a close-when-idle row whose outcome starts "closed ",
// which internal/idleclose's waiter writes only once that close was tried. With tried, any close of <conductor>
// counts, a refused one too: collect ran its close, whatever the close said. A report or events log
// that cannot be read is not collected.
func (d ConductDeps) ReportCollected(name, report string, tried bool) bool {
	fi, err := d.Store.Stat(report)
	if err != nil {
		return false
	}
	t := fi.ModTime().UTC().Format(conductTimeLayout)
	data, err := d.Store.ReadFile(d.EventsLog)
	if err != nil {
		return false
	}
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		row := strings.Split(l, "\t")
		if len(row) < conductEventCols || row[2] != name || row[0] < t {
			continue
		}
		out := eventsoutcome.Outcome(row)
		if (row[1] == conductClose || strings.HasPrefix(row[1], conductClose+":")) && (tried || out == conductOK) {
			return true
		}
		if row[1] == conductCloseIdle && strings.HasPrefix(out, conductClosedBy) {
			return true
		}
	}
	return false
}

// ConductStop is `conduct_stop <epic> <slug>...`: why no conductor may start for these ready stories
// of <epic> (board_ready's column: - for the backlog) and its stories in review, and true. That is
// MergeRuleStop's line; or, as /swarm-dev:swarm's story and resume steps stop, the group's
// conductor's report is newer than every story and epic file and folder on the board, and than the
// state files of the group's epic and of each ready and review slug, so a new one would stop as the
// last did; or, for the backlog, the report lists one of
// the slugs whose build has started (OneOffStarted: its worktree is still there) under "not started:",
// a build that died. False when one may start. A board entry is newer as find -newer tells, to the
// nanosecond where the store gives it, and a state file as bash 3.2's -nt does, in whole seconds. The
// error is OneOffStarted's, which reads as not started.
func (d ConductDeps) ConductStop(epic string, slugs, review []string) (string, bool, error) {
	if line, stop := d.MergeRuleStop(); stop {
		return line, true, nil
	}
	report := d.conductReport(d.GroupConductor(epic))
	what := "conductor for epic " + epic
	if epic == readyNoEpic {
		what = "backlog conductor"
	}
	if !d.Store.IsFile(report) {
		return "", false, nil
	}
	if !d.conductNewer(epic, append(slices.Clone(slugs), review...), report) {
		return "no " + what + " started: no story or epic changed after " + report +
			", so a new one would stop as the last did; read it", true, nil
	}
	if epic != readyNoEpic {
		return "", false, nil
	}
	text, _ := d.Store.ReadFile(report)
	var errs []error
	for _, s := range slugs {
		started, err := d.OneOffStarted(s)
		errs = append(errs, err)
		if started && conductListsNotStarted(string(text), s) {
			return "no backlog conductor started: " + report + " lists " + s +
				" under not started: and its worktree is still there, so its build died; clear it first", true, errors.Join(errs...)
		}
	}
	return "", false, errors.Join(errs...)
}

// conductNewer is conduct_stop's test that something changed after report: an entry under the
// board's stories and epics folders, the folders among them, that is a folder or named *.md, newer
// than the report's time, its symlink followed (find -newer, which follows no symlink under the
// folders); or the state file of the group's epic (none for the backlog), or of one of slugs, newer
// than it in whole seconds (bash 3.2's -nt, which follows them). Never the state folders, whose time every state write moves (its
// lock), nor another group's items. A report whose time cannot be read (gone since the -f test) is
// newer than no board entry, as find then lists nothing, and older than every state file there, as
// -nt holds for a file against a missing one.
func (d ConductDeps) conductNewer(epic string, slugs []string, report string) bool {
	ri, riErr := d.Store.Stat(report)
	var at time.Time
	if riErr == nil {
		at = ri.ModTime()
		if d.conductNewerUnder(d.Board+conductStoriesDir, at) || d.conductNewerUnder(d.Board+conductEpicsDir, at) {
			return true
		}
	}
	states := make([]string, 0, len(slugs)+1)
	if epic != readyNoEpic {
		states = append(states, d.StateDir+conductEpicsDir+"/"+epic)
	}
	for _, s := range slugs {
		states = append(states, d.StateDir+conductStoriesDir+"/"+s)
	}
	for _, p := range states {
		// Whole seconds, as macOS's bash 3.2 compares -nt: a state write in the report's own second
		// is no change, so the stop holds. Linux's newer bash compares fractions, so the two bashes
		// differ; this keeps 3.2's answer, which swarm.sh is written for and testdata/conduct records,
		// and which errs toward the stop, whose line tells the lead to read the report.
		if fi, err := d.Store.Stat(p); err == nil && (riErr != nil || fi.ModTime().Unix() > at.Unix()) {
			return true
		}
	}
	return false
}

// conductNewerUnder is find <path> \( -name '*.md' -o -type d \) -newer <ref> listing something:
// path itself (a start point), then what is under it, each by its own time. A folder find cannot read
// is skipped, as find warns and goes on.
func (d ConductDeps) conductNewerUnder(path string, ref time.Time) bool {
	fi, err := d.Store.Lstat(path)
	if err != nil {
		return false
	}
	if (fi.IsDir() || strings.HasSuffix(path[strings.LastIndexByte(path, '/')+1:], conductMD)) && fi.ModTime().After(ref) {
		return true
	}
	if !fi.IsDir() {
		return false
	}
	entries, err := d.Store.ReadDir(path)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if d.conductNewerUnder(path+"/"+e.Name(), ref) {
			return true
		}
	}
	return false
}

// conductListsNotStarted is grep -qE "not started: <slug>([ (]|$)" over a report's text: a line
// with "not started: <slug>" followed by a space, a ( or the line's end.
func conductListsNotStarted(text, slug string) bool {
	want := conductNotStarted + slug
	for _, l := range strings.Split(text, "\n") {
		for i := strings.Index(l, want); i >= 0; {
			rest := l[i+len(want):]
			if rest == "" || rest[0] == ' ' || rest[0] == '(' {
				return true
			}
			j := strings.Index(l[i+1:], want)
			if j < 0 {
				break
			}
			i += 1 + j
		}
	}
	return false
}

// ConductReady is conduct_ready, and with say conduct_ready --say <groups>: it starts a conductor,
// through Start, for each group of buildable stories (BoardReady: an active epic's, or with no epic the
// backlog's), and each group with a story in review that a review agent has still to act on
// (ReviewStories), whose conductor (GroupConductor) is not in herdr, and gives its lines and false, or
// true when a start failed. A group in review needs a conductor too, as only a conductor starts the
// review agent its PR waits on.
//
// One still in its pane is skipped, and named when it has written its report: that report is the
// lead's to collect, and a start would delete it. So is one whose pane is gone (closed by hand, a herdr
// restart, a crash) with a report nobody collected (ReportCollected). One whose name another project's
// agent holds is skipped and named. fix-main stories are left out: every conductor builds one first,
// and next names it.
//
// Nothing starts while herdr cannot list its agents (Agents fails), since what runs is not known, nor
// while a working conductor (RunningConductors with no report) stopped on an expired login or an API
// error (ConductorStop), which would stop a new one too. No conductor starts for a group while
// ConductStop says why not (a why the group before gave is not said again), and none outside herdr:
// the line says what to run instead.
//
// It fails closed on a cut read: once Cuts moves from its count before the first read (or a count
// cannot be read), no conductor starts, and each it would have started is named with a line telling
// the lead to run next again. A cut read could hide a conductor stopped on an expired login or an API
// error.
//
// A start that works gives `started: <conductor> (swarm.sh conduct <arg>)`. One that fails gives a
// warning naming its exit code and its output's last line, as tail -1 reads it, and the run fails.
// Start's command logs its own conduct event, so ConductReady writes none.
//
// With say (_ready-tell's call; next's has none, so its lines stay as they are), it also says why it
// starts none where it would otherwise be silent: when no story is ready to build (or only fix-main
// ones, which next names) and none in review waits on a review agent, and for each of groups
// (board_ready's epic column) whose conductor runs already.
//
// The groups go in byte order, as sort -u does under LC_ALL=C. The error joins BoardReady's,
// ReviewStories', ConductorStop's and ConductStop's, each of which reads as bash reads a failed read;
// the lines stand beside it.
func (d ConductDeps) ConductReady(say bool, groups []string) ([]string, bool, error) {
	c := &conductRun{d: d}
	all, ready := c.boardReady()
	review, err := d.ReviewStories()
	c.note(err)
	c.review = review
	if len(ready) == 0 && len(review) == 0 {
		switch {
		case !say:
		case len(all) > 0:
			c.say("no conductor started: only fix-main stories are ready, and swarm.sh next names them first")
		default:
			c.say("no conductor started: no story is ready to build")
		}
		return c.done()
	}
	c.cuts, c.cutErr = d.Cuts()
	c.startGroups(say, groups, ready, conductUnion(conductGroups(ready), conductGroups(review)))
	return c.done()
}

// ConductReview is ConductReady for the groups in review alone (ReviewStories) whose conductor is not
// among RunningConductors: next's report runs it after a step that runs no ConductReady, so a group
// whose PRs wait on a review agent never waits with no conductor to start one. It reads nothing more
// and says nothing when every such group has its conductor, or when herdr cannot list its agents
// (the step has said what herdr does). Otherwise it starts, skips and names as ConductReady does.
func (d ConductDeps) ConductReview() ([]string, bool, error) {
	c := &conductRun{d: d}
	review, err := d.ReviewStories()
	c.note(err)
	c.review = review
	if len(review) == 0 {
		return c.done()
	}
	c.cuts, c.cutErr = d.Cuts()
	listing, err := d.Agents()
	if err != nil {
		return c.done()
	}
	running := RunningConductors(listing, d.OwnPanes)
	var gaps []string
	for _, e := range conductGroups(review) {
		if !slices.Contains(running, d.GroupConductor(e)) {
			gaps = append(gaps, e)
		}
	}
	if len(gaps) == 0 {
		return c.done()
	}
	_, ready := c.boardReady()
	c.startGroups(false, nil, ready, gaps)
	return c.done()
}

// startGroups is conduct_ready's start of each of todo's groups, with ready (board_ready's lines, no
// fix-main) for ConductStop's slugs, once herdr lists its agents and no working conductor stopped. A
// group with no ready story whose conductor runs is dropped first, unsaid, as nothing would start
// for it: so a board whose stories in review all have their conductors reads no conductor's stop.
func (c *conductRun) startGroups(say bool, groups, ready, todo []string) {
	d := c.d
	listing, err := d.Agents()
	if err != nil {
		c.say("warning: herdr cannot list its agents, so which conductors run is not known; none was started for ready work")
		return
	}
	running := RunningConductors(listing, d.OwnPanes)
	withReady := conductGroups(ready)
	todo = slices.DeleteFunc(slices.Clone(todo), func(e string) bool {
		return !slices.Contains(withReady, e) && slices.Contains(running, d.GroupConductor(e))
	})
	if len(todo) == 0 || c.stopped(running) {
		return
	}
	said := ""
	for _, e := range todo {
		name := d.GroupConductor(e)
		arg := e
		if e == readyNoEpic {
			arg = conductBacklogArg
		}
		if d.AgentField(name, conductPaneField) != "" {
			if report := d.conductReport(name); d.Store.IsFile(report) {
				c.say("no conductor started: " + name + " has reported; read " + report + " and relay it, then swarm.sh close " + name)
			} else if say && slices.Contains(groups, e) {
				c.say("no conductor started: " + name + " runs already")
			}
			continue
		}
		if d.NameHeld(name) {
			c.say("no conductor started: another project's agent holds the name " + name)
			continue
		}
		report := d.conductReport(name)
		if d.Store.IsFile(report) && !d.ReportCollected(name, report, false) {
			c.say("no conductor started: " + name + " is gone, and nobody collected " + report + "; read it, then delete it")
			continue
		}
		slugs := conductSlugs(ready, e)
		stop, held, err := d.ConductStop(e, slugs, conductSlugs(c.review, e))
		c.note(err)
		if held {
			// The merge rule's line is the same for every group: once is enough.
			if stop != said {
				c.say(stop)
			}
			said = stop
			continue
		}
		if !d.HerdrEnv {
			what := "its ready stories"
			if len(slugs) == 0 {
				what = "its stories in review"
			}
			c.say("no conductor: run swarm.sh conduct " + arg + " for " + what)
			continue
		}
		if now, err := d.Cuts(); c.cutErr != nil || err != nil || now != c.cuts {
			c.say("no conductor started: " + name + ": a read it needs was cut at the report's deadline; run swarm.sh next again")
			continue
		}
		c.start(name, arg)
	}
}

// boardReady is BoardReady's lines, its error noted: all of them, and those of no fix-main story.
func (c *conductRun) boardReady() (all, ready []string) {
	all, err := c.d.BoardReady()
	c.note(err)
	for _, l := range all {
		if f := strings.Fields(l); len(f) == 0 || !strings.HasPrefix(f[0], conductFixMain) {
			ready = append(ready, l)
		}
	}
	return all, ready
}

// conductRun is one ConductReady: its lines, whether a start failed, the errors it noted, and Cuts'
// count before its first read of herdr.
type conductRun struct {
	d      ConductDeps
	lines  []string
	failed bool
	errs   []error
	cuts   int
	cutErr error
	review []string // ReviewStories' lines
}

func (c *conductRun) say(line string) { c.lines = append(c.lines, line) }

func (c *conductRun) note(err error) {
	if err != nil {
		c.errs = append(c.errs, err)
	}
}

func (c *conductRun) done() ([]string, bool, error) { return c.lines, c.failed, errors.Join(c.errs...) }

// stopped is conduct_ready's look at the running conductors: true, with its line said, when one
// with no report stopped on an expired login, an API error or a model error.
func (c *conductRun) stopped(running []string) bool {
	for _, r := range running {
		if c.d.Store.IsFile(c.d.conductReport(r)) {
			continue
		}
		k, err := c.d.ConductorStop(r)
		c.note(err)
		switch k {
		case ConductAuth:
			c.say("no conductor started: " + r + " stopped on an expired login, which would stop a new one too")
		case ConductStuck:
			c.say("no conductor started: " + r + " stopped on an API error, which would stop a new one too")
		case ConductModel:
			c.say("no conductor started: " + r + " stopped on a model error, which would stop a new one too")
		default:
			continue
		}
		return true
	}
	return false
}

// start runs Start once for arg and says how it went. An agent (a conductor's own board merge) has
// only its allowlisted env, which may be why a start fails: the lead's next starts it then.
func (c *conductRun) start(name, arg string) {
	code, out := c.d.Start(arg)
	if code == 0 {
		c.say("started: " + name + " (swarm.sh conduct " + arg + ")")
		return
	}
	todo := "run it yourself"
	if c.d.Agent {
		todo = "the lead's swarm.sh next starts it"
	}
	c.say("warning: swarm.sh conduct " + arg + " failed (exit " + strconv.Itoa(code) + ": " + conductLastLine(out) + "); " + todo)
	c.failed = true
}

// conductLastLine is `$(tail -1 <file>)` of out: its last line, the empty one after a blank line
// too, without its newline.
func conductLastLine(out string) string {
	out = strings.TrimSuffix(out, "\n")
	return out[strings.LastIndexByte(out, '\n')+1:]
}

// conductGroups is `awk '{ print $2 }' | sort -u` over board_ready's lines, the empty one dropped:
// each epic column once, in byte order.
func conductGroups(ready []string) []string {
	var out []string
	for _, l := range ready {
		if f := strings.Fields(l); len(f) > 1 && !slices.Contains(out, f[1]) {
			out = append(out, f[1])
		}
	}
	slices.Sort(out)
	return out
}

// conductUnion is a and b's groups, each once, in byte order.
func conductUnion(a, b []string) []string {
	out := slices.Clone(a)
	for _, e := range b {
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	slices.Sort(out)
	return out
}

// conductSlugs is `awk -v e=<epic> '$2 == e { print $1 }'` over board_ready's lines: the group's
// slugs, in board order.
func conductSlugs(ready []string, epic string) []string {
	var out []string
	for _, l := range ready {
		if f := strings.Fields(l); len(f) > 1 && f[1] == epic {
			out = append(out, f[0])
		}
	}
	return out
}
