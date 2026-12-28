// Package resumestart reopens an agent's Claude session in a pane and reports its resume command to
// herdr, as bash's restart_resume and upgrade_one did (bin/lib/lifecycle.sh). The restart entry
// (cmd/swarm/restart.go) and internal/upgradeone run it in process.
package resumestart

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// retryNap is the nap, in seconds, between restart's two starts.
	retryNap = 3
	// upgradeTries is how many times Upgrade tries a start herdr refuses as the agent's own pane still
	// holds its name, and upgradeNap the nap, in seconds, between two of them.
	upgradeTries = 5
	upgradeNap   = 3
	// upgradeNameTaken is herdr's error code for a name an agent holds, and upgradeHolder starts the word
	// of its message that names the holder's pane.
	upgradeNameTaken = "agent_name_taken"
	upgradeHolder    = "pane_id="
	// closeBound is how long herdr's pane close may take before it is killed and read as failed.
	closeBound = 10 * time.Second
	// resumeFlag comes before the session in a resume command, and the claude flags come after both. The
	// words before it differ by form (agentenv's ResumeArgv, or an older version's python3 -I <wrapper>).
	resumeFlag = "--resume"
)

// Deps is what Restart and Upgrade need: herdr's starts and pane close, the scaled nap, the real clock
// (Report's --seq) and where a warning line goes.
type Deps struct {
	Starts iface.Starts
	Panes  iface.Panes
	Nap    func(seconds float64) error
	Now    func() time.Time
	Warn   func(line string)
}

// Reopen is one session to reopen: the agent, its pane, the Claude session to resume, herdr's
// --timeout, and the resume command (resume_file's .argv), whose words past the session are the flags.
type Reopen struct {
	Name, Pane, Session string
	Timeout             time.Duration
	Argv                []string
}

// Report runs herdr pane report-agent for pane, idle, with session and argv as its resume command and
// the clock's nanoseconds as its --seq, as start_agent reports a fresh start.
func Report(s iface.Starts, now func() time.Time, pane, session string, argv []string) iface.HerdrCall {
	return s.ReportAgent(pane, iface.AgentReport{Source: "swarm", Agent: "claude", State: "idle",
		Seq: now().UnixNano(), Session: session, Argv: argv})
}

// Restart is restart_resume's start: herdr agent start with --resume, tried twice with a nap between,
// then Report, which herdr must take, as without it a herdr restart would resume the session without its
// guards. On a second failed start or a refused report it closes the pane and gives the die line.
func Restart(d Deps, r Reopen) error {
	for try := 1; ; try++ {
		call := start(d, r)
		if call.Err == nil {
			break
		}
		if try == 2 {
			return dieClosed(d, r.Pane, "restart: herdr could not reopen "+r.Name+"'s session "+r.Session+": "+Out(call))
		}
		_ = d.Nap(retryNap) // a scale nap refuses is one the frame's own checks refused first
	}
	if call := Report(d.Starts, d.Now, r.Pane, r.Session, r.Argv); call.Err != nil {
		return dieClosed(d, r.Pane, "restart: herdr did not take "+r.Name+"'s resume command, so a herdr restart would drop its guards; its pane is closed: "+Out(call))
	}
	return nil
}

// Upgrade is upgrade_one's start: herdr agent start with --resume, its die line on a failure, then
// Report, whose refusal only warns, as the hooks report the same command on the agent's next prompt.
// Claude has left the pane by now, but a loaded herdr can still hold the agent's name for it, so a start
// refused for that alone is tried again after a nap, upgradeTries times in all; a nap cut short ends it.
func Upgrade(d Deps, r Reopen) error {
	for try := 1; ; try++ {
		call := start(d, r)
		if call.Err == nil {
			if try > 1 {
				d.Warn("swarm: " + r.Name + ": herdr still held its name for its own pane; started on try " + strconv.Itoa(try))
			}
			break
		}
		if try == upgradeTries || !upgradeHeldByOwn(call, r.Pane) || d.Nap(upgradeNap) != nil {
			return errors.New(r.Name + ": herdr could not start it again (" + Out(call) + ")")
		}
	}
	if call := Report(d.Starts, d.Now, r.Pane, r.Session, r.Argv); call.Err != nil {
		d.Warn("swarm: " + r.Name + ": herdr did not take its resume command; its next prompt's hook reports it")
	}
	return nil
}

// upgradeHeldByOwn says whether herdr refused the start as the name is taken, and every holder its
// message names ("candidates: terminal_id=<id> pane_id=<pane> workspace_id=<id> ...") is pane.
func upgradeHeldByOwn(call iface.HerdrCall, pane string) bool {
	var answer struct {
		Error struct{ Code, Message string }
	}
	if json.Unmarshal([]byte(Out(call)), &answer) != nil || answer.Error.Code != upgradeNameTaken {
		return false
	}
	own := false
	for _, word := range strings.Fields(answer.Error.Message) {
		if holder, ok := strings.CutPrefix(word, upgradeHolder); ok {
			if holder != pane {
				return false
			}
			own = true
		}
	}
	return own
}

// start runs herdr agent start <name> --kind claude --pane <pane> --timeout <ms> -- --resume <session>
// <flags...>.
func start(d Deps, r Reopen) iface.HerdrCall {
	args := []string{resumeFlag, r.Session}
	if at := slices.Index(r.Argv, resumeFlag) + 2; at > 1 && at < len(r.Argv) {
		args = append(args, r.Argv[at:]...)
	}
	return d.Starts.AgentStart(iface.AgentStartArgs{Name: r.Name, Kind: "claude", Pane: r.Pane, Timeout: r.Timeout, Args: args})
}

// dieClosed closes pane and gives msg as the error, with a note when the close failed.
func dieClosed(d Deps, pane, msg string) error {
	if _, _, err := d.Panes.PaneClose(pane, closeBound); err != nil {
		msg += " (and pane " + pane + " could not be closed: close it by hand)"
	}
	return errors.New(msg)
}

// Out is what herdr printed, as bash's "$(herdr ... 2>&1)" kept it: stdout then stderr, the trailing
// newlines dropped. When herdr printed nothing and did not exit on its own (it could not start, or its
// bound cut it), it is why.
func Out(call iface.HerdrCall) string {
	out := strings.TrimRight(call.Stdout+call.Stderr, "\n")
	if out == "" && call.Exit == -1 && call.Err != nil {
		return call.Err.Error()
	}
	return out
}
