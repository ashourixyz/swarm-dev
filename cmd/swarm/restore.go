package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// restoreFileUsage starts the line a _resume-file run with the wrong arguments dies with.
	restoreFileUsage = "_resume-file takes <name> <session> <names> <gh-log> <arg>..."
	// restoreFileArgs is the fewest arguments _resume-file takes: four and one argument of the command.
	restoreFileArgs = 5
	// restoreRefused is _resume-refusal's exit when herdr would refuse the command.
	restoreRefused = 3
)

func init() {
	// bash's resume_file (bin/lib/agents.sh) runs it for start_agent and upgrade_one.
	register("_resume-file", entry{needsFrame: true, run: restoreFileCmd})
	// bash's resume_refusal runs it for the same two, before a pane opens or a key is sent.
	register("_resume-refusal", entry{run: restoreRefusalCmd})
}

// restoreFileCmd is the _resume-file entry, which bash's resume_file runs as `binary_run _resume-file
// <name> <session> <names> <gh-log> <arg>...`: what herdr runs to resume agent <name>, Claude session
// <session>, after a restart. In the frame's RESUME_DIR, made as mkdir -p makes it, it writes
// <session>.argv, the resume command <arg>... one argument a line, and <session>.py, the restore
// wrapper that command starts with (agentenv's RestoreText, with <names>, <gh-log> as gh-shim's log,
// the frame's project, AGENT_SHELL and gh-shim under its home), each through WritePrivate, so 0600
// whatever the umask. A file it cannot write dies with 1, after the os error's line, naming the agent
// and the folder as bash's resume_file did. Fewer than five arguments, or a session that is empty or
// holds a /, which would put its files outside RESUME_DIR, dies with exitUsage before anything is made.
func restoreFileCmd(c *call) int {
	if n := len(c.args); n < restoreFileArgs {
		return c.die(exitUsage, restoreFileUsage+", and was given "+strconv.Itoa(n)+" argument(s)")
	}
	name, session, names, ghLog, argv := c.args[0], c.args[1], c.args[2], c.args[3], c.args[4:] // outcome-scan: ok the entry's arguments; this line reads no file's columns
	if session == "" || strings.ContainsRune(session, '/') {
		return c.die(exitUsage, restoreFileUsage+": the session "+strconv.Quote(session)+" is empty or holds a /")
	}
	dir, err := c.frame.resumeDir()
	if err != nil {
		return c.die(1, err.Error())
	}
	shell, err := c.frame.agentShell()
	if err != nil {
		return c.die(1, err.Error())
	}
	lists, err := agentenv.Load()
	if err != nil {
		return c.die(1, err.Error())
	}
	// Joined as bash joined them, never cleaned, so RESUME_DIR's own spelling stays in each path.
	base := dir + "/" + session
	text := lists.RestoreText(agentenv.Restore{Names: names, Project: c.frame.project, Resume: base + ".argv", Shell: shell,
		Zdotdir: base + ".zdotdir", Name: name, GhLog: ghLog, GhShim: c.frame.home + "/bin/gh-shim"})
	if err := restoreFileWrite(c.store, dir, base, argv, text); err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: "+err.Error())
		return c.die(1, name+": could not write its restore wrapper in "+dir)
	}
	return 0
}

// restoreFileWrite makes dir, then writes base.argv, argv one argument a line, and base.py, text.
func restoreFileWrite(store iface.Store, dir, base string, argv []string, text string) error {
	if err := store.MkdirAll(dir); err != nil {
		return err
	}
	if err := store.WritePrivate(base+".argv", []byte(strings.Join(argv, "\n")+"\n")); err != nil {
		return err
	}
	return store.WritePrivate(base+".py", []byte(text))
}

// restoreRefusalCmd is the _resume-refusal entry, which bash's resume_refusal runs as `binary_run
// _resume-refusal <arg>...`. It fails closed: it exits 0 only when herdr would take <arg>... as a
// resume command (agentenv's ResumeRefusal), and prints why and exits restoreRefused when it would
// refuse it. No argument dies with exitUsage, and a reason it cannot print exits 1.
func restoreRefusalCmd(c *call) int {
	if len(c.args) == 0 {
		return c.die(exitUsage, "_resume-refusal takes <arg>..., and was given none")
	}
	why := agentenv.ResumeRefusal(c.args)
	if why == "" {
		return 0
	}
	if _, err := fmt.Fprintln(c.stdout, why); err != nil {
		return 1
	}
	return restoreRefused
}
