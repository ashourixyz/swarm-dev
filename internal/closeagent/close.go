package closeagent

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// closeCauseWords is the one list of the causes close takes,
// why the builder stopped. met, stalled and bound are attempts; impossible, paused and cleared-on-error
// are not.
var closeCauseWords = []string{"met", closeImpossible, closeStalled, "bound", closePaused, closeCleared}

// The causes Close tells apart.
const (
	closeImpossible = "impossible"
	closeStalled    = "stalled"
	closePaused     = "paused"
	closeCleared    = "cleared-on-error"
)

// CauseWords is a copy of the causes close takes, in CLOSE_CAUSE_WORDS' order.
func CauseWords() []string { return slices.Clone(closeCauseWords) }

// IsCause is is_close_cause: word is one of the causes close takes.
func IsCause(word string) bool { return slices.Contains(closeCauseWords, word) }

// Causes is CLOSE_CAUSES, the causes as prose for messages: "met, impossible, stalled, bound, paused
// or cleared-on-error".
func Causes() string {
	last := len(closeCauseWords) - 1
	return strings.Join(closeCauseWords[:last], ", ") + " or " + closeCauseWords[last]
}

// closeNotClosed is NOT_CLOSED: what a close prints when the builder's pane could not be closed, with
// <name> for the name.
const closeNotClosed = "not closed: <name>'s pane is still open, so nothing was counted or cleared; close it again once herdr answers"

// closeNamePlaceholder is where closeNotClosed takes the name.
const closeNamePlaceholder = "<name>"

// The story's keys and values Close reads, and the trigger it steps a build up for.
const (
	closeKeyStatus   = "status"
	closeKeyHeldBy   = "held_by"
	closeKeyAttempts = "attempts"
	closeReady       = "ready"
	closeStoriesDir  = "/stories/"
	closeItemSuffix  = ".md"
	closeNoPR        = "no-pr"
	closeNoCause     = "no cause"
	closeEmptyList   = "[]"
	closeOpenState   = "OPEN"
	closeClosedState = "CLOSED"
	closeNoHead      = "-"
)

// closeAttemptsRE is the attempts: value close_agent counts on: empty, 0 or a whole number with no
// leading zero.
var closeAttemptsRE = regexp.MustCompile(`^(0|[1-9][0-9]*)?$`)

// CloseDeps is what Close reads and acts through. Writer's Reader reads the story's front matter and
// Writer's Set writes its attempts:. GoalOn is goal not off. StepUpPartway and StepUpBusy are the
// frame's STEP_UP_PARTWAY and STEP_UP_BUSY, which LadderStep exits with.
//
// The rest are the rules close_agent calls, each printing its own lines: Keep is keep_build (its urls
// and heads, - for a head gh did not give), BackToReady back_to_ready, Busy conductor_busy (BUSY_WHY,
// and whether it is busy), Held under_lead_hold (LEAD_HOLD_WHY, whether the story is under the lead's
// hold, and its die as the error), ImpossibleStory impossible_story, HeldStory held_story (leadblock.Held),
// EscalateStory escalate_story (leadblock.Escalate), RecordIncident record_incident <name> <outcome> <slug>, and
// LadderStep ladder_step's exit code. Out and Err are close's stdout and stderr.
//
// Role is the role agents.tsv last records for an agent name, as start records it cut to CutLen ("" for
// none, which IsConductor reads).
type CloseDeps struct {
	Panes                     Panes
	Builds                    Builds
	Writer                    frontmatter.Writer
	GoalOn                    bool
	StepUpPartway, StepUpBusy int
	Keep                      func(slug, cause string, urls, heads []string) error
	BackToReady               func(slug string) error
	Busy                      func(name string) (why string, busy bool)
	Role                      func(name string) string
	Held                      func(slug string) (why string, held bool, err error)
	ImpossibleStory           func(slug, prs string, listed bool) error
	HeldStory                 func(slug, cause, prs string) error
	EscalateStory             func(slug string, attempt int, prs string) error
	RecordIncident            func(name, outcome, slug string) error
	LadderStep                func(slug, trigger string) int
	Out, Err                  io.Writer
}

// closePR is the part of one PR in failed_build's list that Close reads.
type closePR struct {
	URL   string `json:"url"`
	State string `json:"state"`
	Head  string `json:"headRefOid"`
}

// closeRun is one close: what it was given, and what it found on the way.
type closeRun struct {
	d          CloseDeps
	name       string
	cause      string
	drop       bool
	f          string
	prs        string
	counted    bool
	live       bool
	src, wt    string
	resolveErr error
}

// Close is close_agent <name> [cause], with drop for close --drop: every die (the error, bash's text
// without "swarm: ") and line in bash's order. It refuses an unknown cause, a busy conductor, a bare
// close of a ready story with goal on (unless the lead holds it), and an impossible one Impossible
// refuses. Failed decides whether the close ends a failed build; an open PR there keeps the build
// (Keep), and an impossible close with no list, or one whose PR merged or is merging, is refused.
// Under the lead's hold, a counted close is a pause. Else a build that ends with no open or merged PR
// logs its idle-no-pr incident, and the ladder may step it up in place of the close. Then the pane
// shuts; a kept or refused pane ends the close. Before any clear, work origin lacks (Unpushed) keeps
// the worktree and branch, said on stderr. Last, the pause, the impossible hand-on, the paused or
// cleared-on-error hold, or the counted attempt, each clearing the build.
func Close(d CloseDeps, name, cause string, drop bool) error {
	c := &closeRun{d: d, name: name, cause: cause, drop: drop, f: d.Writer.Board + closeStoriesDir + name + closeItemSuffix}
	if err := c.refusals(); err != nil {
		return err
	}
	open, heads, err := c.failed()
	if err != nil {
		return err
	}
	if len(open) > 0 {
		return c.keep(open, heads)
	}
	holdWhy, lead, err := c.leadHold()
	if err != nil {
		return err
	}
	if c.counted && !lead {
		if stop, err := c.idleNoPR(); stop || err != nil {
			return err
		}
	}
	if shut, err := c.shut(); shut != ShutClosed || err != nil {
		return err
	}
	if c.cause == closeImpossible || c.counted {
		if kept, err := c.keptUnpushed(); kept || err != nil {
			return err
		}
	}
	return c.end(lead, holdWhy)
}

// closeHandsOn is a cause that hands the story on and counts nothing: impossible, paused and
// cleared-on-error.
func closeHandsOn(cause string) bool {
	return cause == closeImpossible || cause == closePaused || cause == closeCleared
}

// refusals is what close_agent refuses before Failed runs: an unknown cause, a conductor
// (IsConductor) with no story file that Busy finds busy, a bare close of a ready story with goal on
// and no lead hold, and an impossible close Impossible refuses.
func (c *closeRun) refusals() error {
	if c.cause != "" && !IsCause(c.cause) {
		return fmt.Errorf("close: the cause must be %s (swarm.sh close <name> [cause])", Causes())
	}
	isFile := c.d.Writer.Store.IsFile(c.f)
	if IsConductor(c.name, c.d.Role(agentnames.Cut(c.name, CutLen))) && !isFile {
		if why, busy := c.d.Busy(c.name); busy {
			return fmt.Errorf("close: %s %s, so nothing was closed: close it again once it is idle and no Finish PR of its is open. A swarm.sh merge --board that lands its Finish PR closes %s itself, once that merge has exited and %s is idle, as this close was tried", c.name, why, c.name, c.name)
		}
	}
	if err := c.goal(isFile); err != nil {
		return err
	}
	if c.cause == closeImpossible {
		if why, refused := c.d.Builds.Impossible(c.name); refused {
			return fmt.Errorf("close: %s cannot be closed impossible, because %s; nothing was closed", c.name, why)
		}
	}
	return nil
}

// conductorRole is the role agents.tsv records for a conductor.
const conductorRole = "conduct"

// IsConductor is whether name is a conductor's: conduct-<epic>, with role, the one agents.tsv last
// records for it, conduct or "" (no line). A story's slug may start with conduct- too, and its builder
// then has that name and a builder's role.
func IsConductor(name, role string) bool {
	return strings.HasPrefix(name, cutConductPrefix) && (role == "" || role == conductorRole)
}

// goal refuses a close with no cause, with goal on, of a story still ready that the lead does not hold.
func (c *closeRun) goal(isFile bool) error {
	if c.cause != "" || !c.d.GoalOn || !isFile {
		return nil
	}
	if st, err := c.value(c.d.Writer.FM, closeKeyStatus); st != closeReady || err != nil {
		return err
	}
	if _, held, err := c.d.Held(c.name); held || err != nil {
		return err
	}
	return fmt.Errorf("close: with goal on, %s's story is still ready, so say why its builder stopped: swarm.sh close %s <cause>, the cause one of %s", c.name, c.name, Causes())
}

// failed runs Failed. With a failed build, the close is counted, and without drop it gives the open
// PRs' URLs and heads; a list that cannot be read then dies, as nothing has closed yet. An impossible
// close with no failed build dies when a PR merged or is merging, and, without drop, when the PRs were
// not listed.
func (c *closeRun) failed() (open, heads []string, err error) {
	prs, found := c.d.Builds.Failed(c.name, c.drop)
	switch {
	case found == FailedBuild:
		c.counted, c.prs = true, prs
		var list []closePR
		perr := json.Unmarshal([]byte(prs), &list)
		// bash's any(p['state'] != 'CLOSED') reads as not True when the list does not parse.
		c.live = perr == nil && slices.ContainsFunc(list, func(p closePR) bool { return p.State != closeClosedState })
		if c.drop {
			return nil, nil, nil
		}
		if perr != nil {
			return nil, nil, fmt.Errorf("close: %s's PR list could not be read, so nothing was closed or counted", c.name)
		}
		open, heads = closeOpen(list)
	case c.cause == closeImpossible && found == FailedMerging:
		err = fmt.Errorf("close: a PR on story/%s merged or is merging (auto-merge set), so %s cannot be closed impossible: clearing its build would delete the branch under that PR; nothing was closed", c.name, c.name)
	case c.cause == closeImpossible && !c.drop:
		err = fmt.Errorf("close: %s's PRs were not listed (no builder open, or gh could not list them), so a PR may be open: swarm.sh close %s impossible --drop clears its build anyway; nothing was closed", c.name, c.name)
	}
	return open, heads, err
}

// closeOpen is the URLs of list's open PRs and their heads, - for a head gh did not give.
func closeOpen(list []closePR) (urls, heads []string) {
	for _, p := range list {
		if p.State != closeOpenState {
			continue
		}
		head := p.Head
		if head == "" {
			head = closeNoHead
		}
		urls, heads = append(urls, p.URL), append(heads, head)
	}
	return urls, heads
}

// keep is a close that ends a failed build whose PRs are open: Keep closes the builder alone and keeps
// the PRs in review, and a cause that hands the story on, which would close them, is refused.
func (c *closeRun) keep(open, heads []string) error {
	if closeHandsOn(c.cause) {
		return fmt.Errorf("close: %s's PR %s is open, and a %s close hands the story to the lead and clears its build, closing that PR: run swarm.sh close %s %s --drop for that, or close it with no cause (met, stalled or bound with goal on) to keep the PR in review; nothing was closed", c.name, strings.Join(open, " "), c.cause, c.name, c.cause)
	}
	return c.d.Keep(c.name, c.cause, open, heads)
}

// leadHold reads the lead's hold for a counted close with no cause or a counted one: under it, the
// close is a pause.
func (c *closeRun) leadHold() (why string, held bool, err error) {
	if !c.counted || closeHandsOn(c.cause) {
		return "", false, nil
	}
	return c.d.Held(c.name)
}

// idleNoPR is a counted close of a builder that stopped of itself (no cause, met or bound) with no
// open or merged PR: its idle-no-pr incident, with the slug passed, then the ladder's step-up. stop
// says the close ends here: stepped up, or a step-up that failed partway or is busy (the error).
func (c *closeRun) idleNoPR() (stop bool, err error) {
	if c.cause == closeStalled || closeHandsOn(c.cause) || c.live {
		return false, nil
	}
	cause := c.cause
	if cause == "" {
		cause = closeNoCause
	}
	outcome := fmt.Sprintf("idle-no-pr: closed (%s) with no open or merged PR on story/%s", cause, c.name)
	if err := c.d.RecordIncident(c.name, outcome, c.name); err != nil {
		return true, err
	}
	switch c.d.LadderStep(c.name, closeNoPR) {
	case 0:
		return true, nil
	case c.d.StepUpPartway:
		return true, fmt.Errorf("close: %s's step-up failed partway, after its builder was closed, so nothing more was closed or counted; wait --lead tells the lead, so leave %s alone", c.name, c.name)
	case c.d.StepUpBusy:
		return true, fmt.Errorf("close: another step-up or a restart of %s is running and may be starting its next builder, so nothing was closed or counted: wait on %s, then close it if it still needs closing", c.name, c.name)
	}
	return false, nil
}

// shut closes the pane. A kept pane prints closeNotClosed; a refused one said why already.
func (c *closeRun) shut() (ShutResult, error) {
	shut, err := c.d.Panes.Shut(c.name)
	if err == nil && shut == ShutKept {
		_, err = fmt.Fprintln(c.d.Out, strings.Replace(closeNotClosed, closeNamePlaceholder, c.name, 1))
	}
	return shut, err
}

// keptUnpushed resolves the story's repo and worktree, then keeps them when Unpushed finds work origin
// lacks, saying so on stderr. A repo that is not found leaves nothing unpushed, and the clear says so.
func (c *closeRun) keptUnpushed() (bool, error) {
	c.src, c.wt, c.resolveErr = c.d.Builds.Resolve(c.name)
	if c.resolveErr != nil {
		return false, nil
	}
	lost, kept := c.d.Builds.Unpushed(c.src, c.wt, c.name)
	if !kept {
		return false, nil
	}
	st, err := c.value(c.d.Writer.FM, closeKeyStatus)
	if err != nil {
		return true, err
	}
	heldBy, err := c.value(c.d.Writer.GetFM, closeKeyHeldBy)
	if err != nil {
		return true, err
	}
	why := ""
	// restart (internal/restart's Restart) starts only a ready story's builder with no hold (held_by:), so
	// only that one is told to.
	if st == closeReady && heldBy == "" {
		why = fmt.Sprintf(", and swarm.sh restart %s starts its builder there again", c.name)
	}
	_, err = fmt.Fprintf(c.d.Err, "swarm: %s: kept its worktree %s and branch story/%s in %s: %s. So this close closed its pane only, and nothing was counted, held, handed on or cleared. Push the work%s, or remove the worktree and branch by hand once the work is not wanted\n", c.name, c.wt, c.name, c.src, lost, why)
	return true, err
}

// end is the close's last step, once the pane has closed: the pause under the lead's hold, the
// impossible hand-on, the paused or cleared-on-error hold, a close that ended no build, or the attempt.
func (c *closeRun) end(lead bool, holdWhy string) error {
	switch {
	case lead:
		return c.paused(holdWhy)
	case c.cause == closeImpossible:
		// With drop, the build is cleared even when Failed found none; only PRs it listed are closed.
		if err := c.d.ImpossibleStory(c.name, c.prs, c.counted); err != nil {
			return err
		}
		return c.clear(fmt.Sprintf("the build of %s stopped (impossible), which is not an attempt", c.name))
	case c.cause == closePaused || c.cause == closeCleared:
		return c.held()
	case !c.counted:
		if !c.drop || !c.d.Writer.Store.IsFile(c.f) {
			return nil
		}
		_, err := fmt.Fprintf(c.d.Out, "not dropped: %s has no build this close can drop (it is neither ready nor in review or held with a PR open, its builder is closed with no PR open, a PR merged or is merging, or gh could not list its PRs)\n", c.name)
		return err
	}
	return c.attempt()
}

// paused is a counted close under the lead's hold: back to ready and cleared, with no attempt.
func (c *closeRun) paused(why string) error {
	if err := c.d.BackToReady(c.name); err != nil {
		return err
	}
	if err := c.clear(fmt.Sprintf("the build of %s stopped under the lead's hold (%s), which is not an attempt", c.name, why)); err != nil {
		return err
	}
	_, err := fmt.Fprintf(c.d.Out, "paused: %s is held by the lead (%s), so this close counted no attempt and started no step-up; swarm.sh hold --release %s lets a conductor start it again\n", c.name, why, c.name)
	return err
}

// held is a paused or cleared-on-error close: a counted one holds the story for the lead first, so a
// hold that cannot be written leaves the build there, then clears it. One that ended no build says so
// for a story an agent builds.
func (c *closeRun) held() error {
	if !c.counted {
		if _, refused := c.d.Builds.Impossible(c.name); refused {
			return nil
		}
		_, err := fmt.Fprintf(c.d.Out, "not held: %s (%s) ended no build here (no builder open, a PR merged or merging, or gh could not list its PRs), so its story is as it was: list it for the lead and do not start it again\n", c.name, c.cause)
		return err
	}
	if err := c.d.HeldStory(c.name, c.cause, c.list()); err != nil {
		return err
	}
	if err := c.d.BackToReady(c.name); err != nil {
		return err
	}
	return c.clear(fmt.Sprintf("the build of %s stopped (%s), which is not an attempt", c.name, c.cause))
}

// attempt counts the failed build: attempts: raised by one, back to ready, cleared, then escalated
// when it was an escalate build. An attempts: value that is not a whole number counts and clears
// nothing.
func (c *closeRun) attempt() error {
	v, err := c.value(c.d.Writer.GetFM, closeKeyAttempts)
	if err != nil {
		return err
	}
	n, aerr := strconv.Atoi(v)
	if !closeAttemptsRE.MatchString(v) || (v != "" && aerr != nil) {
		_, err := fmt.Fprintf(c.d.Err, "swarm: %s: attempts must be a non-negative whole number, not '%s'; this failed build is not counted or cleared\n", c.f, v)
		return err
	}
	n++
	if err := c.d.Writer.Set(c.f, []frontmatter.Pair{{Key: closeKeyAttempts, Value: strconv.Itoa(n)}}); err != nil {
		return err
	}
	if err := c.d.BackToReady(c.name); err != nil {
		return err
	}
	if err := c.clear(fmt.Sprintf("attempt %d at %s failed", n, c.name)); err != nil {
		return err
	}
	return c.d.EscalateStory(c.name, n, c.prs)
}

// clear is clear_build in the repo Resolve gave; when Resolve found none, stderr says so and nothing is
// cleared.
func (c *closeRun) clear(why string) error {
	if c.resolveErr != nil {
		_, err := fmt.Fprintf(c.d.Err, "swarm: %s: %s; nothing cleared\n", c.name, c.resolveErr)
		return err
	}
	return c.d.Builds.Clear(c.src, c.wt, c.name, why, c.list(), c.drop)
}

// list is Failed's PR list, [] when there is none.
func (c *closeRun) list() string {
	if c.prs == "" {
		return closeEmptyList
	}
	return c.prs
}

// value is $(fm <f> <key>) or $(get_fm <f> <key>), by read: the value with its trailing newlines cut.
func (c *closeRun) value(read func(item, key string) ([]byte, bool, error), key string) (string, error) {
	out, _, err := read(c.f, key)
	return strings.TrimRight(string(out), "\n"), err
}
