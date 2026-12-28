package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// restoreRunTestClaude is a pane whose claude ends as end says, and keeps what each start was given.
type restoreRunTestClaude struct {
	end    iface.StartResult
	starts int
	args   []string
	env    []string
}

func (r *restoreRunTestClaude) TTYName() string { return "/dev/pts/9" }

func (r *restoreRunTestClaude) RunAttached(args, env []string) iface.StartResult {
	r.starts++
	r.args, r.env = args, env
	return r.end
}

// restoreRunTestStore is the real store, but for what a test cannot make on disk: a folder another user
// owns (other), an entry that cannot be removed (stuck) and a file another restore makes first (taken
// times).
type restoreRunTestStore struct {
	store.Files
	other, stuck bool
	taken        *int
}

func (s restoreRunTestStore) Owned(path string) (bool, error) {
	own, err := s.Files.Owned(path)
	return own && !s.other, err
}

func (s restoreRunTestStore) RemoveAll(path string) error {
	if s.stuck {
		return fs.ErrPermission
	}
	return s.Files.RemoveAll(path)
}

func (s restoreRunTestStore) WritePrivate(path string, data []byte) error {
	if s.taken != nil && *s.taken > 0 {
		*s.taken--
		return &fs.PathError{Op: "open", Path: path, Err: fs.ErrExist}
	}
	return s.Files.WritePrivate(path, data)
}

// restoreRunTestRun runs _restore over st in a pane of claude's, for a ZDOTDIR that holds one stray
// file, and gives the ZDOTDIR, its exit code and its stderr.
func restoreRunTestRun(t *testing.T, st iface.Store, claude *restoreRunTestClaude) (zdotdir string, code int, said string) {
	t.Helper()
	dir := t.TempDir()
	zdotdir = filepath.Join(dir, "s.zdotdir")
	text, err := agentenv.EncodeRestore(agentenv.RestoreData{Keep: []string{"HOME"}, Prefixes: []string{"LC_"}, Pane: []string{"HERDR_PANE_ID"}, Zdotdir: zdotdir})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(zdotdir, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string][]byte{filepath.Join(dir, "s.restore"): text, filepath.Join(zdotdir, ".zshrc"): []byte("stray\n")} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var errOut bytes.Buffer
	c := &call{args: []string{filepath.Join(dir, "s.restore"), "claude", "--resume", "s"}, stdout: &bytes.Buffer{}, stderr: &errOut, store: st}
	code = restoreRun(c, claude, []string{"HOME=/h", "LEAK=x"})
	return zdotdir, code, errOut.String()
}

// restoreRunTestNames is dir's entries, sorted and joined with a space.
func restoreRunTestNames(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

// If a ZDOTDIR another user owns were used, claude's shell would read files that user can change: this
// goes red, and so it does when the refusal comes after the folder was emptied.
func TestRestoreRunOtherUser(t *testing.T) {
	claude := &restoreRunTestClaude{}
	z, code, said := restoreRunTestRun(t, restoreRunTestStore{other: true}, claude)
	want := "swarm: " + z + " is not a folder of this user's, so the agent is not restored\n"
	if code != 1 || said != want || claude.starts != 0 {
		t.Errorf("exit %d, stderr %q, %d claude started; want 1, %q, none", code, said, claude.starts, want)
	}
	if got := restoreRunTestNames(t, z); got != ".zshrc" {
		t.Errorf("the refused folder holds %q, want .zshrc alone, as it was", got)
	}
}

// If an entry that could not be removed were let by, claude's shell would read it: this goes red.
func TestRestoreRunHoldsMore(t *testing.T) {
	claude := &restoreRunTestClaude{}
	z, code, said := restoreRunTestRun(t, restoreRunTestStore{stuck: true}, claude)
	want := "swarm: " + z + " holds more than its two files, so the agent is not restored\n"
	if code != 1 || said != want || claude.starts != 0 {
		t.Errorf("exit %d, stderr %q, %d claude started; want 1, %q, none", code, said, claude.starts, want)
	}
}

// If a file another restore of the session makes first stopped this one, two restores at once would
// leave an agent dead: this goes red. A file that is made first every time still fails the run.
func TestRestoreRunTakenFile(t *testing.T) {
	for _, c := range []struct{ taken, code, starts int }{{1, 0, 1}, {restoreRunTries, 1, 0}} {
		claude, taken := &restoreRunTestClaude{}, c.taken
		z, code, said := restoreRunTestRun(t, restoreRunTestStore{taken: &taken}, claude)
		if code != c.code || claude.starts != c.starts {
			t.Errorf("a file taken %d times: exit %d, %d claude started, stderr %q; want %d and %d", c.taken, code, claude.starts, said, c.code, c.starts)
		}
		if got := restoreRunTestNames(t, z); c.code == 0 && got != ".zprofile .zshenv" {
			t.Errorf("a file taken %d times: the folder holds %q, want its two files", c.taken, got)
		}
	}
}

// If claude's end is not _restore's, herdr and the user read a failed agent as a finished one; if its
// arguments, the kept names or the pane's terminal are lost, the agent comes back as another: this goes red.
func TestRestoreRunEnds(t *testing.T) {
	for _, c := range []struct {
		name string
		end  iface.StartResult
		code int
		said string
	}{
		{name: "exit 0"},
		{name: "exit 7", end: iface.StartResult{Exit: 7}, code: 7},
		{name: "killed by a HUP", end: iface.StartResult{Exit: -1, Signal: 1}, code: 129},
		{name: "no claude", end: iface.StartResult{Exit: -1, NoStart: errors.New("no such file")}, code: 1, said: "swarm: claude did not start: no such file\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			claude := &restoreRunTestClaude{end: c.end}
			_, code, said := restoreRunTestRun(t, store.Files{}, claude)
			if code != c.code || said != c.said || claude.starts != 1 {
				t.Errorf("exit %d, stderr %q, %d starts; want %d, %q, 1", code, said, claude.starts, c.code, c.said)
			}
			if !slices.Equal(claude.args, []string{"--resume", "s"}) {
				t.Errorf("claude's arguments are %q, want --resume s", claude.args)
			}
			for kv, want := range map[string]bool{"HOME=/h": true, "GPG_TTY=/dev/pts/9": true, "LEAK=x": false} {
				if slices.Contains(claude.env, kv) != want {
					t.Errorf("claude's environment has %s: %v, want %v", kv, !want, want)
				}
			}
		})
	}
}
