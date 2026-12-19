package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// tidyPanesArgs is how many arguments _tidy-panes takes: <state> <me>.
const tidyPanesArgs = 2

// tidyPanesUsage names _tidy-panes' arguments in its usage line.
const tidyPanesUsage = "_tidy-panes takes <state> <me>"

// tidyPanesLists is how many lists _tidy-panes reads on stdin (stdinLists): herdr's agent list, then
// its pane list.
const tidyPanesLists = 2

// The reasons tidy gives for a pane it may close, by the agent state that makes it closable.
const (
	tidyReasonEmpty   = "empty: no agent started"
	tidyReasonRetired = "retired"
)

// The keys tidy reads in herdr's agent and pane lists.
const (
	tidyKeyResult = "result"
	tidyKeyAgents = "agents"
	tidyKeyPanes  = "panes"
	tidyKeyPane   = "pane_id"
	tidyKeyName   = "name"
	tidyKeyCwd    = "cwd"
)

// The keys tidySession reads in herdr's entry for an agent: the session it names, and the id under it.
const (
	tidyKeySession = "agent_session"
	tidyKeyValue   = "value"
)

// tidyKeep is the last field of a line for a pane tidy keeps and names, where a pane it closes has none.
const tidyKeep = "keep"

func init() {
	// The pick alone, as bash's tidy_panes ran it; the binary's tidy runs tidyPanes in process.
	register("_tidy-panes", entry{needsFrame: true, run: tidyPanesEntry})
}

// tidyPane is one pane tidy may close, or keeps and names (Keep): its id, its agent's name, why it may
// go or stays, and the tab record file that names it.
type tidyPane struct {
	Pane, Name, Reason, Tab string
	Keep                    bool
}

// tidyInput is what tidyPanes reads: the tab records' folder, herdr's two lists as read, the pane
// tidy runs in, and this project's panes as own_panes prints them.
type tidyInput struct {
	State         string          // STATE_DIR
	Agents, Panes string          // the text of `herdr agent list` and `herdr pane list`
	Me            string          // HERDR_PANE_ID, never closed; "" when unset
	Own           map[string]bool // own_panes' ids (ownPanes)
	Origin        *tidyOrigin     // reads origin's board, a worktree's state and a session log, for a done agent
}

// tidyPanesEntry is the _tidy-panes entry, which bash's tidy_panes ran as
// `binary_run _tidy-panes <state> <me>`, with herdr's agent and pane lists on stdin (stdinLists) and
// own_panes' ids in the variable ownPanes reads. The lists come on stdin, never as arguments: past
// 131,072 bytes Linux refuses one argument, and tidy is the command that shrinks them. It prints
// tidyPanes' panes one per line, as tidy_panes.py printed them:
// <pane>\t<name>\t<reason>\t<tab>, and a pane it keeps and names with a fifth field, keep. It writes
// nothing. Where tidyPanes fails, stdin does not hold the two lists, or the ids were not
// handed over, it prints no pane and exits 1 with one line, so its caller dies with its own line.
// With any other number of arguments it exits exitUsage.
func tidyPanesEntry(c *call) int {
	if len(c.args) != tidyPanesArgs {
		return c.die(exitUsage, tidyPanesUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	own, ok := ownPanes(os.LookupEnv)
	if !ok {
		return c.die(1, "_tidy-panes: "+envOwn+" is not set, so this project's panes are not known")
	}
	lists, err := stdinLists(c.stdin, tidyPanesLists)
	if err != nil {
		return c.die(1, "_tidy-panes: "+err.Error())
	}
	origin := &tidyOrigin{repo: git.Repo{}, store: c.store, project: c.frame.project, board: c.frame.board,
		bases: c.frame.setting(tidyBasesKey), sess: sessions.Sessions{Store: c.store, Projects: c.frame.claudeProjects},
		agentsLog: c.frame.agentsLog, runner: herdr.Runner{Ctx: c.readCtx()}}
	in := tidyInput{State: c.args[0], Agents: lists[0], Panes: lists[1], Me: c.args[1], Own: own, Origin: origin}
	closable, err := tidyPanes(c.store, in)
	if err != nil {
		return c.die(1, "_tidy-panes: "+err.Error())
	}
	var b strings.Builder
	for _, p := range closable {
		f := []string{p.Pane, p.Name, p.Reason, p.Tab}
		if p.Keep {
			f = append(f, tidyKeep)
		}
		b.WriteString(strings.Join(f, "\t") + "\n")
	}
	if _, err := c.stdout.Write([]byte(b.String())); err != nil {
		return c.die(1, "_tidy-panes: writing the panes: "+err.Error())
	}
	return 0
}

// tidyPanes is the list tidy closes from: each of this project's panes that herdr still lists, the
// pane tidy runs in aside, whose agent is gone (panes.Empty: a start that failed) or retired
// (panes.Retired: retire_agent's <name>-done, in no turn and on no prompt). It is in the order of
// panes.PaneRecords. A pane's name is herdr's name for its agent, or the tab record's when herdr
// gives none. Working and waiting agents are never listed. An agent herdr has done or idle is listed
// only as drive.Tidy's DoneOffBoard decides, once its story or epic has left origin's board (in.Origin reads
// it, the worktree and the session log, only for such an agent): closed when its worktree holds nothing
// to lose and its session log shows its turn ended with only swarm.sh waits live, and kept, with what
// it holds or what still runs, when either fails.
//
// herdr's state comes from panes.AgentState with no session: retired is a rename in herdr, which no
// session reports, so this is the one caller that reads herdr's word for a Claude agent. Its done or
// idle closes nothing alone: the item must be off the board, the worktree must hold nothing, and the
// session log decides whether the agent is between turns (bgtasks.Between), as status's between rows
// read it. A review agent whose background swarm.sh merge still waits for CI on main reads done in
// herdr, and the log keeps its pane.
//
// The error is a list tidy_panes.py raised on, so tidy closes nothing: either list not JSON as
// json.loads reads it, with no result.agents or result.panes, or with no list there (an empty
// object or string reads as no entries); an agent that is no object, or whose pane_id is a list or an
// object; a pane that is no object, or has no pane_id, or one that is a list or an object; a tab
// record that could not be read; an agent whose name is truthy but no string, unless herdr has it
// working or blocked; and an agent whose status is a list or an object that is not empty
// (panes.UnhashableStatus), unless its name is retired. Only where the Python went on does the Go
// differ: a list with bytes that are not UTF-8 is not JSON to pyjson.Decode, where tidy_panes.py
// read its argument with surrogateescape.
func tidyPanes(st iface.Store, in tidyInput) ([]tidyPane, error) {
	agents, err := tidyAgents(in.Agents)
	if err != nil {
		return nil, err
	}
	live, err := tidyLive(in.Panes)
	if err != nil {
		return nil, err
	}
	keep := map[string]bool{}
	for p := range in.Own {
		if live[p] && p != in.Me {
			keep[p] = true
		}
	}
	records, err := panes.PaneRecords(st, in.State, keep)
	if err != nil {
		return nil, err
	}
	var out []tidyPane
	for _, r := range records {
		a := agents[r.Pane]
		name, named := tidyAgentName(a, r.Name)
		state, _ := panes.AgentState(a, name, nil)
		if !named && state != panes.Working && state != panes.Waiting {
			return nil, fmt.Errorf("herdr's agent in pane %s has a name that is no string", r.Pane)
		}
		if state != panes.Retired && panes.UnhashableStatus(a) {
			return nil, fmt.Errorf("herdr's agent in pane %s has a status that is a list or an object", r.Pane)
		}
		reason, keep := "", false
		switch state {
		case panes.Empty:
			reason = tidyReasonEmpty
		case panes.Retired:
			reason = tidyReasonRetired
		default:
			cwd, _ := a.Get(tidyKeyCwd)
			dir, _ := cwd.(string)
			done := drive.DoneAgent{Record: r.Name, Tab: r.Tab, Cwd: dir, State: state, Name: name, Session: tidySession(a)}
			var closes bool
			rule := drive.Tidy{Project: in.Origin.project, Board: in.Origin.read, Lost: in.Origin.lost,
				Log: in.Origin.log, Runner: in.Origin.runner}
			reason, closes = rule.DoneOffBoard(done)
			keep = !closes
		}
		if reason != "" {
			out = append(out, tidyPane{Pane: r.Pane, Name: name, Reason: reason, Tab: r.Tab, Keep: keep})
		}
	}
	return out, nil
}

// tidySession is the session herdr's agent_session names for agent a, its value when that is a string,
// and "" otherwise, as status's between rows read it.
func tidySession(a pyjson.Object) string {
	v, _ := a.Get(tidyKeySession)
	o, ok := v.(pyjson.Object)
	if !ok {
		return ""
	}
	v, _ = o.Get(tidyKeyValue)
	sid, _ := v.(string)
	return sid
}

// tidyAgents is herdr's agent list as tidy_panes.py keyed it, by each agent's pane_id: a later agent
// with the same id wins. An agent whose pane_id is missing, or no string, keys no pane, since a tab
// record's pane is a string.
func tidyAgents(raw string) (map[string]pyjson.Object, error) {
	entries, err := tidyList(raw, "agent", tidyKeyAgents)
	if err != nil {
		return nil, err
	}
	agents := map[string]pyjson.Object{}
	for _, e := range entries {
		a, ok := e.(pyjson.Object)
		if !ok {
			return nil, errors.New("herdr's agent list holds an agent that is no object")
		}
		id, _ := a.Get(tidyKeyPane)
		switch id := id.(type) {
		case string:
			agents[id] = a
		case []any, pyjson.Object:
			return nil, errors.New("herdr's agent list holds a " + tidyKeyPane + " that is a list or an object")
		}
	}
	return agents, nil
}

// tidyLive is the pane ids herdr's pane list gives that are strings.
func tidyLive(raw string) (map[string]bool, error) {
	entries, err := tidyList(raw, "pane", tidyKeyPanes)
	if err != nil {
		return nil, err
	}
	live := map[string]bool{}
	for _, e := range entries {
		p, ok := e.(pyjson.Object)
		if !ok {
			return nil, errors.New("herdr's pane list holds a pane that is no object")
		}
		id, ok := p.Get(tidyKeyPane)
		if !ok {
			return nil, errors.New("herdr's pane list holds a pane with no " + tidyKeyPane)
		}
		switch id := id.(type) {
		case string:
			live[id] = true
		case []any, pyjson.Object:
			return nil, errors.New("herdr's pane list holds a " + tidyKeyPane + " that is a list or an object")
		}
	}
	return live, nil
}

// tidyList is the entries under result.<key> in raw, one of herdr's lists, named for errors by what.
// The Python iterated what it found there: a list gives its entries, and an empty object or an empty
// string none. A non-empty object or string gave keys or characters, which are no entries, and any
// other value could not be iterated, so each of those is an error.
func tidyList(raw, what, key string) ([]any, error) {
	v, err := pyjson.Decode([]byte(raw))
	if err != nil {
		return nil, fmt.Errorf("herdr's %s list: %w", what, err)
	}
	for _, k := range []string{tidyKeyResult, key} {
		o, ok := v.(pyjson.Object)
		if !ok {
			return nil, fmt.Errorf("herdr's %s list has no %s.%s", what, tidyKeyResult, key)
		}
		if v, ok = o.Get(k); !ok {
			return nil, fmt.Errorf("herdr's %s list has no %s.%s", what, tidyKeyResult, key)
		}
	}
	switch x := v.(type) {
	case []any:
		return x, nil
	case pyjson.Object:
		if len(x) == 0 {
			return nil, nil
		}
	case string:
		if x == "" {
			return nil, nil
		}
	}
	return nil, fmt.Errorf("herdr's %s list has no list under %s.%s", what, tidyKeyResult, key)
}

// tidyAgentName is tidy_panes.py's `(a or {}).get("name") or recorded`: herdr's name for the agent
// a, or recorded when a is nil or its name is missing or falsy in Python (null, "", false, 0, [] or
// {}). ok is false for a name that is truthy but no string, which the Python passed on as it was.
func tidyAgentName(a pyjson.Object, recorded string) (name string, ok bool) {
	v, _ := a.Get(tidyKeyName)
	truthy := true
	switch x := v.(type) {
	case nil:
		truthy = false
	case string:
		if x != "" {
			return x, true
		}
		truthy = false
	case bool:
		truthy = x
	case int64:
		truthy = x != 0
	case float64:
		truthy = x != 0
	case []any:
		truthy = len(x) > 0
	case pyjson.Object:
		truthy = len(x) > 0
	}
	if truthy {
		return "", false // a BigInt is never 0, so it is truthy too
	}
	return recorded, true
}

// tidyBasesKey is the setting that names the base branches, as base_for reads it.
const tidyBasesKey = "base_branches"

// tidyGitBound is how long one of tidy's git runs may take.
const tidyGitBound = 30 * time.Second

// Where tidy reads origin's board: the clone's refs for origin, and the board's two folders.
const (
	tidyOriginRefs   = "refs/remotes/origin/"
	tidyOriginHead   = tidyOriginRefs + "HEAD"
	tidyOriginPrefix = "origin/"
	tidyStories      = "stories/"
	tidyEpics        = "epics/"
	tidyBoardExt     = ".md"
)

// What a worktree holds that closing its agent's pane could leave behind.
const (
	tidyLostStatus  = "git status fails in its worktree"
	tidyLostWork    = "its worktree has uncommitted work"
	tidyLostHead    = "git could not read its worktree's HEAD"
	tidyLostCommits = "its worktree has commits not on origin"
	tidyLostBase    = "origin's base branch could not be told, so whether its worktree's HEAD is on origin is unknown"
)

// tidyOrigin reads, for drive.Tidy's DoneOffBoard, origin's board, what a worktree holds and an agent's
// session log. It reads the board once, on the first call, so a tidy with no done agent off the board
// runs no git.
type tidyOrigin struct {
	repo                  iface.Repo
	store                 iface.Store
	project, board, bases string // the frame's project and board, and the base_branches setting
	read1                 bool
	got                   drive.OriginBoard
	sess                  sessions.Sessions // the session logs, under the frame's claude_projects
	agentsLog             string            // the frame's agents.tsv, which names each agent's session
	runner                iface.AgentRunner // asks whether a process holds a background task's output file
}

// log is the lines of a's session log: the session herdr's agent_session names for its pane (a /clear
// moves it), else the one agents.tsv last recorded for its name, as status's between rows pick it.
// False when neither names a session, no projects folder was handed over, or the log cannot be read.
func (o *tidyOrigin) log(a drive.DoneAgent) ([]string, bool) {
	if o.sess.Projects == "" {
		return nil, false
	}
	sid := a.Session
	if sid == "" {
		sid = o.sess.SessionID(o.agentsLog, a.Name)
	}
	return o.sess.Log(sid)
}

// read is origin's board as this clone last fetched it: the files under the board's stories/ and
// epics/ on refs/remotes/origin/<base>. The base is the first base_branches entry the clone has a
// ref for, or origin's default branch (refs/remotes/origin/HEAD) when the list is empty, as base_for
// picks it but with no fetch: a clone behind origin still lists a story that has left it, which keeps
// its agent until a later tidy. A board outside the project's repo, a base it cannot tell, or a git
// that fails gives a board that is not Known.
func (o *tidyOrigin) read() drive.OriginBoard {
	if o.read1 {
		return o.got
	}
	o.read1 = true
	base := o.baseBranch(o.project)
	rel, ok := o.boardRel()
	if base == "" || !ok {
		return o.got
	}
	res, ok := o.git(o.project, "ls-tree", "-z", "--name-only", tidyOriginRefs+base, "--", rel+tidyStories, rel+tidyEpics)
	if !ok {
		return o.got
	}
	b := drive.OriginBoard{Stories: map[string]bool{}, Epics: map[string]bool{}, Known: true}
	for _, p := range strings.Split(res, "\x00") {
		if slug, ok := tidyItem(p, rel+tidyStories); ok {
			b.Stories[slug] = true
		} else if slug, ok := tidyItem(p, rel+tidyEpics); ok {
			b.Epics[slug] = true
		}
	}
	o.got = b
	return b
}

// tidyItem is the slug of the board file p names right under dir, <dir><slug>.md.
func tidyItem(p, dir string) (string, bool) {
	file, ok := strings.CutPrefix(p, dir)
	if !ok || strings.Contains(file, "/") {
		return "", false
	}
	slug, ok := strings.CutSuffix(file, tidyBoardExt)
	return slug, ok && slug != ""
}

// boardRel is the board's folder inside the project, "" or ending in /, as board_rel gives it, and
// false when the board is outside the project, so origin's copy of it is not the project's to read.
func (o *tidyOrigin) boardRel() (string, bool) {
	project, err := o.store.RealPath(o.project)
	if err != nil {
		return "", false
	}
	board, err := o.store.RealPath(o.board)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(project, board)
	switch {
	case err != nil || rel == ".." || strings.HasPrefix(rel, "../"):
		return "", false
	case rel == ".":
		return "", true
	}
	return filepath.ToSlash(rel) + "/", true
}

// baseBranch is origin's base branch as the clone at dir has it, or "" when it cannot tell. Each repo
// has its own, as base_for <repo> reads it: a story with repo: works in a repo whose default branch
// may differ from the project's.
func (o *tidyOrigin) baseBranch(dir string) string {
	if bases := strings.Fields(o.bases); len(bases) > 0 {
		for _, b := range bases {
			if _, ok := o.git(dir, "rev-parse", "-q", "--verify", tidyOriginRefs+b); ok {
				return b
			}
		}
		return ""
	}
	head, ok := o.git(dir, "symbolic-ref", "-q", "--short", tidyOriginHead)
	if !ok {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(head), tidyOriginPrefix)
}

// lost is what the worktree at dir holds that closing its agent's pane would leave behind, checked
// as tidy_worktrees checks a worktree it removes: nothing uncommitted, and its HEAD on
// origin/<its branch> or on origin's base branch in the worktree's own repo. A folder that is gone
// holds nothing.
func (o *tidyOrigin) lost(dir string) string {
	if _, err := o.store.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	st, ok := o.git(dir, "status", "--porcelain", "--untracked-files=normal")
	switch {
	case !ok:
		return tidyLostStatus
	case st != "":
		return tidyLostWork
	}
	head, ok := o.git(dir, "rev-parse", "--verify", "HEAD")
	if head = strings.TrimSpace(head); !ok || head == "" {
		return tidyLostHead
	}
	if branch, ok := o.git(dir, "symbolic-ref", "-q", "--short", "HEAD"); ok {
		if _, on := o.git(dir, "merge-base", "--is-ancestor", head, tidyOriginRefs+strings.TrimSpace(branch)); on {
			return ""
		}
	}
	base := o.baseBranch(dir)
	if base == "" {
		return tidyLostBase
	}
	if _, on := o.git(dir, "merge-base", "--is-ancestor", head, tidyOriginRefs+base); on {
		return ""
	}
	return tidyLostCommits
}

// git runs git in dir and gives its stdout, and whether it exited 0 in time.
func (o *tidyOrigin) git(dir string, args ...string) (string, bool) {
	res, err := o.repo.Run(iface.GitCall{Dir: dir, Bound: tidyGitBound, Args: args})
	if err != nil || res.TimedOut || res.Code != 0 {
		return "", false
	}
	return res.Stdout, true
}
