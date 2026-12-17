package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// readerReleaseGrantGhMode names the stub gh's answer to kept's PR list: merged (at the commit
// readerReleaseGrantGhOID names), none, or anything else for a gh that fails.
const (
	readerReleaseGrantGhMode = "READER_RELEASE_GRANT_GH"
	readerReleaseGrantGhOID  = "READER_RELEASE_GRANT_OID"
)

// readerReleaseGrantStub is the stub gh: it answers only kept's PR list, as readerReleaseGrantGhMode says.
const readerReleaseGrantStub = `#!/bin/sh
[ "$1 $2 $6" = "pr list story/kept" ] || exit 1
case "$` + readerReleaseGrantGhMode + `" in
  merged) printf '[{"mergeCommit":{"oid":"%s"}}]\n' "$` + readerReleaseGrantGhOID + `" ;;
  none) printf '[]\n' ;;
  *) exit 1 ;;
esac
`

// readerReleaseGrantNo ends a story's refusal.
const readerReleaseGrantNo = ", is under no agreed HLD that grants release\n"

// readerReleaseGrantGit runs git -C dir with args, under no config but the test's own, and gives its
// stdout trimmed.
func readerReleaseGrantGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t",
		"-c", "commit.gpgsign=false"}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

// readerReleaseGrantCommit writes files (path from the root, then text; "" deletes it), commits them
// all and gives the commit.
func readerReleaseGrantCommit(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	for p, text := range files {
		f := filepath.Join(dir, p)
		if text == "" {
			if err := os.Remove(f); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	readerReleaseGrantGit(t, dir, "add", "-A")
	readerReleaseGrantGit(t, dir, "commit", "-q", "--no-verify", "-m", "c")
	return readerReleaseGrantGit(t, dir, "rev-parse", "HEAD")
}

// readerReleaseGrantRepo is a project with its board in docs/: tag, the tag's commit; then one
// commit landing story s1 under ship (an agreed HLD granting release), s2 under bad (an agreed HLD
// whose grants: is a block list) and kept (active, under no HLD); then shipped, deleting s1; then
// broke, deleting s2. kept is done in .swarm/board-state alone, and the checkout's docs/ is gone, so
// only git at a commit holds the board. The stub gh is first on PATH, and TMPDIR a folder of its own,
// which it gives too.
func readerReleaseGrantRepo(t *testing.T) (proj, tag, shipped, broke, tmp string) {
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
	proj, tmp = filepath.Join(root, "proj"), filepath.Join(root, "tmp")
	bin := filepath.Join(root, "bin")
	for _, d := range []string{proj, tmp, bin, filepath.Join(proj, ".swarm", "board-state", "stories")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	readerReleaseGrantGit(t, proj, "init", "-q", "--template=")
	tag = readerReleaseGrantCommit(t, proj, map[string]string{"docs/stories/README.md": "# Stories\n"})
	readerReleaseGrantCommit(t, proj, map[string]string{
		"docs/hld/ship.md":     "---\nstatus: agreed\ngrants: [merge, release]\n---\n",
		"docs/epics/ship.md":   "---\nhld: ship\n---\n",
		"docs/stories/s1.md":   "---\nepic: ship\n---\n",
		"docs/hld/bad.md":      "---\nstatus: agreed\ngrants:\n  - release\n---\n",
		"docs/epics/bad.md":    "---\nhld: bad\n---\n",
		"docs/stories/s2.md":   "---\nepic: bad\n---\n",
		"docs/stories/kept.md": "---\nstatus: active\nepic: none-such\n---\n",
	})
	shipped = readerReleaseGrantCommit(t, proj, map[string]string{"docs/stories/s1.md": ""})
	broke = readerReleaseGrantCommit(t, proj, map[string]string{"docs/stories/s2.md": ""})
	if err := os.RemoveAll(filepath.Join(proj, "docs")); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(proj, ".swarm", "board-state", "stories", "kept")
	if err := os.WriteFile(state, []byte("status: done\nstatus@base: active\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(readerReleaseGrantStub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TMPDIR", tmp)
	return proj, tag, shipped, broke, tmp
}

// readerReleaseGrantRun runs `_reader release-grant` with args through the binary's table, as main
// does, in proj's frame with its board in docs/, and gives the exit code, stdout and stderr.
func readerReleaseGrantRun(proj string, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: proj, board: filepath.Join(proj, "docs"), boardRel: "docs/", boardInRepo: true}}
	return run(entries, append([]string{"_reader", readerReleaseGrant}, args...), c), out.String(), errs.String()
}

// The form hands Grant its arguments in order and wires its three reads. kept's done comes from its
// board-state file, which applies only when the status read's board is the view's copy of origin's;
// s1's HLD from the view's epics and hld folders, as the checkout has no docs/; and bad's grants:,
// which dies, refuses naming it, with die's line on stderr. If the status read took the frame's board,
// the first two rows print nothing; if ItemHLD read the frame's folders, s1 has no HLD and the third
// row is refused; if Grants passed a grants: that dies, or kept its line off stderr, the fourth row
// goes red; if the arguments were out of order, the lines name the wrong base or version. Every row
// exits 0, and leaves TMPDIR empty, as the view is removed.
func TestReaderReleaseGrantForm(t *testing.T) {
	proj, tag, shipped, broke, tmp := readerReleaseGrantRepo(t)
	t.Setenv(readerReleaseGrantGhOID, shipped)
	for _, tc := range []struct {
		name, checked, gh, want, stderr string
	}{
		{"kept merged per gh", shipped, "merged", "story kept, done on the board since v1.2.0" + readerReleaseGrantNo, ""},
		{"gh fails on kept", shipped, "fails",
			"story kept, done on the board (gh cannot list its PRs, so it may have merged since v1.2.0)" + readerReleaseGrantNo, ""},
		{"kept not merged, s1 granted", shipped, "none", "", ""},
		{"s2 under an HLD whose grants: dies", broke, "none",
			"the grants: of hld/bad.md, over story s2, cannot be read\n", "/origin/hld/bad.md:3: "},
		{"no story since the tag", tag, "none", "no story was merged into main since v1.2.0, so no HLD covers it\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(readerReleaseGrantGhMode, tc.gh)
			code, out, errs := readerReleaseGrantRun(proj, "", "-", "30", "o/r", "main", "1.2.0", tag, tc.checked, "--", ":(exclude)docs/")
			if code != 0 || out != tc.want {
				t.Errorf("exit %d, stdout %q; want exit 0 and %q", code, out, tc.want)
			}
			if tc.stderr == "" && errs != "" || tc.stderr != "" && !(strings.HasPrefix(errs, "swarm: ") && strings.Contains(errs, tc.stderr)) {
				t.Errorf("stderr %q; want %q", errs, map[bool]string{true: "nothing", false: "a swarm: line holding " + tc.stderr}[tc.stderr == ""])
			}
			if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
				t.Errorf("TMPDIR holds %v (%v); want nothing, as the view is removed", left, err)
			}
		})
	}
}

// If the form ran on with arguments it cannot take, release_reader would print what it made of them
// as the grant's answer. Each refusal exits exitUsage with nothing on stdout and its one line on
// stderr, so release_reader adds its failed: line and release_check refuses the release.
func TestReaderReleaseGrantRefuses(t *testing.T) {
	proj := t.TempDir()
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"four arguments", []string{"", "-", "30", "o/r", "main", "1.2.0", "abc", "--"}},
		{"six arguments", []string{"", "-", "30", "o/r", "main", "1.2.0", "abc", "def", "x", "--"}},
		{"no --", []string{"", "-", "30", "o/r", "main", "1.2.0", "abc", "def"}},
		{"a deadline that does not read", []string{"", "soon", "30", "o/r", "main", "1.2.0", "abc", "def", "--"}},
	} {
		code, out, errs := readerReleaseGrantRun(proj, tc.args...)
		if prefix := "swarm: _reader " + readerReleaseGrant; code != exitUsage || out != "" || !strings.HasPrefix(errs, prefix) || strings.Count(errs, "\n") != 1 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit %d, no stdout and one line starting %q", tc.name, code, out, errs, exitUsage, prefix)
		}
	}
}
