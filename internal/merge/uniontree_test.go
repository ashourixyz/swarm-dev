package merge

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants below were recorded from base_union's tree step (bin/lib/merge.sh, from its merge-tree
// to its write-tree), run over the same repos with union_file stubbed as unionTreeTestIsList is.

const (
	unionTreeTestList  = "docs/port/x.tsv"
	unionTreeTestOther = "README.md"
	unionTreeTestBound = 30 * time.Second
	// unionTreeTestTree is the tree bash's step wrote for unionTreeTestOK: README.md, and the list
	// file holding the base's line, ours, then theirs.
	unionTreeTestTree = "4361c242ade7b1e5e7208c0ee38e7d258fc25a4f"
)

// unionTreeTestEdit is one change a side commits: path holding data, executable when exec is set,
// or path removed when del is.
type unionTreeTestEdit struct {
	path, data string
	exec, del  bool
}

// unionTreeTestCase is a base list file, the base tip's edits and the PR head's.
type unionTreeTestCase struct {
	base      string
	tip, head []unionTreeTestEdit
}

// unionTreeTestOK conflicts only in the list file, where each side added a line.
var unionTreeTestOK = unionTreeTestCase{base: "a\n",
	tip: []unionTreeTestEdit{{path: unionTreeTestList, data: "a\nt\n"}}, head: []unionTreeTestEdit{{path: unionTreeTestList, data: "a\nh\n"}}}

// unionTreeTestFixture is a repo whose branch pr is the PR's head and whose main is the base tip.
type unionTreeTestFixture struct {
	t         *testing.T
	dir, tmp  string // the repo, and the TMPDIR UnionTree makes its temp folder in
	head, tip string
}

// unionTreeTestStart makes c's repo, with no GIT_ variable of the caller's and no global or system
// git config, and points TMPDIR at an empty folder of its own.
func unionTreeTestStart(t *testing.T, c unionTreeTestCase) *unionTreeTestFixture {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	f := &unionTreeTestFixture{t: t, dir: filepath.Join(root, "w"), tmp: filepath.Join(root, "tmp")}
	if err := os.Mkdir(f.tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", f.tmp)
	f.git("init", "-q", "-b", "main", f.dir)
	f.commit("base", []unionTreeTestEdit{{path: unionTreeTestOther, data: "r\n"}, {path: unionTreeTestList, data: c.base}})
	f.git("-C", f.dir, "branch", "pr")
	f.tip = f.commit("tip", c.tip)
	f.git("-C", f.dir, "checkout", "-q", "pr")
	f.head = f.commit("head", c.head)
	return f
}

// git runs git with args as a plain committer, and gives its stdout with the ends trimmed; any
// failure ends the test.
func (f *unionTreeTestFixture) git(args ...string) string {
	f.t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: f.tmp, Bound: unionTreeTestBound,
		Args: append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgSign=false"}, args...)})
	if err != nil || got.TimedOut || got.Code != 0 {
		f.t.Fatalf("git %q: %v %+v", args, err, got)
	}
	return strings.TrimSpace(got.Stdout)
}

// commit makes edits in the repo, commits them as msg and gives the commit.
func (f *unionTreeTestFixture) commit(msg string, edits []unionTreeTestEdit) string {
	f.t.Helper()
	for _, e := range edits {
		path := filepath.Join(f.dir, e.path)
		if e.del {
			f.git("-C", f.dir, "rm", "-q", e.path)
			continue
		}
		mode := os.FileMode(0o644)
		if e.exec {
			mode = 0o755
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(e.data), mode); err != nil {
			f.t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			f.t.Fatal(err)
		}
	}
	f.git("-C", f.dir, "add", "-A")
	f.git("-C", f.dir, "commit", "-q", "-m", msg)
	return f.git("-C", f.dir, "rev-parse", "HEAD")
}

// run runs UnionTree over the fixture with resolve, then fails the test when its temp folder is left.
func (f *unionTreeTestFixture) run(resolve func(string) (string, error)) (UnionTreeResult, error) {
	f.t.Helper()
	got, err := UnionTree(git.Repo{}, store.Files{}, UnionTreeCall{Dir: f.dir, Head: f.head, Tip: f.tip, Base: "main",
		IsList: unionTreeTestIsList, Resolve: resolve})
	left, rerr := os.ReadDir(f.tmp)
	if rerr != nil || len(left) != 0 {
		f.t.Errorf("TMPDIR after UnionTree holds %v (%v), want nothing", left, rerr)
	}
	return got, err
}

// unionTreeTestIsList is the stub list-file test: a .tsv file under docs/port/.
func unionTreeTestIsList(p string) bool {
	return strings.HasPrefix(p, "docs/port/") && strings.HasSuffix(p, ".tsv")
}

// unionTreeTestResolve is the stub resolver: it keeps every line but the markers and each hunk's
// base part, so ours then theirs.
func unionTreeTestResolve(merged string) (string, error) {
	var out strings.Builder
	base := false
	for _, l := range strings.SplitAfter(merged, "\n") {
		switch {
		case strings.HasPrefix(l, "|||||||"):
			base = true
		case strings.HasPrefix(l, "======="):
			base = false
		case base, strings.HasPrefix(l, "<<<<<<<"), strings.HasPrefix(l, ">>>>>>>"):
		default:
			out.WriteString(l)
		}
	}
	return out.String(), nil
}

// TestUnionTreeResolves: a conflict only in a list file gives bash's tree, whose file holds ours then
// theirs, from the diff3 merge the resolver got, and leaves the repo's own index as it was.
func TestUnionTreeResolves(t *testing.T) {
	f := unionTreeTestStart(t, unionTreeTestOK)
	var merged string
	got, err := f.run(func(m string) (string, error) { merged = m; return unionTreeTestResolve(m) })
	if err != nil {
		t.Fatalf("UnionTree: %v", err)
	}
	if got.Tree != unionTreeTestTree || strings.Join(got.Files, " ") != unionTreeTestList {
		t.Errorf("UnionTree = %+v, want tree %s and files [%s]", got, unionTreeTestTree, unionTreeTestList)
	}
	if !strings.Contains(merged, "\n||||||| ") {
		t.Errorf("the resolver got %q, want a diff3 merge", merged)
	}
	if blob := f.git("-C", f.dir, "cat-file", "blob", got.Tree+":"+unionTreeTestList); blob != "a\nh\nt" {
		t.Errorf("the tree's %s holds %q, want a, h, t", unionTreeTestList, blob)
	}
	if st := f.git("-C", f.dir, "status", "--porcelain"); st != "" {
		t.Errorf("git status after UnionTree = %q, want the index and worktree as they were", st)
	}
}

// TestUnionTreeRefuses: each refusal gives bash's line, calls the resolver only once every check
// before it passed, and leaves no temp folder.
func TestUnionTreeRefuses(t *testing.T) {
	list := func(data string) []unionTreeTestEdit {
		return []unionTreeTestEdit{{path: unionTreeTestList, data: data}}
	}
	stop := errors.New(`conflict hunk 1 is not only added lines: a side changed or deleted the base line "a"` + "\n")
	cases := []struct {
		name    string
		c       unionTreeTestCase
		resolve error // what the resolver stops with, or nil for the stub that resolves
		want    string
	}{
		{name: "no conflict", c: unionTreeTestCase{base: "a\n", tip: list("a\nt\n"),
			head: []unionTreeTestEdit{{path: unionTreeTestOther, data: "r\nh\n"}}},
			want: "git merges main (%s) into %s with no conflict, so GitHub's refusal is no conflict merge can resolve"},
		{name: "a conflict in another file", c: unionTreeTestCase{base: "a\n",
			tip:  []unionTreeTestEdit{{path: unionTreeTestOther, data: "r\nt\n"}},
			head: []unionTreeTestEdit{{path: unionTreeTestOther, data: "r\nh\n"}}},
			want: "README.md conflicts too, and it is not one of the append-only list files"},
		{name: "a mode change", c: unionTreeTestCase{base: "a\n", tip: list("a\nt\n"),
			head: []unionTreeTestEdit{{path: unionTreeTestList, data: "a\nh\n", exec: true}}},
			want: "docs/port/x.tsv's conflict is not one between three plain-file versions of it"},
		{name: "a delete conflict", c: unionTreeTestCase{base: "a\n", tip: list("a\nt\n"),
			head: []unionTreeTestEdit{{path: unionTreeTestList, del: true}}},
			want: "docs/port/x.tsv's conflict is not one between three plain-file versions of it"},
		{name: "a marker-like line in a version", c: unionTreeTestCase{base: "=======\na\n", tip: list("=======\na\nt\n"),
			head: list("=======\na\nh\n")},
			want: "docs/port/x.tsv holds a line that starts like a conflict marker, so its conflict cannot be read"},
		{name: "a merge with no final newline", c: unionTreeTestCase{base: "a\nz", tip: list("a\nt\nz"), head: list("a\nh\nz")},
			want: "the merge of docs/port/x.tsv does not end in a newline"},
		{name: "a resolver stop", c: unionTreeTestCase{base: "a\n", tip: list("c\n"), head: list("b\n")}, resolve: stop,
			want: `docs/port/x.tsv: conflict hunk 1 is not only added lines: a side changed or deleted the base line "a"`},
		{name: "a resolver stop with no text", c: unionTreeTestCase{base: "a\n", tip: list("c\n"), head: list("b\n")},
			resolve: errors.New("\n"), want: "docs/port/x.tsv: its conflict cannot be read"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := unionTreeTestStart(t, tc.c)
			called := false
			got, err := f.run(func(m string) (string, error) {
				called = true
				if tc.resolve != nil {
					return "", tc.resolve
				}
				return unionTreeTestResolve(m)
			})
			want := tc.want
			if strings.Contains(want, "%s") {
				want = fmt.Sprintf(want, f.tip[:7], f.head[:7])
			}
			if err == nil || err.Error() != want {
				t.Fatalf("UnionTree = %+v, %v; want the error %q", got, err, want)
			}
			if called != (tc.resolve != nil) {
				t.Errorf("the resolver ran: %v, want %v", called, tc.resolve != nil)
			}
		})
	}
}

// TestUnionTreeMessages: once every file passes, a conflict message that is not a content conflict
// refuses, and a line that is no conflict does not.
func TestUnionTreeMessages(t *testing.T) {
	m := unionTreeMerged{files: []string{unionTreeTestList}, info: []string{
		"100644 a 1\t" + unionTreeTestList, "100644 b 2\t" + unionTreeTestList, "100644 c 3\t" + unionTreeTestList}}
	m.msgs = []string{"Auto-merging docs/port/x.tsv", "CONFLICT (content): Merge conflict in docs/port/x.tsv"}
	if err := unionTreeCheck(m, unionTreeTestIsList); err != nil {
		t.Errorf("unionTreeCheck over a content conflict = %v, want nil", err)
	}
	m.msgs = append(m.msgs, "CONFLICT (rename/delete): x deleted in a and renamed in b")
	want := "git reports CONFLICT (rename/delete): x deleted in a and renamed in b"
	if err := unionTreeCheck(m, unionTreeTestIsList); err == nil || err.Error() != want {
		t.Errorf("unionTreeCheck over a rename/delete = %v, want %q", err, want)
	}
}
