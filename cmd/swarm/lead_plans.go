package main

// lead_plans.go holds two entries from bash's lead queue (bin/lib/lifecycle.sh), which the lead queue's
// _lead-queue (lead_queue.go) runs in-process: _stop-lines is stop_lines, the stopped: lines of review
// agents' stop notes, and _plan-lines is plan_lines, the planned:, plan-missing: and
// plan-stalled: lines of each plan swarm. Their rules are
// internal/prqueue's (stops.go and plans.go). Each reads the poll's herdr agent list on stdin, as
// `herdr agent list` printed it (LEAD_AGENTS), and an empty stdin as a poll with no list (LEAD_AGENTS_OK
// empty): bash's here-string always gives at least a newline. This file hands each its reads:
//   - the board, the lead's seen file (LEAD_SEEN), events.tsv and the tab records through the store;
//   - the merge setting, stall_minutes and the log paths from the frame, and the time from the clock;
//   - SWARM_STOP_GRACE from the environment, as bash's STOP_GRACE read it, and PLAN_START_GRACE,
//     whose formula reads the agent starts' timings, from _plan-lines' --start-grace;
//   - in-process: no_agent_granted (the item-grants reader), prs_held for costs_tag (pr_stories' and
//     money_walk's Go), plan_pr_open (internal/next) and bg_running (internal/bgtasks over the agent's
//     session log);
//   - in-process too: story_conductor (leadReadsConductor), asked only when a line needs it, then for
//     every slug it may need, and label_record (panes.LabelRecord).
//
// A story_conductor read that fails fails the entry with exit 1, and it prints no line. So the queue fails as
// a die inside the bash's lead_queue did, and wait --lead keeps LEAD_SEEN as the last good poll left it.

import (
	"errors"
	"io"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
)

// The entries.
const (
	leadPlansStopEntry = "_stop-lines"
	leadPlansPlanEntry = "_plan-lines"
)

// leadPlansGraceFlag is _plan-lines' one flag: PLAN_START_GRACE, in seconds.
const leadPlansGraceFlag = "--start-grace"

// leadPlansGraceArgs is how many arguments _plan-lines takes: the flag and its value.
const leadPlansGraceArgs = 2

// leadPlansStopGraceEnv is the variable bash's STOP_GRACE read, and leadPlansStopGraceDefault its value
// when unset or empty, in seconds.
const (
	leadPlansStopGraceEnv     = "SWARM_STOP_GRACE"
	leadPlansStopGraceDefault = 120
)

// The paths under the project the entries read: the tab records' folder (bash's STATE_DIR) and the
// review agents' stop notes, with the tail of a note's name.
const (
	leadPlansStateDir   = "/.swarm/state"
	leadPlansReviewsDir = "/.swarm/reviews"
	leadPlansNoteGlob   = "*.stop.md"
	leadPlansNoteTail   = ".stop.md"
)

// The readers bash ran for prs_held, which name themselves on stderr when a read fails.
const leadPlansMoneyWalk = "_reader money-walk: "

// leadPlansStuck is prs_held's why for a PR whose stories cannot be read: it holds the PR.
const leadPlansStuck = " (a story on the board cannot be read, so whether it costs money is unknown)"

func init() {
	register(leadPlansStopEntry, entry{needsFrame: true, run: leadPlansStops})
	register(leadPlansPlanEntry, entry{needsFrame: true, run: leadPlansPlans})
}

// leadPlansStops is the _stop-lines entry: prqueue.Stops' StopLines, one line a stopped: line, with
// herdr's list on stdin, and exit 0. It exits 1 with one line when stdin cannot be read, when
// SWARM_STOP_GRACE is not a whole number, or when its story_conductor read fails;
// exitUsage with an argument.
func leadPlansStops(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, leadPlansStopEntry+" takes no argument, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	grace, err := leadPlansStopGrace(os.Getenv(leadPlansStopGraceEnv))
	if err != nil {
		return c.die(1, leadPlansStopEntry+": "+err.Error())
	}
	list, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, leadPlansStopEntry+": reading herdr's agent list: "+err.Error())
	}
	w, err := leadPlansWire(c)
	if err != nil {
		return c.die(1, leadPlansStopEntry+": "+err.Error())
	}
	defer w.close(false)
	reads := &leadPlansReads{
		read:  func(slugs []string) ([]string, error) { return leadReadsConductor(c, slugs) },
		slugs: func() []string { return leadPlansNoteSlugs(c) },
	}
	holds := w.holds()
	s := prqueue.Stops{
		Store: c.store, Project: c.frame.project, Board: c.frame.board, EventsLog: c.frame.eventsLog,
		Seen: c.frame.project + leadLinesDir + leadLinesSeenFile, Merge: c.frame.setting(mergeKey),
		Grace: grace, Now: clock.Real(), Listed: len(list) > 0,
		NoAgentGranted: func(slug string) bool {
			// granted_merge drops item-grants' stderr, and a grants: it cannot read grants nothing.
			yes, _ := holds.NoAgentGranted(slug)
			return yes
		},
		PRsHeld:        leadPlansHeld(c, w),
		StoryConductor: reads.conductor,
	}
	lines := s.StopLines()
	w.flush()
	if reads.err != nil {
		return c.die(1, leadPlansStopEntry+": "+reads.err.Error())
	}
	return leadLinesPrint(c, lines)
}

// leadPlansPlans is the _plan-lines entry: `_plan-lines --start-grace <seconds>`, prqueue.PlanLines'
// lines, with herdr's list on stdin, and exit 0. It exits 1 with one line when stdin cannot be read;
// exitUsage with other arguments, or a grace that is not a whole number.
func leadPlansPlans(c *call) int {
	if len(c.args) != leadPlansGraceArgs || c.args[0] != leadPlansGraceFlag {
		return c.die(exitUsage, leadPlansPlanEntry+" takes "+leadPlansGraceFlag+" <seconds>, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	grace, err := strconv.ParseInt(c.args[1], 10, 64)
	if err != nil {
		return c.die(exitUsage, leadPlansPlanEntry+": "+leadPlansGraceFlag+" takes a whole number of seconds, not "+strconv.Quote(c.args[1]))
	}
	list, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, leadPlansPlanEntry+": reading herdr's agent list: "+err.Error())
	}
	w, err := leadPlansWire(c)
	if err != nil {
		return c.die(1, leadPlansPlanEntry+": "+err.Error())
	}
	defer w.close(false)
	state := c.frame.project + leadPlansStateDir
	lines := prqueue.PlanLines(prqueue.PlanReads{
		Store: c.store, Project: c.frame.project, Board: c.frame.board, BoardInRepo: c.frame.boardInRepo,
		StateDir: state, Seen: c.frame.project + leadLinesDir + leadLinesSeenFile,
		Agents: list, AgentsOK: len(list) > 0, StartGrace: grace, Now: clock.Real,
		PlanPROpen:  w.idle().PlanPROpen,
		LabelRecord: func(file, label string) bool { return panes.LabelRecord(state, file, label) },
		BgRunning:   func(name string) bool { return leadPlansBgRunning(c, name) },
	})
	w.flush()
	return leadLinesPrint(c, lines)
}

// leadPlansWire is next's wiring for an entry, which asks herdr for no agent list: the poll's list
// comes on stdin, as bash's readers took LEAD_AGENTS, and herdr is not asked again.
func leadPlansWire(c *call) (*nextWire, error) {
	w, err := newNextWire(c, nextMode{})
	if err == nil {
		w.agentsDone = true
	}
	return w, err
}

// leadPlansStopGrace is STOP_GRACE from SWARM_STOP_GRACE's value v: leadPlansStopGraceDefault when v
// is empty, else v as a whole number of seconds. bash read any other value as an arithmetic
// expression; the entry refuses it, so a grace it cannot read stops the poll and says why.
func leadPlansStopGrace(v string) (int64, error) {
	if v == "" {
		return leadPlansStopGraceDefault, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, errors.New(leadPlansStopGraceEnv + " is " + strconv.Quote(v) + ", not a whole number of seconds")
	}
	return n, nil
}

// leadPlansNoteSlugs is the slug of each stop note under the project's reviews folder whose story
// file is on the board: every story StopLines may ask story_conductor about.
func leadPlansNoteSlugs(c *call) []string {
	notes, _ := c.store.Glob(c.frame.project+leadPlansReviewsDir, leadPlansNoteGlob)
	var out []string
	for _, f := range notes {
		slug := strings.TrimSuffix(path.Base(f), leadPlansNoteTail)
		if c.store.IsFile(c.frame.board + "/" + nextStories + "/" + slug + nextItemExt) {
			out = append(out, slug)
		}
	}
	return out
}

// leadPlansReads is story_conductor for StopLines (leadReadsConductor), and the first error of its reads.
// The first question reads every slug slugs gives, and the question itself; a later question reads that
// answer, or asks for a slug the first read did not have. A read that fails answers "", and its error
// stays in err.
type leadPlansReads struct {
	read  func(slugs []string) ([]string, error)
	slugs func() []string
	got   map[string]string
	err   error
}

// conductor is story_conductor <slug>.
func (r *leadPlansReads) conductor(slug string) string {
	if v, ok := r.got[slug]; ok || r.err != nil {
		return v
	}
	ask := []string{slug}
	if r.got == nil {
		if all := r.slugs(); slices.Contains(all, slug) {
			ask = all
		} else {
			ask = append(all, slug)
		}
	}
	answers, err := r.read(ask)
	if err != nil {
		r.err = err
		return ""
	}
	if r.got == nil {
		r.got = map[string]string{}
	}
	for i, s := range ask {
		r.got[s] = answers[i]
	}
	return r.got[slug]
}

// leadPlansHeld is `prs_held - <url>...` for costs_tag: for each URL, why its PR waits for the user's
// merge, money_walk over the stories whose prs: lists it (pr_stories), or "". A URL whose stories
// cannot be read is held, with prs_held's why. Each read that fails says why on stderr, as the
// readers prs_held ran did: pr_stories' as it reads, then money_walk's.
func leadPlansHeld(c *call, w *nextWire) boardstate.PRsHeld {
	g, m := readerGraphBoards(c, git.Repo{})
	same := storyprsRepo(c, gh.Host{}, git.Repo{})
	return func(urls []string) ([]string, error) {
		out := make([]string, len(urls))
		var walkErrs []error
		for i, u := range urls {
			slugs, err := storyprs.Stories(g.Reader, u, same)
			if err != nil {
				readerStoryPRsSay(c, err)
				out[i] = u + leadPlansStuck
				continue
			}
			why, err := graph.MoneyWalk(m, strings.Join(slugs, "\n"))
			walkErrs = append(walkErrs, err)
			out[i] = why
		}
		for _, err := range walkErrs {
			if err != nil {
				for _, l := range strings.Split(err.Error(), "\n") {
					w.warn(errors.New(leadPlansMoneyWalk + l))
				}
			}
		}
		return out, nil
	}
}

// leadPlansBgRunning is bg_running <name>, as _bg-running runs it with the config's stall_minutes and
// no <now>: whether the agent's Claude session, the one agents.tsv records for it, has a background
// task that counts. A log that cannot be read has none. A log line it cannot read says so on stderr,
// as _bg-running does, and counts as none.
func leadPlansBgRunning(c *call, name string) bool {
	s := sessions.Sessions{Store: c.store, Projects: c.frame.claudeProjects}
	lines, _ := s.Log(s.SessionID(c.frame.agentsLog, name))
	tasks, err := bgtasks.Scan(lines)
	running := false
	if err == nil {
		running, err = tasks.Running(c.frame.setting(stallMinutesKey), "", float64(clock.Real().UnixNano())/nanosPerSecond, herdr.Runner{})
	}
	if err != nil {
		// A stderr that fails to take the line leaves the answer, which is what plan_lines reads.
		_, _ = c.stderr.Write([]byte("swarm: _bg-running: " + err.Error() + "\n"))
		return false
	}
	return running
}
