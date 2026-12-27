package events

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
)

// stamp is the time every test appends at, in a zone an hour east of UTC, so a line that kept the
// zone shows 11:04:05 where UTC is 10:04:05.
var stamp = time.Date(2026, 11, 24, 11, 4, 5, 0, time.FixedZone("east", 3600))

// stampCol is stamp's first column.
const stampCol = "2026-11-24T10:04:05Z"

// testVersion is the version the default plugin.json holds.
const testVersion = "0.32.0"

// project is a temp project and plugin root, with the environment the Appender reads pinned: no
// forbidden project and the pane %7, unless a test changes them.
func project(t *testing.T, manifestJSON string) (dir, root string) {
	t.Helper()
	t.Setenv(forbidVar, "")
	t.Setenv(paneVar, "%7")
	dir, root = t.TempDir(), t.TempDir()
	writeManifest(t, root, manifestJSON)
	return dir, root
}

// writeManifest writes root's plugin.json.
func writeManifest(t *testing.T, root, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+manifest, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// logOf is the project's events.tsv.
func logOf(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, LogFile))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestLines writes one line per case to a fresh project and compares the whole file.
func TestLines(t *testing.T) {
	tail := Sep + "version=" + testVersion
	cases := []struct {
		name, target, outcome string
		fields                []string
		unsetPane             bool
		want                  string
	}{
		{name: "Sep twice in the outcome", target: "s", outcome: "a ~~ b ~~ c",
			want: "s\t%7\ta b c" + tail},
		{name: "outcome ending in the cut", target: "s", outcome: "done ~~",
			want: "s\t%7\tdone" + tail},
		{name: "outcome ending in the cut after spaces and a Sep", target: "s", outcome: "x ~~  ~~",
			want: "s\t%7\tx" + tail},
		{name: "outcome ending in a whole Sep", target: "s", outcome: "die: no story ~~ ",
			want: "s\t%7\tdie: no story" + tail},
		{name: "outcome ending in the cut before a field", target: "s", outcome: "die: foo ~~", fields: []string{"round=2"},
			want: "s\t%7\tdie: foo" + Sep + "round=2 version=" + testVersion},
		{name: "Seps run together, before two fields", target: "s", outcome: "a ~~ ~~ b ~~  ~~ c", fields: []string{"n=1", "m=two"},
			want: "s\t%7\ta b  c" + Sep + "n=1 m=two version=" + testVersion},
		{name: "a tab in the target", target: "a\tb", outcome: "ok",
			want: "a b\t%7\tok" + tail},
		{name: "an empty target and outcome", target: "", outcome: "",
			want: "-\t%7\tok" + tail},
		{name: "an unset pane", target: "s", outcome: "ok", unsetPane: true,
			want: "s\t-\tok" + tail},
		{name: "breaks in the outcome", target: "s", outcome: "a\nb\rc\td",
			want: "s\t%7\ta b c d" + tail},
		{name: "good fields before version=", target: "s", outcome: "ok", fields: []string{"slug=x", "a_b=c=d"},
			want: "s\t%7\tok" + Sep + "slug=x a_b=c=d version=" + testVersion},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir, root := project(t, `{"version": "`+testVersion+`"}`)
			if c.unsetPane {
				if err := os.Unsetenv(paneVar); err != nil {
					t.Fatal(err)
				}
			}
			var stderr bytes.Buffer
			if err := New(store.Files{}, dir, root, &stderr).Append(stamp, "cmd", c.target, c.outcome, c.fields...); err != nil {
				t.Fatal(err)
			}
			if got, want := logOf(t, dir), stampCol+"\tcmd\t"+c.want+"\n"; got != want {
				t.Errorf("line\n got %q\nwant %q", got, want)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr %q, want nothing", stderr.String())
			}
		})
	}
}

// TestBadField leaves out each bad field with its warning, cut at its first tab, and still writes the
// line with the good ones, or with the outcome alone when there is none and no version.
func TestBadField(t *testing.T) {
	cases := []struct {
		name, version string
		fields        []string
		want          string   // the outcome column
		leftOut       []string // each warning's field, in order
	}{
		{name: "beside a good one", version: testVersion, fields: []string{"Bad=x", "k=a\tb", "v=a b", "slug=y", "empty="},
			want: "ok" + Sep + "slug=y version=" + testVersion, leftOut: []string{"Bad=x", "k=a", "v=a b", "empty="}},
		{name: "every field bad", fields: []string{"Bad=1"}, want: "ok", leftOut: []string{"Bad=1"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir, root := project(t, `{"version": "`+c.version+`"}`)
			var stderr bytes.Buffer
			if err := New(store.Files{}, dir, root, &stderr).Append(stamp, "cmd", "s", "ok", c.fields...); err != nil {
				t.Fatal(err)
			}
			if got, want := logOf(t, dir), stampCol+"\tcmd\ts\t%7\t"+c.want+"\n"; got != want {
				t.Errorf("line\n got %q\nwant %q", got, want)
			}
			want := ""
			for _, f := range c.leftOut {
				want += "append_event: left out " + f + ": a field is key=value, the key [a-z_]+, the value not empty and with no whitespace\n"
			}
			if stderr.String() != want {
				t.Errorf("stderr\n got %q\nwant %q", stderr.String(), want)
			}
		})
	}
}

// TestVersionReadOnce keeps the first version when plugin.json changes between two appends.
func TestVersionReadOnce(t *testing.T) {
	dir, root := project(t, `{"version": "1.0"}`)
	a := New(store.Files{}, dir, root, &bytes.Buffer{})
	if err := a.Append(stamp, "one", "s", "ok"); err != nil {
		t.Fatal(err)
	}
	writeManifest(t, root, `{"version": "2.0"}`)
	if err := a.Append(stamp, "two", "s", "ok"); err != nil {
		t.Fatal(err)
	}
	want := stampCol + "\tone\ts\t%7\tok" + Sep + "version=1.0\n" + stampCol + "\ttwo\ts\t%7\tok" + Sep + "version=1.0\n"
	if got := logOf(t, dir); got != want {
		t.Errorf("log\n got %q\nwant %q", got, want)
	}
}

// TestVersionText keeps a version that ends in LFs, which $( ) strips, and drops one that ends in a
// CR or holds an LF inside, or that plugin.json does not hold.
func TestVersionText(t *testing.T) {
	cases := []struct{ name, json, want string }{
		{"1.0 then an LF", `{"version": "1.0\n"}`, "ok" + Sep + "version=1.0"},
		{"1.0 then two LFs", `{"version": "1.0\n\n"}`, "ok" + Sep + "version=1.0"},
		{"1.0 then a CR", `{"version": "1.0\r"}`, "ok"},
		{"1. then an LF then 0", `{"version": "1.\n0"}`, "ok"},
		{"only LFs", `{"version": "\n"}`, "ok"},
		{"no version", `{}`, "ok"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir, root := project(t, c.json)
			if err := New(store.Files{}, dir, root, &bytes.Buffer{}).Append(stamp, "cmd", "s", ""); err != nil {
				t.Fatal(err)
			}
			if got, want := logOf(t, dir), stampCol+"\tcmd\ts\t%7\t"+c.want+"\n"; got != want {
				t.Errorf("line\n got %q\nwant %q", got, want)
			}
		})
	}
}

// versionedStore is the real store, but it logs each ReadFile's path in reads.
type versionedStore struct {
	store.Files
	reads *[]string
}

func (s versionedStore) ReadFile(path string) ([]byte, error) {
	*s.reads = append(*s.reads, path)
	return s.Files.ReadFile(path)
}

// TestNewVersioned writes version= from the caller's value, after the fields, and none for "", where
// a New beside it on the same project writes plugin.json's 9.9.9; a version the field test refuses is
// left out with the warning, where readVersion would strip its LF. If NewVersioned read plugin.json,
// its read shows, or its line carries 9.9.9: a case goes red.
func TestNewVersioned(t *testing.T) {
	cases := []struct {
		name, version string
		fields        []string
		want, stderr  string
	}{
		{name: "a version", version: "1.0", want: "version=1.0"},
		{name: "a version after the fields", version: "1.0", fields: []string{"slug=x", "role=code"}, want: "slug=x role=code version=1.0"},
		{name: "a version ending in an LF", version: "1.0\n", stderr: "append_event: left out version=1.0" + leftOut + "\n"},
		{name: "no version"},
		{name: "no version after a field", fields: []string{"slug=x"}, want: "slug=x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir, root := project(t, `{"version": "9.9.9"}`)
			var reads []string
			var stderr bytes.Buffer
			if err := NewVersioned(versionedStore{reads: &reads}, dir, c.version, &stderr).Append(stamp, "cmd", "s", "ok", c.fields...); err != nil {
				t.Fatal(err)
			}
			if err := New(store.Files{}, dir, root, &bytes.Buffer{}).Append(stamp, "cmd", "s", "ok", c.fields...); err != nil {
				t.Fatal(err)
			}
			tail := ""
			if c.want != "" {
				tail = Sep + c.want
			}
			newTail := Sep + strings.Join(append(slices.Clip(c.fields), "version=9.9.9"), " ")
			want := stampCol + "\tcmd\ts\t%7\tok" + tail + "\n" + stampCol + "\tcmd\ts\t%7\tok" + newTail + "\n"
			if got := logOf(t, dir); got != want {
				t.Errorf("log\n got %q\nwant %q", got, want)
			}
			if len(reads) != 0 {
				t.Errorf("NewVersioned read %q, want no file", reads)
			}
			if stderr.String() != c.stderr {
				t.Errorf("stderr %q, want %q", stderr.String(), c.stderr)
			}
		})
	}
}

// failingStore is the real store, but its AppendLine fails with errAppend.
type failingStore struct{ store.Files }

var errAppend = errors.New("append failed")

func (failingStore) AppendLine(string, string) error { return errAppend }

// TestAppendFails returns AppendLine's error and writes nothing on stderr.
func TestAppendFails(t *testing.T) {
	dir, root := project(t, `{"version": "`+testVersion+`"}`)
	var stderr bytes.Buffer
	err := New(failingStore{}, dir, root, &stderr).Append(stamp, "cmd", "s", "ok", "slug=x")
	if !errors.Is(err, errAppend) {
		t.Errorf("err %v, want %v", err, errAppend)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr %q, want nothing", stderr.String())
	}
}

// TestForbidden refuses the project forbidVar names through a symlink, making no .swarm, and writes
// when it names another folder.
func TestForbidden(t *testing.T) {
	dir, root := project(t, `{"version": "`+testVersion+`"}`)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv(forbidVar, link)
	err := New(store.Files{}, dir, root, &bytes.Buffer{}).Append(stamp, "cmd", "s", "ok")
	if err == nil || !strings.Contains(err.Error(), forbidVar) {
		t.Errorf("err %v, want one naming %s", err, forbidVar)
	}
	if _, serr := os.Lstat(filepath.Join(dir, ".swarm")); !errors.Is(serr, os.ErrNotExist) {
		t.Errorf("a refused append left .swarm: %v", serr)
	}

	t.Setenv(forbidVar, t.TempDir())
	if err := New(store.Files{}, dir, root, &bytes.Buffer{}).Append(stamp, "cmd", "s", "ok"); err != nil {
		t.Fatal(err)
	}
	if got, want := logOf(t, dir), stampCol+"\tcmd\ts\t%7\tok"+Sep+"version="+testVersion+"\n"; got != want {
		t.Errorf("line\n got %q\nwant %q", got, want)
	}
}

// gitTimeout bounds each git call a test makes.
const gitTimeout = 30 * time.Second

// git runs git -C dir args with no user or system config, failing the test on an error.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=A", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=C", "GIT_COMMITTER_EMAIL=c@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
}

// checkouts is a checkout with one commit and a folder sub, a linked worktree of it under
// <checkout>-wt as swarm.sh makes them, another repo with a worktree of its own, and a symlink to the
// checkout, all made by git itself, under a temp folder whose path may hold a symlink (macOS's /var).
type checkouts struct {
	checkout, worktree, other, otherWorktree, link string
}

// makeCheckouts makes a checkouts under base.
func makeCheckouts(t *testing.T, base string) checkouts {
	t.Helper()
	c := checkouts{
		checkout: filepath.Join(base, "proj"), worktree: filepath.Join(base, "proj-wt", "story"),
		other: filepath.Join(base, "other"), otherWorktree: filepath.Join(base, "other-wt", "story"),
		link: filepath.Join(base, "link"),
	}
	for _, repo := range []struct{ dir, wt string }{{c.checkout, c.worktree}, {c.other, c.otherWorktree}} {
		if err := os.MkdirAll(filepath.Join(repo.dir, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo.dir, "sub", "f"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, repo.dir, "init", "-q")
		git(t, repo.dir, "add", "sub/f")
		git(t, repo.dir, "commit", "-q", "-m", "one")
		git(t, repo.dir, "worktree", "add", "-q", "-b", "story", repo.wt)
	}
	if err := os.Symlink(c.checkout, c.link); err != nil {
		t.Fatal(err)
	}
	return c
}

// TestForbiddenCases is bin/swarm.sh's SWARM_FORBID_PROJECT refusal, over checkouts git made: the
// checkout forbidVar names through a symlink is forbidden, and so is a worktree of it, as bin/swarm.sh
// compares the worktree's main checkout too. A folder in that worktree is forbidden when forbidVar
// names the same folder in the checkout, as main_checkout keeps the path below the top. Another repo,
// and a worktree of it, are not. If Forbidden stopped resolving a worktree to its main checkout, or
// matched a worktree by its path's prefix, or stopped resolving the symlink, a case goes red.
func TestForbiddenCases(t *testing.T) {
	base := t.TempDir()
	c := makeCheckouts(t, base)
	cases := []struct {
		name, forbid, project string
		want                  bool
	}{
		{"the forbidden checkout", c.link, c.checkout, true},
		{"a worktree of it", c.link, c.worktree, true},
		{"a folder in a worktree of it", filepath.Join(c.link, "sub"), filepath.Join(c.worktree, "sub"), true},
		{"a folder in a worktree of it, the checkout forbidden", c.link, filepath.Join(c.worktree, "sub"), false},
		{"another project", c.link, c.other, false},
		{"a worktree of another project", c.link, c.otherWorktree, false},
		{"none forbidden", "", c.worktree, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(forbidVar, tc.forbid)
			if got := New(store.Files{}, tc.project, base, &bytes.Buffer{}).Forbidden(); got != tc.want {
				t.Errorf("Forbidden() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestForbiddenWorktreeAppend appends through a worktree of the forbidden checkout and is refused,
// writing no .swarm in the worktree or the checkout, then appends to another repo's worktree with the
// same forbidVar and writes its line. If Append stopped refusing a worktree of the forbidden checkout,
// a test run from a worktree would log to it; if it refused every worktree, no worktree would log.
func TestForbiddenWorktreeAppend(t *testing.T) {
	_, root := project(t, `{"version": "`+testVersion+`"}`)
	c := makeCheckouts(t, t.TempDir())
	t.Setenv(forbidVar, c.link)
	err := New(store.Files{}, c.worktree, root, &bytes.Buffer{}).Append(stamp, "cmd", "s", "ok")
	if err == nil || !strings.Contains(err.Error(), forbidVar) {
		t.Errorf("err %v, want one naming %s", err, forbidVar)
	}
	for _, d := range []string{c.worktree, c.checkout} {
		if _, serr := os.Lstat(filepath.Join(d, ".swarm")); !errors.Is(serr, os.ErrNotExist) {
			t.Errorf("a refused append left %s/.swarm: %v", d, serr)
		}
	}

	if err := New(store.Files{}, c.otherWorktree, root, &bytes.Buffer{}).Append(stamp, "cmd", "s", "ok"); err != nil {
		t.Fatal(err)
	}
	if got, want := logOf(t, c.otherWorktree), stampCol+"\tcmd\ts\t%7\tok"+Sep+"version="+testVersion+"\n"; got != want {
		t.Errorf("line\n got %q\nwant %q", got, want)
	}
}

// If Append writes a tail that eventsoutcome does not read back, or a reader takes the tail for part of
// the outcome, this goes red: each outcome of the v0.29.1 sample, written with k=v, must read back as
// itself and {k: v}.
func TestEventsReadBack(t *testing.T) {
	dir, _ := project(t, `{}`)
	sample := strings.Split(strings.TrimSuffix(string(readFile(t, sampleFile)), "\n"), "\n")
	var stderr bytes.Buffer
	a := NewVersioned(store.Files{}, dir, "", &stderr)
	for _, line := range sample {
		row := strings.Split(line, "\t")
		if err := a.Append(stamp, row[1], row[2], row[4], "k=v"); err != nil {
			t.Fatal(err)
		}
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr %q, want nothing", stderr.String())
	}
	wrote := strings.Split(strings.TrimSuffix(logOf(t, dir), "\n"), "\n")
	if len(wrote) != len(sample) {
		t.Fatalf("%d lines written, want %d", len(wrote), len(sample))
	}
	for i, line := range wrote {
		row, want := strings.Split(line, "\t"), strings.Split(sample[i], "\t")[4]
		if got := eventsoutcome.Outcome(row); got != want {
			t.Errorf("line %d: outcome %q, want %q", i+1, got, want)
		}
		if got := eventsoutcome.Fields(row); !maps.Equal(got, map[string]string{"k": "v"}) {
			t.Errorf("line %d: fields %v, want k=v alone", i+1, got)
		}
	}
}
