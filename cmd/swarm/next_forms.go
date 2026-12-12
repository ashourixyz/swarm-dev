package main

// next_forms.go is the _next-form entry: the rules of next that bash outside next still calls, each
// one form, so bash keeps a one-line binary_run for each and no copy of the rule. The forms read
// through next's wiring (next.go): the board as it is now, and, when a bash report hands down its
// deadline and skip file (SWARM_REPORT_END, SWARM_REPORT_SKIP_FILE), that deadline.

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/next"
)

// The forms' names and words.
const (
	nextFormBoardReady   = "board-ready"
	nextFormBuildable    = "buildable"
	nextFormOneOff       = "one-off-started"
	nextFormPlannable    = "plannable-epics"
	nextFormRunning      = "running-conductors"
	nextFormStop         = "conductor-stop"
	nextFormConductReady = "conduct-ready"
	nextFormGroup        = "group-conductor"
	nextFormCollected    = "report-collected"
	nextFormWorkLeft     = "agent-work-left"
	nextFormNoteGroup    = "note-group"
	nextFormPlanPR       = "plan-pr-open"
	nextFormIdleWarned   = "idle-warned"
	nextFormWaiting      = "waiting-on-user"
	nextFormLines        = "next-lines"

	nextFormReview  = "--review"
	nextFormStarted = "--started"
	nextFormSay     = "--say"
	nextFormCount   = "count"
	// nextFormNo is a yes-or-no form's exit for no, as the bash function's test returned 1.
	nextFormNo = 1
)

// nextFormRun is one form: it gets the wire and the form's arguments, and returns the exit code.
type nextFormRun func(w *nextWire, args []string) int

// nextForms is the forms by name, each with how many arguments it takes at least and at most.
var nextForms = map[string]struct {
	min, max int
	run      nextFormRun
}{
	nextFormBoardReady:   {0, 1, nextFormBoardReadyRun},
	nextFormBuildable:    {1, 1, nextFormBuildableRun},
	nextFormOneOff:       {1, 1, nextFormOneOffRun},
	nextFormPlannable:    {0, 0, nextFormPlannableRun},
	nextFormRunning:      {0, 0, nextFormRunningRun},
	nextFormStop:         {1, 1, nextFormStopRun},
	nextFormConductReady: {0, 2, nextFormConductReadyRun},
	nextFormGroup:        {1, 1, nextFormGroupRun},
	nextFormCollected:    {2, 3, nextFormCollectedRun},
	nextFormWorkLeft:     {1, 2, nextFormWorkLeftRun},
	nextFormNoteGroup:    {1, 2, nextFormNoteGroupRun},
	nextFormPlanPR:       {1, 1, nextFormPlanPRRun},
	nextFormIdleWarned:   {0, 2, nextFormIdleWarnedRun},
	nextFormWaiting:      {0, 1, nextFormWaitingRun},
	nextFormLines:        {0, 0, nextFormLinesRun},
}

func init() {
	register("_next-form", entry{needsFrame: true, run: nextForm})
}

// nextFormUsage names the forms in the usage line.
const nextFormUsage = "_next-form takes a form: board-ready [--review|--started], buildable <story file>, one-off-started <slug>, " +
	"plannable-epics, running-conductors, conductor-stop <conductor>, conduct-ready [--say <groups>], group-conductor <epic>, " +
	"report-collected <conductor> <report> [tried], agent-work-left <epic> [count], note-group <slug> [<epic>], plan-pr-open <epic>, " +
	"idle-warned [<tail>] [<step>], waiting-on-user [<holds>] or next-lines"

// nextForm is the _next-form entry: `_next-form <form> [args]` runs the form, which prints what its
// bash function printed and exits as it returned. With no form, one it does not know, or the wrong
// number of arguments, it exits exitUsage with one line.
func nextForm(c *call) int {
	if len(c.args) == 0 {
		return c.die(exitUsage, nextFormUsage+", and was given none")
	}
	f, ok := nextForms[c.args[0]]
	args := c.args[1:]
	if !ok || len(args) < f.min || len(args) > f.max {
		return c.die(exitUsage, nextFormUsage+", and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	signalsIgnorePipe()
	handed := envSet(envReportEnd)
	w, err := newNextWire(c, nextMode{bounded: handed, handed: handed})
	if err != nil {
		return c.die(1, "_next-form: "+err.Error())
	}
	defer w.close(handed)
	code := f.run(w, args)
	w.flush()
	return code
}

// envSet reports whether the variable is set and not empty.
func envSet(name string) bool {
	return os.Getenv(name) != ""
}

// nextFormPrint prints each line and a newline, and gives code. A stdout that fails to take a line (a
// reader that stopped early, `| head -1`) ends the printing, and the form's answer stands.
func (w *nextWire) nextFormPrint(lines []string, code int) int {
	for _, l := range lines {
		if _, err := fmt.Fprintln(w.c.stdout, l); err != nil {
			break
		}
	}
	return code
}

// nextFormBool is a yes-or-no form's exit.
func nextFormBool(yes bool) int {
	if yes {
		return 0
	}
	return nextFormNo
}

// nextFormBoardReadyRun is board_ready [--review|--started].
func nextFormBoardReadyRun(w *nextWire, args []string) int {
	mode := next.ReadyPlain
	if len(args) == 1 {
		switch args[0] {
		case nextFormReview:
			mode = next.ReadyReview
		case nextFormStarted:
			mode = next.ReadyStarted
		default:
			return w.c.die(exitUsage, "_next-form board-ready takes --review or --started, not "+strconv.Quote(args[0]))
		}
	}
	lines, err := w.ready().BoardReady(mode)
	w.warn(err)
	return w.nextFormPrint(lines, 0)
}

// nextFormBuildableRun is buildable_story <story file>.
func nextFormBuildableRun(w *nextWire, args []string) int {
	yes, err := w.ready().BuildableStory(args[0])
	w.warn(err)
	return nextFormBool(yes)
}

// nextFormOneOffRun is one_off_started <slug>.
func nextFormOneOffRun(w *nextWire, args []string) int {
	yes, err := w.ready().OneOffStarted(args[0])
	w.warn(err)
	return nextFormBool(yes)
}

// nextFormPlannableRun is plannable_epics.
func nextFormPlannableRun(w *nextWire, _ []string) int {
	lines, err := w.ready().PlannableEpics()
	w.warn(err)
	return w.nextFormPrint(lines, 0)
}

// nextFormRunningRun is running_conductors over the agent list on stdin: bash's one line pipes
// `herdr agent list` in, so a caller that answers it from a list it read (herdr_from) keeps that list,
// inside a pane or not.
func nextFormRunningRun(w *nextWire, _ []string) int {
	in, err := io.ReadAll(w.c.stdin)
	if err != nil {
		return w.c.die(1, "_next-form running-conductors: reading the agent list: "+err.Error())
	}
	w.listing = strings.TrimRight(string(in), "\n")
	w.listOK, w.agentsDone = w.listing != "", true
	return w.nextFormPrint(w.running(), 0)
}

// nextFormStopRun is conductor_stop <conductor>: auth, stuck, model or nothing.
func nextFormStopRun(w *nextWire, args []string) int {
	w.listAnyway = true // conductor_stop's agent_field read herdr's list wherever it ran
	stop, err := w.conduct().ConductorStop(args[0])
	w.warn(err)
	if stop == "" {
		return 0
	}
	return w.nextFormPrint([]string{stop}, 0)
}

// nextFormConductReadyRun is conduct_ready [--say <groups>]: its lines, and exit 1 when a start failed.
func nextFormConductReadyRun(w *nextWire, args []string) int {
	say, groups := false, []string(nil)
	if len(args) > 0 {
		if args[0] != nextFormSay {
			return w.c.die(exitUsage, "_next-form conduct-ready takes --say <groups>, not "+strconv.Quote(args[0]))
		}
		say = true
		if len(args) == 2 {
			groups = nextLines(args[1])
		}
	}
	// conduct_ready read herdr's list wherever it ran, a merge outside a pane included: outside herdr it
	// then names the swarm.sh conduct to run.
	w.listAnyway = true
	lines, failed, err := w.conduct().ConductReady(say, groups)
	w.warn(err)
	return w.nextFormPrint(lines, nextFormBool(!failed))
}

// nextFormGroupRun is group_conductor <epic>.
func nextFormGroupRun(w *nextWire, args []string) int {
	return w.nextFormPrint([]string{w.conduct().GroupConductor(args[0])}, 0)
}

// nextFormCollectedRun is report_collected <conductor> <report> [tried].
func nextFormCollectedRun(w *nextWire, args []string) int {
	return nextFormBool(w.conduct().ReportCollected(args[0], args[1], len(args) == 3 && args[2] != ""))
}

// nextFormWorkLeftRun is agent_work_left <epic> [count]: with count, how many stories it counts.
func nextFormWorkLeftRun(w *nextWire, args []string) int {
	h := w.holds()
	if len(args) == 2 && args[1] == nextFormCount {
		n, err := h.AgentWorkCount(args[0])
		w.warn(err)
		return w.nextFormPrint([]string{strconv.Itoa(n)}, nextFormBool(n > 0))
	}
	yes, err := h.AgentWorkLeft(args[0])
	w.warn(err)
	return nextFormBool(yes)
}

// nextFormNoteGroupRun is note_group <slug> <epic>.
func nextFormNoteGroupRun(w *nextWire, args []string) int {
	epic := ""
	if len(args) == 2 {
		epic = args[1]
	}
	g, err := w.holds().NoteGroup(args[0], epic)
	w.warn(err)
	return w.nextFormPrint([]string{g}, 0)
}

// nextFormPlanPRRun is plan_pr_open <epic>.
func nextFormPlanPRRun(w *nextWire, args []string) int {
	return nextFormBool(w.idle().PlanPROpen(args[0]))
}

// nextFormIdleWarnedRun is idle_warned [<tail>] [<step>]: the lines, or the warning on stderr and exit 1.
func nextFormIdleWarnedRun(w *nextWire, args []string) int {
	tail, step := "", ""
	if len(args) > 0 {
		tail = args[0]
	}
	if len(args) > 1 {
		step = args[1]
	}
	lines, warning := w.idle().IdleWarned(tail, step)
	if warning != nil {
		w.warnNow(warning.Error())
		return 1
	}
	return w.nextFormPrint(lines, 0)
}

// nextFormWaitingRun is waiting_on_user [holds].
func nextFormWaitingRun(w *nextWire, args []string) int {
	holds, given := "", len(args) == 1
	if given {
		holds = args[0]
	}
	rows, err := w.wait().WaitingOnUser(holds, given)
	w.warn(err)
	return w.nextFormPrint(rows, 0)
}

// nextFormLinesRun is next_lines, status's read of next: the step's lines, its release-held: line and
// the lead-hold: lines. The no-agent lines status read come on stdin, so the step asks herdr and ps
// nothing more for them.
func nextFormLinesRun(w *nextWire, _ []string) int {
	in, err := io.ReadAll(w.c.stdin)
	if err != nil {
		return w.c.die(1, "_next-form next-lines: reading the no-agent lines: "+err.Error())
	}
	given := nextLines(string(in))
	w.given = &given
	lines, err := next.Lines(next.LinesDeps{Step: w.reportStep, Holds: w.holdLines})
	w.flush()
	if code := w.nextFormPrint(lines, 0); code != 0 || err == nil {
		return code
	}
	return w.c.die(1, "_next-form next-lines: the step could not be worked out: "+err.Error())
}
