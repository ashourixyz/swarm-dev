package stacked

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// linesDir holds one <case>.stub per case and expected.tsv, which record.sh wrote from the bash: one
// row a case, <case> TAB <stdout> TAB <calls>, the last two Go-quoted without their quotes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/stacked/testdata/lines/record.sh
const linesDir = "testdata/lines"

// linesRoot stands for the case's root folder, which the repo folders sit in.
const linesRoot = "/case"

// linesCases are the cases expected.tsv must hold, so a re-recording that drops one fails.
var linesCases = []string{
	"merge-parent", "has-parent", "lost-closed", "lost-branch", "open-over-merged", "merged-over-closed",
	"merged-base", "merged-base-in", "comma-parents", "left-open", "left-open-lost", "left-merged",
	"no-pr-no-file", "no-pr-file", "bad-slug", "child-origin-lacks", "child-fetch-fail",
	"no-builder-herdr", "no-builder-outside", "builder-unknown", "base-once", "base-fail-once",
	"base-ref-fail", "gh-fail", "gh-bad-reply", "fetch-fail", "ref-fail", "skipped",
}

// linesRow is one recorded case.
type linesRow struct {
	name, stdout, calls string
}

func linesLoad(t *testing.T) []linesRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(linesDir, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []linesRow
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 3 {
			t.Fatalf("expected.tsv row %q has %d fields, want 3", l, len(f))
		}
		for i := 1; i < 3; i++ {
			v, err := strconv.Unquote(`"` + f[i] + `"`)
			if err != nil {
				t.Fatalf("expected.tsv row %q field %d: %v", l, i, err)
			}
			f[i] = v
		}
		rows = append(rows, linesRow{name: f[0], stdout: f[1], calls: f[2]})
	}
	return rows
}

// linesFake answers the reads from the case's stub, as record.sh's stubs do, and logs each call in
// the stubs' words.
type linesFake struct {
	stub  []string
	calls []string
}

func linesNewFake(t *testing.T, name string) *linesFake {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(linesDir, name+".stub"))
	if err != nil {
		t.Fatal(err)
	}
	return &linesFake{stub: strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")}
}

// value is the text after `<keys...> ` on stub's first line whose words start with keys, as
// record.sh's stub_value gives it, and whether there is one.
func (f *linesFake) value(keys ...string) (string, bool) {
	for _, l := range f.stub {
		w := strings.SplitN(l, " ", len(keys)+1)
		if len(w) < len(keys) || !slices.Equal(w[:len(keys)], keys) {
			continue
		}
		if len(w) == len(keys) {
			return "", true
		}
		return w[len(keys)], true
	}
	return "", false
}

// has is true when stub has a <key> line.
func (f *linesFake) has(key string) bool {
	for _, l := range f.stub {
		if w := strings.Fields(l); len(w) > 0 && w[0] == key {
			return true
		}
	}
	return false
}

func (f *linesFake) log(s string) { f.calls = append(f.calls, s) }

// rel names a repo folder as record.sh's rel does: relative to the case's root.
func (f *linesFake) rel(dir string) string { return strings.TrimPrefix(dir, linesRoot+"/") }

// status and repo are a story's two fields, from its story line.
func (f *linesFake) field(story, key string) string {
	v, _ := f.value("story", strings.TrimSuffix(filepath.Base(story), ".md"))
	w := strings.Fields(v)
	switch {
	case key == "status" && len(w) > 0:
		return w[0]
	case key == "repo" && len(w) > 1 && w[1] != "-":
		return w[1]
	}
	return ""
}

func (f *linesFake) repoDir(repo string) (string, error) {
	if repo == "" {
		repo = "-"
	}
	v, _ := f.value("repodir", repo)
	if v == "" {
		return "", errors.New("no repo folder")
	}
	return linesRoot + "/" + v, nil
}

func (f *linesFake) rc(v string) int {
	if v == "" {
		return 0
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		panic(err)
	}
	return n
}

func (f *linesFake) deps() Deps {
	return Deps{
		Stories: func() []string {
			var out []string
			for _, l := range f.stub {
				if w := strings.Fields(l); len(w) > 1 && w[0] == "story" {
					out = append(out, "/board/stories/"+w[1]+".md")
				}
			}
			return out
		},
		Field: f.field,
		HasStory: func(slug string) bool {
			_, ok := f.value("story", slug)
			return ok
		},
		RepoDir: f.repoDir,
		HasWorktree: func(dir, child string) bool {
			if _, ok := f.value("worktree", child); !ok {
				return false
			}
			d, err := f.repoDir(f.field(child, "repo"))
			return err == nil && d == dir
		},
		Parents: func(child, mode string) string {
			v, _ := f.value(mode, child)
			return v
		},
		Herdr: f.has("herdr"),
		Builder: func(child string) string {
			f.log("builder " + child)
			if v, _ := f.value("builder", child); v != "" {
				return v
			}
			return "open"
		},
		PRList: func(dir, p string) (string, error) {
			f.log("gh " + f.rel(dir) + " " + p)
			if v, _ := f.value("pr-fail", p); v != "" {
				return "", errors.New("gh failed")
			}
			if v, _ := f.value("pr", p); v != "" {
				return v + "\n", nil
			}
			return "[]\n", nil
		},
		FetchBranch: func(dir, branch string) int {
			f.log("fetch " + f.rel(dir) + " " + branch)
			v, _ := f.value("fetch", branch)
			return f.rc(v)
		},
		RefIn: func(dir, ref, branch string) int {
			f.log("ref " + f.rel(dir) + " " + ref + " " + branch)
			v, _ := f.value("ref", f.rel(dir), ref, branch)
			return f.rc(v)
		},
		Base: func(dir string) (string, error) {
			f.log("base " + f.rel(dir))
			if v, _ := f.value("base", f.rel(dir)); v != "" {
				return v, nil
			}
			return "", errors.New("no base")
		},
	}
}

// linesText is lines as the bash printed them, one a line.
func linesText(ls []string) string {
	var b strings.Builder
	for _, l := range ls {
		b.WriteString(l + "\n")
	}
	return b.String()
}

// TestLinesMatchesBash goes red when Lines prints a line, or reads in an order or a number of times,
// other than stacked_lines did for the same reads: each line kind, a left-out parent open and merged,
// a parent with no PR, a bad slug, a child origin lacks, the builder in and out of herdr, the base read
// once for a run of stories in one repo, and each failed read.
func TestLinesMatchesBash(t *testing.T) {
	rows := linesLoad(t)
	var names []string
	for _, r := range rows {
		names = append(names, r.name)
	}
	for _, c := range linesCases {
		if !slices.Contains(names, c) {
			t.Errorf("expected.tsv has no case %s", c)
		}
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			f := linesNewFake(t, r.name)
			got := linesText(Lines(f.deps()))
			if got != r.stdout {
				t.Errorf("lines:\n%s\nwant (bash):\n%s", got, r.stdout)
			}
			if calls := linesText(f.calls); calls != r.calls {
				t.Errorf("calls:\n%s\nwant (bash):\n%s", calls, r.calls)
			}
		})
	}
}

// TestLinesState goes red when gh's reply is read other than as bash's python read it: the first of
// OPEN, MERGED and CLOSED some PR has, and a failure on a reply python could not read.
func TestLinesState(t *testing.T) {
	for _, c := range []struct {
		reply, want string
		fails       bool
	}{
		{reply: `[]`, want: ""},
		{reply: `[{"state":"CLOSED"},{"state":"OPEN"}]`, want: "OPEN"},
		{reply: `[{"state":"CLOSED"},{"state":"MERGED"}]`, want: "MERGED"},
		{reply: `[{"state":"DRAFT"}]`, want: ""},
		{reply: `[{"state":"OPEN"},{"title":"x"}]`, want: "OPEN"},
		{reply: `[{"title":"x"},{"state":"OPEN"}]`, fails: true},
		{reply: `{}`, want: ""},
		{reply: `""`, want: ""},
		{reply: `{"state":"OPEN"}`, fails: true},
		{reply: `null`, fails: true},
		{reply: `["OPEN"]`, fails: true},
		{reply: ``, fails: true},
	} {
		got, err := linesState(c.reply)
		if (err != nil) != c.fails || got != c.want {
			t.Errorf("linesState(%q) = %q, %v; want %q, fails %v", c.reply, got, err, c.want, c.fails)
		}
	}
}

// If a fetch the window cut read as a branch that is not there, or a cut fetch with an earlier origin
// ref gave no merge line, or one with none gave "could not check", or a branch origin lacks lost its
// own line, this goes red. The child's fetch answers fetch; the parent's always succeeds and is not in
// the child's branch.
func TestLinesFetchCut(t *testing.T) {
	const child, parent = "c", "p"
	for _, tc := range []struct {
		name   string
		fetch  int
		hasRef bool
		want   []string
	}{
		{"a cut fetch with a local origin ref", RefCut, true,
			[]string{"c: merge origin/story/p (origin/story/c as last fetched)"}},
		{"a cut fetch with no local ref", RefCut, false,
			[]string{"c: could not fetch story/c in status's time"}},
		{"a branch origin does not have", RefOther, true,
			[]string{"c: merge origin/story/p"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := Deps{
				Stories:     func() []string { return []string{"stories/c.md"} },
				Field:       func(story, key string) string { return map[string]string{"status": "ready"}[key] },
				HasStory:    func(string) bool { return true },
				RepoDir:     func(string) (string, error) { return "/repo", nil },
				HasWorktree: func(string, string) bool { return true },
				Parents: func(c, mode string) string {
					if mode == ModeOn {
						return parent
					}
					return ""
				},
				PRList: func(string, string) (string, error) { return `[{"state":"OPEN"}]`, nil },
				FetchBranch: func(dir, branch string) int {
					if branch == "story/"+child {
						return tc.fetch
					}
					return RefYes
				},
				HasRef: func(dir, ref string) bool { return tc.hasRef && ref == "origin/story/c" },
				RefIn:  func(dir, ref, branch string) int { return RefNo },
			}
			got := Lines(d)
			if !slices.Equal(got, tc.want) {
				t.Errorf("Lines = %q, want %q", got, tc.want)
			}
		})
	}
}
