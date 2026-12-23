package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/resumestart"
)

// resumeStartUsage starts the line a run with the wrong arguments dies with.
const resumeStartUsage = "_resume-start takes restart|upgrade <name> <pane> <session> <timeout-ms> <argv-file>"

func init() {
	// bash's upgrade_one (bin/lib/lifecycle.sh) runs it with no frame but the plugin root; restart
	// (restart.go) runs internal/resumestart's Restart in process.
	register("_resume-start", entry{run: func(c *call) int {
		h := herdr.Runner{}
		return resumeStartRun(c, resumestart.Deps{Starts: h, Panes: h, Nap: clock.Nap, Now: clock.Real,
			Warn: func(l string) { _, _ = fmt.Fprintln(c.stderr, l) }})
	}})
}

// resumeStartRun is _resume-start restart|upgrade <name> <pane> <session> <timeout-ms> <argv-file>: it
// reopens <session> in <pane> with herdr's --timeout <timeout-ms> and the flags of the resume command in
// <argv-file> (resume_file's .argv, one word a line), then reports that command to herdr, through
// resumestart's Restart or Upgrade. It prints nothing on stdout and exits 0 once the session is open,
// or dies with 1 and the form's die line. Wrong arguments, or an argv file it cannot read, die with
// exitUsage or 1, before herdr starts. Started from a background job (SIGINT ignored), it ignores
// SIGQUIT too (signalsJobQuit), so its herdr runs as bash's did.
func resumeStartRun(c *call, d resumestart.Deps) int {
	signalsJobQuit()
	if len(c.args) != 6 {
		return c.die(exitUsage, fmt.Sprintf("%s, and was given %d arguments", resumeStartUsage, len(c.args)))
	}
	form, msArg := c.args[0], c.args[4] // outcome-scan: ok _resume-start's own <timeout-ms> argument, read from no file
	run := map[string]func(resumestart.Deps, resumestart.Reopen) error{"restart": resumestart.Restart, "upgrade": resumestart.Upgrade}[form]
	ms, err := strconv.Atoi(msArg)
	if run == nil || err != nil || ms < 1 {
		return c.die(exitUsage, resumeStartUsage+": the form must be restart or upgrade and the timeout a whole number above 0, not "+
			strconv.Quote(form)+" and "+strconv.Quote(msArg))
	}
	data, err := c.store.ReadFile(c.args[5])
	if err != nil {
		return c.die(1, "_resume-start: reading the resume command: "+err.Error())
	}
	r := resumestart.Reopen{Name: c.args[1], Pane: c.args[2], Session: c.args[3], Timeout: time.Duration(ms) * time.Millisecond,
		Argv: strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")}
	if err := run(d, r); err != nil {
		return c.die(1, err.Error())
	}
	return 0
}
