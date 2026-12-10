package reviewers

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// splitFile holds each case's tree, the gh and git calls flow_reviewers.py's split block made over
// it with their answers, and what it printed, recorded once by python3 (the version it names), so
// the test starts no python3, git or gh and still holds once the Python is gone.
const splitFile = "testdata/splits.json"

const (
	splitTestRoot = "/splitroot" // where the double's tree sits
	splitRootMark = "<root>"     // the temp root in a recorded path
	splitProject  = "proj"       // the project under the root
)

// splitRecording is splitFile's shape.
type splitRecording struct {
	Recorded struct {
		Python    string `json:"python"`
		Reviewers string `json:"reviewers"`
	} `json:"recorded"`
	Cases []splitCase `json:"cases"`
}

// splitCase is one run of the block: the tree before it (each file's bytes in hex, relative to the
// root), its arguments, what it printed or raised, its calls and the gh cache's files after it.
type splitCase struct {
	Name  string            `json:"name"`
	Tree  map[string]string `json:"tree"`
	Dirs  []string          `json:"dirs"`
	Epic  string            `json:"epic"`
	Since string            `json:"since"`
	Until string            `json:"until"`
	Cache bool              `json:"cache"`
	Want  struct {
		Text  *string `json:"text"`
		Error *string `json:"error"`
	} `json:"want"`
	GhCalls    []splitCall       `json:"gh_calls"`
	GitCalls   []splitCall       `json:"git_calls"`
	CacheAfter map[string]string `json:"cache_after"`
}

// splitCall is one recorded gh or git call: its folder (git's -C, under <root>), its arguments and
// its answer, the bytes in hex.
type splitCall struct {
	Dir    string   `json:"dir"`
	Args   []string `json:"args"`
	Stdout string   `json:"stdout"`
	Stderr string   `json:"stderr"`
	Code   int      `json:"code"`
}

// splitStoryCases are the cases the story names, so a re-recording that drops one fails.
var splitStoryCases = []string{
	"a clean split shows with 0 fixed, 0 declined, 0 escaped",
	"--epic big-a, a child, by its parent",
	"--epic big-a after its file is deleted, by its last version in git",
	"--epic big when gh fails",
	"--since 2026-10-04 leaves out the split made before it",
	"--until 2026-10-03 keeps the split and its later escaped split-gap",
	"damaged records are skipped",
	"a split with a record takes the record's epic and day over gh's and its rows'",
}

func splitLoad(t *testing.T) splitRecording {
	t.Helper()
	raw, err := os.ReadFile(splitFile)
	if err != nil {
		t.Fatal(err)
	}
	var r splitRecording
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func splitHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// splitStore is a Store over an in-memory tree rooted at splitTestRoot: the reads and the writes the
// block and the gh cache make. Any other method panics, through the nil Store it embeds.
type splitStore struct {
	iface.Store
	fs fstest.MapFS
}

// splitName is p's name in the tree: the absolute path without its leading /.
func splitName(p string) string { return strings.TrimPrefix(path.Clean(p), "/") }

func (s *splitStore) ReadFile(p string) ([]byte, error) { return s.fs.ReadFile(splitName(p)) }

func (s *splitStore) Stat(p string) (fs.FileInfo, error) { return s.fs.Stat(splitName(p)) }

func (s *splitStore) IsFile(p string) bool {
	info, err := s.fs.Stat(splitName(p))
	return err == nil && info.Mode().IsRegular()
}

// Glob takes the one pattern the block passes, */split-pr, and gives what Python's glob gives for it:
// each <dir>/<name>/split-pr there is, a dot name left out, sorted.
func (s *splitStore) Glob(dir, pattern string) ([]string, error) {
	if pattern != splitRecordGlob {
		return nil, fs.ErrInvalid
	}
	entries, err := s.fs.ReadDir(splitName(dir))
	if err != nil {
		return nil, nil
	}
	var got []string
	for _, e := range entries {
		p := path.Join(dir, e.Name(), "split-pr")
		if _, err := s.fs.Stat(splitName(p)); err == nil && !strings.HasPrefix(e.Name(), ".") {
			got = append(got, p)
		}
	}
	return got, nil
}

func (s *splitStore) MkdirAll(string) error { return nil }

func (s *splitStore) WriteAtomic(p string, data []byte) error {
	s.fs[splitName(p)] = &fstest.MapFile{Data: data, Mode: 0o644}
	return nil
}

// splitReplay answers each call from the recorded ones, and logs each call made.
type splitReplay struct {
	t     *testing.T
	calls []splitCall
	made  []splitCall
}

func (r *splitReplay) answer(c splitCall) (splitCall, bool) {
	r.made = append(r.made, splitCall{Dir: c.Dir, Args: c.Args})
	for _, rec := range r.calls {
		if rec.Dir == c.Dir && slices.Equal(rec.Args, c.Args) {
			return rec, true
		}
	}
	r.t.Errorf("a call the Python never made: %q in %q", c.Args, c.Dir)
	return splitCall{}, false
}

// splitRepo is a Repo that replays the recorded git calls, failing the test on a call with no bound.
type splitRepo struct {
	iface.Repo
	*splitReplay
}

func (r splitRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Bound <= 0 {
		r.t.Errorf("a git call with no bound (Bound %v): %q", call.Bound, call.Args)
	}
	dir := strings.Replace(call.Dir, splitTestRoot, splitRootMark, 1)
	rec, ok := r.answer(splitCall{Dir: dir, Args: call.Args})
	if !ok {
		return iface.GitResult{Code: 128}, nil
	}
	return iface.GitResult{Code: rec.Code, Stdout: string(splitHex(r.t, rec.Stdout)), Stderr: string(splitHex(r.t, rec.Stderr))}, nil
}

// splitHost is a CodeHost that replays the recorded gh calls, failing the test on a call with no
// deadline.
type splitHost struct {
	*splitReplay
}

func (h splitHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if _, ok := ctx.Deadline(); !ok {
		h.t.Errorf("a gh call with no deadline: %q", args)
	}
	rec, ok := h.answer(splitCall{Args: args})
	if !ok {
		return iface.GhResult{Exit: 1}
	}
	return iface.GhResult{Exit: rec.Code, Stdout: splitHex(h.t, rec.Stdout), Stderr: splitHex(h.t, rec.Stderr)}
}

// splitCalls is calls as the replay logs them: folder and arguments alone.
func splitCalls(calls []splitCall) []splitCall {
	out := []splitCall{}
	for _, c := range calls {
		out = append(out, splitCall{Dir: c.Dir, Args: c.Args})
	}
	return out
}

func TestSplitStoryCases(t *testing.T) {
	r := splitLoad(t)
	for _, name := range splitStoryCases {
		if !slices.ContainsFunc(r.Cases, func(c splitCase) bool { return c.Name == name }) {
			t.Errorf("%s has no case %q", splitFile, name)
		}
	}
}

func TestSplitBlock(t *testing.T) {
	r := splitLoad(t)
	for _, c := range r.Cases {
		t.Run(c.Name, func(t *testing.T) {
			t.Setenv("SWARM_FINDING_REVIEWERS", r.Recorded.Reviewers)
			t.Setenv("SWARM_GH_FRESH", "")
			t.Setenv("SWARM_GH_CACHE", "")
			if c.Cache {
				t.Setenv("SWARM_GH_CACHE", path.Join(splitTestRoot, "cache"))
			}
			st := &splitStore{fs: fstest.MapFS{}}
			for rel, hx := range c.Tree {
				st.fs[splitName(path.Join(splitTestRoot, rel))] = &fstest.MapFile{Data: splitHex(t, hx), Mode: 0o644}
			}
			for _, rel := range c.Dirs {
				st.fs[splitName(path.Join(splitTestRoot, rel))] = &fstest.MapFile{Mode: fs.ModeDir | 0o755}
			}
			git, gh := &splitReplay{t: t, calls: c.GitCalls}, &splitReplay{t: t, calls: c.GhCalls}
			proj := path.Join(splitTestRoot, splitProject)
			got, err := SplitBlock(SplitInput{
				Store: st, Repo: splitRepo{splitReplay: git}, Host: splitHost{gh},
				Findings: path.Join(proj, ".swarm", "findings.tsv"), Board: path.Join(proj, "docs"),
				Epic: c.Epic, Since: c.Since, Until: c.Until,
			})
			switch {
			case c.Want.Error != nil:
				if err == nil || err.Error() != *c.Want.Error {
					t.Errorf("error %v, want %q (printed %q)", err, *c.Want.Error, got)
				}
			case err != nil:
				t.Errorf("error %v, want the text %q", err, *c.Want.Text)
			case got != *c.Want.Text:
				t.Errorf("printed\n%q\nwant\n%q", got, *c.Want.Text)
			}
			if want := splitCalls(c.GitCalls); !reflect.DeepEqual(git.made, want) && len(git.made)+len(want) > 0 {
				t.Errorf("git calls\n%+v\nwant\n%+v", git.made, want)
			}
			if want := splitCalls(c.GhCalls); !reflect.DeepEqual(gh.made, want) && len(gh.made)+len(want) > 0 {
				t.Errorf("gh calls\n%+v\nwant\n%+v", gh.made, want)
			}
			cache := map[string]string{}
			for name, f := range st.fs {
				if rel := strings.TrimPrefix(name, splitName(splitTestRoot)+"/"); strings.HasPrefix(rel, "cache/") {
					cache[rel] = hex.EncodeToString(f.Data)
				}
			}
			if want := c.CacheAfter; !reflect.DeepEqual(cache, want) && len(cache)+len(want) > 0 {
				t.Errorf("the gh cache holds\n%q\nwant\n%q", cache, want)
			}
		})
	}
}
