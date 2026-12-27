// This file holds close's lists and its tab closers: close_lists, the two
// reads conductor_busy makes over them, close_tabs, close_tab, live_agents, close_heads and
// close_stories. cmd/swarm/close_panes.go fills TabsDeps.

package closepanes

import (
	"context"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// The keys close_lists reads in herdr's pane and agent lists.
const (
	tabsKeyResult = "result"
	tabsKeyPanes  = "panes"
	tabsKeyPane   = "pane_id"
	tabsKeyTab    = "tab_id"
	tabsKeyName   = "name"
)

// The words close_lists and live_agents use.
const (
	tabsUnknown     = "unknown" // herdr's status for an agent that gives none
	tabsNone        = "-"       // close_lists' word for an agent's name, or a pane's tab, herdr gives none
	tabsHerdr       = "herdr"   // session_state's word when herdr answers for the agent
	tabsHerdrPrefix = "herdr:"  // live_agents' mark on a state herdr gave
	tabsConductor   = "conductor"
	tabsStoryPrefix = "story/"
	tabsStoryExt    = ".md"
	tabsRepoKey     = "repo"
)

// herdr's own words for an agent's status, as live_agents reads them.
const (
	tabsHerdrWorking = tabsHerdrPrefix + "working"
	tabsHerdrBlocked = tabsHerdrPrefix + "blocked"
	tabsHerdrIdle    = tabsHerdrPrefix + "idle"
	tabsHerdrDone    = tabsHerdrPrefix + "done"
	tabsHerdrUnknown = tabsHerdrPrefix + tabsUnknown
)

// The reasons live_agents keeps a tab for an agent, as close_tab prints them.
const (
	tabsWhyOwn      = "the pane running this command"
	tabsWhyNoList   = "herdr gave no agent list, so its state is unknown"
	tabsWhyStarting = "starting: no agent in it yet"
	tabsWhyNoStory  = "its story could not be found"
	tabsWhyWorking  = "working"
	tabsWhyWaiting  = "waiting"
	tabsWhyUnread   = "its state could not be read"
	tabsWhyState    = "state "
	tabsWhyPR       = "PR open"
	tabsWhyGh       = "gh could not list its PRs"
	tabsWhyGit      = "git could not read its repo's origin"
)

// The lines close_tabs and close_tab print, each with its own args.
const (
	tabsUnlistedLine = "kept tab %s: herdr could not list its workspace's tabs, so it was neither checked nor closed\n"
	tabsKeptLine     = "kept %s (%s) in tab %s: --all closes it too\n"
	tabsStrayLine    = "kept %s (%s) in tab %s: no tab record of this project has it, so it stays unrecorded\n"
	tabsNoCloseLine  = "swarm: could not close tab %s (%s): it is still open, and its record keeps it\n"
	tabsClosedLine   = "closed %s\n"
	tabsNoRepoLine   = "swarm: %s: %s, so no PR of its was looked for\n"
)

// The codes OpenHeads gives besides 0: close_heads' 1 and 2, and the Go's own 3.
const (
	OpenHeadsNoOrigin     = 1 // the repo has no origin, so it has no PR
	OpenHeadsUnread       = 2 // gh could not list the open PRs
	OpenHeadsOriginUnread = 3 // git could not start, failed or ran past its bound, so the origin is not known
)

// GitNoRemote is git remote get-url's exit for a remote the repo does not have (git 2.30 and later;
// an older git's 128 is also its exit for a repo it cannot read, so it reads as unread).
const GitNoRemote = 2

// tabsHeadsLimit is how many open PRs close_heads asks gh for.
// ponytail: 1000 open PRs per repo, as close_heads; page through gh api if a repo ever holds more.
const tabsHeadsLimit = "1000"

// close_heads ran git and gh with no bound; these are the bounds the Go gives them, as
// internal/merge's origin read and gh reads have. A read either bound cuts short keeps the tab.
const (
	tabsGitBound = 30 * time.Second
	tabsGhBound  = 60 * time.Second
)

// tabsAgentFields is how many tab-separated fields an agents.tsv line has.
const tabsAgentFields = 7

// tabsStartedField is the field of an agents.tsv line that names the agent.
const tabsStartedField = 2

// tabsPaneID is a tab record's pane id, as close_tab matches a line's first word.
var tabsPaneID = regexp.MustCompile(`^[A-Za-z0-9]+:[A-Za-z0-9]+$`)

// tabsRetired is a retired builder's name: retire_agent renames it <slug>-done, or -done<n>.
var tabsRetired = regexp.MustCompile(`-done[0-9]*$`)

// tabsSlug is a name live_agents looks for a story's PR under.
var tabsSlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// TabsDeps is what the tab closers read and run. The folders and Pane are the frame's, as bash holds
// them. The funcs are the rules of the stories building beside this one (close-records-go,
// close-fields-go, close-archive-go) and herdr's and Claude Code's reads, which the wiring fills.
type TabsDeps struct {
	Store iface.Store
	Repo  iface.Repo     // reads a story repo's origin, for OpenHeads
	Host  iface.CodeHost // lists that origin's open PRs, for OpenHeads
	// State is STATE_DIR, Board BOARD, Project PROJECT_DIR, ReposDir the repos_dir setting and
	// AgentsLog AGENTS_LOG.
	State, Board, Project, ReposDir, AgentsLog string
	// Pane is HERDR_PANE_ID: the pane running this command, "" outside herdr.
	Pane string
	// Conductors names the conductor of a tab whose record line says conductor (tab_conductor).
	Conductors agentnames.Conductors
	// Out and Err take what bash printed on stdout and on stderr.
	Out, Err io.Writer

	// PaneList, AgentList and ClaudeList run herdr pane list, herdr agent list and claude agents
	// --json, each giving what it printed, or an error when it failed.
	PaneList, AgentList, ClaudeList func() ([]byte, error)
	// TabIDs is tab_ids: the ids of the herdr tabs labelled as record is, or an error when herdr
	// could not list them.
	TabIDs func(record string) ([]string, error)
	// LabelRecord is label_record: record is label's own, or its numbered overflow's.
	LabelRecord func(record, label string) bool
	// RecordKept is record_kept: put pane, kept for its agent named name (agent, "" for none), in
	// record, false when it is no pane of this project's, which then stays unrecorded.
	RecordKept func(record, pane, name, agent string) bool
	// PaneClosed is pane_closed: log pane's pane-closed line under name, recorded being the name its
	// tab record held ("" for none).
	PaneClosed func(pane, name, recorded string)
	// Archive is archive_session: keep name's session log, never failing.
	Archive func(name string)
	// TabClose runs herdr tab close tab.
	TabClose func(tab string) iface.HerdrCall
}

// TabsPane is one line of close_lists' herdr panes: a pane and its tab, "-" for none.
type TabsPane struct{ Pane, Tab string }

// TabsAgent is one line of close_lists' herdr agents: its pane, its status (HerdrStatus) and its
// name, "-" for none. Each is a word of the line as awk splits it.
type TabsAgent struct {
	Pane, Status, Name string
	line               string // the whole line, which live_agents reads as bash's read does
}

// TabsLive is one agent LiveAgents keeps a tab for: its pane, the name close_tab prints, why it is
// kept, and its herdr name, "-" for none.
type TabsLive struct{ Pane, Name, Why, Agent string }

// tabsHeads is what close_heads read for one repo: its code and its open PRs' heads.
type tabsHeads struct {
	heads []string
	code  int
}

// Lists is close_lists: what one close reads of herdr, Claude Code, the tab records and agents.tsv,
// read once, when first asked for, and kept for the close, as CLOSE_READ and CLOSE_KEEP_READ keep
// them. A caller holds one value per close, so conductor_busy's Session and Herdr and the close's
// CloseTabs share one read. The open PRs (OpenHeads) and the records' full names (CutNames) are read
// when first asked for, and the lists' read starts them afresh.
type Lists struct {
	d         TabsDeps
	read      bool
	panes     []TabsPane
	agents    []TabsAgent
	agentsOK  bool
	claude    string
	records   string
	started   []string
	heads     map[string]tabsHeads
	names     []string
	namesRead bool
}

// NewLists is one close's Lists, reading nothing yet.
func NewLists(d TabsDeps) *Lists { return &Lists{d: d} }

// load reads the lists, once.
func (l *Lists) load() {
	if l.read {
		return
	}
	l.read = true
	l.panes = tabsPaneRows(l.d.PaneList)
	l.agents, l.agentsOK = tabsAgentRows(l.d.AgentList)
	if out, err := l.d.ClaudeList(); err == nil {
		l.claude = string(out)
	}
	l.records = tabsCat(l.d.Store, l.d.State)
	l.started = tabsStarted(l.d.Store, l.d.AgentsLog)
	l.heads, l.names, l.namesRead = nil, nil, false
}

// Panes is herdr's panes (CLOSE_PANES), none when herdr gave no list.
func (l *Lists) Panes() []TabsPane {
	l.load()
	return l.panes
}

// Agents is herdr's agents (CLOSE_AGENTS), and whether herdr gave an agent list (CLOSE_AGENTS_OK).
func (l *Lists) Agents() ([]TabsAgent, bool) {
	l.load()
	return l.agents, l.agentsOK
}

// Session is session_state's word for name over the lists' Claude Code read: busy, idle,
// waiting[: <what it waits for>], unknown or gone, or herdr when no session is recorded for name.
// A Claude Code read that failed is unknown.
func (l *Lists) Session(name string) string {
	l.load()
	st, ok := sessions.SessionState(sessions.Sessions{Store: l.d.Store}.SessionID(l.d.AgentsLog, name), l.claude)
	if !ok {
		return tabsHerdr
	}
	if st.Why != "" {
		return st.Status + ": " + st.Why
	}
	return st.Status
}

// Herdr is conductor_busy's read of herdr's status for name: the status of the first agent the lists
// hold under that name, "" for none, and whether herdr gave an agent list at all.
func (l *Lists) Herdr(name string) (status string, listed bool) {
	l.load()
	for _, a := range l.agents {
		if a.Name == name {
			return a.Status, l.agentsOK
		}
	}
	return "", l.agentsOK
}

// HerdrStatus is herdr's status for agent, an entry of its agent list: its agent_status as Python's
// str() gives it, or unknown when that is missing or falsy, as close_lists prints it. It is the one
// read of that key here, which internal/layers' agent status rule allows.
func HerdrStatus(agent pyjson.Object) string {
	if v, _ := agent.Get("agent_status"); panes.Truthy(v) {
		return panes.Str(v)
	}
	return tabsUnknown
}

// tabsPaneRows is close_lists' herdr panes: "<pane> <tab>" for each pane, the tab "-" for none, cut
// into awk's words. A list that fails, does not parse, or holds a pane with no pane_id gives none,
// as the inline program's failure left CLOSE_PANES empty.
func tabsPaneRows(list func() ([]byte, error)) []TabsPane {
	out, err := list()
	if err != nil {
		return nil
	}
	entries, ok := tabsPaneEntries(out)
	if !ok {
		return nil
	}
	lines := make([]string, 0, len(entries))
	for _, e := range entries {
		p, ok := e.(pyjson.Object)
		id, has := p.Get(tabsKeyPane)
		if !ok || !has {
			return nil
		}
		lines = append(lines, panes.Str(id)+" "+tabsOr(p, tabsKeyTab))
	}
	rows, ok := tabsAwk(lines, 2)
	if !ok {
		return nil
	}
	out2 := make([]TabsPane, 0, len(rows))
	for _, r := range rows {
		out2 = append(out2, TabsPane{Pane: r[0], Tab: r[1]})
	}
	return out2
}

// tabsAgentRows is close_lists' herdr agents: "<pane> <status> <name>" for each agent, the name "-"
// for none, cut into awk's words, and true. A list that fails, does not parse, or holds an agent with
// no pane_id gives none and false.
func tabsAgentRows(list func() ([]byte, error)) ([]TabsAgent, bool) {
	out, err := list()
	if err != nil {
		return nil, false
	}
	entries, err := panes.Agents(out)
	if err != nil {
		return nil, false
	}
	lines := make([]string, 0, len(entries))
	for _, e := range entries {
		a, ok := e.(pyjson.Object)
		id, has := a.Get(tabsKeyPane)
		if !ok || !has {
			return nil, false
		}
		lines = append(lines, panes.Str(id)+" "+HerdrStatus(a)+" "+tabsOr(a, tabsKeyName))
	}
	rows, ok := tabsAwk(lines, 3)
	if !ok {
		return nil, false
	}
	agents := make([]TabsAgent, 0, len(rows))
	for _, r := range rows {
		agents = append(agents, TabsAgent{Pane: r[0], Status: r[1], Name: r[2], line: r[3]})
	}
	return agents, true
}

// tabsPaneEntries is d['result']['panes'] of herdr's pane list as a Python loop over it sees it, and
// false where that raised: no JSON, no result object, no panes, or panes a non-empty object or string,
// whose loop gives keys or characters, which no subscript takes.
func tabsPaneEntries(list []byte) ([]any, bool) {
	v, err := pyjson.Decode(list)
	if err != nil {
		return nil, false
	}
	top, _ := v.(pyjson.Object)
	r, _ := top.Get(tabsKeyResult)
	result, ok := r.(pyjson.Object)
	if !ok {
		return nil, false
	}
	ps, ok := result.Get(tabsKeyPanes)
	if !ok {
		return nil, false
	}
	switch x := ps.(type) {
	case []any:
		return x, true
	case pyjson.Object:
		return nil, len(x) == 0
	case string:
		return nil, x == ""
	}
	return nil, false
}

// tabsOr is o.get(key) or '-', as Python's str() gives it.
func tabsOr(o pyjson.Object, key string) string {
	if v, _ := o.Get(key); panes.Truthy(v) {
		return panes.Str(v)
	}
	return tabsNone
}

// tabsAwk is the inline program's lines, as bash holds them, cut into n of awk's words each, then
// the line itself: false when Python's print refused text that is not UTF-8. None gives no row.
func tabsAwk(lines []string, n int) ([][]string, bool) {
	text := strings.TrimRight(strings.Join(lines, "\n"), "\n")
	if !utf8.ValidString(text) {
		return nil, false
	}
	if text == "" {
		return nil, true
	}
	var rows [][]string
	for line := range strings.SplitSeq(text, "\n") {
		row := make([]string, n+1)
		copy(row, tabsFields(line))
		row[n] = line
		rows = append(rows, row)
	}
	return rows, true
}

// tabsFields is line cut into awk's words: at runs of spaces and tabs, none at either end.
func tabsFields(line string) []string {
	return strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
}

// tabsRead is `read -r` of line into n variables with bash's default IFS: the first n-1 words, then
// the rest of the line, its blanks at either end dropped.
func tabsRead(line string, n int) []string {
	out := make([]string, n)
	rest := strings.Trim(line, " \t\n")
	for i := 0; i < n-1 && rest != ""; i++ {
		j := strings.IndexAny(rest, " \t\n")
		if j < 0 {
			out[i], rest = rest, ""
			break
		}
		out[i], rest = rest[:j], strings.TrimLeft(rest[j:], " \t\n")
	}
	out[n-1] = rest
	return out
}

// tabsCat is `cat "${STATE_DIR}"/*`: every file in dir, in name order, as one text. A folder, or a
// file it cannot read, adds nothing.
func tabsCat(st iface.Store, dir string) string {
	paths, err := st.Glob(dir, "*")
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, p := range paths {
		if data, err := st.ReadFile(p); err == nil {
			b.Write(data)
		}
	}
	return b.String()
}

// tabsStarted is CLOSE_STARTED: the name on each line of agents.tsv that has seven fields.
func tabsStarted(st iface.Store, log string) []string {
	data, err := st.ReadFile(log)
	if err != nil {
		return nil
	}
	var names []string
	for line := range strings.SplitSeq(string(data), "\n") {
		if f := strings.Split(line, "\t"); len(f) == tabsAgentFields {
			names = append(names, f[tabsStartedField])
		}
	}
	return names
}

// tabsFileLines is the lines `while read` takes from path: each one a newline ends, so a last line
// with none is left out. A file it cannot read gives none.
func tabsFileLines(st iface.Store, path string) []string {
	data, err := st.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := strings.Split(string(data), "\n")
	return lines[:len(lines)-1]
}

// tabsFirst is the first of names that is not empty, as ${a:-${b:-c}} gives it.
func tabsFirst(names ...string) string {
	for _, n := range names {
		if n != "" {
			return n
		}
	}
	return ""
}

// CloseTabs is close_tabs: close every tab this project opened under label and its numbered overflow
// (LabelRecord), each by CloseTab, pane's agent aside from the check, every agent with all. Every
// tab, with its herdr ids (TabIDs), is listed before any is kept or closed: keeping one can move a
// later one's last line out of its record, which then goes, and that tab is visited all the same. A
// tab whose ids herdr could not list is kept and said, and the rest go on.
func (l *Lists) CloseTabs(label, pane string, all bool) {
	type tab struct {
		record string
		ids    []string
	}
	var tabs []tab
	for _, rec := range l.tabsRecords(label) {
		if !l.d.Store.IsFile(rec) || !l.d.LabelRecord(rec, label) {
			continue
		}
		ids, err := l.d.TabIDs(rec)
		if err != nil {
			_, _ = fmt.Fprintf(l.d.Out, tabsUnlistedLine, path.Base(rec))
			continue
		}
		tabs = append(tabs, tab{rec, ids})
	}
	for _, t := range tabs {
		l.CloseTab(t.record, t.ids, pane, all)
	}
}

// tabsRecords is "${STATE_DIR}/<label>" and then each "${STATE_DIR}/<label>"-* in name order.
func (l *Lists) tabsRecords(label string) []string {
	recs := []string{l.d.State + "/" + label}
	paths, _ := l.d.Store.Glob(l.d.State, "*")
	for _, p := range paths {
		if strings.HasPrefix(path.Base(p), label+"-") {
			recs = append(recs, p)
		}
	}
	return recs
}

// CloseTab is close_tab: close record's herdr tabs (ids) and the record, archiving the session of
// each agent in it first. herdr's tab close asks nothing, so without all a tab that holds a live
// agent besides pane's (LiveAgents) is kept: each such agent is printed as kept and, when it is this
// project's, joins the tab's record (RecordKept), so a later close --all, and tidy, still find the
// tab once the panes recorded there close; one that is not is said to stay unrecorded. With no tab of
// that label, nothing is closed and the record goes. A tab herdr could not close keeps its record, and
// that is said. Once its tabs closed, each pane the record holds gets its pane-closed line
// (PaneClosed), a conductor line under its conductor's name (tab_conductor).
func (l *Lists) CloseTab(record string, ids []string, pane string, all bool) {
	label := path.Base(record)
	if !all && len(ids) > 0 {
		if live := l.LiveAgents(ids, record, pane); len(live) > 0 {
			l.tabsKept(record, label, live)
			return
		}
	}
	var lines []string
	if l.d.Store.IsFile(record) {
		lines = tabsFileLines(l.d.Store, record)
	}
	for _, line := range lines {
		if n := tabsRead(line, 2)[1]; n != "" {
			l.d.Archive(n)
		}
	}
	for _, t := range ids {
		// Checked: a tab still open keeps its record, so close and tidy find it again.
		if call := l.d.TabClose(t); call.Err != nil {
			_, _ = fmt.Fprintf(l.d.Err, tabsNoCloseLine, label, t)
			return
		}
	}
	if len(ids) > 0 {
		l.tabsPanesClosed(label, lines)
	}
	_ = l.d.Store.Remove(record)
	_, _ = fmt.Fprintf(l.d.Out, tabsClosedLine, label)
}

// tabsKept prints each agent close_tab keeps record's tab for, and puts it in the record when it is
// this project's (RecordKept).
func (l *Lists) tabsKept(record, label string, live []TabsLive) {
	for _, k := range live {
		line := tabsStrayLine
		if l.d.RecordKept(record, k.Pane, k.Name, strings.TrimPrefix(k.Agent, tabsNone)) {
			line = tabsKeptLine
		}
		_, _ = fmt.Fprintf(l.d.Out, line, k.Name, k.Why, label)
	}
}

// tabsPanesClosed logs the pane-closed line of each pane a closed tab's record lines hold: a line of
// a pane id and at most a name, a conductor line under tab_conductor's name for label.
func (l *Lists) tabsPanesClosed(label string, lines []string) {
	for _, line := range lines {
		f := tabsRead(line, 3)
		p, n := f[0], f[1]
		if f[2] != "" || !tabsPaneID.MatchString(p) {
			continue
		}
		if n == tabsConductor {
			l.d.PaneClosed(p, agentnames.Cut(l.d.Conductors.Full(l.d.Store, label), closeagent.CutLen), "")
			continue
		}
		l.d.PaneClosed(p, tabsFirst(n, tabsNone), n)
	}
}

// LiveAgents is live_agents: each agent in a pane of the tabs ids, pane's aside, that a tab close
// must not take, with why, in this order: the pane running this command (TabsDeps.Pane), whatever is
// in it, since a review agent idles there while its own swarm.sh tell or merge runs in the background;
// herdr gave no agent list; a recorded pane with no agent yet (starting); for a name agent_name may
// have cut, no story found (the records hold no name under it, or two, or one that is no story's);
// working or waiting (the session's state, else herdr's status); its state unknown, or any other
// state not known to be idle or finished; its story's PR open on story/<name> (OpenHeads), or gh
// could not say. The panes are herdr's, since a pane moved in by hand closes with the tab and one
// moved out does not; the record's stand in when herdr lists none in those tabs. The name is the
// record's, else that story's, else herdr's, else the pane. An unrecorded pane with no agent, or a
// story whose repo has no origin, has nothing to keep.
func (l *Lists) LiveAgents(ids []string, record, pane string) []TabsLive {
	l.load()
	var live []TabsLive
	for _, p := range l.tabsPanesIn(ids, record) {
		if p == "" || p == pane {
			continue
		}
		if k, keep := l.tabsKeep(p); keep {
			live = append(live, k)
		}
	}
	return live
}

// tabsPanesIn is the panes herdr lists in the tabs ids, else, when it lists none there, the first
// word of each of record's lines.
func (l *Lists) tabsPanesIn(ids []string, record string) []string {
	var out []string
	for _, p := range l.panes {
		if p.Tab != "" && slices.Contains(ids, p.Tab) {
			out = append(out, p.Pane)
		}
	}
	if len(out) > 0 || !l.d.Store.IsFile(record) {
		return out
	}
	data, _ := l.d.Store.ReadFile(record)
	for line := range strings.SplitSeq(strings.TrimRight(string(data), "\n"), "\n") {
		out = append(out, tabsFirst(tabsFields(line)...))
	}
	return out
}

// tabsKeep is why live_agents keeps pane p's agent, and whether it does.
func (l *Lists) tabsKeep(p string) (TabsLive, bool) {
	name := tabsRecordName(l.records, p)
	if p == l.d.Pane {
		who := l.tabsOwnAgent(p)
		return TabsLive{p, tabsFirst(name, who, p), tabsWhyOwn, tabsFirst(who, tabsNone)}, true
	}
	if !l.agentsOK {
		return TabsLive{p, tabsFirst(name, p), tabsWhyNoList, tabsNone}, true
	}
	st, who := l.tabsAgentIn(p)
	if st == "" {
		// No agent in it: a recorded one may be still starting (next_pane records the pane before the
		// agent starts), so it is kept; any other holds nothing to lose.
		return TabsLive{p, tabsFirst(name, p), tabsWhyStarting, tabsNone}, tabsRecorded(l.records, p)
	}
	if who == tabsNone {
		who = ""
	}
	if name == "" && utf8.RuneCountInString(who) == closeagent.CutLen {
		full, ok := l.tabsStory(who)
		if !ok {
			return TabsLive{p, who, tabsWhyNoStory, who}, true
		}
		name = full
	}
	name = tabsFirst(name, who, p)
	agent := tabsFirst(who, tabsNone)
	if why, keep := l.tabsState(st, who); keep {
		return TabsLive{p, name, why, agent}, true
	}
	why, keep := l.tabsPR(name)
	return TabsLive{p, name, why, agent}, keep
}

// tabsState is why live_agents keeps an agent for its state, herdr's status st and its name who,
// and whether it does. The session's state answers, else herdr's where no session is recorded or
// Claude Code lists none live under the recorded id (gone). Idle, herdr's idle or done, and a retired
// builder (<slug>-done, a name no agent started under) are finished; any other is kept.
func (l *Lists) tabsState(st, who string) (string, bool) {
	s := tabsHerdr
	if who != "" {
		s = l.Session(who)
	}
	if s == tabsHerdr || s == sessions.StateGone {
		s = tabsHerdrPrefix + st
	}
	switch {
	case s == sessions.StateBusy || s == tabsHerdrWorking:
		return tabsWhyWorking, true
	case strings.HasPrefix(s, sessions.StateWaiting) || s == tabsHerdrBlocked:
		return tabsWhyWaiting, true
	case s == sessions.StateIdle || s == tabsHerdrIdle || s == tabsHerdrDone:
		return "", false
	case tabsRetired.MatchString(who) && !slices.Contains(l.started, who):
		return "", false
	case s == sessions.StateUnknown || s == tabsHerdrUnknown:
		return tabsWhyUnread, true
	}
	return tabsWhyState + strings.TrimPrefix(s, tabsHerdrPrefix), true
}

// tabsPR is why live_agents keeps a finished agent's tab for its story name's PR, and whether it does:
// the PR open on story/<name>, gh could not list the repo's open PRs, or git could not read its origin.
// A name that is no story's, or a story whose repo is not found (said on Err) or has no origin, keeps
// nothing.
func (l *Lists) tabsPR(name string) (string, bool) {
	f := l.d.Board + "/stories/" + name + tabsStoryExt
	if !tabsSlug.MatchString(name) || !l.d.Store.IsFile(f) {
		return "", false
	}
	repo, _, _ := frontmatter.Reader{Store: l.d.Store, Board: l.d.Board, ProjectDir: l.d.Project}.FM(f, tabsRepoKey)
	src, err := base.RepoDir(l.d.Store, l.d.Project, l.d.ReposDir, strings.TrimRight(string(repo), "\n"))
	if err != nil {
		_, _ = fmt.Fprintf(l.d.Err, tabsNoRepoLine, name, err)
		return "", false
	}
	heads, code := l.OpenHeads(src)
	switch {
	case code == 0 && slices.Contains(heads, tabsStoryPrefix+name):
		return tabsWhyPR, true
	case code == OpenHeadsUnread:
		return tabsWhyGh, true
	case code == OpenHeadsOriginUnread:
		return tabsWhyGit, true
	}
	return "", false
}

// tabsRecordName is record_name over the lists' records: the second word of the first line of two
// words whose first is pane, or "".
func tabsRecordName(records, pane string) string {
	for line := range strings.SplitSeq(records, "\n") {
		if f := tabsFields(line); len(f) == 2 && f[0] == pane {
			return f[1]
		}
	}
	return ""
}

// tabsRecorded reports whether a line of the records starts with pane.
func tabsRecorded(records, pane string) bool {
	for line := range strings.SplitSeq(records, "\n") {
		if f := tabsFields(line); len(f) > 0 && f[0] == pane {
			return true
		}
	}
	return false
}

// tabsOwnAgent is herdr's name for the first agent in pane p whose name is not "-", "" for none.
func (l *Lists) tabsOwnAgent(p string) string {
	for _, a := range l.agents {
		if a.Pane == p && a.Name != tabsNone {
			return a.Name
		}
	}
	return ""
}

// tabsAgentIn is herdr's status and name for the first agent in pane p, read from its line as bash's
// read does: "" and "" for none.
func (l *Lists) tabsAgentIn(p string) (status, who string) {
	for _, a := range l.agents {
		if a.Pane == p {
			f := tabsRead(a.line, 3)
			return f[1], f[2]
		}
	}
	return "", ""
}

// tabsStory is the story whose full name the cut name who stands for: the one name the records hold
// under it (cut_record over CutNames) with a story file, and whether there is one.
func (l *Lists) tabsStory(who string) (string, bool) {
	var hits []string
	for _, n := range l.CutNames() {
		if agentnames.Cut(n, closeagent.CutLen) == who {
			hits = append(hits, n)
		}
	}
	if len(hits) != 1 || !l.d.Store.IsFile(l.d.Board+"/stories/"+hits[0]+tabsStoryExt) {
		return "", false
	}
	return hits[0], true
}

// CutNames is close_stories: the full names this project's records hold (cut_names: the tab records'
// pane names, the briefs' and the board's stories'), read once per close.
func (l *Lists) CutNames() []string {
	if l.namesRead {
		return l.names
	}
	l.namesRead = true
	var rec closeagent.Records
	paths, _ := l.d.Store.Glob(l.d.State, "*")
	for _, p := range paths {
		if strings.Contains(path.Base(p), ".") || !l.d.Store.IsFile(p) {
			continue
		}
		if data, err := l.d.Store.ReadFile(p); err == nil {
			rec.Tabs = append(rec.Tabs, string(data))
		}
	}
	for _, dir := range []string{l.d.Project + "/.swarm/briefs", l.d.Board + "/stories"} {
		files, _ := l.d.Store.Glob(dir, "*"+tabsStoryExt)
		for _, f := range files {
			rec.Files = append(rec.Files, strings.TrimSuffix(path.Base(f), tabsStoryExt))
		}
	}
	l.names = closeagent.Names(rec)
	return l.names
}

// OpenHeads is close_heads: the heads of the open PRs on the origin of the repo at src, read once per
// repo per close, and 0; OpenHeadsNoOrigin when git says the repo has no origin, which has no PR;
// OpenHeadsUnread when gh could not list them; and OpenHeadsOriginUnread when git's read could not
// start, failed or ran past its bound, which says nothing of the origin.
func (l *Lists) OpenHeads(src string) ([]string, int) {
	if h, ok := l.heads[src]; ok {
		return h.heads, h.code
	}
	h := l.tabsReadHeads(src)
	if l.heads == nil {
		l.heads = map[string]tabsHeads{}
	}
	l.heads[src] = h
	return h.heads, h.code
}

// tabsReadHeads is close_heads' one read of src: its origin through git, then gh pr list of the
// open PRs' heads, each line that holds a word.
func (l *Lists) tabsReadHeads(src string) tabsHeads {
	got, err := l.d.Repo.Run(iface.GitCall{Dir: src, Bound: tabsGitBound, Args: []string{"remote", "get-url", "origin"}})
	switch {
	case err == nil && !got.TimedOut && got.Code == GitNoRemote:
		return tabsHeads{code: OpenHeadsNoOrigin}
	case err != nil || got.TimedOut || got.Code != 0:
		return tabsHeads{code: OpenHeadsOriginUnread}
	}
	ctx, cancel := context.WithTimeout(context.Background(), tabsGhBound)
	defer cancel()
	res := l.d.Host.Run(ctx, "pr", "list", "-R", strings.TrimRight(got.Stdout, "\n"), "--state", "open",
		"--limit", tabsHeadsLimit, "--json", "headRefName", "--jq", ".[].headRefName")
	if res.Exit != 0 {
		return tabsHeads{code: OpenHeadsUnread}
	}
	var heads []string
	for line := range strings.SplitSeq(string(res.Stdout), "\n") {
		if strings.Trim(line, " \t") != "" {
			heads = append(heads, line)
		}
	}
	return tabsHeads{heads: heads}
}
