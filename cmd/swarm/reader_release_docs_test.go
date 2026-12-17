package main

import (
	"bytes"
	"context"
	"errors"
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

// readerReleaseDocsTimeout bounds each bash run of the wrappers.
const readerReleaseDocsTimeout = 2 * time.Minute

// readerReleaseDocsForms is the Docs: none forms every docs refusal ends with, as bash's
// DOCS_NONE_FORMS gave them.
const readerReleaseDocsForms = "a line 'Docs: none — ' and why no doc changes (a '- ' or '* ' bullet before it, or - or -- for the dash, also do; not in a ``` block or a > quote)"

// readerReleaseDocsBoardPaths is board_paths' lines for a board in docs/.
const readerReleaseDocsBoardPaths = "docs/stories/\ndocs/epics/\ndocs/hld/\ndocs/Board.base\ndocs/.obsidian/\ndocs/retros/*.md"

// readerReleaseDocsRefusal is the refusal, past --release:, for bin/x alone changed since v1.2.0.
const readerReleaseDocsRefusal = "bin/x changed since v1.2.0 but README.md, AGENTS.md and docs/ did not: land a docs PR first, or give the PR body " + readerReleaseDocsForms

// readerReleaseDocsFx is a project whose origin, a bare repo beside it, has main and the tags: v1.2.0
// at init, then one commit that changes bin/x, cmd/x/main.go and docs/stories/z.md (a board path),
// tagged v1.2.5. home is a plugin root whose plugin.json names acme/widgets.
type readerReleaseDocsFx struct {
	proj, home, init, head string
}

// readerReleaseDocsGit runs git -C dir with args, failing the test when it fails, and gives its stdout
// with the trailing newline off.
func readerReleaseDocsGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: readerNonfixTestBound, Args: args})
	if err != nil || got.TimedOut || got.Code != 0 {
		t.Fatalf("git %q: %v, exit %d: %s", args, err, got.Code, got.Stderr)
	}
	return strings.TrimRight(got.Stdout, "\n")
}

// readerReleaseDocsProject makes the fixture; git reads no config of the user's.
func readerReleaseDocsProject(t *testing.T) readerReleaseDocsFx {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
	} {
		t.Setenv(k, v)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fx := readerReleaseDocsFx{proj: filepath.Join(root, "proj"), home: readerHome(t, `{"repository": "https://github.com/acme/widgets"}`)}
	origin := filepath.Join(root, "origin.git")
	readerReleaseDocsGit(t, root, "init", "-q", "--bare", "--template=", "-b", "main", origin)
	write := func(name string) {
		t.Helper()
		path := filepath.Join(fx.proj, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("README.md")
	readerReleaseDocsGit(t, fx.proj, "init", "-q", "--template=", "-b", "main")
	readerReleaseDocsGit(t, fx.proj, "remote", "add", "origin", origin)
	readerReleaseDocsGit(t, fx.proj, "add", "-A")
	readerReleaseDocsGit(t, fx.proj, "commit", "-q", "-m", "init")
	readerReleaseDocsGit(t, fx.proj, "tag", "v1.2.0")
	for _, f := range []string{"bin/x", "cmd/x/main.go", "docs/stories/z.md"} {
		write(f)
	}
	readerReleaseDocsGit(t, fx.proj, "add", "-A")
	readerReleaseDocsGit(t, fx.proj, "commit", "-q", "-m", "change")
	readerReleaseDocsGit(t, fx.proj, "tag", "v1.2.5")
	readerReleaseDocsGit(t, fx.proj, "push", "-q", "origin", "main", "v1.2.0", "v1.2.5")
	fx.init = readerReleaseDocsGit(t, fx.proj, "rev-parse", "v1.2.0^{commit}")
	fx.head = readerReleaseDocsGit(t, fx.proj, "rev-parse", "HEAD")
	return fx
}

// readerReleaseDocsRun runs `_reader <form> "" - 0 <args> --` in fx's frame, its board in docs/,
// with stdin, and the board's paths set to *paths (unset when nil). It gives the exit code, stdout and
// stderr.
func readerReleaseDocsRun(fx readerReleaseDocsFx, paths *string, stdin, form string, args ...string) (int, string, string) {
	var out, errs strings.Builder
	env := map[string]string{}
	if paths != nil {
		env[frameEnvBoardPaths] = *paths
	}
	argv := slices.Concat([]string{form, "", "-", "0"}, args, []string{"--", ":(exclude)docs/"})
	c := &call{
		args: argv, stdin: strings.NewReader(stdin), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{home: fx.home, project: fx.proj, board: filepath.Join(fx.proj, "docs"), boardRel: "docs/", boardInRepo: true, env: env},
	}
	return reader(c), out.String(), errs.String()
}

// Each row is what bash's release_docs gave on the same project, body and tag, recorded before the
// port deleted it: a refusal as one `failed: ` line, its --release: off, and exit 1; a pass as
// nothing and exit 0. If the form dropped the body on stdin, kept --release: on its line, ignored a
// tag it was given, read the board's paths from anywhere but the frame, or counted the Go tree in a
// foreign repo, a row goes red.
func TestReaderReleaseDocs(t *testing.T) {
	fx := readerReleaseDocsProject(t)
	board, outside := readerReleaseDocsBoardPaths, ""
	for _, tc := range []struct {
		name, repo, version, tag, body string
		paths                          *string
		code                           int
		out                            string
	}{
		{"code and no doc, a foreign repo: bin/x alone", "o/r", "1.2.0", "", "", &board, 1, "failed: " + readerReleaseDocsRefusal + "\n"},
		{"the same, the tag given", "o/r", "1.2.0", fx.init, "", &board, 1, "failed: " + readerReleaseDocsRefusal + "\n"},
		{"the plugin's own repo: the Go tree too", "Acme/Widgets", "1.2.0", "", "", &board, 1,
			"failed: bin/x, cmd/x/main.go changed since v1.2.0 but README.md, AGENTS.md and docs/ did not: land a docs PR first, or give the PR body " + readerReleaseDocsForms + "\n"},
		{"a Docs: none line, with the LF a here-string adds", "o/r", "1.2.0", "", "Summary\n\nDocs: none — only the scripts changed\n", &board, 0, ""},
		{"a Docs: none line in a fence", "o/r", "1.2.0", "", "```\nDocs: none — only the scripts changed\n```\n", &board, 1, "failed: " + readerReleaseDocsRefusal + "\n"},
		{"the tag given is the base: nothing changed", "o/r", "1.2.0", fx.head, "", &board, 0, ""},
		{"a board outside the repo: docs/stories/z.md is a doc", "o/r", "1.2.0", "", "", &outside, 0, ""},
		{"no such tag on origin", "o/r", "9.9.9", "", "", &board, 1,
			"failed: no v9.9.9 tag on origin to compare against: tag main's last release v9.9.9, or give the PR body " + readerReleaseDocsForms + "\n"},
	} {
		code, out, errs := readerReleaseDocsRun(fx, tc.paths, tc.body, readerReleaseDocsForm, tc.repo, "main", tc.version, tc.tag, fx.head)
		if code != tc.code || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, nothing", tc.name, code, out, errs, tc.code, tc.out)
		}
	}
}

// Each row is what bash's release_tag gave on the same project, recorded before the port deleted it:
// the tag's commit on a pass, else its why with the hint, which release_tag prints past `failed: `.
func TestReaderReleaseDocsTag(t *testing.T) {
	fx := readerReleaseDocsProject(t)
	for _, tc := range []struct {
		name, version, hint, commit string
		code                        int
		out                         string
	}{
		{"origin's v1.2.0 on main", "1.2.0", "", fx.head, 0, fx.init + "\n"},
		{"no such tag on origin", "9.9.9", ", or not", fx.head, 1, "failed: no v9.9.9 tag on origin to compare against: tag main's last release v9.9.9, or not\n"},
		{"the tag past the base", "1.2.5", ", or not", fx.init, 1, "failed: the tag v1.2.5 is not on origin/main, so the changes since it are unknown: retag v1.2.5 on main, or not\n"},
	} {
		code, out, errs := readerReleaseDocsRun(fx, nil, "", readerReleaseDocsTag, "main", tc.version, tc.hint, tc.commit)
		if code != tc.code || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, nothing", tc.name, code, out, errs, tc.code, tc.out)
		}
	}
}

// Another number of arguments, or release-docs in a frame with no board paths, stops with exitUsage,
// one line on stderr and nothing on stdout, which release_reader --failed-line turns into a refusal.
func TestReaderReleaseDocsRefuses(t *testing.T) {
	fx := readerReleaseDocsProject(t)
	board := readerReleaseDocsBoardPaths
	for _, tc := range []struct {
		name  string
		paths *string
		form  string
		args  []string
	}{
		{"release-docs with four arguments", &board, readerReleaseDocsForm, []string{"o/r", "main", "1.2.0", fx.head}},
		{"release-docs with no board paths in the frame", nil, readerReleaseDocsForm, []string{"o/r", "main", "1.2.0", "", fx.head}},
		{"release-tag with three arguments", nil, readerReleaseDocsTag, []string{"main", "1.2.0", fx.head}},
	} {
		code, out, errs := readerReleaseDocsRun(fx, tc.paths, "", tc.form, tc.args...)
		if code != exitUsage || out != "" || strings.Count(errs, "\n") != 1 {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, one line", tc.name, code, out, errs, exitUsage)
		}
	}
}

// readerReleaseDocsScript sources bin/lib as swarm.sh does and runs one wrapper: `docs <body>` runs
// release_docs for o/r, then prints merged; `tag <version>` runs release_tag and prints its exit code
// and its line. merge_fail prints `merge: <line>` on stderr and exits 1, as its die does.
const readerReleaseDocsScript = `PROJECT_DIR="$1"; SWARM_HOME="$2"; BOARD="$1/docs"; AGENT_NAME_MAX=32; REPORT_SECONDS=0
source "$2/bin/lib/agents.sh"
source "$2/bin/lib/board.sh"
source "$2/bin/lib/merge.sh"
source "$2/bin/lib/binary.sh"
die() { echo "$*" >&2; exit 1; }
merge_fail() { echo "merge: $1" >&2; exit 1; }
board_rel() { echo docs/; }
RELEASE_BASE="$3"
DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""; BOARD_IN_REPO=1
case "$4" in
  docs) release_docs o/r "$5" main 1.2.0 ""; echo merged ;;
  tag) out="$(release_tag main "$5" ", or not")"; echo "$? ${out}" ;;
esac
`

// readerReleaseDocsBash runs readerReleaseDocsScript in fx's project with SWARMDEV_BIN set to bin,
// the pane's SWARM_ and SWARMDEV_ settings dropped, and gives the exit code, stdout and stderr.
func readerReleaseDocsBash(t *testing.T, fx readerReleaseDocsFx, bin string, args ...string) (int, string, string) {
	t.Helper()
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "wrapper.sh")
	if err := os.WriteFile(script, []byte(readerReleaseDocsScript), 0o644); err != nil {
		t.Fatal(err)
	}
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "SWARM_") || strings.HasPrefix(kv, "SWARMDEV_")
	})
	ctx, cancel := context.WithTimeout(context.Background(), readerReleaseDocsTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{script, fx.proj, checkout, fx.head}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = fx.proj, append(env, "SWARMDEV_BIN="+bin), &stdout, &stderr
	err = cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), stdout.String(), stderr.String()
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0, stdout.String(), stderr.String()
}

// The wrappers' contract, through bash's binary_run and release_reader --failed-line: the binary
// itself (this test binary run as the command), one that crashes (a Go panic's exit 2, nothing on
// stdout) and one that is missing. release_docs refuses with the form's line, or with the line
// release_reader adds for a binary that failed, and never reaches the merge; release_tag gives the
// tag's commit, or its why and exit 1. If release_docs passed on a binary that failed, or lost the
// --release: prefix, or release_tag kept `failed: ` or exited 0 on one, a row goes red.
func TestReaderReleaseDocsWrappers(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	fx := readerReleaseDocsProject(t)
	self, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	stubs := t.TempDir()
	real, crash := filepath.Join(stubs, "swarm"), filepath.Join(stubs, "crash")
	writeExecutable(t, real, "#!/bin/sh\n"+runMainEnv+"=1 exec '"+self+"' \"$@\"\n")
	writeExecutable(t, crash, "#!/bin/sh\necho 'panic: runtime error' >&2\nexit 2\n")
	missing := filepath.Join(stubs, "no-such-binary")
	for _, tc := range []struct {
		name, bin, refusal string
	}{
		{"the binary refuses", real, "merge: --release: " + readerReleaseDocsRefusal},
		{"a binary that crashes", crash, "merge: --release: the swarm binary exited 2"},
		{"a missing binary", missing, "merge: --release: the swarm binary exited 1"},
	} {
		code, out, errs := readerReleaseDocsBash(t, fx, tc.bin, "docs", "")
		if code != 1 || out != "" || !slices.Contains(strings.Split(errs, "\n"), tc.refusal) {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 1, no merged line, the line %q", tc.name, code, out, errs, tc.refusal)
		}
	}
	if code, out, errs := readerReleaseDocsBash(t, fx, real, "docs", "Docs: none — only the scripts changed"); code != 0 || out != "merged\n" {
		t.Errorf("a Docs: none line: code %d, stdout %q, stderr %q; want 0 and merged", code, out, errs)
	}
	for _, tc := range []struct {
		name, bin, version, out string
	}{
		{"the binary finds the tag", real, "1.2.0", "0 " + fx.init + "\n"},
		{"the binary finds no tag", real, "9.9.9", "1 no v9.9.9 tag on origin to compare against: tag main's last release v9.9.9, or not\n"},
		{"a binary that crashes", crash, "1.2.0", "1 the swarm binary exited 2\n"},
		{"a missing binary", missing, "1.2.0", "1 the swarm binary exited 1\n"},
	} {
		code, out, errs := readerReleaseDocsBash(t, fx, tc.bin, "tag", tc.version)
		if code != 0 || out != tc.out {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q", tc.name, code, out, errs, tc.out)
		}
	}
}
