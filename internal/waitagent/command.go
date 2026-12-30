package waitagent

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// CommandNotIdle is WAIT_NOT_IDLE: a wait --idle on a builder ended 0 on anything but idle or done.
const CommandNotIdle = 5

// CommandTimeoutMs is a wait's timeout when its argv gives none: an hour.
const CommandTimeoutMs = 3600000

// ErrCommandOutsideHerdr is require_herdr's refusal: HERDR_ENV is not 1. The entry dies with
// start-agent's text for it, so the text has one copy.
var ErrCommandOutsideHerdr = errors.New("wait: HERDR_ENV is not 1")

// commandUsage is the missing-name refusal's form.
const commandUsage = "wait [--stall] [--idle] [--past <sha>] <name> [timeout-ms] | --until-report <name>"

// commandReview is a review agent's slug, review-<slug>, with the story's slug as its group.
var commandReview = regexp.MustCompile(`^review-([a-z0-9-]+)$`)

// CommandDeps is what Command reads and runs, with Conductor's own.
type CommandDeps struct {
	ConductorDeps
	Past    func(slug, sha, name string) error // past_target: wait --past's refusals, nil on a builder
	Role    func(name string) string           // the role agents.tsv last records for name, "" with none
	Reviews string                             // the project's .swarm/reviews folder
}

// CommandOutcome is a wait's stdout, the stderr line Command adds itself, and its exit code. Any
// other stderr line is the waits' own.
type CommandOutcome struct {
	Out  string
	Err  string
	Code int
}

// Command is wait_command and wait_body, every form but wait --lead, whose argv the wait entry hands
// to its --lead form (cmd/swarm/lead_wait.go). args are the command's arguments; herdrEnv is HERDR_ENV's value. A refusal is an error,
// which the entry dies with (exit 1).
// In the bash's order: --past with --until-report (or --lead) anywhere is refused; HERDR_ENV not 1
// is refused (ErrCommandOutsideHerdr) before any agent is looked up; then --until-report as the first
// argument, then --stall, --idle and --past <sha> in any order, then the name, cut to an agent name,
// and its timeout. --past runs past_target. --until-report waits on a live conductor with no
// deadline; a live conductor (pastConductor) is waited on with its report; a review agent, by its
// recorded role, with .swarm/reviews/<slug>.md from the full slug given, and an idle one whose file
// never came fails; any other agent through wait_agent, a wait with neither --stall nor --idle with
// Stopped set, and --idle mapping a 0 on anything but idle or done to CommandNotIdle.
func Command(args []string, herdrEnv string, d CommandDeps) (CommandOutcome, error) {
	if err := commandPastOther(args); err != nil {
		return CommandOutcome{}, err
	}
	if herdrEnv != "1" {
		return CommandOutcome{}, ErrCommandOutsideHerdr
	}
	f, err := commandParse(args)
	if err != nil {
		return CommandOutcome{}, err
	}
	n := agentnames.Cut(f.slug, report.AgentNameMax)
	if f.past {
		if err := d.Past(f.slug, f.sha, n); err != nil {
			return CommandOutcome{}, err
		}
	}
	live := pastConductor(n, d.Role)
	if f.until {
		if !live {
			return CommandOutcome{}, fmt.Errorf("wait --until-report waits only on a conductor (conduct-<epic>), not %s", n)
		}
		r := Conductor(n, 0, "", false, d.ConductorDeps)
		return CommandOutcome{Out: r.Out, Code: r.Code}, nil
	}
	ms, err := commandTimeout(f.timeout)
	if err != nil {
		return CommandOutcome{}, err
	}
	if live {
		r := Conductor(n, ms, "", f.idle, d.ConductorDeps)
		return CommandOutcome{Out: r.Out, Code: r.Code}, nil
	}
	if m := commandReview.FindStringSubmatch(f.slug); m != nil && d.Role(n) == "review" {
		return commandReviewWait(n, ms, d.Reviews+"/"+m[1]+".md", d), nil
	}
	// A plain wait asks turn_stopped itself: --stall has it in wait_ends, and --idle has turn_idle.
	plain := !f.stall && !f.idle
	r := d.Agent(CommandWait{Name: n, Timeout: ms, Stall: f.stall, Idle: f.idle, Stopped: plain})
	if !f.idle {
		return CommandOutcome{Out: r.Out, Code: r.Code}, nil
	}
	return commandIdle(r), nil
}

// commandForm is a wait's argv, read.
type commandForm struct {
	until, stall, idle, past bool
	sha, slug, timeout       string
}

// commandPastOther is wait_command's first refusal: --past waits on a builder, so an argv that also
// holds --until-report or --lead, anywhere, names the last of those two.
func commandPastOther(args []string) error {
	past, other := false, ""
	for _, a := range args {
		switch a {
		case "--past":
			past = true
		case "--lead", "--until-report":
			other = a
		}
	}
	if past && other != "" {
		return fmt.Errorf("wait [--stall] --past <sha> <slug> waits on a builder; it takes no %s", other)
	}
	return nil
}

// commandParse reads args as wait_body does: --past anywhere marks a --past wait; --until-report
// only as the first argument; then --stall, --idle and --past <sha> in any order; then the name and
// the timeout. A missing or empty name is the usage error.
func commandParse(args []string) (commandForm, error) {
	var f commandForm
	for _, a := range args {
		f.past = f.past || a == "--past"
	}
	if len(args) > 0 && args[0] == "--until-report" {
		f.until, args = true, args[1:]
	}
	for len(args) > 0 {
		switch args[0] {
		case "--stall":
			f.stall, args = true, args[1:]
		case "--idle":
			f.idle, args = true, args[1:]
		case "--past":
			args = args[1:]
			if len(args) > 0 {
				f.sha, args = args[0], args[1:]
			}
		default:
			return commandRest(f, args)
		}
	}
	return commandRest(f, args)
}

// commandRest takes the name and the timeout from what is left of the argv.
func commandRest(f commandForm, args []string) (commandForm, error) {
	if len(args) == 0 || args[0] == "" {
		return f, fmt.Errorf("%s: no agent name", commandUsage)
	}
	f.slug = args[0]
	if len(args) > 1 {
		f.timeout = args[1]
	}
	return f, nil
}

// commandTimeout is the timeout in milliseconds: CommandTimeoutMs when none or an empty one is
// given, else a whole number.
func commandTimeout(s string) (int, error) {
	if s == "" {
		return CommandTimeoutMs, nil
	}
	ms, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("%s: the timeout is a whole number of milliseconds, not '%s'", commandUsage, s)
	}
	return ms, nil
}

// commandReviewWait waits on the review agent n as on a conductor, with its findings file f as the
// report: an idle one whose file never came fails, so a caller never takes a timeout for a finished
// review.
func commandReviewWait(n string, ms int, f string, d CommandDeps) CommandOutcome {
	r := Conductor(n, ms, f, false, d.ConductorDeps)
	out := strings.TrimRight(r.Out, "\n")
	o := CommandOutcome{Out: out + "\n", Code: r.Code}
	if r.Code == 0 && out == "idle" && !d.Exists(f) {
		o.Err = fmt.Sprintf("swarm: %s: idle with no findings file (%s) at the timeout\n", n, f)
		o.Code = 1
	}
	return o
}

// commandIdle is a builder's wait --idle after its wait_agent: the lines it printed, and its exit
// code, unless it ended 0 on anything but idle or done, which is CommandNotIdle.
func commandIdle(r CommandResult) CommandOutcome {
	out := strings.TrimRight(r.Out, "\n")
	o := CommandOutcome{Code: r.Code}
	if out != "" {
		o.Out = out + "\n"
	}
	if r.Code != 0 {
		return o
	}
	last := out[strings.LastIndex(out, "\n")+1:]
	if last != "idle" && last != "done" {
		o.Code = CommandNotIdle
	}
	return o
}
