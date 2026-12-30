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

// restoreRunTestCall runs _restore with args over the real store in a pane of claude's, and gives its exit
// code and its stderr.
func restoreRunTestCall(claude *restoreRunTestClaude, args ...string) (int, string) {
	var errOut bytes.Buffer
	c := &call{args: args, stdout: &bytes.Buffer{}, stderr: &errOut, store: store.Files{}}
	return restoreRun(c, claude, []string{"HOME=/h"}), errOut.String()
}

// If _restore ran another program than claude, went on with no data file or a bad one, or followed a
// symlink where the ZDOTDIR should be, a restored pane would start what nobody stored, or empty a folder
// of the user's: this goes red. A symlink inside the ZDOTDIR goes, and the folder it names is kept.
func TestRestoreRunRefuses(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	nextTestWrite(t, at("elsewhere/f"), "kept\n")
	nextTestWrite(t, at("bad"), `{"zdotdir": "/x"}`)
	data := func(zdotdir string) string {
		text, err := agentenv.EncodeRestore(agentenv.RestoreData{Keep: []string{"HOME"}, Prefixes: []string{"LC_"}, Pane: []string{"HERDR_PANE_ID"}, Zdotdir: zdotdir})
		if err != nil {
			t.Fatal(err)
		}
		nextTestWrite(t, zdotdir+".restore", string(text))
		return zdotdir + ".restore"
	}
	if err := os.Symlink(at("elsewhere"), at("link")); err != nil {
		t.Fatal(err)
	}
	nextTestWrite(t, at("own/.zshrc"), "stray\n")
	link, own := data(at("link")), data(at("own"))
	for _, c := range []struct {
		name string
		args []string
		code int
		said string // stderr after "swarm: ", or its start when it ends in "..."
	}{
		{"a program that is not claude", []string{own, "sh", "-c", "true"}, exitUsage, restoreRunUsage + `: the program "sh" is not claude`},
		{"a data file alone", []string{own}, exitUsage, restoreRunUsage + ", and was given 1 argument(s)"},
		{"no arguments", nil, exitUsage, restoreRunUsage + ", and was given 0 argument(s)"},
		{"a missing data file", []string{at("none"), "claude"}, 1, "open " + at("none") + ": ..."},
		{"a data file with a key missing", []string{at("bad"), "claude"}, 1, at("bad") + ": restore data: gh_caller is missing"},
		{"a ZDOTDIR that is a symlink", []string{link, "claude"}, 1, at("link") + " is not a folder of this user's, so the agent is not restored"},
	} {
		t.Run(c.name, func(t *testing.T) {
			claude := &restoreRunTestClaude{}
			code, said := restoreRunTestCall(claude, c.args...)
			start, open := strings.CutSuffix("swarm: "+c.said, "...")
			if code != c.code || !strings.HasPrefix(said, start) || !open && said != start+"\n" || claude.starts != 0 {
				t.Errorf("exit %d, stderr %q, %d claude started; want %d, %q, none", code, said, claude.starts, c.code, start)
			}
			if got := restoreRunTestNames(t, at("own")) + " " + restoreRunTestNames(t, at("elsewhere")); got != ".zshrc f" {
				t.Errorf("the ZDOTDIR and the folder the symlink names hold %q, want .zshrc and f, as they were", got)
			}
		})
	}
	t.Run("a symlink inside the ZDOTDIR", func(t *testing.T) {
		if err := os.Symlink(at("elsewhere"), at("own/link")); err != nil {
			t.Fatal(err)
		}
		claude := &restoreRunTestClaude{}
		if code, said := restoreRunTestCall(claude, own, "claude"); code != 0 || claude.starts != 1 {
			t.Errorf("exit %d, stderr %q, %d claude started; want 0 and one", code, said, claude.starts)
		}
		if got := restoreRunTestNames(t, at("own")) + " " + restoreRunTestNames(t, at("elsewhere")); got != ".zprofile .zshenv f" {
			t.Errorf("the ZDOTDIR and the folder the symlink names hold %q, want the two files and f", got)
		}
	})
}

// _restore as herdr runs it: the claude on the pane's PATH gets its arguments, the names the data file
// keeps with the pane's values, and none of the pane's others, and its exit is _restore's. If the entry
// handed restoreRun another environment or starter than the pane's, every restored agent would come back
// wrong: this goes red.
func TestRestoreRunEntry(t *testing.T) {
	dir := t.TempDir()
	text, err := agentenv.EncodeRestore(agentenv.RestoreData{Keep: []string{"PATH", "RESTORE_KEPT"}, Prefixes: []string{"LC_"},
		Pane: []string{"HERDR_PANE_ID"}, Zdotdir: filepath.Join(dir, "s.zdotdir")})
	if err != nil {
		t.Fatal(err)
	}
	nextTestWrite(t, dir+"/s.restore", string(text))
	nextTestWrite(t, dir+"/bin/README", "")
	writeExecutable(t, dir+"/bin/claude", "#!/bin/sh\necho \"$*|$RESTORE_KEPT|${RESTORE_LEAK-none}\"\nexit 7\n")
	env := []string{"PATH=" + dir + "/bin:/usr/bin:/bin", "RESTORE_KEPT=pane value", "RESTORE_LEAK=leaked"}
	code, out, errs := runMain(t, env, "", "_restore", dir+"/s.restore", "claude", "--resume", "s")
	if want := "--resume s|pane value|none\n"; code != 7 || out != want || errs != "" {
		t.Errorf("_restore: exit %d, stdout %q, stderr %q; want 7, %q and nothing", code, out, errs, want)
	}
}
