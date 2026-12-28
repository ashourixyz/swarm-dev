package main

import (
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// restoreRunUsage starts the line a _restore run with the wrong arguments dies with.
	restoreRunUsage = "_restore takes <data file> claude <arg>..."
	// restoreRunProgram is the one program _restore runs.
	restoreRunProgram = "claude"
	// restoreRunTries is how often a file is written when another restore of the session makes it first.
	// Each other restore can be first once a file, so this is ample for the few that ever run at once.
	restoreRunTries = 10
)

func init() {
	// Nothing runs it yet: restore-wrapper-binary makes it the command herdr stores for an agent.
	register("_restore", entry{run: func(c *call) int { return restoreRun(c, herdr.Runner{}, os.Environ()) }})
}

// restoreRun is the _restore <data file> claude <arg>... entry, the Go of the wrapper agentenv's
// RestoreText writes: what herdr runs in a restored pane, whose environment is environ, to bring a
// Claude agent back. It reads the file's RestoreData, makes the agent's ZDOTDIR afresh (restoreRunZdot)
// and runs claude with <arg>... under RestoreEnv's environment alone, on the pane's terminal. It exits
// with claude's code, or 128+N when signal N ended it. A data file it cannot read, a ZDOTDIR it will
// not use and a claude that does not start each die with 1. Fewer than two arguments, or a program
// other than claude, die with exitUsage before anything is read or made.
func restoreRun(c *call, claude iface.Restorer, environ []string) int {
	if n := len(c.args); n < 2 {
		return c.die(exitUsage, restoreRunUsage+", and was given "+strconv.Itoa(n)+" argument(s)")
	}
	if c.args[1] != restoreRunProgram {
		return c.die(exitUsage, restoreRunUsage+": the program "+strconv.Quote(c.args[1])+" is not "+restoreRunProgram)
	}
	text, err := c.store.ReadFile(c.args[0])
	if err != nil {
		return c.die(1, err.Error())
	}
	d, err := agentenv.DecodeRestore(text)
	if err != nil {
		return c.die(1, c.args[0]+": "+err.Error())
	}
	if err := restoreRunZdot(c.store, d); err != nil {
		// die adds the "swarm: " the refusals' texts start with.
		return c.die(1, strings.TrimPrefix(err.Error(), "swarm: "))
	}
	res := claude.RunAttached(c.args[2:], agentenv.RestoreEnv(environ, d, claude.TTYName()))
	switch {
	case res.NoStart != nil:
		return c.die(1, "claude did not start: "+res.NoStart.Error())
	case res.Signal != 0:
		return signalsExitBase + res.Signal
	}
	return res.Exit
}

// restoreRunZdot makes d.Zdotdir afresh, as the wrapper does: a folder of this user's at 0700
// (restoreRunOwn), emptied, then given ZdotFiles' files at 0600. It fails when anything else is there
// at the end, such as an entry that could not be removed, with agentenv's ZdotHoldsMore.
func restoreRunZdot(s iface.Store, d agentenv.RestoreData) error {
	st, ok := s.(iface.OwnerStore)
	if !ok {
		return errors.New("the store cannot say who owns a folder (iface.OwnerStore)")
	}
	if err := restoreRunOwn(st, d.Zdotdir); err != nil {
		return err
	}
	// Not filepath.Join, which cuts a .. before the os has followed the symlink ahead of it, and so
	// could name another folder than the one restoreRunOwn checked.
	in := d.Zdotdir + "/"
	old, err := st.ReadDir(d.Zdotdir)
	if err != nil {
		return err
	}
	for _, e := range old {
		_ = st.RemoveAll(in + e.Name()) // what stays is found below, or fails its file's write
	}
	files := agentenv.ZdotFiles(d)
	for name, text := range files {
		if err := restoreRunWrite(st, in+name, []byte(text)); err != nil {
			return err
		}
	}
	made, err := st.ReadDir(d.Zdotdir)
	if err != nil {
		return err
	}
	for _, e := range made {
		if _, ok := files[e.Name()]; !ok {
			return errors.New(agentenv.ZdotHoldsMore(d.Zdotdir))
		}
	}
	return nil
}

// restoreRunOwn makes the folder zdotdir when nothing is there, and sets it to 0700. It fails with
// agentenv's ZdotNotOwned, changing nothing, when what is there is no folder, as a symlink to one is
// not, or is another user's.
func restoreRunOwn(st iface.OwnerStore, zdotdir string) error {
	info, err := st.Lstat(zdotdir)
	if errors.Is(err, fs.ErrNotExist) {
		if err := st.MakePrivateDir(zdotdir); err != nil {
			return err
		}
		info, err = st.Lstat(zdotdir)
	}
	if err != nil {
		return err
	}
	own, err := st.Owned(zdotdir)
	if err != nil {
		return err
	}
	if !info.IsDir() || !own {
		return errors.New(agentenv.ZdotNotOwned(zdotdir))
	}
	return st.MakePrivateDir(zdotdir) // keeps the folder and sets its mode, following no symlink
}

// restoreRunWrite is WritePrivate, tried again when another restore of the same session made path
// between its removal and its create, which O_EXCL refuses: restores at once all start claude, as the
// wrapper's open, which had no O_EXCL, let them.
func restoreRunWrite(st iface.Store, path string, text []byte) (err error) {
	for range restoreRunTries {
		if err = st.WritePrivate(path, text); !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	return err
}
