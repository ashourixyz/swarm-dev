package initproject

// What init writes into a project runs there as bash and make: these tests run the written CI gate, CI
// step and pre-commit hook as GitHub and git do. TestRepo holds each file's bytes.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
)

// The Makefiles a case puts in the project, by what make check does there.
const (
	writtenNoCheck   = "build:\n\t@true\n"
	writtenCheckOK   = "check:\n\t@echo checked\n"
	writtenCheckFail = "check:\n\t@echo checked; false\n"
)

// writtenProject is a fixture with init run over it, its board at p/dir. The variables of a make this
// test runs under are dropped, as they would add make[1] lines to what the scripts print.
func writtenProject(t *testing.T, dir string) repoFx {
	t.Helper()
	f := repoBuild(t, repoCase{})
	for _, k := range []string{"MAKEFLAGS", "MAKELEVEL", "MFLAGS"} {
		t.Setenv(k, "")
		repoOK(t, os.Unsetenv(k))
	}
	repoOK(t, projectOn(f, dir, &bytes.Buffer{}).Run())
	return f
}

// writtenRun runs name with args in dir, env added, and gives its stdout and stderr together and its exit.
func writtenRun(t *testing.T, dir string, env []string, name string, args ...string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), repoTestBash)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() < 0 {
		t.Fatalf("%s %q: %v: %s", name, args, err, out)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

// If the gate init writes lets a path past that is not one of the board's own files, CI skips the checks
// on a code change; if it stops one that is, every board change waits on them; and with no base to diff
// against it must run them. Each case is a PR that changes the paths, and goes red on the wrong verdict.
func TestWrittenGate(t *testing.T) {
	type gateCase struct {
		base  string // BASE_SHA, or the commit before the PR's when empty
		paths []string
		want  string
	}
	for board, cases := range map[string][]gateCase{
		"docs": {
			{paths: []string{"docs/stories/a.md"}, want: "true"},
			{paths: []string{"docs/guide.md"}, want: "false"},
			{base: strings.Repeat("0", 40), paths: []string{"docs/stories/b.md"}, want: "false"},
			{paths: []string{"docs/retros/v1.0.0.md"}, want: "true"},
			{paths: []string{"docs/retros/x.sh"}, want: "false"},
			{paths: []string{"docs/retros/v1.0.0.md", "bin/x"}, want: "false"},
		},
		".": {
			{paths: []string{"stories/a.md"}, want: "true"},
			{paths: []string{"src/main.go"}, want: "false"},
			{paths: []string{"retros/v1.0.0.md"}, want: "true"},
		},
	} {
		t.Run("board_dir "+board, func(t *testing.T) {
			f := writtenProject(t, board)
			f.git(t, "add", "-A")
			f.git(t, "commit", "-qm", "init", "--no-verify")
			for i, c := range cases {
				base := c.base
				if base == "" {
					base = strings.TrimSpace(f.git(t, "rev-parse", "HEAD"))
				}
				for _, p := range c.paths {
					repoWriteFile(t, f.root+"/p/"+p, strings.Repeat("x\n", i+1)) // new bytes in each case, so each changes it
				}
				f.git(t, "add", "-A")
				f.git(t, "commit", "-qm", "pr", "--no-verify")
				output := f.root + "/github-output"
				repoWriteFile(t, output, "")
				said, code := writtenRun(t, f.root+"/p", []string{"BASE_SHA=" + base, "GITHUB_OUTPUT=" + output}, "bash", repoGatePath)
				if got := repoRead(t, output); code != 0 || got != "board_only="+c.want+"\n" {
					t.Errorf("a PR of %q on base %.7s: the gate exits %d and gives CI %q, want 0 and board_only=%s; it said %q", c.paths, base, code, got, c.want, said)
				}
			}
		})
	}
}

// If init, for a board at the project's root, left the board's files out of the line that says what to
// commit, or named the user's own files there, CI would run without them or the user would commit work of
// theirs: this goes red. TestRepo holds the line for a board in a folder.
func TestWrittenCommitLineAtTheRoot(t *testing.T) {
	f := repoBuild(t, repoCase{})
	repoWriteFile(t, f.root+"/p/notes.txt", "mine\n")
	var out bytes.Buffer
	repoOK(t, projectOn(f, ".", &out).Run())
	want := "\nCommit what init wrote, so CI runs and the config travels with the repo: .gitignore .claude/swarm/config " +
		repoCIPath + " " + repoGatePath + " " + strings.Join(repoTemplates(t, f.home), " ") + "\n"
	if !strings.Contains(out.String(), want) {
		t.Errorf("init's output has no line %q:\n%s", want, out.String())
	}
}

// If the make check step of the ci.yml init writes passes with no check target, CI is green having
// checked nothing; if it does not run the target, the same. Either way this goes red.
func TestWrittenCIMakeCheck(t *testing.T) {
	f := writtenProject(t, "docs")
	_, step, _ := strings.Cut(repoRead(t, f.root+"/p/"+repoCIPath), "      - name: make check\n")
	_, script, found := strings.Cut(step, "        run: |\n")
	if !found {
		t.Fatalf("%s has no make check step with a run: block", repoCIPath)
	}
	repoWriteFile(t, f.root+"/step.sh", strings.ReplaceAll("\n"+script, "\n          ", "\n"))
	for _, c := range []struct {
		makefile, want string
		code           int
	}{
		{writtenNoCheck, "::error::make has no check target; add one to the Makefile for CI to run\n", 1},
		{writtenCheckOK, "checked\n", 0},
	} {
		repoWriteFile(t, f.root+"/p/Makefile", c.makefile)
		if out, code := writtenRun(t, f.root+"/p", nil, "bash", f.root+"/step.sh"); out != c.want || code != c.code {
			t.Errorf("with the Makefile %q the step says %q and exits %d, want %q and %d", c.makefile, out, code, c.want, c.code)
		}
	}
}

// If the pre-commit hook init writes stops running make check on a code change, or lets one past a failing
// check, or runs it on a commit of the board's own files, or refuses a project with no check target, this
// goes red. Each case is a commit of one path, through git and the hook.
func TestWrittenHook(t *testing.T) {
	const checked = "checked"
	f := writtenProject(t, "docs")
	for _, c := range []struct {
		name, makefile, path string
		commits              bool
		says                 string // what the hook prints, or "" when it prints nothing
	}{
		{"a board-only commit skips the check", writtenCheckFail, "docs/stories/s.md", true, ""},
		{"a retro is the board's own", writtenCheckFail, "docs/retros/v1.0.0.md", true, ""},
		{"a script beside the retros is not", writtenCheckFail, "docs/retros/x.sh", false, checked},
		{"a failing check refuses the commit", writtenCheckFail, "code.txt", false, checked},
		{"a passing check lets it through", writtenCheckOK, "code.txt", true, checked},
		{"with no check target it warns", writtenNoCheck, "more.txt", true,
			"pre-commit: make has no check target, so nothing was checked; add one to the Makefile"},
	} {
		repoWriteFile(t, f.root+"/p/Makefile", c.makefile)
		repoWriteFile(t, f.root+"/p/"+c.path, "x\n")
		f.git(t, "add", "--", c.path)
		out, code := writtenRun(t, f.root+"/p", nil, "git", "commit", "-qm", c.name)
		said := strings.Contains("\n"+out, "\n"+c.says+"\n")
		if c.says == "" {
			said = out == ""
		}
		if (code == 0) != c.commits || !said {
			t.Errorf("%s: git commit exits %d and prints %q; want committed %v and the line %q", c.name, code, out, c.commits, c.says)
		}
		f.git(t, "reset", "-q") // a refused commit leaves its path staged
	}
}

// If init wrote the current template into an unedited older Board.base in place, a file hard-linked to it
// elsewhere would change too; if it took Board.base.tmp for its scratch file, the user's would be lost;
// and if it kept a scratch file's mode, the board's file would differ from a copied one's under the
// user's umask. This goes red on each.
func TestWrittenBoardBaseIsANewFile(t *testing.T) {
	c := boardStart(t, "hard-link")
	const board = "p/board/"
	template := c.path("home/templates/docs/" + boardBaseName)
	repoOK(t, os.Chmod(template, 0o666))
	past := repoRead(t, boardPast)
	repoWriteFile(t, c.path("linked.base"), past)
	repoWriteFile(t, c.path(board+"Board.base.tmp"), "mine\n")
	repoOK(t, os.Link(c.path("linked.base"), c.path(board+boardBaseName)))

	umask := syscall.Umask(0o002) // the process's own: no test of this package runs in parallel
	defer syscall.Umask(umask)
	b := Board{Store: store.Files{}, Templates: c.path("home/templates/docs"), Project: c.path("p"), Dir: c.path("p/board"), Quote: agentenv.Quote}
	lines, err := b.Copy([]string{boardBaseName})
	repoOK(t, err)
	if want := []string{"updated board/Board.base (an older template nobody edited, now the current one)"}; !slices.Equal(lines, want) {
		t.Errorf("init said %q, want %q", lines, want)
	}
	for path, want := range map[string]string{board + boardBaseName: repoRead(t, template), "linked.base": past, board + "Board.base.tmp": "mine\n"} {
		if got := repoRead(t, c.path(path)); got != want {
			t.Errorf("%s holds %.60q..., want %.60q...", path, got, want)
		}
	}
	info, err := os.Stat(c.path(board + boardBaseName))
	repoOK(t, err)
	if info.Mode().Perm() != 0o664 {
		t.Errorf("under umask 002 the new Board.base of a 0666 template has mode %o, want 664", info.Mode().Perm())
	}
}
