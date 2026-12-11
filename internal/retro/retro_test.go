package retro

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The fixture's tag, its commit's day, the plugin copy's version and the one open finding.
const (
	retroTestTag     = "v0.1.0"
	retroTestDay     = "2026-11-19"
	retroTestVersion = "9.8.7"
	retroTestOpen    = "out-of-scope\t2026-11-20 docs o/r#1: the README names a gone flag"
	retroTestSection = "## fixture\na section's line\n"
)

// If a flag stops being read as retro_report read it (a later flag no longer wins, a tag with shell
// syntax or a flag with no value is taken, or an unknown flag passes), this goes red.
func TestRetroParseFlags(t *testing.T) {
	good := []struct {
		args []string
		want Flags
	}{
		{nil, Flags{}},
		{[]string{"--since", "v1.2.3"}, Flags{Tag: "v1.2.3"}},
		{[]string{"--memory", "/m", "--since", "rel/x_1-2.3"}, Flags{Tag: "rel/x_1-2.3", Memory: "/m"}},
		{[]string{"--since", "v1", "--since", "v2"}, Flags{Tag: "v2"}},
		{[]string{"--memory", "--since"}, Flags{Memory: "--since"}},
	}
	for _, c := range good {
		if got, err := ParseFlags(c.args); err != nil || got != c.want {
			t.Errorf("ParseFlags(%q) = %+v, %v; want %+v", c.args, got, err, c.want)
		}
	}
	bad := [][]string{{"--since"}, {"--since", ""}, {"--since", "v1;x"}, {"--since", "-v1"}, {"--since", "v1\nx"},
		{"--memory"}, {"--memory", ""}, {"--until", "v1"}, {"v1"}, {"--since", "v1", "--memory"}}
	for _, args := range bad {
		if _, err := ParseFlags(args); err == nil || err.Error() != Usage {
			t.Errorf("ParseFlags(%q) = %v, want the usage line", args, err)
		}
	}
}

// retroScene is a project tagged retroTestTag on retroTestDay, with a board, a findings log holding
// one open decline, and a plugin copy that is no git checkout. It returns the Input over them, its
// temp folder empty, with stdout and stderr in the buffers it gives.
func retroScene(t *testing.T) (Input, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	readsGitEnv(t)
	t.Setenv("TZ", "UTC")
	readsLocal(t, "+0000") // the TZ above does not reach this process's time.Local, which WindowDay reads in
	root := readsRoot(t)
	p, home, tmp := filepath.Join(root, "proj"), filepath.Join(root, "plugin"), filepath.Join(root, "tmp")
	for _, d := range []string{p + "/.swarm", p + "/docs/stories", home + "/.claude-plugin", tmp} {
		readsMkdir(t, d)
	}
	readsRun(t, p, "", "init", "-q", "-b", "main")
	t.Setenv("GIT_COMMITTER_DATE", retroTestDay+"T12:00:00Z")
	t.Setenv("GIT_AUTHOR_DATE", retroTestDay+"T12:00:00Z")
	readsRun(t, p, "", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "one")
	readsRun(t, p, "", "tag", retroTestTag)
	writes := map[string]string{
		home + "/.claude-plugin/plugin.json": `{"name": "swarm-dev", "version": "` + retroTestVersion + `"}`,
		p + "/.swarm/findings.tsv": "2026-11-20\tdocs\to/r#1\tthe README names a gone flag\tdeclined\tcodex\tout-of-scope\n" +
			"2026-11-18\tdocs\to/r#2\tdeclined before the tag's day\tdeclined\tcodex\tdeferred\n",
	}
	for f, s := range writes {
		if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	return Input{Project: p, Board: p + "/docs", Home: home, ClaudeProjects: root + "/projects",
		Events: p + "/.swarm/events.tsv", Findings: p + "/.swarm/findings.tsv", TempDir: tmp,
		Store: store.Files{}, Repo: git.Repo{}, Stdout: &out, Stderr: &errOut}, &out, &errOut
}

// retroTempLeft lists what is left in the temp folder.
func retroTempLeft(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	return names
}

// If Run stops printing the head lines, hands the sections another context or order, writes the open
// findings from another day or not at all, makes the temp file readable by others, drops the
// sections' code or output, or leaves its temp file behind after a clean run or a failing one, this
// goes red.
func TestRetroRun(t *testing.T) {
	for _, code := range []int{0, 1} {
		in, out, errOut := retroScene(t)
		in.Args = []string{"--since", retroTestTag, "--memory", "/m"}
		var ctx []string
		var open string
		in.Sections = func(c []string, stdout io.Writer) int {
			ctx = c
			b, err := os.ReadFile(c[len(c)-1])
			if err != nil {
				t.Errorf("the sections cannot read the temp file: %v", err)
			}
			if st, err := os.Stat(c[len(c)-1]); err != nil || st.Mode().Perm() != 0o600 {
				t.Errorf("the temp file's mode = %v, %v; want 0600, as mktemp makes it", st.Mode().Perm(), err)
			}
			open = string(b)
			_, _ = io.WriteString(stdout, retroTestSection)
			return code
		}
		got, err := Run(in)
		if err != nil || got != code {
			t.Fatalf("Run with the sections exiting %d = %d, %v; want %d, nil", code, got, err, code)
		}
		head := "retro since " + retroTestTag + ": from " + retroTestDay + ", the day of its commit\n" +
			"written by swarm.sh at version " + retroTestVersion + ", not a git checkout\n\n"
		if out.String() != head+retroTestSection {
			t.Errorf("stdout = %q, want %q", out.String(), head+retroTestSection)
		}
		if len(ctx) > 0 && !strings.HasPrefix(ctx[len(ctx)-1], in.TempDir+"/retro-findings.") {
			t.Errorf("the temp file %q is not retro-findings.<random> under %s", ctx[len(ctx)-1], in.TempDir)
		}
		want := []string{retroTestTag, retroTestDay, in.Project, in.Board, in.Events, in.Findings, "/m"}
		if len(ctx) != len(want)+1 || !slices.Equal(ctx[:len(want)], want) {
			t.Errorf("the sections' context = %q, want %q and the temp file", ctx, want)
		}
		if open != retroTestOpen+"\n" {
			t.Errorf("the temp file held %q, want %q", open, retroTestOpen+"\n")
		}
		if left := retroTempLeft(t, in.TempDir); len(left) != 0 {
			t.Errorf("with the sections exiting %d, the temp folder still holds %q", code, left)
		}
		if errOut.Len() != 0 {
			t.Errorf("stderr = %q, want nothing", errOut.String())
		}
	}
}

// retroGoneWriter fails the test when it is written to while the temp file at *path is still there.
type retroGoneWriter struct {
	t    *testing.T
	path *string
	out  bytes.Buffer
}

func (w *retroGoneWriter) Write(b []byte) (int, error) {
	if *w.path != "" {
		if _, err := os.Stat(*w.path); err == nil {
			w.t.Errorf("stdout was written to while the temp file %s was still there", *w.path)
		}
	}
	return w.out.Write(b)
}

// If the sections' output reaches stdout before the temp file is removed, a reader that closes the
// pipe early (head) ends the process with the file left; or if a panic in the sections leaves it, or a
// temp folder that is not there runs the sections anyway: this goes red.
func TestRetroRunTempFile(t *testing.T) {
	in, _, _ := retroScene(t)
	in.Args = []string{"--since", retroTestTag, "--memory", "/m"}
	var temp string
	w := &retroGoneWriter{t: t, path: &temp}
	in.Stdout = w
	in.Sections = func(c []string, stdout io.Writer) int {
		temp = c[len(c)-1]
		_, _ = io.WriteString(stdout, retroTestSection)
		return 0
	}
	if code, err := Run(in); err != nil || code != 0 || !strings.HasSuffix(w.out.String(), retroTestSection) {
		t.Errorf("Run = %d, %v, stdout %q; want 0, nil and the section's line last", code, err, w.out.String())
	}

	in, _, _ = retroScene(t)
	in.Args = []string{"--since", retroTestTag, "--memory", "/m"}
	in.Sections = func([]string, io.Writer) int { panic("a section past Run's recover") }
	func() {
		defer func() { _ = recover() }()
		_, _ = Run(in)
	}()
	if left := retroTempLeft(t, in.TempDir); len(left) != 0 {
		t.Errorf("a panic in the sections left %q in the temp folder", left)
	}

	in, out, _ := retroScene(t)
	in.Args = []string{"--since", retroTestTag, "--memory", "/m"}
	in.TempDir = filepath.Join(in.TempDir, "gone")
	ran := false
	in.Sections = func([]string, io.Writer) int { ran = true; return 0 }
	if _, err := Run(in); !errors.Is(err, ErrNoTemp) || ran {
		t.Errorf("Run with no temp folder = %v, sections ran %v; want ErrNoTemp and no sections", err, ran)
	}
	if !strings.HasPrefix(out.String(), "retro since ") {
		t.Errorf("the head lines come before the temp file, as in the bash: stdout = %q", out.String())
	}
}

// If a stop before the sections (a bad flag, a missing tag) still prints the head or runs the
// sections, or says it in other words than retro_report did, this goes red.
func TestRetroRunStops(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--until"}, Usage},
		{[]string{"--since", "v9.9.9", "--memory", "/m"}, "retro: no tag v9.9.9 in "},
		{[]string{"--memory", "/m"}, "retro: origin/HEAD is not set in "},
	} {
		in, out, _ := retroScene(t)
		in.Args = c.args
		ran := false
		in.Sections = func([]string, io.Writer) int { ran = true; return 0 }
		_, err := Run(in)
		if err == nil || !strings.HasPrefix(err.Error(), c.want) || ran || out.Len() != 0 {
			t.Errorf("Run(%q) = %v, sections ran %v, stdout %q; want an error starting %q, no sections and no stdout",
				c.args, err, ran, out.String(), c.want)
		}
		if left := retroTempLeft(t, in.TempDir); len(left) != 0 {
			t.Errorf("Run(%q) left %q in the temp folder", c.args, left)
		}
	}
}
