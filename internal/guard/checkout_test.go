package guard

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// checkoutRecord is testdata/checkout.json: each case's call of the Python, the git calls it made with
// what git gave, and its answer, with the tree under /rec the cases read.
type checkoutRecord struct {
	Dirs  []string          `json:"dirs"`
	Files []string          `json:"files"`
	Links map[string]string `json:"links"`
	Cases []checkoutCase    `json:"cases"`
}

// checkoutCase is one call of a Python function: dir is its d, top or cwd; args its git words, paths
// or rest. want is what it returned and error the class of what it raised.
type checkoutCase struct {
	Name   string          `json:"name"`
	Func   string          `json:"func"`
	Dir    string          `json:"dir"`
	Args   []string        `json:"args"`
	Staged bool            `json:"staged"`
	Target string          `json:"target"`
	Keep   *[]string       `json:"keep"`
	Git    []checkoutCall  `json:"git"`
	Want   json.RawMessage `json:"want"`
	Error  string          `json:"error"`
}

// checkoutCall is one git the Python ran: git -C dir args, and what it gave. A stream that is not
// UTF-8 is in its _b64 field.
type checkoutCall struct {
	Dir       string   `json:"dir"`
	Args      []string `json:"args"`
	NoStart   bool     `json:"nostart"`
	Code      int      `json:"code"`
	Stdout    string   `json:"stdout"`
	Stderr    string   `json:"stderr"`
	StdoutB64 string   `json:"stdout_b64"`
	StderrB64 string   `json:"stderr_b64"`
}

func checkoutLoad(t *testing.T) checkoutRecord {
	t.Helper()
	raw, err := os.ReadFile("testdata/checkout.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec checkoutRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

// checkoutRepo gives the Python's git calls back in their order, failing a call that is not the next
// one the Python made, or that is not bounded by gitBound under LC_ALL=C. The call numbered cut, from
// 1, is cut short by its bound.
type checkoutRepo struct {
	iface.Repo
	t     *testing.T
	calls []checkoutCall
	ran   int
	cut   int
}

func (r *checkoutRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.t.Helper()
	r.ran++
	if call.Bound != gitBound || !slices.Equal(call.Env, []string{"LC_ALL=C"}) {
		r.t.Errorf("git call %d has Bound %s and Env %q, want gitBound and LC_ALL=C", r.ran, call.Bound, call.Env)
	}
	if r.ran > len(r.calls) {
		r.t.Errorf("git call %d, git -C %q %q, is past the %d the Python made", r.ran, call.Dir, call.Args, len(r.calls))
		return iface.GitResult{Code: 1}, nil
	}
	want := r.calls[r.ran-1]
	if call.Dir != want.Dir || !slices.Equal(call.Args, want.Args) {
		r.t.Errorf("git call %d is git -C %q %q, the Python's was git -C %q %q", r.ran, call.Dir, call.Args, want.Dir, want.Args)
	}
	if r.ran == r.cut {
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	if want.NoStart {
		return iface.GitResult{}, errors.New(`exec: "git": executable file not found in $PATH`)
	}
	return iface.GitResult{Code: want.Code, Stdout: checkoutBytes(r.t, want.Stdout, want.StdoutB64),
		Stderr: checkoutBytes(r.t, want.Stderr, want.StderrB64)}, nil
}

func checkoutBytes(t *testing.T, text, b64 string) string {
	if b64 == "" {
		return text
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// checkoutStore is the recorded tree: folders, files and symlinks under /rec, read as the os reads
// a path, each symlink on the way followed.
type checkoutStore struct {
	iface.Store
	modes map[string]fs.FileMode
	links map[string]string
}

func newCheckoutStore(rec checkoutRecord) *checkoutStore {
	s := &checkoutStore{modes: map[string]fs.FileMode{}, links: rec.Links}
	for _, d := range rec.Dirs {
		s.modes[d] = fs.ModeDir
	}
	for _, f := range rec.Files {
		s.modes[f] = 0
	}
	for l := range rec.Links {
		s.modes[l] = fs.ModeSymlink
	}
	return s
}

// walk is the physical path p names and its mode, following the last symlink only when follow.
func (s *checkoutStore) walk(p string, follow bool, hops int) (string, fs.FileMode, error) {
	if !strings.HasPrefix(p, "/") || hops > 40 {
		return "", 0, fs.ErrInvalid
	}
	parts := slices.DeleteFunc(strings.Split(p, "/"), func(w string) bool { return w == "" || w == "." })
	at, mode := "/", fs.ModeDir
	for i, part := range parts {
		if mode != fs.ModeDir {
			return "", 0, fs.ErrNotExist // ENOTDIR
		}
		if part == ".." {
			at = path.Dir(at)
			continue
		}
		next := path.Join(at, part)
		m, ok := s.modes[next]
		if !ok {
			return "", 0, fs.ErrNotExist
		}
		if m == fs.ModeSymlink && (follow || i < len(parts)-1) {
			target := s.links[next]
			if !strings.HasPrefix(target, "/") {
				target = at + "/" + target
			}
			var err error
			if next, m, err = s.walk(target, true, hops+1); err != nil {
				return "", 0, err
			}
		}
		at, mode = next, m
	}
	return at, mode, nil
}

// checkoutInfo is a file's info with its mode alone.
type checkoutInfo struct {
	fs.FileInfo
	mode fs.FileMode
}

func (i checkoutInfo) Mode() fs.FileMode { return i.mode }
func (i checkoutInfo) IsDir() bool       { return i.mode.IsDir() }

func (s *checkoutStore) Stat(p string) (fs.FileInfo, error) {
	_, m, err := s.walk(p, true, 0)
	return checkoutInfo{mode: m}, err
}

func (s *checkoutStore) Lstat(p string) (fs.FileInfo, error) {
	_, m, err := s.walk(p, false, 0)
	return checkoutInfo{mode: m}, err
}

// RealPath takes . and .. as words first, as the store does, then fails for a path that is no folder.
func (s *checkoutStore) RealPath(dir string) (string, error) {
	real, m, err := s.walk(path.Clean(dir), true, 0)
	if err == nil && m != fs.ModeDir {
		err = errors.New(dir + ": not a folder")
	}
	return real, err
}

// checkoutRun calls c's function in Go, its answer in the form checkoutWant gives the Python's.
func checkoutRun(c checkoutCase, r iface.Repo, s iface.Store) (any, error) {
	switch c.Func {
	case "git":
		return checkoutGit(r, c.Dir, c.Args...)
	case "git_dirs":
		top, main, err := checkoutGitDirs(r, s, c.Dir)
		return [2]string{top, main}, err
	case "main_checkout":
		return checkoutMainCheckout(r, s, c.Dir)
	case "swarm_dir":
		return checkoutSwarmDir(s, c.Dir), nil
	case "project":
		return checkoutProject(r, s, c.Dir)
	case "status":
		return checkoutStatus(r, c.Dir, c.Args)
	case "overwrites":
		return checkoutOverwrites(r, c.Dir, c.Args, c.Staged)
	case "drops_changes":
		return checkoutDropsChanges(r, c.Dir, c.Args)
	case "displaced":
		var keep map[string]bool
		if c.Keep != nil {
			keep = map[string]bool{}
			for _, k := range *c.Keep {
				keep[k] = true
			}
		}
		return checkoutDisplaced(r, s, c.Dir, c.Target, keep)
	}
	return nil, errors.New("no such function: " + c.Func)
}

// checkoutWant is the Python's answer in Go's form: None is "" (every caller reads it as "", and
// git_dirs' as two), a list is a []string.
func checkoutWant(t *testing.T, c checkoutCase) any {
	t.Helper()
	var want any
	switch c.Func {
	case "git_dirs":
		want = &[2]string{}
	case "status", "overwrites", "displaced":
		want = &[]string{}
	case "drops_changes":
		want = new(bool)
	default:
		want = new(string)
	}
	if string(c.Want) != "null" {
		if err := json.Unmarshal(c.Want, want); err != nil {
			t.Fatalf("want %s: %v", c.Want, err)
		}
	}
	switch w := want.(type) {
	case *[2]string:
		return *w
	case *[]string:
		return *w
	case *bool:
		return *w
	}
	return *want.(*string)
}

// checkoutSame reports whether got is want, a nil list and an empty one alike.
func checkoutSame(want, got any) bool {
	if list, ok := want.([]string); ok {
		gotList, ok := got.([]string)
		return ok && slices.Equal(list, gotList)
	}
	return want == got
}

// checkoutClass is the Python class err stands for, "" for none.
func checkoutClass(err error) string {
	var py interface{ PyClass() string }
	if errors.As(err, &py) {
		return py.PyClass()
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// TestCheckoutRecorded: each Go function answers each recorded case as the Python did, with the same
// git calls in the same order, each bounded by gitBound.
func TestCheckoutRecorded(t *testing.T) {
	rec := checkoutLoad(t)
	store := newCheckoutStore(rec)
	funcs := map[string]bool{}
	for _, c := range rec.Cases {
		funcs[c.Func] = true
		t.Run(c.Name, func(t *testing.T) {
			repo := &checkoutRepo{t: t, calls: c.Git}
			got, err := checkoutRun(c, repo, store)
			if repo.ran != len(c.Git) {
				t.Errorf("Go made %d git calls, the Python %d", repo.ran, len(c.Git))
			}
			if class := checkoutClass(err); class != c.Error || c.Error != "" {
				if class != c.Error {
					t.Errorf("error %q, the Python raised %q", class, c.Error)
				}
				return
			}
			if want := checkoutWant(t, c); !checkoutSame(want, got) {
				t.Errorf("got %q, the Python gave %q", got, want)
			}
		})
	}
	for _, f := range []string{"git", "git_dirs", "main_checkout", "swarm_dir", "project", "status", "overwrites", "drops_changes", "displaced"} {
		if !funcs[f] {
			t.Errorf("testdata/checkout.json holds no case of %s", f)
		}
	}
}

// TestCheckoutBoundCut: a git the bound cuts, at any call of any recorded case, gives ErrGitBound out
// of the function, never a failed git's answer, and runs no git after it.
func TestCheckoutBoundCut(t *testing.T) {
	rec := checkoutLoad(t)
	store := newCheckoutStore(rec)
	cut := map[string]int{}
	for _, c := range rec.Cases {
		for k := 1; k <= len(c.Git); k++ {
			repo := &checkoutRepo{t: t, calls: c.Git, cut: k}
			if _, err := checkoutRun(c, repo, store); !errors.Is(err, ErrGitBound) {
				t.Errorf("%s, git call %d cut: error %v, want ErrGitBound", c.Name, k, err)
			}
			if repo.ran != k {
				t.Errorf("%s, git call %d cut: %d git calls ran", c.Name, k, repo.ran)
			}
			cut[c.Func]++
		}
	}
	for _, f := range []string{"git_dirs", "status", "displaced"} {
		if cut[f] == 0 {
			t.Errorf("no %s case had a git call to cut", f)
		}
	}
}

// TestCheckoutOwnOptions: the record holds story_merge's form, git's own options before the
// subcommand, with the answer the Python's git gave.
func TestCheckoutOwnOptions(t *testing.T) {
	rec := checkoutLoad(t)
	i := slices.IndexFunc(rec.Cases, func(c checkoutCase) bool {
		return c.Func == "git" && len(c.Args) == 6 && c.Args[0] == "--git-dir" && c.Args[2] == "--work-tree" &&
			slices.Equal(c.Args[4:], []string{"rev-parse", "--show-toplevel"})
	})
	if i < 0 {
		t.Fatal("no git --git-dir <d> --work-tree <w> rev-parse --show-toplevel case")
	}
	if got := string(rec.Cases[i].Want); got != `"/rec/proj\n"` {
		t.Errorf("its want is %s, not the project's top", got)
	}
}
