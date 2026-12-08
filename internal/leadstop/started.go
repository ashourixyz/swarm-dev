package leadstop

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// NameMax is the hook's cut: name() keeps an agent name's first 32 bytes.
const NameMax = 32

// The steps Started knows, as `swarm.sh _step` names them. Any other step has started.
const (
	stepPlanEpic = "plan-epic"
	stepPlanHLD  = "plan-hld"
	stepHLD      = "hld"
	stepStory    = "story"
	stepResume   = "resume"
	stepConduct  = "conduct"
	stepCollect  = "collect"
)

// The names and paths the hook builds from a step's subject.
const (
	scopeBranch    = "board/scope-" // + the epic: the small path's plan branch
	planBranch     = "board/plan-"  // + the HLD
	scopeTab       = "scope-"       // + the epic: the planner's tab
	planTab        = "plan-"        // + the HLD
	conductPrefix  = "conduct-"     // + the epic: its conductor's name
	backlogPrefix  = "conduct-backlog-"
	doneSuffix     = "-done" // retire_agent's rename, before an optional count
	finishDir      = "-wt/_board-finish-"
	swarmDir       = "/.swarm/"
	criticFile     = "/critic.json"
	stateDir       = "/.swarm/state"
	backlogReport  = "/.swarm/conduct-backlog.report.md"
	notStartedKey  = "not started: "
	tmpSuffix      = ".tmp"
	mdSuffix       = ".md"
	headsRef       = "refs/heads/"
	originHeadRef  = "refs/remotes/origin/HEAD"
	boardStories   = "/stories"
	boardEpics     = "/epics"
	boardEpicFile  = "epics/" // + the epic + mdSuffix, under the board
	boardHLDFile   = "hld/"   // + the HLD + mdSuffix
	asciiDigits    = "0123456789"
	herdrResult    = "result"
	herdrAgents    = "agents"
	herdrPaneID    = "pane_id"
	herdrAgentName = "name"
)

// paneID is a record line's first field when it names a pane: herdr's <workspace>:<pane>.
var paneID = regexp.MustCompile(`^[A-Za-z0-9]+:[A-Za-z0-9]+$`)

// errHerdrList is herdr's agent list in a shape the hook's python3 raised on.
var errHerdrList = errors.New("leadstop: herdr's agent list is not {\"result\": {\"agents\": [...]}}")

// Cutter is agent_name's cut, which the caller passes (agentnames.Cut): name lowered, each byte
// outside [a-z0-9_-] a dash, an s first when it does not start with a letter, kept to max bytes.
type Cutter func(name string, max int) string

// Name is the hook's name(): the agent name swarm.sh gives slug.
func Name(slug string, cut Cutter) string { return cut(slug, NameMax) }

// Check holds what Started reads: the project, through the store and git, and the lookups the
// caller passes. Started calls a lookup only in the branch that needs it.
type Check struct {
	Store   iface.Store
	Repo    iface.Repo
	Project string // the project's root, as the hook's ${project}
	// GitBound gives the time left before the hook's deadline, which bounds each git call.
	GitBound func() time.Duration
	// Board gives the board's folder (swarm.sh config board_dir), one that exists, or an error.
	Board func() (string, error)
	// Agents gives herdr's agent list as `herdr agent list` printed it, or an error, such as when
	// the session is outside herdr.
	Agents func() ([]byte, error)
	// Listed says whether herdr lists an agent with a known status (panes.Listed).
	Listed func(agent pyjson.Object) bool
	Cut    Cutter
}

// Started is the hook's started(): step, with subject, is under way or is a stop that waits on the
// user. The error is a lookup that failed, which proves nothing either way.
func (c Check) Started(step, subject string) (bool, error) {
	switch step {
	case stepPlanEpic:
		return c.plan(subject, scopeBranch+subject, boardEpicFile+subject+mdSuffix, scopeTab+subject)
	case stepPlanHLD:
		return c.plan(subject, planBranch+subject, boardHLDFile+subject+mdSuffix, planTab+subject)
	case stepHLD:
		return c.finishing(subject), nil
	case stepStory:
		return c.backlogOr(subject)
	case stepResume:
		if c.notStarted(subject) {
			return true, nil
		}
		return c.backlogOr(subject)
	case stepConduct:
		return c.live(Name(conductPrefix+subject, c.Cut), "", false)
	case stepCollect:
		return false, nil // the lead's own step
	}
	return true, nil
}

// plan is plan_drafted's verdict, else an agent in the planner's tab.
func (c Check) plan(subject, branch, file, tab string) (bool, error) {
	drafted, err := c.drafted(subject, branch, file)
	if err != nil || drafted {
		return drafted, err
	}
	return c.live("", tab, false)
}

// drafted is plan_drafted: the plan is reported and waits on the user. Either the small path's
// stories are committed on branch past origin's default branch, or the critic's answer in
// .swarm/<subject>/ is newer than the board's file and parses as JSON.
func (c Check) drafted(subject, branch, file string) (bool, error) {
	past, err := c.committed(branch)
	if err != nil || past {
		return past, err
	}
	board, err := c.Board()
	if err != nil {
		return false, fmt.Errorf("leadstop: the board folder: %w", err)
	}
	return c.critic(c.Project+swarmDir+subject+criticFile, board+"/"+file), nil
}

// committed says branch exists and has a commit origin's default branch lacks. A branch that is
// missing is none. A git that does not answer in time, or cannot start, is an error, where the hook
// gives git no deadline.
func (c Check) committed(branch string) (bool, error) {
	ref := headsRef + branch
	show, err := c.git("show-ref", "-q", "--verify", ref)
	if err != nil || show.Code != 0 {
		return false, err
	}
	base, err := c.gitLine("symbolic-ref", "-q", "--short", originHeadRef)
	if err != nil {
		return false, err
	}
	past, err := c.gitLine("rev-list", "-n", "1", base+".."+ref)
	return past != "", err
}

// gitLine is git's stdout as $(...) gives it, its newlines at the end dropped; a git that fails is
// an error.
func (c Check) gitLine(args ...string) (string, error) {
	got, err := c.git(args...)
	if err == nil && got.Code != 0 {
		err = fmt.Errorf("leadstop: git %s exited %d", args[0], got.Code)
	}
	return strings.TrimRight(got.Stdout, "\n"), err
}

// git runs git in the project, bounded by the deadline.
func (c Check) git(args ...string) (iface.GitResult, error) {
	got, err := c.Repo.Run(iface.GitCall{Dir: c.Project, Bound: c.GitBound(), Args: args})
	if err == nil && got.TimedOut {
		err = fmt.Errorf("leadstop: git %s ran past the deadline", args[0])
	}
	return got, err
}

// critic says the critic's answer at path is newer than file (any time beats a file that is
// missing) and parses as JSON, as the hook's python3 reads it: times as os.path.getmtime's floats,
// and the text through internal/pyjson.
func (c Check) critic(path, file string) bool {
	than := 0.0
	if info, err := c.Store.Stat(file); err == nil {
		than = pyTime(info.ModTime())
	}
	info, err := c.Store.Stat(path)
	if err != nil || pyTime(info.ModTime()) <= than {
		return false
	}
	data, err := c.Store.ReadFile(path)
	if err != nil {
		return false
	}
	_, err = pyjson.Decode(data)
	return err == nil
}

// pyTime is t as os.stat's st_mtime float: seconds plus nanoseconds times 1e-9. The conversion
// keeps Go from fusing the multiply and the add, which C does not do here either.
func pyTime(t time.Time) float64 {
	return float64(t.Unix()) + float64(float64(t.Nanosecond())*1e-9)
}

// finishing says the HLD's finish board-PR worktree, <repo>-wt/_board-finish-<hld>, is a folder.
func (c Check) finishing(hld string) bool {
	p := c.Project
	if trimmed := strings.TrimRight(p, "/"); trimmed != "" {
		p = trimmed // dirname and basename drop a trailing slash
	}
	info, err := c.Store.Stat(filepath.Dir(p) + "/" + filepath.Base(p) + finishDir + hld)
	return err == nil && info.IsDir()
}

// backlogOr is a story's or resume's check after not_started: the backlog conductor's report has
// stopped, else the story's agent or the backlog conductor runs.
func (c Check) backlogOr(subject string) (bool, error) {
	stopped, err := c.backlogStopped()
	if err != nil || stopped {
		return stopped, err
	}
	return c.live(Name(subject, c.Cut), "", true)
}

// backlogStopped is backlog_stopped: the backlog conductor's report is newer than every story and
// epic, so a new conductor would stop the same way.
func (c Check) backlogStopped() (bool, error) {
	report := c.Project + backlogReport
	if !c.Store.IsFile(report) {
		return false, nil
	}
	board, err := c.Board()
	if err != nil {
		return false, fmt.Errorf("leadstop: the board folder: %w", err)
	}
	return !BoardNewer(c.Store, board, report), nil
}

// notStarted is not_started: a line of the backlog conductor's report holds `not started: <slug>`,
// its first one on the line followed by the line's end, a space or '(', as awk's index finds it.
// A report that cannot be read lists nothing. awk's -v would read a backslash in slug as an escape,
// which no slug holds.
func (c Check) notStarted(slug string) bool {
	data, err := c.Store.ReadFile(c.Project + backlogReport)
	if err != nil {
		return false
	}
	key := notStartedKey + slug
	for _, line := range strings.Split(string(data), "\n") {
		i := strings.Index(line, key)
		if i < 0 {
			continue
		}
		if rest := line[i+len(key):]; rest == "" || rest[0] == ' ' || rest[0] == '(' {
			return true
		}
	}
	return false
}

// BoardNewer is board_newer: a story or epic under board's stories/ or epics/ at any depth, or a
// folder there (its time moves when a file in it is added or removed), is newer than file. It walks
// as `find <board>/stories <board>/epics \( -name '*.md' -o -type d \) -newer <file>` does: no
// symlink followed, a folder it cannot list skipped, and nothing newer than a file that is missing.
func BoardNewer(st iface.Store, board, file string) bool {
	ref, err := st.Lstat(file)
	if err != nil {
		return false
	}
	return newerUnder(st, board+boardStories, ref.ModTime()) || newerUnder(st, board+boardEpics, ref.ModTime())
}

// newerUnder says path, or a path under it, is a .md file or a folder modified after than.
func newerUnder(st iface.Store, path string, than time.Time) bool {
	info, err := st.Lstat(path)
	if err != nil {
		return false
	}
	dir := info.IsDir()
	if (dir || strings.HasSuffix(filepath.Base(path), mdSuffix)) && info.ModTime().After(than) {
		return true
	}
	if !dir {
		return false
	}
	entries, err := st.ReadDir(path)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if newerUnder(st, path+"/"+e.Name(), than) {
			return true
		}
	}
	return false
}

// live is the hook's live(): herdr lists, in a pane of the project's tab records (.swarm/state), the
// agent name, an agent in tab or <tab>-<n>, or with backlog the backlog conductor that is not
// retired. It reads every record file but a dot file and *.tmp, and every line of one or two fields
// whose first is a pane id, in each file, as the hook does: not panes.PaneRecords, which keeps a
// pane's first record alone. An agent's name is herdr's, else the record's.
func (c Check) live(name, tab string, backlog bool) (bool, error) {
	raw, err := c.Agents()
	if err != nil {
		return false, fmt.Errorf("leadstop: herdr's agent list: %w", err)
	}
	agents, err := agentsByPane(raw)
	if err != nil {
		return false, err
	}
	paths, err := c.Store.Glob(c.Project+stateDir, "*")
	if err != nil {
		return false, fmt.Errorf("leadstop: list the tab records: %w", err)
	}
	for _, path := range paths {
		t := filepath.Base(path)
		if strings.HasSuffix(t, tmpSuffix) || !c.Store.IsFile(path) {
			continue
		}
		data, err := c.Store.ReadFile(path)
		if err != nil {
			// The hook's python3 ends on its traceback here; the Go says the lookup failed.
			return false, fmt.Errorf("leadstop: read %s: %w", path, err)
		}
		for _, line := range strings.Split(pytext.Text(data, pytext.DecodeReplace), "\n") {
			f := panes.Fields(line)
			if len(f) == 0 || len(f) > 2 || !paneID.MatchString(f[0]) {
				continue
			}
			a, ok := agents[f[0]]
			if !ok || !c.Listed(a) {
				continue
			}
			n := agentName(a, f)
			if name != "" && n == name || backlog && strings.HasPrefix(n, backlogPrefix) && !retired(n) {
				return true, nil
			}
			if tab != "" && inTab(t, tab) {
				return true, nil
			}
		}
	}
	return false, nil
}

// agentsByPane is the hook's {a.get("pane_id"): a for a in json.load(stdin)["result"]["agents"]},
// keyed by the string ids alone, since a record's pane is a string. A later entry wins. It fails
// where python3 raised: text that is not JSON, no object at result or agents, an entry that is no
// object (an object's keys or a string's characters, which python3 iterates), a pane_id that is a
// list or an object, or agents that are not iterable.
func agentsByPane(raw []byte) (map[string]pyjson.Object, error) {
	v, err := pyjson.Decode(raw)
	if err != nil {
		return nil, fmt.Errorf("leadstop: herdr's agent list: %w", err)
	}
	for _, key := range []string{herdrResult, herdrAgents} {
		o, ok := v.(pyjson.Object)
		if !ok {
			return nil, errHerdrList
		}
		if v, ok = o.Get(key); !ok {
			return nil, errHerdrList
		}
	}
	var entries []any
	switch v := v.(type) {
	case []any:
		entries = v
	case pyjson.Object:
		if len(v) > 0 {
			return nil, errHerdrList
		}
	case string:
		if v != "" {
			return nil, errHerdrList
		}
	default:
		return nil, errHerdrList
	}
	agents := map[string]pyjson.Object{}
	for _, e := range entries {
		a, ok := e.(pyjson.Object)
		if !ok {
			return nil, errHerdrList
		}
		id, _ := a.Get(herdrPaneID)
		switch id := id.(type) {
		case []any, pyjson.Object:
			return nil, errHerdrList
		case string:
			agents[id] = a
		}
	}
	return agents, nil
}

// agentName is the hook's a.get("name") or the record's name: herdr's name when Python reads it as
// true, else the record's second field, else "". A true name that is no string matches no agent;
// with backlog the hook's python3 raises on it and ends the walk.
func agentName(a pyjson.Object, fields []string) string {
	v, _ := a.Get(herdrAgentName)
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	if truthy(v) {
		return ""
	}
	if len(fields) > 1 {
		return fields[1]
	}
	return ""
}

// truthy is Python's bool() of a JSON value, as pyjson decodes it.
func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case int64:
		return v != 0
	case float64:
		return v != 0 // NaN is true, as in Python
	case []any:
		return len(v) > 0
	case pyjson.Object:
		return len(v) > 0
	}
	return true // a BigInt, which is never zero
}

// retired is re.search(r"-done[0-9]*$", n): retire_agent renamed the agent <name>-done, -done2 ...
// Python's $ also matches before a last newline.
func retired(n string) bool {
	return strings.HasSuffix(strings.TrimRight(strings.TrimSuffix(n, "\n"), asciiDigits), doneSuffix)
}

// inTab says the record file t is tab, or tab-<n> (next_pane's later panes).
func inTab(t, tab string) bool {
	if t == tab {
		return true
	}
	n, ok := strings.CutPrefix(t, tab+"-")
	return ok && n != "" && strings.Trim(n, asciiDigits) == ""
}
