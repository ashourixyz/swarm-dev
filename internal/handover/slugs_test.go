package handover

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// slugsFile holds each case with the answer handover.py's known_slugs or own_panes gave over the same
// tree. It was recorded once by a script that built each tree in a temp folder from its steps and ran
// the function from bin/lib/handover.py in a child python3 -I (Python 3.14.7; 3.9.6 gave the same
// answers). A case where handover.py raised has the traceback's last line in place of a want. The PR
// that added it shows the run. This test starts no python3, so it outlives the .py. Every string in a
// step, and a stand-in git's output, is latin-1 text, one code point per byte.
const slugsFile = "testdata/slugs.json"

// slugsStepBound bounds one git call that builds a tree.
const slugsStepBound = 30 * time.Second

// slugsRecord is slugsFile's shape. GitEnv is the git config, names and dates the recording ran every
// git under, the trees' and known_slugs' own, so each commit is the one recorded and no user or system
// config changes git's output.
type slugsRecord struct {
	RecordedWith string            `json:"recorded_with"`
	GitEnv       map[string]string `json:"git_env"`
	KnownSlugs   []slugsCase       `json:"known_slugs"`
	OwnPanes     []panesCase       `json:"own_panes"`
}

// slugsStep is one step that builds a tree, under its root: write Text to the file Write, make the
// folder Mkdir, make Symlink point at To, set Chmod's mode to Mode, or run git -C <root>/<In> Git.
type slugsStep struct {
	Write   string   `json:"write"`
	Text    string   `json:"text"`
	Mkdir   string   `json:"mkdir"`
	Symlink string   `json:"symlink"`
	To      string   `json:"to"`
	Chmod   string   `json:"chmod"`
	Mode    uint32   `json:"mode"`
	Git     []string `json:"git"`
	In      string   `json:"in"`
}

// slugsCase is one tree KnownSlugs reads, the folders it is given under the tree's root and the git it
// runs: the real one, or a stand-in that could not start ("nostart"), that was cut short with Result's
// partial output ("cut") or that gave Result ("fake"). Want or Error is what handover.py gave. A cut
// git has no Python answer: the recording ran with no git on PATH, so its want is a failed git's.
type slugsCase struct {
	Name     string      `json:"name"`
	Steps    []slugsStep `json:"steps"`
	Swarm    string      `json:"swarm"`
	Board    string      `json:"board"`
	Checkout string      `json:"checkout"`
	Git      string      `json:"git"`
	Result   *struct {
		Code   int    `json:"code"`
		Stdout string `json:"stdout"`
		Stderr string `json:"stderr"`
	} `json:"result"`
	Want  []string `json:"want"`
	Error string   `json:"error"`
}

// panesCase is one tree OwnPanes reads, with the slugs it is given, and what handover.py gave.
type panesCase struct {
	Name  string      `json:"name"`
	Steps []slugsStep `json:"steps"`
	Swarm string      `json:"swarm"`
	Known []string    `json:"known"`
	Want  []string    `json:"want"`
	Error string      `json:"error"`
}

// loadSlugs reads slugsFile, failing on a key the shape does not name, an empty table, a case with
// neither or both of a want and an error, and a stand-in git with no result, any of which would let a
// case pass unchecked.
func loadSlugs(t *testing.T) slugsRecord {
	t.Helper()
	data, err := os.ReadFile(slugsFile)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r slugsRecord
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("%s: %v", slugsFile, err)
	}
	if len(r.GitEnv) == 0 || len(r.KnownSlugs) == 0 || len(r.OwnPanes) == 0 {
		t.Fatalf("%s has an empty table", slugsFile)
	}
	for _, c := range r.KnownSlugs {
		needsResult := c.Git == "cut" || c.Git == "fake"
		if (c.Want == nil) == (c.Error == "") || !slices.Contains([]string{"real", "nostart", "cut", "fake"}, c.Git) ||
			needsResult != (c.Result != nil) {
			t.Fatalf("%s: known_slugs case %q needs one of want and error, and a result only for a cut or fake git",
				slugsFile, c.Name)
		}
	}
	for _, c := range r.OwnPanes {
		if (c.Want == nil) == (c.Error == "") {
			t.Fatalf("%s: own_panes case %q needs one of want and error", slugsFile, c.Name)
		}
	}
	return r
}

// slugsBuild makes each step under root. A chmod is undone when the test ends, so the temp folder
// can be removed.
func slugsBuild(t *testing.T, root string, steps []slugsStep) {
	t.Helper()
	under := func(rel string) string { return filepath.Join(root, string(latin1(t, rel))) }
	for _, s := range steps {
		var err error
		switch {
		case len(s.Git) > 0:
			slugsGitStep(t, under(s.In), s.Git)
		case s.Write != "":
			p := under(s.Write)
			if err = os.MkdirAll(filepath.Dir(p), 0o755); err == nil {
				err = os.WriteFile(p, latin1(t, s.Text), 0o644)
			}
		case s.Mkdir != "":
			err = os.MkdirAll(under(s.Mkdir), 0o755)
		case s.Symlink != "":
			err = os.Symlink(string(latin1(t, s.To)), under(s.Symlink))
		case s.Chmod != "":
			p := under(s.Chmod)
			err = os.Chmod(p, fs.FileMode(s.Mode))
			t.Cleanup(func() { _ = os.Chmod(p, 0o700) })
		default:
			t.Fatalf("%s has a step with nothing to do: %+v", slugsFile, s)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// slugsGitStep runs git -C dir args, each arg latin-1 text, with no stdin.
func slugsGitStep(t *testing.T, dir string, args []string) {
	t.Helper()
	argv := []string{"-C", dir}
	for _, a := range args {
		argv = append(argv, string(latin1(t, a)))
	}
	ctx, cancel := context.WithTimeout(context.Background(), slugsStepBound)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "git", argv...).CombinedOutput(); err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
}

// slugsHasChmod reports whether a case's tree takes a mode away, which root reads past.
func slugsHasChmod(steps []slugsStep) bool {
	return slices.ContainsFunc(steps, func(s slugsStep) bool { return s.Chmod != "" })
}

// errNoGit is what Repo.Run gives for a git it cannot start.
var errNoGit = errors.New(`exec: "git": executable file not found in $PATH`)

// slugsGit is the Repo a case's git gives: the git adapter for a real one, and for a stand-in, the
// case's result with no git run. It fails the test on a call whose bound is not 60 s.
type slugsGit struct {
	git.Repo
	t    *testing.T
	c    slugsCase
	runs int
}

func (g *slugsGit) Run(call iface.GitCall) (iface.GitResult, error) {
	g.runs++
	if call.Bound != 60*time.Second {
		g.t.Errorf("git %q bound %v, want 60 s", call.Args, call.Bound)
	}
	switch g.c.Git {
	case "real":
		return git.Repo{}.Run(call)
	case "nostart":
		return iface.GitResult{}, errNoGit
	}
	r := g.c.Result
	return iface.GitResult{Code: r.Code, Stdout: string(latin1(g.t, r.Stdout)), Stderr: string(latin1(g.t, r.Stderr)),
		TimedOut: g.c.Git == "cut"}, nil
}

// slugsMembers is the set m holds, sorted.
func slugsMembers(m map[string]bool) []string {
	out := []string{}
	for k, in := range m {
		if in {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// slugsSameError reports whether err is the Go form of the Python exception recorded: a permission
// error for PermissionError, and Python's own text, which pytext.Strict gives, for UnicodeDecodeError.
func slugsSameError(err error, recorded string) bool {
	kind, text, _ := strings.Cut(recorded, ": ")
	switch kind {
	case "PermissionError":
		return errors.Is(err, fs.ErrPermission)
	case "UnicodeDecodeError":
		return err != nil && strings.Contains(err.Error(), text)
	}
	return false
}

// slugsCheck fails the test unless got and err are the answer handover.py gave: want, or the error
// recorded.
func slugsCheck(t *testing.T, got map[string]bool, err error, want []string, recorded string) {
	t.Helper()
	if recorded != "" {
		if !slugsSameError(err, recorded) {
			t.Errorf("got %q and error %v, handover.py raised %s", slugsMembers(got), err, recorded)
		}
		return
	}
	if err != nil {
		t.Fatalf("error %v, handover.py gave %q", err, want)
	}
	if g := slugsMembers(got); !slices.Equal(g, want) {
		t.Errorf("got %q, handover.py %q", g, want)
	}
}

// TestKnownSlugs builds each tree and runs KnownSlugs over it through the store adapter and the
// case's git. If README is kept, the wrong agents.tsv column is read, agents.tsv is read without
// errors=replace or text mode's newlines, a name without .md is taken, a cut git's partial output is
// used, git's bound moves or a git output that is not UTF-8 passes, a case goes red.
func TestKnownSlugs(t *testing.T) {
	r := loadSlugs(t)
	for k, v := range r.GitEnv {
		t.Setenv(k, v)
	}
	for _, c := range r.KnownSlugs {
		t.Run(c.Name, func(t *testing.T) {
			parent := t.TempDir()
			t.Setenv("GIT_CEILING_DIRECTORIES", parent)
			root := filepath.Join(parent, "root")
			if err := os.Mkdir(root, 0o755); err != nil {
				t.Fatal(err)
			}
			slugsBuild(t, root, c.Steps)
			repo := &slugsGit{t: t, c: c}
			got, err := KnownSlugs(repo, store.Files{}, Tree{Swarm: filepath.Join(root, c.Swarm),
				Board: filepath.Join(root, c.Board), Checkout: filepath.Join(root, c.Checkout)})
			slugsCheck(t, got, err, c.Want, c.Error)
			if repo.runs != 1 {
				t.Errorf("KnownSlugs ran git %d times, want once", repo.runs)
			}
		})
	}
}

// slugsWatch is the store adapter, failing the test on each read OwnPanes must never make: any of a
// file in state/ whose name looks like a credential's, and, when state/ is a symlink, any read through
// it. An Lstat of state/ itself is how OwnPanes finds the symlink, so that one is allowed.
type slugsWatch struct {
	iface.Store
	t     *testing.T
	state string
	known Slugs
	link  bool
}

func (s slugsWatch) check(op, p string) {
	s.t.Helper()
	name, inState := strings.CutPrefix(p, s.state+"/")
	switch {
	case s.link && (inState || p == s.state && op != "Lstat"):
		s.t.Errorf("OwnPanes ran %s on %s, through state/, a symlink", op, p)
	case inState && !strings.Contains(name, "/") && s.known.CredentialNamed(name):
		s.t.Errorf("OwnPanes ran %s on %s, whose name looks like a credential's", op, p)
	}
}

func (s slugsWatch) ReadFile(p string) ([]byte, error) {
	s.check("ReadFile", p)
	return s.Store.ReadFile(p)
}

func (s slugsWatch) Stat(p string) (fs.FileInfo, error) {
	s.check("Stat", p)
	return s.Store.Stat(p)
}

func (s slugsWatch) Lstat(p string) (fs.FileInfo, error) {
	s.check("Lstat", p)
	return s.Store.Lstat(p)
}

func (s slugsWatch) IsFile(p string) bool {
	s.check("IsFile", p)
	return s.Store.IsFile(p)
}

func (s slugsWatch) ReadDir(p string) ([]fs.DirEntry, error) {
	s.check("ReadDir", p)
	return s.Store.ReadDir(p)
}

// TestOwnPanes builds each tree and runs OwnPanes over it through slugsWatch. If a file is read before
// its name is checked, state/ is followed as a symlink, a pane record is read without text mode's
// newlines, or a folder that cannot be listed or a record that cannot be read is passed over, a case
// goes red.
func TestOwnPanes(t *testing.T) {
	for _, c := range loadSlugs(t).OwnPanes {
		t.Run(c.Name, func(t *testing.T) {
			if slugsHasChmod(c.Steps) && os.Geteuid() == 0 {
				t.Skip("root reads a file whatever its mode")
			}
			root := t.TempDir()
			slugsBuild(t, root, c.Steps)
			known := Slugs{}
			for _, k := range c.Known {
				known[k] = true
			}
			swarm := filepath.Join(root, c.Swarm)
			state := filepath.Join(swarm, StateDir)
			info, err := os.Lstat(state)
			link := err == nil && info.Mode()&fs.ModeSymlink != 0
			got, err := known.OwnPanes(slugsWatch{Store: store.Files{}, t: t, state: state, known: known, link: link}, swarm)
			slugsCheck(t, got, err, c.Want, c.Error)
		})
	}
}
