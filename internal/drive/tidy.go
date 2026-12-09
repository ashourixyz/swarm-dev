package drive

// tidy.go is the rule swarm.sh tidy applies to a pane whose agent herdr reports done or idle: close
// it once its story or epic has left origin's board and its worktree holds nothing a close could
// lose. The drive's tidy action is swarm.sh tidy --yes (KindTidy), so the drive closes the same panes.

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
)

// The words herdr gives an agent whose turn has ended.
const (
	herdrDone = "done"
	herdrIdle = "idle"
)

// What says which agent a pane holds, as bash's start_agent and start_conductor record it.
const (
	conductorRecord = "conductor"        // start_conductor's pane name, in a tab named for its epic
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
)

// DoneAgent is one of this project's panes whose agent herdr reports done or idle.
type DoneAgent struct {
	Record string // the tab record's name for the pane, as start_agent wrote it, never cut
	Tab    string // the tab record file the pane is in
	Cwd    string // herdr's cwd for the agent, "" when it gives none
	State  string // herdr's word for the agent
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

// Tidy is what DoneOffBoard reads besides the agent.
type Tidy struct {
	Project string    // PROJECT_DIR, which names the project's backlog conductor
	Board   BoardRead // origin's board, read only for an agent the rule covers
	Lost    Lost      // what a worktree holds that a close could leave behind
}

// DoneOffBoard decides a done or idle agent's pane: close reports whether tidy closes it, and reason
// says why, or why it is kept. reason is "" for a pane this rule does not cover, which tidy leaves as
// it did before: an agent herdr has in no ended turn, the backlog's conductor, and any agent that is
// no builder, review agent or epic conductor, such as the lead or a planner.
//
// A builder is a pane whose record names the folder it runs in, a worktree <repo>-wt/<slug>; a review
// agent's record is review-<slug> in that same worktree. Either closes once stories/<slug>.md is off
// origin's board and lost finds nothing in the worktree, and is kept, with what lost found, while the
// worktree holds work. A conductor's record is conductor, in the tab next_pane named for its epic
// (<epic>, or <epic>-<n> past the first): it closes once no epic on origin's board has that tab. A
// conductor runs in the main checkout, which holds no work of its own, so lost is not asked.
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
		return whyStoryLeft, true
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
		return whyEpicLeft, true
	}
	return "", false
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

// hashMod keeps path_hash's six hex digits: the checksum modulo 16^6.
const hashMod = 1 << 24

// BacklogConductor is bash's conductor_name backlog for the project at project: agent_name's
// conduct-backlog-<the folder's name>, cut to 25, then - and path_hash's six hex digits.
func BacklogConductor(project string) string {
	n := agentnames.Cut(backlogName+filepath.Base(project), nameMax)
	if len(n) > backlogCut {
		n = n[:backlogCut]
	}
	return fmt.Sprintf("%s-%06x", n, cksum([]byte(project))%hashMod)
}

// cksumPoly is the CRC-32 polynomial POSIX cksum uses, taken most significant bit first.
const cksumPoly = 0x04C11DB7

// cksum is POSIX cksum's checksum of data, which path_hash reads from `printf '%s' <path> | cksum`:
// a CRC over the bytes and then the length, least significant byte first, complemented.
func cksum(data []byte) uint32 {
	var crc uint32
	step := func(b byte) {
		crc ^= uint32(b) << 24
		for range 8 {
			if crc&(1<<31) != 0 {
				crc = crc<<1 ^ cksumPoly
			} else {
				crc <<= 1
			}
		}
	}
	for _, b := range data {
		step(b)
	}
	for n := len(data); n > 0; n >>= 8 {
		step(byte(n))
	}
	return ^crc
}
