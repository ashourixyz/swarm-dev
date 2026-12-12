package prqueue

// plans.go is bin/lib/lifecycle.sh's plan_lines as the bash had it, rule for rule: the lead queue's
// planned:, plan-missing: and plan-stalled: lines for each plan swarm. The binary's _plan-lines entry
// runs it (cmd/swarm/lead_plans.go), and the lead queue's _lead-queue runs that in-process
// (cmd/swarm/lead_queue.go). PlanLines' comment is the rule.
//
// Inputs the Go reads differently, none of which a run writes: names a folder lists come in byte
// order, where bash's glob sorts them by the locale's collation (the same in the C locale, and for
// names of lower-case letters, digits and single dashes between them); a name that is not ASCII
// goes to report.AgentName, which works per code point where bash's agent_name works per byte; a
// file's time is compared to the nanosecond, as bash 5's -nt does, where macOS's bash 3.2 compares
// whole seconds; a LEAD_SEEN that holds a NUL byte, on which grep prints "Binary file matches"; an
// output nested deeper than Python's recursion limit and no deeper than pyjson's, which Python
// refuses and the Go counts; a herdr name or status that holds a lone surrogate, which Python's print
// cannot write, so bash reads no herdr list; and a herdr name that is no string, which the Go reads
// as a word no agent has, where Python's str of a float's NaN or infinity is nan or inf.

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// PlanStallMinutes is what bash's PLAN_STALL_MINUTES was: how long a working plan agent's start
// mark, output and .partial may all stay unchanged before PlanLines calls it stalled. The line names
// this number, never the minutes elapsed: LEAD_SEEN dedupes whole lines, so a count would wake the
// lead every poll.
const PlanStallMinutes = 60

// The two kinds of plan swarm, by their tab records' prefix: scope-<epic> and plan-<hld>.
const (
	plansScope = "scope"
	plansPlan  = "plan"
)

// The files and folders a plan swarm keeps under <project>/.swarm/<slug>/.
const (
	plansSwarm       = "/.swarm"
	plansStarted     = "started"
	plansOutTail     = ".json"
	plansPartialTail = ".json.partial"
	plansBaseRev     = "base-rev"
	plansMDTail      = ".md"
	plansEpicsDir    = "/epics"
	plansHLDDir      = "/hld"
)

const (
	// plansSplitCritic is the one planner whose reference is the scope worktree, not the epic file.
	plansSplitCritic = "split-critic"
	// plansScopeWorktree is the scope board PR's worktree slug, less its epic.
	plansScopeWorktree = "_board-scope-"
	// plansNoName is the live list's name for an agent herdr gives no name, or a falsy one.
	plansNoName = "-"
	// plansOtherName is the live list's name for one that is no string: no agent has it.
	plansOtherName = "?"
	// plansDone is done_list's mark of an agent without its output, which keeps the planned: line back.
	plansDone = "-"
	// plansDoneSep goes before each name in done_list.
	plansDoneSep = ", "
	// plansDot marks a label as a codex brief copy or a temporary file, as cut_names skips it.
	plansDot = "."
	// plansSecondsPerMinute turns PlanStallMinutes into seconds.
	plansSecondsPerMinute = 60
)

// The words herdr gives a plan agent that PlanLines acts on.
const (
	plansIdle    = "idle"
	plansDoneW   = "done"
	plansWorking = "working"
)

// The parts of each line.
const (
	plansEpicExit    = "/swarm-dev:plan-epic "
	plansHLDExit     = "/swarm-dev:plan-hld "
	plansPlanned     = "planned: "
	plansMissing     = "plan-missing: "
	plansMissingTail = " ended without its output, "
	plansStalled     = "plan-stalled: "
	plansStalledOpen = " ("
)

// PlanReads is what PlanLines reads through, and the values bash passes in.
type PlanReads struct {
	Store       iface.Store
	Project     string // PROJECT_DIR
	Board       string // BOARD
	BoardInRepo bool   // BOARD_IN_REPO is 1: the board is inside the project's git repo
	StateDir    string // STATE_DIR, the tab records' folder
	Seen        string // LEAD_SEEN, the lead's queue at wait --lead's last read
	// Agents is the poll's herdr agent list as herdr printed it, and AgentsOK whether it was read
	// (LEAD_AGENTS and LEAD_AGENTS_OK).
	Agents   []byte
	AgentsOK bool
	// StartGrace is PLAN_START_GRACE: seconds after a start mark before an agent may be called ended.
	// Its formula reads the agent starts' timings, so bash passes it in.
	StartGrace int64
	Now        func() time.Time
	// PlanPROpen is plan_pr_open <epic> (internal/next's PlanPROpen): whether the epic's plan board
	// PR's worktree exists.
	PlanPROpen func(epic string) bool
	// LabelRecord is label_record <file> <label>: whether the tab record file is <label>'s, or
	// an overflow <label>-<n> of it.
	LabelRecord func(file, label string) bool
	// BgRunning is bg_running <name>: whether the agent's session has a background task in flight.
	BgRunning func(name string) bool
}

// plansGroup is one plan swarm: its kind (plansScope or plansPlan) and its epic's or HLD's slug.
type plansGroup struct{ kind, slug string }

// plansRow is one agent of a swarm: its name less a trailing -<slug> (n), its full name, whether
// its start mark is this attempt's, and whether its output is newer than its reference.
type plansRow struct {
	n, name        string
	started, fresh bool
}

// PlanLines is plan_lines: `planned: <epic> (<names> done), exit: /swarm-dev:plan-epic <epic>` for
// each plan swarm whose agents have all written their output, `plan-missing: <epic> <name> ended
// without its output, exit: /swarm-dev:plan-epic <epic> (it starts that agent again)` for each agent
// of its attempt that has ended without one, and `plan-stalled: <epic> <name> (output unchanged
// <PlanStallMinutes> min, working), exit: herdr pane close <pane>, then /swarm-dev:plan-epic <epic>
// (it starts that agent again from its .partial)` for each one herdr shows working in <pane> whose
// start mark, output and .partial (those that exist) are all PlanStallMinutes or more old.
//
// A swarm is a tab record scope-<epic> (or an overflow scope-<epic>-<n>) of an epic on the board, or
// plan-<hld> of an HLD on it, with `/swarm-dev:plan-hld <hld>` as the exit, or a
// .swarm/<slug>/started folder of such an epic or HLD that no record names. planned: comes only with
// a record that lists an agent and no plan board PR worktree (PlanPROpen; _board-plan-<hld> for an
// HLD). Its agents are the records' `<pane> <name>` lines and the attempt's start marks,
// .swarm/<slug>/started/<name>, newer than the reference below. The planners name each agent
// <name>-<slug>; a plan started before that names it <name> alone, and is read the same way. Each
// <name>, less a trailing -<slug>, writes .swarm/<slug>/<name>.json, which counts only when it is
// newer than its reference and parses as Python's json.load reads it. The reference is the epic
// file; for split-critic the scope worktree; for an HLD .swarm/<hld>/base-rev, or the HLD file on a
// board outside the repo. A missing reference counts nothing. planned: needs every agent counted.
//
// plan-missing: names a marked agent with no counted output whose mark is StartGrace seconds old and
// that the herdr list shows in no pane of the swarm's own records, or shows idle or done with no
// background task in flight (BgRunning). With no herdr list, or one Python could not read, each such
// agent keeps the plan-missing: and plan-stalled: lines LEAD_SEEN has for it. The lines come per
// swarm: those kept from LEAD_SEEN, then planned:, then the rest.
func PlanLines(r PlanReads) []string {
	var lines []string
	for _, g := range r.plansGroups() {
		lines = append(lines, r.plansSwarmLines(g)...)
	}
	return lines
}

// plansGroups is plan_lines' swarms, each once, in its order: the scope-?* records, then the plan-?*
// ones, by name, then each .swarm/<slug>/started folder no record named.
func (r PlanReads) plansGroups() []plansGroup {
	var groups []plansGroup
	seen := map[plansGroup]bool{}
	add := func(g plansGroup) {
		if !seen[g] {
			seen[g] = true
			groups = append(groups, g)
		}
	}
	labels := r.plansList(r.StateDir)
	for _, kind := range []string{plansScope, plansPlan} {
		for _, label := range labels {
			slug, ok := strings.CutPrefix(label, kind+"-")
			if !ok || slug == "" || !r.Store.IsFile(r.StateDir+"/"+label) || strings.Contains(label, plansDot) {
				continue
			}
			item := r.plansItemDir(kind)
			if !r.plansItem(item, slug) {
				if base, ok := plansOverflow(slug); ok && r.plansItem(item, base) {
					slug = base // an overflow tab of the same swarm
				}
			}
			if r.plansItem(item, slug) {
				add(plansGroup{kind, slug})
			}
		}
	}
	// A plan with start marks but no tab record: its first agent's start failed before a tab opened.
	// Its epic's (else its HLD's) swarm, unless a record already names the slug.
	swarm := r.Project + plansSwarm
	for _, slug := range r.plansList(swarm) {
		if !r.plansIsDir(swarm+"/"+slug+"/"+plansStarted) || seen[plansGroup{plansScope, slug}] || seen[plansGroup{plansPlan, slug}] {
			continue
		}
		switch {
		case r.plansItem(r.Board+plansEpicsDir, slug):
			add(plansGroup{plansScope, slug})
		case r.plansItem(r.Board+plansHLDDir, slug):
			add(plansGroup{plansPlan, slug})
		}
	}
	return groups
}

// plansSwarmLines is one swarm's lines.
func (r PlanReads) plansSwarmLines(g plansGroup) []string {
	wt, exit := r.plansWorktree(g)
	listed, paneSet := r.plansRecords(g)
	rows := r.plansRows(g, listed)
	if len(rows) == 0 {
		return nil
	}
	bad := r.plansBad(g.slug, rows)
	var kept, out []string
	doneList := ""
	live, liveRead, liveOK := []string(nil), false, false
	for _, row := range rows {
		if row.fresh && !bad[row.n] {
			doneList += plansDoneSep + row.n
			continue
		}
		doneList = plansDone // an agent without its output: no planned: line
		if !row.started {
			continue
		}
		age, quiet := r.plansAges(g.slug, row)
		if age < r.StartGrace {
			continue
		}
		if !liveRead {
			liveRead = true
			live, liveOK = plansLive(r.Agents, r.AgentsOK, paneSet)
		}
		if !liveOK {
			kept = append(kept, r.plansSeenLines(g.slug, row.n)...)
			continue
		}
		hname := report.AgentName(row.name)
		st, pane := plansFind(live, hname)
		switch st {
		case "":
			// In no pane of this swarm's records: its pane closed, it never started, or another holds the name.
		case plansIdle, plansDoneW:
			// A turn that ended with a background task in flight still waits on it.
			if r.BgRunning(hname) {
				continue
			}
		case plansWorking:
			// A turn that wrote nothing for an hour: a tell queues behind it, so only closing the pane frees the agent.
			if quiet >= PlanStallMinutes*plansSecondsPerMinute {
				out = append(out, plansStalled+g.slug+" "+row.n+plansStalledOpen+"output unchanged "+strconv.Itoa(PlanStallMinutes)+
					" min, working), exit: herdr pane close "+pane+", then "+exit+" (it starts that agent again from its .partial)")
			}
			continue
		default:
			continue
		}
		out = append(out, plansMissing+g.slug+" "+row.n+plansMissingTail+"exit: "+exit+" (it starts that agent again)")
	}
	lines := kept
	// While the plan's board PR worktree exists the plan is in its board PR, or about to be: no planned:
	// line, but an agent that ended without its output is still named. planned: needs a tab record that
	// lists an agent: marks alone outlive a finished plan's closed tab.
	if !wt && len(listed) > 0 && doneList != "" && !strings.HasPrefix(doneList, plansDone) {
		lines = append(lines, plansPlanned+g.slug+" ("+strings.TrimPrefix(doneList, plansDoneSep)+" done), exit: "+exit)
	}
	return append(lines, out...)
}

// plansWorktree is whether the swarm's plan board PR worktree exists, and the swarm's exit.
func (r PlanReads) plansWorktree(g plansGroup) (bool, string) {
	if g.kind == plansScope {
		return r.PlanPROpen(g.slug), plansEpicExit + g.slug
	}
	return boardstate.HLDPROpen(r.Store, r.Project, g.slug, plansPlan), plansHLDExit + g.slug
}

// plansRecords is the names the swarm's tab records list, in order, and their panes: each `<pane>
// <name>` line, of two words with a pane of the form <letters and digits>:<letters and digits>, of
// the record <kind>-<slug> and each <kind>-<slug>-* that LabelRecord takes.
func (r PlanReads) plansRecords(g plansGroup) ([]string, map[string]bool) {
	label := g.kind + "-" + g.slug
	files := []string{r.StateDir + "/" + label}
	for _, name := range r.plansList(r.StateDir) {
		if strings.HasPrefix(name, label+"-") {
			files = append(files, r.StateDir+"/"+name)
		}
	}
	var listed []string
	paneSet := map[string]bool{}
	for _, f := range files {
		if !r.Store.IsFile(f) || !r.LabelRecord(f, label) {
			continue
		}
		data, err := r.Store.ReadFile(f)
		if err != nil {
			continue // awk prints nothing for a file it cannot read
		}
		for _, line := range strings.Split(string(data), "\n") {
			w := plansAwkFields(line)
			if len(w) == 2 && plansPane(w[0]) {
				listed = append(listed, w[1])
				paneSet[w[0]] = true
			}
		}
	}
	return listed, paneSet
}

// plansRows is the swarm's agents, each <n> once: the listed names, then the start marks, each name
// once, less a mark from an earlier attempt of an agent no record lists.
func (r PlanReads) plansRows(g plansGroup, listed []string) []plansRow {
	dir := r.Project + plansSwarm + "/" + g.slug
	names := append([]string(nil), listed...)
	for _, m := range r.plansList(dir + "/" + plansStarted) {
		if r.Store.IsFile(dir + "/" + plansStarted + "/" + m) {
			names = append(names, m)
		}
	}
	isListed := map[string]bool{}
	for _, n := range listed {
		isListed[n] = true
	}
	var rows []plansRow
	once := map[string]bool{}
	seen := " " // bash's " <n> <n> " list, read as bash reads it
	for _, name := range names {
		if name == "" || once[name] {
			continue
		}
		once[name] = true
		n := strings.TrimSuffix(name, "-"+g.slug)
		if strings.Contains(seen, " "+n+" ") {
			continue
		}
		ref := r.plansRef(g, n)
		started := r.Store.IsFile(dir+"/"+plansStarted+"/"+name) && r.plansNewer(dir+"/"+plansStarted+"/"+name, ref)
		// A mark from an earlier attempt, of an agent no longer in the record, is no agent of this one.
		if !started && !isListed[name] {
			continue
		}
		out := dir + "/" + n + plansOutTail
		fresh := r.Store.IsFile(out) && r.plansNewer(out, ref)
		rows = append(rows, plansRow{n: n, name: name, started: started, fresh: fresh})
		seen += n + " "
	}
	return rows
}

// plansRef is the file an agent's mark and output must be newer than: for an HLD .swarm/<hld>/base-rev,
// or the HLD file on a board outside the repo; for split-critic the scope worktree; else the epic file.
func (r PlanReads) plansRef(g plansGroup, n string) string {
	switch {
	case g.kind == plansPlan && r.BoardInRepo:
		return r.Project + plansSwarm + "/" + g.slug + "/" + plansBaseRev
	case g.kind == plansPlan:
		return r.Board + plansHLDDir + "/" + g.slug + plansMDTail
	case n == plansSplitCritic:
		return boardstate.WorktreeFor(r.Project, plansScopeWorktree+g.slug)
	}
	return r.Board + plansEpicsDir + "/" + g.slug + plansMDTail
}

// plansNewer is `[[ -e ref && f -nt ref ]]`: both there, their symlinks followed, and f's mtime later.
// -nt alone is true against a missing reference.
func (r PlanReads) plansNewer(f, ref string) bool {
	ri, err := r.Store.Stat(ref)
	if err != nil {
		return false
	}
	fi, err := r.Store.Stat(f)
	return err == nil && fi.ModTime().After(ri.ModTime())
}

// plansBad is the fresh outputs, by <n>, that do not parse as Python's json.load reads a file opened
// as UTF-8: a read error is one too.
func (r PlanReads) plansBad(slug string, rows []plansRow) map[string]bool {
	bad := map[string]bool{}
	for _, row := range rows {
		if !row.fresh {
			continue
		}
		data, err := r.Store.ReadFile(r.Project + plansSwarm + "/" + slug + "/" + row.n + plansOutTail)
		if err == nil {
			_, err = pyjson.Decode(data)
		}
		if err != nil {
			bad[row.n] = true
		}
	}
	return bad
}

// plansAges is the mark's age in whole seconds, then how long the agent wrote nothing: the age of the
// newest of the mark, the output and its .partial. A mark that cannot be read gives 0 and 0.
func (r PlanReads) plansAges(slug string, row plansRow) (age, quiet int64) {
	dir := r.Project + plansSwarm + "/" + slug
	mi, err := r.Store.Stat(dir + "/" + plansStarted + "/" + row.name)
	if err != nil {
		return 0, 0
	}
	s := mi.ModTime().Unix()
	newest := s
	for _, f := range []string{dir + "/" + row.n + plansOutTail, dir + "/" + row.n + plansPartialTail} {
		if fi, err := r.Store.Stat(f); err == nil && fi.ModTime().Unix() > newest {
			newest = fi.ModTime().Unix()
		}
	}
	now := r.Now().Unix()
	return now - s, now - newest
}

// plansSeenLines is the lines of LEAD_SEEN that hold the agent's plan-missing: or plan-stalled: line's
// start, as grep -F prints them: none when it cannot be read.
func (r PlanReads) plansSeenLines(slug, n string) []string {
	data, err := r.Store.ReadFile(r.Seen)
	if err != nil {
		return nil
	}
	missing := plansMissing + slug + " " + n + plansMissingTail
	stalled := plansStalled + slug + " " + n + plansStalledOpen
	var out []string
	for _, line := range strings.SplitAfter(string(data), "\n") {
		line = strings.TrimSuffix(line, "\n")
		if strings.Contains(line, missing) || strings.Contains(line, stalled) {
			out = append(out, line)
		}
	}
	return out
}

// plansLive is the poll's herdr list as plan_lines' Python printed it, one line a record: `<name>
// <status> <pane>` for each agent in a pane of paneSet, and whether the Python read the list. It did
// not when there is no list, or the list is not JSON, has no result object with agents in it, or its
// agents are not objects. Another plan's agent of the same bare name says nothing about this one.
func plansLive(list []byte, ok bool, paneSet map[string]bool) ([]string, bool) {
	if !ok {
		return nil, false
	}
	v, err := pyjson.Decode(list)
	if err != nil {
		return nil, false
	}
	d, isObj := v.(pyjson.Object)
	if !isObj {
		return nil, false
	}
	res, has := d.Get("result")
	resObj, isObj := res.(pyjson.Object)
	if !has || !isObj {
		return nil, false
	}
	agents, has := resObj.Get("agents")
	if !has {
		return nil, false
	}
	var items []any
	switch x := agents.(type) {
	case []any:
		items = x
	case pyjson.Object, string:
		// A for over a dict gives its keys and over a str its characters, and neither has .get.
		if plansLen(x) > 0 {
			return nil, false
		}
		return nil, true
	default:
		return nil, false
	}
	var text []string
	for _, it := range items {
		a, isObj := it.(pyjson.Object)
		if !isObj {
			return nil, false
		}
		pid, _ := a.Get("pane_id")
		pane, isStr := pid.(string)
		if !isStr || !paneSet[pane] {
			continue
		}
		name, _ := a.Get("name")
		text = append(text, plansName(name)+" "+panes.PlanWord(a)+" "+pane)
	}
	return strings.Split(strings.Join(text, "\n"), "\n"), true
}

// plansLen is the length of an Object or a string, as Python's len counts a str's characters.
func plansLen(v any) int {
	if o, ok := v.(pyjson.Object); ok {
		return len(o)
	}
	return len(v.(string))
}

// plansName is `a.get('name') or '-'` as '%s' prints it, for a name that could match an agent's: a
// string is itself, a falsy value is plansNoName, a float's NaN or infinity is nan, inf or -inf, and
// any other value is plansOtherName, as Python's str of it never starts with a letter.
func plansName(v any) string {
	switch x := v.(type) {
	case nil:
		return plansNoName
	case string:
		if x == "" {
			return plansNoName
		}
		return x
	case bool:
		if !x {
			return plansNoName
		}
	case int64:
		if x == 0 {
			return plansNoName
		}
	case float64:
		switch {
		case x == 0:
			return plansNoName
		case math.IsNaN(x):
			return "nan"
		case math.IsInf(x, 1):
			return "inf"
		case math.IsInf(x, -1):
			return "-inf"
		}
	case []any:
		if len(x) == 0 {
			return plansNoName
		}
	case pyjson.Object:
		if len(x) == 0 {
			return plansNoName
		}
	}
	return plansOtherName
}

// plansFind is `read -r st pane <<< "$(awk -v n=<hname> '$1 == n { print $2, $3; exit }' <<< live)"`:
// the second and third words of live's first record whose first word is hname, "" for each it lacks.
func plansFind(live []string, hname string) (st, pane string) {
	for _, rec := range live {
		w := plansAwkFields(rec)
		if len(w) == 0 || w[0] != hname {
			continue
		}
		if len(w) > 1 {
			st = w[1]
		}
		if len(w) > 2 {
			pane = w[2]
		}
		return st, pane
	}
	return "", ""
}

// plansAwkFields is awk's default field split of one record: the runs of what is not a space or a tab.
func plansAwkFields(rec string) []string {
	return strings.FieldsFunc(rec, func(c rune) bool { return c == ' ' || c == '\t' })
}

// plansPane is awk's $1 ~ /^[A-Za-z0-9]+:[A-Za-z0-9]+$/: a herdr pane id.
func plansPane(w string) bool {
	a, b, ok := strings.Cut(w, ":")
	return ok && plansAlnum(a) && plansAlnum(b)
}

// plansAlnum reports whether s is one or more ASCII letters and digits.
func plansAlnum(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// plansOverflow is `[[ slug =~ ^(.+)-[0-9]+$ ]]`'s ${BASH_REMATCH[1]}: slug less a last -<digits>,
// and whether it had one after at least one character.
func plansOverflow(slug string) (string, bool) {
	i := strings.LastIndexByte(slug, '-')
	if i < 1 || i == len(slug)-1 {
		return "", false
	}
	for j := i + 1; j < len(slug); j++ {
		if slug[j] < '0' || slug[j] > '9' {
			return "", false
		}
	}
	return slug[:i], true
}

// plansItemDir is the board folder a kind's items sit in: epics for scope, hld for plan.
func (r PlanReads) plansItemDir(kind string) string {
	if kind == plansScope {
		return r.Board + plansEpicsDir
	}
	return r.Board + plansHLDDir
}

// plansItem is `[[ -f <dir>/<slug>.md ]]`.
func (r PlanReads) plansItem(dir, slug string) bool {
	return r.Store.IsFile(dir + "/" + slug + plansMDTail)
}

// plansIsDir is `[[ -d <path> ]]`, a symlink followed.
func (r PlanReads) plansIsDir(path string) bool {
	fi, err := r.Store.Stat(path)
	return err == nil && fi.IsDir()
}

// plansList is the names in dir that bash's * gives: no dot name, in byte order; none when it
// cannot be listed.
func (r PlanReads) plansList(dir string) []string {
	entries, err := r.Store.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), plansDot) {
			names = append(names, e.Name())
		}
	}
	return names
}
