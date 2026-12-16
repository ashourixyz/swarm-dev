// Package startenv is bash's clean_env (bin/lib/agents.sh): before an agent starts in a herdr pane, the
// pane's shell swaps itself through env -i for a launch wrapper (internal/agentenv's LaunchText), as
// herdr passes no environment and the pane's shell holds the user's whole one. The wrapper is a 0600
// file under .swarm/launch, so no value reaches argv, herdr's typed line or the scrollback.
package startenv

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// EnvReady starts the marker each wrapper prints once its environment is set: bash's ENV_READY.
	EnvReady = "swarm: agent environment ready"
	// EnvReadyWait is how long CleanEnv waits for the pane's shell to print it: bash's ENV_READY_MS,
	// which bin/lib/lifecycle.sh's PLAN_START_GRACE still counts, so the two stay equal. A cold shell
	// took 14 s when measured (#688); what saves a start whose shell never prints it is start_agent's
	// one retry in a fresh pane, not a longer wait.
	EnvReadyWait = 60 * time.Second
	// DefaultShell is AGENT_SHELL's default, which a test overrides: what the pane runs once its
	// environment is clean, with no rc file, which could export a secret again.
	DefaultShell = "/bin/zsh -f"
	// closeBound is how long herdr's pane close may take before it is killed and read as failed.
	closeBound = 10 * time.Second
	// runNap is the seconds, scaled, between the two pane run tries.
	runNap = 3
)

// The modes CleanEnv takes, bash's clean_env's fourth argument.
const (
	// Close is the default: a pane whose shell never takes the environment is closed, and the start dies.
	Close = ""
	// Keep dies and leaves the pane open (upgrade's restart, where the pane is the agent's own).
	Keep = "keep"
	// Try neither closes the pane nor dies: CleanEnv gives the reason, and its caller decides
	// (start_agent's retry in a fresh pane).
	Try = "try"
)

// notTaken is the reason's text after the agent's name, as bash's clean_env words it.
const notTaken = "the pane's shell did not take the agent's environment"

// Deps is what CleanEnv needs from its caller.
type Deps struct {
	Store  iface.Store
	Shells iface.Shells
	Panes  iface.Panes
	// Nap sleeps seconds, scaled as bash's nap scales them.
	Nap func(seconds float64)
}

// Start is one agent's environment to set up.
type Start struct {
	Pid     string   // swarm.sh's own pid, bash's $$, which each try's marker names
	Pane    string   // the herdr pane the agent starts in
	Name    string   // the agent's name: its ZDOTDIR's and its launch files' name
	Names   string   // the story's and agent_env's variable names, space-separated
	Mode    string   // Close, Keep or Try
	Project string   // PROJECT_DIR
	Shell   string   // AGENT_SHELL
	Env     []string // swarm.sh's environment, as os.Environ gives it
}

// CleanEnv makes the agent's ZDOTDIR (.swarm/zdotdir/<name>) afresh at 0700, with the lists' .zshenv
// and .zprofile at 0600, so nothing an earlier agent wrote there runs, then types the launch line into
// s.Pane. A freshly split pane is not always ready, so a run herdr refuses is tried once more after a
// nap; a refused run may still have typed its line, so each try has its own wrapper
// (.swarm/launch/<name>.<try>) and marker (EnvReady <pid>.<try>), and the wait (EnvReadyWait) is for
// the last one's: two typed lines run both wrappers in turn, and the second leaves the clean shell.
// Both wrappers are removed at the end, as each deletes itself when it runs. When the shell did not
// take the environment (herdr refused both runs, or no marker came), Try mode gives the reason,
// "<name>: the pane's shell did not take the agent's environment: <herdr's output>", with a nil
// error; Keep mode gives an error whose text is that reason; Close mode closes the pane first, and
// the error's text adds when the close failed. Any other error is a file CleanEnv could not make or
// remove, or lists.txt it could not read, and names the agent.
func CleanEnv(d Deps, s Start) (string, error) {
	out, typed, err := cleanEnvRun(d, s)
	switch {
	case err != nil:
		return "", fmt.Errorf("%s: could not set up the agent's environment files: %w", s.Name, err)
	case typed:
		return "", nil
	}
	reason := s.Name + ": " + notTaken + ": " + out
	switch s.Mode {
	case Try:
		return reason, nil
	case Close:
		if _, _, err := d.Panes.PaneClose(s.Pane, closeBound); err != nil {
			reason += " (and pane " + s.Pane + " could not be closed: close it by hand)"
		}
	}
	return "", errors.New(reason)
}

// cleanEnvRun is CleanEnv up to its verdict: whether the pane's shell took the environment, and what
// herdr printed last.
func cleanEnvRun(d Deps, s Start) (out string, typed bool, err error) {
	lists, err := agentenv.Load()
	if err != nil {
		return "", false, err
	}
	swarm := filepath.Join(s.Project, ".swarm")
	zdot := filepath.Join(swarm, "zdotdir", s.Name)
	base := filepath.Join(swarm, "launch", s.Name)
	if err := cleanEnvZdot(d.Store, zdot, lists); err != nil {
		return "", false, err
	}
	if err := d.Store.MkdirAll(filepath.Dir(base)); err != nil {
		return "", false, err
	}
	var marker string
	for try := 1; try <= 2 && !typed; try++ {
		file := fmt.Sprintf("%s.%d", base, try)
		marker = fmt.Sprintf("%s %s.%d", EnvReady, s.Pid, try)
		text := lists.LaunchText(agentenv.Launch{File: file, Env: s.Env, Names: s.Names, Project: s.Project, Shell: s.Shell, Zdotdir: zdot, Marker: marker})
		if err := d.Store.WritePrivate(file, []byte(text)); err != nil {
			return "", false, err
		}
		call := d.Shells.PaneRun(s.Pane, lists.LaunchLine(file))
		typed, out = call.Err == nil, cleanEnvOut(call)
		if !typed && try == 1 {
			d.Nap(runNap)
		}
	}
	if typed {
		call := d.Shells.PaneWaitOutput(s.Pane, marker, EnvReadyWait)
		typed, out = call.Err == nil, cleanEnvOut(call)
	}
	return out, typed, cleanEnvRemove(d.Store, base+".1", base+".2")
}

// cleanEnvZdot makes zdot afresh: whatever is there removed, then the folder, and each missing one
// above it, at 0700, as mkdir -p under umask 077 makes them, and its two files at 0600.
func cleanEnvZdot(st iface.Store, zdot string, lists agentenv.Lists) error {
	if err := st.RemoveAll(zdot); err != nil {
		return err
	}
	var missing []string
	for dir := zdot; ; dir = filepath.Dir(dir) {
		if _, err := st.Lstat(dir); !errors.Is(err, fs.ErrNotExist) || dir == filepath.Dir(dir) {
			break
		}
		missing = append(missing, dir)
	}
	for i := len(missing) - 1; i >= 0; i-- {
		if err := st.MakePrivateDir(missing[i]); err != nil {
			return err
		}
	}
	for _, f := range []struct{ name, text string }{{".zshenv", lists.ZdotEnv}, {".zprofile", lists.ZdotProfile}} {
		if err := st.WritePrivate(filepath.Join(zdot, f.name), []byte(f.text+"\n")); err != nil {
			return err
		}
	}
	return nil
}

// cleanEnvRemove removes each file, as rm -f does: one already gone is no error.
func cleanEnvRemove(st iface.Store, files ...string) error {
	for _, f := range files {
		if err := st.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// cleanEnvOut is what herdr printed, as bash's "$(herdr ... 2>&1)" kept it: stdout then stderr, the
// trailing newlines dropped. When herdr printed nothing and did not exit on its own (it could not
// start, or its bound cut it), it is why.
func cleanEnvOut(call iface.HerdrCall) string {
	out := strings.TrimRight(call.Stdout+call.Stderr, "\n")
	if out == "" && call.Exit == -1 && call.Err != nil {
		return call.Err.Error()
	}
	return out
}
