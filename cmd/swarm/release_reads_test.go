package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/plugin"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// releaseReadsPluginCases is internal/plugin's recorded plugin.json cases, which PluginRepo runs over.
const releaseReadsPluginCases = "../../internal/plugin/testdata/repo"

// releaseReadsFixture is a fixture project: a story a.md whose state file sets status, an epic, a
// README.md and a dangling symlink the listing leaves out, and a plugin home. It gives the project
// and a call over it with stdin reading in and args after the form's name.
func releaseReadsFixture(t *testing.T, in string, args ...string) (string, *call) {
	t.Helper()
	root := t.TempDir()
	board := filepath.Join(root, "board")
	files := map[string]string{
		"board/stories/a.md":              "---\nstatus: ready\nepic: e1\nkind: code\n---\n\nbody\nstatus: body-line\n",
		"board/stories/b.md":              "---\nstatus: ready\n---\n",
		"board/stories/README.md":         "---\nstatus: none\n---\n",
		"board/epics/e1.md":               "---\nstatus: active\n---\n",
		".swarm/board-state/stories/a":    "status: review\n",
		"home/.claude-plugin/plugin.json": `{"version": "1.2.3", "repository": "https://github.com/O/R"}`,
		"board/epics/README.md":           "",
		"board/stories/not-an-item.txt":   "",
	}
	for p, body := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "nowhere.md"), filepath.Join(board, "stories", "dangling.md")); err != nil {
		t.Fatal(err)
	}
	c := &call{
		args: args, stdin: strings.NewReader(in), stdout: &strings.Builder{}, stderr: &strings.Builder{},
		store: store.Files{},
		frame: frame{
			home: filepath.Join(root, "home"), project: root, board: board, boardRel: "board/", boardInRepo: true,
			settings: []setting{{key: reposDirKey, value: filepath.Join(root, "repos")}},
		},
	}
	return root, c
}

// releaseReadsBuild runs releaseDeps on a fixture call and fails the test on its error.
func releaseReadsBuild(t *testing.T, in string, args ...string) (string, release.Deps, []string) {
	t.Helper()
	root, c := releaseReadsFixture(t, in, args...)
	d, rest, err := releaseDeps(c)
	if err != nil {
		t.Fatalf("releaseDeps(%q) = %v", args, err)
	}
	return root, d, rest
}

// releaseReadsArgs is a form's arguments outside a report, with one exclude line.
var releaseReadsArgs = []string{"", "-", "30", "v1.2.3", "main", "--", ":(exclude)board/"}

func TestReleaseReadsFM(t *testing.T) {
	snap := "s a.md epic\tfrom-snap\n" + "s a.md kind\t\n" + "s gone.md epic\tstale\n" + "e e1.md status\tsnap-active\n"
	root, d, _ := releaseReadsBuild(t, snap, releaseReadsArgs...)
	stories, epics := filepath.Join(root, "board", "stories"), filepath.Join(root, "board", "epics")
	cases := []struct {
		name, file, key, want string
	}{
		// If FM read the file before the lines, the report would see an edit made during it.
		{"a line whose value differs from the file answers the line's", filepath.Join(stories, "a.md"), "epic", "from-snap"},
		{"an epic's line answers too", filepath.Join(epics, "e1.md"), "status", "snap-active"},
		{"a key the lines leave out reads the board state over the file", filepath.Join(stories, "a.md"), "status", "review"},
		{"a file no line names reads its front matter alone", filepath.Join(stories, "b.md"), "status", "ready"},
		{"a line with an empty value answers empty", filepath.Join(stories, "a.md"), "kind", ""},
		{"a gone file has no value, its line ignored", filepath.Join(stories, "gone.md"), "epic", ""},
		{"a file outside the story and epic folders takes no line", filepath.Join(root, "board", "a.md"), "epic", ""},
	}
	for _, tc := range cases {
		got, err := d.Reads.FM(tc.file, tc.key)
		if err != nil || got != tc.want {
			t.Errorf("%s: FM(%s, %s) = %q, %v; want %q, nil", tc.name, tc.file, tc.key, got, err, tc.want)
		}
	}
	if err := os.Chmod(filepath.Join(root, ".swarm", "board-state", "stories", "a"), 0); err != nil {
		t.Fatal(err)
	}
	if got, err := d.Reads.FM(filepath.Join(stories, "a.md"), "status"); err == nil {
		t.Errorf("FM over a state file that cannot be read = %q, nil; want the read's error", got)
	}
}

func TestReleaseReadsFMText(t *testing.T) {
	_, d, _ := releaseReadsBuild(t, "", releaseReadsArgs...)
	text := "---\nstage:   v0.4.0\nparent: p\n---\nstage: body\n"
	for key, want := range map[string]string{"stage": "v0.4.0", "parent": "p", "missing": ""} {
		if got := d.Reads.FMText(text, key); got != want {
			t.Errorf("FMText(%s) = %q; want %q", key, got, want)
		}
	}
}

func TestReleaseReadsFiles(t *testing.T) {
	root, d, _ := releaseReadsBuild(t, "", releaseReadsArgs...)
	want := map[string][]string{
		"stories": {filepath.Join(root, "board", "stories", "a.md"), filepath.Join(root, "board", "stories", "b.md")},
		"epics":   {filepath.Join(root, "board", "epics", "e1.md")},
	}
	for kind, w := range want {
		if got, err := d.Reads.Files(kind); err != nil || !reflect.DeepEqual(got, w) {
			t.Errorf("Files(%s) = %q, %v; want %q (README.md and a dangling symlink left out)", kind, got, err, w)
		}
	}
	if got, err := d.Reads.Files("hld"); err == nil {
		t.Errorf("Files(hld) = %q, nil; want an error", got)
	}
}

func TestReleaseReadsFirstSlug(t *testing.T) {
	_, d, _ := releaseReadsBuild(t, "", releaseReadsArgs...)
	for value, want := range map[string]string{
		"": "-", "epic-one": "epic-one", "[a, b]": "a", `"q"  # note`: "q", "[ ]": "-", "[]": "-", " [a]": "[a",
	} {
		if got, err := d.Reads.FirstSlug(value); err != nil || got != want {
			t.Errorf("FirstSlug(%q) = %q, %v; want %q, nil", value, got, err, want)
		}
	}
}

func TestReleaseReadsPluginVersion(t *testing.T) {
	_, d, _ := releaseReadsBuild(t, "", releaseReadsArgs...)
	if got, ok := d.Reads.PluginVersion([]byte(`{"version": "0.45.1"}` + "\n")); !ok || got != "0.45.1" {
		t.Errorf("PluginVersion = %q, %v; want 0.45.1, true", got, ok)
	}
	if got, ok := d.Reads.PluginVersion([]byte(`{"name": "x"}`)); ok {
		t.Errorf("PluginVersion with no version = %q, true; want false", got)
	}
}

func TestReleaseReadsPluginRepo(t *testing.T) {
	cases, err := filepath.Glob(filepath.Join(releaseReadsPluginCases, "*.json"))
	if err != nil || len(cases) == 0 {
		t.Fatalf("no plugin.json cases under %s: %v", releaseReadsPluginCases, err)
	}
	answered, failed := 0, 0
	for _, p := range cases {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		root, c := releaseReadsFixture(t, "", releaseReadsArgs...)
		if err := os.WriteFile(filepath.Join(root, "home", readerPluginJSON), b, 0o600); err != nil {
			t.Fatal(err)
		}
		d, _, err := releaseDeps(c)
		if err != nil {
			t.Fatal(err)
		}
		wantRepo, wantOK := plugin.Repo(b)
		if got, ok := d.Reads.PluginRepo(); got != wantRepo || ok != wantOK {
			t.Errorf("%s: PluginRepo = %q, %v; want plugin.Repo's %q, %v", filepath.Base(p), got, ok, wantRepo, wantOK)
		}
		if wantOK {
			answered++
		} else {
			failed++
		}
	}
	if answered == 0 || failed == 0 {
		t.Errorf("the cases gave %d answers and %d failures; want both kinds", answered, failed)
	}
	root, c := releaseReadsFixture(t, "", releaseReadsArgs...)
	if err := os.Remove(filepath.Join(root, "home", readerPluginJSON)); err != nil {
		t.Fatal(err)
	}
	if d, _, _ := releaseDeps(c); d.Reads != nil {
		if got, ok := d.Reads.PluginRepo(); ok {
			t.Errorf("PluginRepo with no plugin.json = %q, true; want false", got)
		}
	}
	_, c = releaseReadsFixture(t, "", releaseReadsArgs...)
	c.frame.home = ""
	if d, _, _ := releaseDeps(c); d.Reads != nil {
		if got, ok := d.Reads.PluginRepo(); ok {
			t.Errorf("PluginRepo with no home = %q, true; want false", got)
		}
	}
}

func TestReleaseReadsTouches(t *testing.T) {
	root, d, _ := releaseReadsBuild(t, "", releaseReadsArgs...)
	own := filepath.Base(root)
	cases := []struct {
		name, text string
		want       []release.TouchesFile
	}{
		{"a Makefile:lint with no Makefile is a further part of the entry before it, and another repo's entry is kept",
			"---\ntouches: [cmd/x.go, other: tests/y.sh, tests/z.sh, Makefile:lint]\n---\n",
			[]release.TouchesFile{
				{File: "cmd/x.go"}, {Repo: "other", File: "tests/y.sh"}, {File: "tests/z.sh"}, {File: "tests/z.sh"},
			}},
		// Python's strip() takes the space and the \x1c off repo:, so the entries name repo other.
		{"repo: is trimmed as port_touches.py trims it, and the project's own name is its own repo",
			"---\nrepo: other \x1c\ntouches: [cmd/x.go, " + own + ": tests/y.sh]\n---\n",
			[]release.TouchesFile{{Repo: "other", File: "cmd/x.go"}, {File: "tests/y.sh"}}},
	}
	for _, tc := range cases {
		if got, err := d.Reads.Touches(tc.text); err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: Touches = %q, %v; want %q, nil", tc.name, got, err, tc.want)
		}
	}
}

func TestReleaseReadsNonFix(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "gh-cache")
	t.Setenv("SWARM_GH_CACHE", cache)
	t.Setenv("SWARM_GH_FRESH", "")
	_, d, _ := releaseReadsBuild(t, "", releaseReadsArgs...)
	k := release.NonFixKey{Rule: "3", Repo: "o/r", Board: "board/", From: "a", To: "b"}
	if got, ok := d.Reads.NonFixGet(k); ok {
		t.Errorf("NonFixGet before a put = %q, true; want false", got)
	}
	d.Reads.NonFixPut(k, "story x: not a fix\nline two")
	if got, ok := d.Reads.NonFixGet(k); !ok || got != "story x: not a fix\nline two" {
		t.Errorf("NonFixGet after a put = %q, %v; want the answer put, true", got, ok)
	}
	if got, ok := d.Reads.NonFixGet(release.NonFixKey{Rule: "3", Repo: "o/r", Board: "board/", From: "a", To: "c"}); ok {
		t.Errorf("NonFixGet of another key = %q, true; want false", got)
	}
	t.Setenv("SWARM_GH_FRESH", "1")
	if got, ok := d.Reads.NonFixGet(k); ok {
		t.Errorf("NonFixGet under SWARM_GH_FRESH = %q, true; want false", got)
	}
	t.Setenv("SWARM_GH_FRESH", "")
	t.Setenv("SWARM_GH_CACHE", "")
	if got, ok := d.Reads.NonFixGet(k); ok {
		t.Errorf("NonFixGet with no cache = %q, true; want false", got)
	}
}

func TestReleaseDepsFields(t *testing.T) {
	t.Setenv("SWARM_DASH_NOW", "1000")
	args := []string{"7", "1765000000.250", "45", "v1.2.3", "--", "main", "--", ":(exclude)board/", ":(exclude)x"}
	root, d, rest := releaseReadsBuild(t, "", args...)
	if _, ok := d.Repo.(git.Repo); !ok {
		t.Errorf("Repo is %T; want git.Repo", d.Repo)
	}
	if _, ok := d.Host.(gh.Host); !ok {
		t.Errorf("Host is %T; want gh.Host", d.Host)
	}
	if _, ok := d.Store.(store.Files); !ok {
		t.Errorf("Store is %T; want the call's store.Files", d.Store)
	}
	if now := clock.Real(); d.Clock == nil || d.Clock().Sub(now).Abs() > time.Minute {
		t.Errorf("Clock does not give the real time under SWARM_DASH_NOW's pin")
	}
	if _, ok := d.Reads.(releaseReads); !ok {
		t.Errorf("Reads is %T; want releaseReads", d.Reads)
	}
	strs := []struct{ name, got, want string }{
		{"ProjectDir", d.ProjectDir, root},
		{"Board", d.Board, filepath.Join(root, "board")},
		{"BoardRel", d.BoardRel, "board/"},
		{"NonFixWait", d.NonFixWait, "7"},
		{"ReportSeconds", d.ReportSeconds, "45"},
	}
	for _, s := range strs {
		if s.got != s.want {
			t.Errorf("%s = %q; want %q", s.name, s.got, s.want)
		}
	}
	if !d.BoardInRepo {
		t.Errorf("BoardInRepo = false; want the frame's true")
	}
	if want := []string{":(exclude)board/", ":(exclude)x"}; !reflect.DeepEqual(d.Excludes, want) {
		t.Errorf("Excludes = %q; want %q, the lines after the last --", d.Excludes, want)
	}
	if want := []string{"v1.2.3", "--", "main"}; !reflect.DeepEqual(rest, want) {
		t.Errorf("the form's own arguments = %q; want %q", rest, want)
	}
	if want := time.Unix(1765000000, 250_000_000); !d.ReportEnd.Equal(want) {
		t.Errorf("ReportEnd from 1765000000.250 = %v; want %v", d.ReportEnd, want)
	}
	_, d, _ = releaseReadsBuild(t, "", "", "-", "30", "--")
	if !d.ReportEnd.IsZero() || d.NonFixWait != "" || len(d.Excludes) != 0 {
		t.Errorf("outside a report, ReportEnd = %v, NonFixWait = %q, Excludes = %q; want the zero time, empty, none", d.ReportEnd, d.NonFixWait, d.Excludes)
	}
}

func TestReleaseDepsRefuses(t *testing.T) {
	for name, tc := range map[string]struct {
		in   string
		args []string
	}{
		"no --":                       {"", []string{"", "-", "30", "x"}},
		"a -- among the first three":  {"", []string{"", "--", "30"}},
		"a deadline that is a word":   {"", []string{"", "soon", "30", "--"}},
		"a deadline that ends in a .": {"", []string{"", "1765000000.", "30", "--"}},
		"a deadline of ten decimals":  {"", []string{"", "1.0123456789", "30", "--"}},
		"an empty deadline":           {"", []string{"", "", "30", "--"}},
		"a snapshot line with no tab": {"s a.md epic\n", releaseReadsArgs},
		"a snapshot line of a hld":    {"h x.md epic\tv\n", releaseReadsArgs},
		"snapshot lines with no end":  {"s a.md epic\tv", releaseReadsArgs},
	} {
		_, c := releaseReadsFixture(t, tc.in, tc.args...)
		if _, _, err := releaseDeps(c); err == nil {
			t.Errorf("%s: releaseDeps(%q) = nil error; want one", name, tc.args)
		}
	}
}
