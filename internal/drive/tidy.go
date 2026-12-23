package drive

// tidy.go is the rule swarm.sh tidy applies to a pane whose agent herdr reports done or idle: close
// it once its story or epic has left origin's board, its worktree holds nothing a close could lose,
// and its session log shows its turn ended with only swarm.sh waits live. The drive's tidy action is
// swarm.sh tidy --yes (KindTidy), so the drive closes the same panes.

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pathhash"
)

// The words herdr gives an agent whose turn has ended.
const (
	herdrDone = "done"
	herdrIdle = "idle"
)

// What says which agent a pane holds, as bash's start_agent and internal/conduct's Start record it.
const (
	conductorRecord = "conductor"        // a conductor's pane name, in a tab named for its epic
	reviewPrefix    = "review-"          // a review agent's pane name, review-<slug>
	worktreeSuffix  = "-wt"              // worktree_for's folder, <repo>-wt/<slug>
	backlogName     = "conduct-backlog-" // conductor_name backlog: this, the project folder's name, then its hash
	backlogOldTab   = "backlog"          // the backlog conductor's tab before conductor_name, or backlog-<n>
	tabSep          = "-"                // next_pane's <tab>-<n> for a tab past the first
)

// The reasons DoneOffBoard gives.
const (
	whyStoryLeft = "done; its story left the board"
	whyEpicLeft  = "done; its epic left the board"
	whyUnread    = "done, but origin's board could not be read, so whether its item left it is unknown"
	whyBut       = ", but "
	whyNoLog     = "no session log of its could be read, so whether a background task of its still runs is unknown"
	whyBadLog    = "its session log holds an entry the background-task scan cannot read"
)

// DoneAgent is one of this project's panes whose agent herdr reports done or idle.
type DoneAgent struct {
	Record  string // the tab record's name for the pane, as start_agent wrote it, never cut
	Tab     string // the tab record file the pane is in
	Cwd     string // herdr's cwd for the agent, "" when it gives none
	State   string // herdr's word for the agent
	Name    string // herdr's name for the agent, or the record's when herdr gives none
	Session string // the session herdr's agent_session names for the pane, "" when it names none
}

// OriginBoard is the slugs of the stories and epics on origin's board. Known is false when the board
// could not be read: then no agent's item can be said to have left it.
type OriginBoard struct {
	Stories, Epics map[string]bool
	Known          bool
}

// BoardRead reads origin's board. DoneOffBoard calls it only for an agent this rule covers, so a
// tidy with none reads nothing.
type BoardRead func() OriginBoard

// Lost says what the worktree at dir holds that closing its agent's pane could leave behind, such as
// uncommitted work or commits not on origin, and "" when it holds nothing.
type Lost func(dir string) string

// SessionLog is the lines of a's session log, and false when no session is known for it or its log
// cannot be read.
type SessionLog func(a DoneAgent) ([]string, bool)

// Tidy is what DoneOffBoard reads besides the agent.
type Tidy struct {
	Project string            // PROJECT_DIR, which names the project's backlog conductor
	Board   BoardRead         // origin's board, read only for an agent the rule covers
	Lost    Lost              // what a worktree holds that a close could leave behind
	Log     SessionLog        // an agent's session log, read only for one the rule would close
	Runner  iface.AgentRunner // asks whether a process still holds a background task's output file
}

// DoneOffBoard decides a done or idle agent's pane: close reports whether tidy closes it, and reason
// says why, or why it is kept. reason is "" for a pane this rule does not cover, which tidy leaves as
// it did before: an agent herdr has in no ended turn, the backlog's conductor, and any agent that is
// no builder, review agent or epic conductor, such as the lead or a planner.
//
// A builder is a pane whose record names the folder it runs in, a worktree <repo>-wt/<slug>; a review
// agent's record is review-<slug> in that same worktree. Either closes once stories/<slug>.md is off
// origin's board, lost finds nothing in the worktree and busy finds nothing, and is kept, with what
// lost found, while the worktree holds work. A conductor's record is conductor, in the tab next_pane
// named for its epic (<epic>, or <epic>-<n> past the first): it closes once no epic on origin's board
// has that tab and busy finds nothing. A conductor runs in the main checkout, which holds no work of
// its own, so lost is not asked.
//
// Before any close, the agent's session log must show it between turns (bgtasks.Between): its turn
// has ended and every live task is a swarm.sh wait, watch or wait-pr with no swarm.sh merge in it.
// herdr's done or idle alone does not say so: a review agent whose background swarm.sh merge still
// waits for CI on main reads done, and a close would kill the merge. Any other live task, a turn under
// way, a log that cannot be read and one bgtasks.Scan errors on each keep the pane, named (busy).
//
// The backlog's conductor is the one in the tab conductor_name backlog names (BacklogConductor), or
// <it>-<n>, or in an older swarm.sh's backlog tab.
func (t Tidy) DoneOffBoard(a DoneAgent) (reason string, close bool) {
	if a.State != herdrDone && a.State != herdrIdle {
		return "", false
	}
	slug, worktree := storyOf(a)
	switch {
	case worktree:
		b := t.Board()
		if !b.Known {
			return whyUnread, false
		}
		if b.Stories[slug] {
			return "", false
		}
		if why := t.Lost(a.Cwd); why != "" {
			return whyStoryLeft + whyBut + why, false
		}
		return t.closeIf(a, whyStoryLeft)
	case a.Record == conductorRecord:
		if epicTab(a.Tab, map[string]bool{BacklogConductor(t.Project): true, backlogOldTab: true}) {
			return "", false
		}
		b := t.Board()
		if !b.Known {
			return whyUnread, false
		}
		if epicTab(a.Tab, b.Epics) {
			return "", false
		}
		return t.closeIf(a, whyEpicLeft)
	}
	return "", false
}

// closeIf closes a's pane, for reason left, unless busy finds something a close would cut short: then
// the pane is kept, with left and what busy found.
func (t Tidy) closeIf(a DoneAgent, left string) (string, bool) {
	if why := t.busy(a); why != "" {
		return left + whyBut + why, false
	}
	return left, true
}

// busy is what keeps a from being between turns, as bgtasks.BetweenWhy reads its session log and
// herdr's word for it, and "" when it is between turns. A log that cannot be read is whyNoLog, and one
// Scan errors on is whyBadLog: neither says the agent is idle, so neither lets the pane close.
func (t Tidy) busy(a DoneAgent) string {
	lines, ok := t.Log(a)
	if !ok {
		return whyNoLog
	}
	why, err := bgtasks.BetweenWhy(lines, a.State, t.Runner)
	if err != nil {
		return whyBadLog
	}
	return why
}

// storyOf is the story a builder or review agent works on, the folder its worktree is named for, and
// whether a's record and cwd make it one.
func storyOf(a DoneAgent) (slug string, ok bool) {
	if a.Cwd == "" {
		return "", false
	}
	dir := filepath.Clean(a.Cwd)
	slug = filepath.Base(dir)
	if !strings.HasSuffix(filepath.Base(filepath.Dir(dir)), worktreeSuffix) {
		return "", false
	}
	return slug, a.Record == slug || a.Record == reviewPrefix+slug
}

// epicTab reports whether tab is the tab next_pane names for an epic in epics: the epic itself, or
// <epic>-<n> for a number n of 2 or more. Two epics may claim one tab (foo-2 is foo's second tab and
// the epic foo-2's first); either one on the board keeps the conductor.
func epicTab(tab string, epics map[string]bool) bool {
	if epics[tab] {
		return true
	}
	i := strings.LastIndex(tab, tabSep)
	if i <= 0 {
		return false
	}
	n, err := strconv.Atoi(tab[i+1:])
	return err == nil && n >= 2 && tab[i+1:] == strconv.Itoa(n) && epics[tab[:i]]
}

// nameMax is bash's AGENT_NAME_MAX, the length agent_name cuts a name to.
const nameMax = 32

// backlogCut is how much of agent_name's conduct-backlog-<folder> conductor_name keeps before the hash.
const backlogCut = 25

// BacklogConductor is bash's conductor_name backlog for the project at project: agent_name's
// conduct-backlog-<the folder's name>, cut to 25, then - and path_hash's six hex digits
// (pathhash.PathHash, which bash's path_hash runs too).
func BacklogConductor(project string) string {
	n := agentnames.Cut(backlogName+filepath.Base(project), nameMax)
	if len(n) > backlogCut {
		n = n[:backlogCut]
	}
	return n + "-" + pathhash.PathHash(project)
}
