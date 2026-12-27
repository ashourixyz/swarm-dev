package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

const boardPRTestURL = "https://github.com/o/r/pull/9"

// boardPRFx is a project cloned from a bare origin, its board at the repo's root, and env, the frame and
// the git config every run of the entry gets.
type boardPRFx struct {
	root, proj, die string
	env             []string
}

// boardPRSetup makes the fixture: commit_trailers names one trailer, the project's brief another, and a
// gh on PATH answers pr list with root/prs (none without it) and pr create with the URL.
func boardPRSetup(t *testing.T) boardPRFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := boardPRFx{root: root, proj: filepath.Join(root, "proj"), die: filepath.Join(root, "die")}
	cfg := filepath.Join(root, "gitconfig")
	pullBoardWrite(t, cfg, "[user]\n\tname = t\n\temail = t@t\n[init]\n\tdefaultBranch = main\n[commit]\n\tgpgsign = false\n")
	for name, value := range map[string]string{"GIT_CONFIG_GLOBAL": cfg, "GIT_CONFIG_NOSYSTEM": "1", boardPRNetVar: "", boardPRLocalVar: ""} {
		t.Setenv(name, value)
	}
	refsGit(t, root, "init", "-q", "--bare", "origin.git")
	refsGit(t, root, "clone", "-q", "origin.git", "proj")
	pullBoardWrite(t, filepath.Join(f.proj, "stories", "a.md"), "a\n")
	refsGit(t, f.proj, "add", "-A")
	refsGit(t, f.proj, "commit", "-q", "-m", "board")
	refsGit(t, f.proj, "push", "-q", "-u", "origin", "main")
	pullBoardWrite(t, filepath.Join(root, "brief.md"), "End with `B-By: b <b@x>`.\n")
	pullBoardWrite(t, filepath.Join(root, "body.md"), "The edit.\n")
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(bin, "gh"), `#!/bin/sh
case "$1 $2" in
  "pr list") cat '`+root+`/prs' 2>/dev/null || echo '[]' ;;
  "pr create") echo `+boardPRTestURL+` ;;
  *) exit 1 ;;
esac
`)
	f.env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		envProject + "=" + f.proj, envBoard + "=" + f.proj, envBoardRel + "=", envBoardInRepo + "=1", envDieFile + "=" + f.die,
		frameEnvBoardPaths + "=stories/\nepics/", frameEnvProjectBrief + "=" + filepath.Join(root, "brief.md"),
		envCfgPrefix + briefTrailersKey + "=A-By: a <a@x>"}
	return f
}

// boardPRWant runs the binary's board-pr with args and fails the test unless it gives code, stdout,
// stderr and the die file's line ("gone" for none), each with the fixture's root written <root>.
func (f boardPRFx) boardPRWant(t *testing.T, code int, stdout, stderr, die string, args ...string) {
	t.Helper()
	if err := os.RemoveAll(f.die); err != nil {
		t.Fatal(err)
	}
	gotCode, out, errs := runMain(t, f.env, "", append([]string{"board-pr"}, args...)...)
	tag := func(s string) string { return strings.ReplaceAll(s, f.root, "<root>") }
	out, errs = tag(out), tag(errs)
	if gotDie := tag(pullBoardRead(t, f.die)); gotCode != code || out != stdout || errs != stderr || gotDie != die {
		t.Errorf("board-pr %q: exit %d, stdout %q, stderr %q, die file %q; want %d, %q, %q, %q",
			args, gotCode, out, errs, gotDie, code, stdout, stderr, die)
	}
}

// The three steps in turn on a board at the repo's root. If the entry handed over no board paths, no
// brief or no commit_trailers, printed a step's answer without its newline, or ran another step, a run
// here goes red.
func TestBoardPRSteps(t *testing.T) {
	f := boardPRSetup(t)
	wt := filepath.Join(f.root, "proj-wt", "_board-x")
	f.boardPRWant(t, 0, "<root>/proj-wt/_board-x\n", "", "gone", "start", "x")
	pullBoardWrite(t, filepath.Join(wt, "src.go"), "package src\n")
	outside := "board-pr: src.go is outside the board's paths (stories/, epics/)"
	f.boardPRWant(t, 1, "", "swarm: "+outside+"\n", outside+"\n", "open", "x", "An edit", filepath.Join(f.root, "body.md"))
	if err := os.Remove(filepath.Join(wt, "src.go")); err != nil {
		t.Fatal(err)
	}
	pullBoardWrite(t, filepath.Join(wt, "stories", "a.md"), "changed\n")
	f.boardPRWant(t, 0, boardPRTestURL+"\n", "board-pr: x is a story-scope edit PR: no codex-review\n", "gone",
		"open", "x", "An edit", filepath.Join(f.root, "body.md"))
	if got, want := refsGit(t, f.proj, "log", "-1", "--format=%B", "refs/remotes/origin/board/x"), "An edit\n\nA-By: a <a@x>\nB-By: b <b@x>"; got != want {
		t.Errorf("the commit's message is %q; want %q", got, want)
	}
	head := refsGit(t, f.proj, "rev-parse", "board/x")
	pullBoardWrite(t, filepath.Join(f.root, "prs"), `[{"state":"MERGED","headRefOid":"`+head+`"}]`)
	f.boardPRWant(t, 0, "removed <root>/proj-wt/_board-x and board/x\n", "", "gone", "done", "x")
}

// The step is checked before the name, and the name before open's arguments. A refusal exits 1 with its
// die line in the die file; a base read that fails, which bash ran bare, exits with no die line. If the
// entry took extra arguments for open, or wrote a die line for a bare stop, a row goes red.
func TestBoardPRRefusals(t *testing.T) {
	f := boardPRSetup(t)
	body := filepath.Join(f.root, "body.md")
	name := "board-pr: 'Bad' is not a name (a-z, 0-9 and -)"
	usage := `usage: swarm.sh board-pr start <name> | open <name> "<title>" <body-file> | done <name>`
	openUsage := `usage: swarm.sh board-pr open <name> "<title>" <body-file>`
	for _, tc := range []struct {
		want string
		args []string
	}{
		{usage, nil}, {usage, []string{"frob", "Bad"}},
		{name, []string{"start", "Bad"}}, {name, []string{"open", "Bad"}}, {name, []string{"done", "Bad"}},
		{openUsage, []string{"open", "x"}}, {openUsage, []string{"open", "x", "T"}}, {openUsage, []string{"open", "x", "", body}},
		{openUsage, []string{"open", "x", "T", body, "more"}},
	} {
		f.boardPRWant(t, 1, "", "swarm: "+tc.want+"\n", tc.want+"\n", tc.args...)
	}
	f.env = append(f.env, envCfgPrefix+baseBranchesKey+"=nope")
	f.boardPRWant(t, 1, "", "swarm: <root>/proj: origin has none of base_branches (nope)\n", "gone", "start", "x")
}

// An INT while open's push or done's gh runs ends that call at once, with whatever it started, and the
// binary exits 130. If the entry left git and gh on no stop, each in a group of its own the signal never
// reaches, the call would sleep on past the binary or hold it to its bound. The stub sends the INT to
// the binary, its parent.
func TestBoardPRStops(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	hang := `echo $$ > "$(dirname "$0")/hung"; kill -INT $PPID; exec sleep 60`
	for _, tc := range []struct{ name, git, gh, step, want string }{
		{"git", `case " $* " in *" push "*) ` + hang + ` ;; esac`, "echo '[]'", "open", "board-pr: cannot push board/x"},
		{"gh", "", hang, "done", "board-pr: gh cannot list the PRs on board/x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := boardPRSetup(t)
			bin := filepath.Join(f.root, "bin")
			f.boardPRWant(t, 0, "<root>/proj-wt/_board-x\n", "", "gone", "start", "x")
			pullBoardWrite(t, filepath.Join(f.root, "proj-wt", "_board-x", "stories", "a.md"), "changed\n")
			writeExecutable(t, filepath.Join(bin, "git"), "#!/bin/sh\n"+tc.git+"\nexec "+strconv.Quote(real)+" \"$@\"\n")
			writeExecutable(t, filepath.Join(bin, "gh"), "#!/bin/sh\n"+tc.gh+"\n")
			args := map[string][]string{"open": {"open", "x", "T", filepath.Join(f.root, "body.md")}, "done": {"done", "x"}}[tc.step]
			start := time.Now()
			f.boardPRWant(t, 128+int(syscall.SIGINT), "", "swarm: "+tc.want+"\n", tc.want+"\n", args...)
			if took := time.Since(start); took > 30*time.Second {
				t.Errorf("board-pr ended %v after its start; want it stopped at the INT", took)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(pullBoardRead(t, filepath.Join(bin, "hung"))))
			if err != nil {
				t.Fatalf("the hung call never ran: %v", err)
			}
			if err := syscall.Kill(pid, 0); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				t.Errorf("the hung %s, pid %d, outlived board-pr", tc.name, pid)
			}
		})
	}
}

// Each setting open reads reaches Deps under its own name, the bounds default and follow their variables,
// and a frame with a field missing is refused before any git runs. If the entry crossed the two bounds,
// or read a setting's other values as on, this goes red.
func TestBoardPRDeps(t *testing.T) {
	env := []string{envProject + "=/proj", envBoard + "=/proj/docs", envBoardRel + "=docs/", envBoardInRepo + "=1",
		frameEnvBoardPaths + "=docs/stories/", frameEnvProjectBrief + "=/proj/brief.md",
		envCfgPrefix + baseBranchesKey + "=dev main", envCfgPrefix + reposDirKey + "=/repos",
		envCfgPrefix + briefSignKey + "=true", envCfgPrefix + readerEpicguardLeadEpics + "=on"}
	build := func(env []string) *call { return &call{frame: readFrame(env), store: store.Files{}} }
	t.Setenv(boardPRNetVar, "")
	t.Setenv(boardPRLocalVar, "")
	d, err := boardPRDeps(build(env), context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if d.NetBound != time.Minute || d.LocalBound != 10*time.Minute {
		t.Errorf("the bounds are %v and %v; want 1m and 10m", d.NetBound, d.LocalBound)
	}
	if d.Project != "/proj" || !d.BoardInRepo || d.BoardRel != "docs/" || d.BaseBranches != "dev main" || d.ReposDir != "/repos" ||
		!d.SignCommits || !d.LeadEpics || d.Grants == nil {
		t.Errorf("Deps is %+v; want each field from the frame", d)
	}
	t.Setenv(boardPRNetVar, "7")
	t.Setenv(boardPRLocalVar, "9")
	off := append(env[:len(env)-2:len(env)-2], envCfgPrefix+briefSignKey+"=false", envCfgPrefix+readerEpicguardLeadEpics+"=off")
	if d, err = boardPRDeps(build(off), context.Background()); err != nil || d.NetBound != 7*time.Second || d.LocalBound != 9*time.Second ||
		d.SignCommits || d.LeadEpics {
		t.Errorf("Deps is %+v, %v; want bounds of 7s and 9s, and both settings off", d, err)
	}
	for _, field := range []string{frameEnvBoardPaths, frameEnvProjectBrief} {
		var less []string
		for _, kv := range env {
			if !strings.HasPrefix(kv, field+"=") {
				less = append(less, kv)
			}
		}
		if _, err := boardPRDeps(build(less), context.Background()); err == nil || !strings.HasPrefix(err.Error(), field+" is unset") {
			t.Errorf("a frame with no %s gives %v; want it refused by name", field, err)
		}
	}
}

// boardPRSupersededBy writes the lead file, in which sess-b superseded sess-a, and stubs of git, gh and
// ps that log each call before the real git, the fixture's gh, or ps's one row, sess-b's process. It
// gives f run as the session id with CLAUDE_PID pid, and the log's path.
func (f boardPRFx) boardPRSupersededBy(t *testing.T, id, pid string) (boardPRFx, string) {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	pullBoardWrite(t, filepath.Join(f.proj, ".swarm", "lead", "leads.tsv"), nextLeadTestRows)
	bin, calls := filepath.Join(f.root, "bin"), filepath.Join(f.root, "calls")
	if err := os.Rename(filepath.Join(bin, "gh"), filepath.Join(bin, "gh-fixture")); err != nil {
		t.Fatal(err)
	}
	for name, then := range map[string]string{
		"git": "exec " + strconv.Quote(real) + ` "$@"`,
		"gh":  "exec " + strconv.Quote(filepath.Join(bin, "gh-fixture")) + ` "$@"`,
		"ps":  "echo ' 4343 " + nextLeadTestStartB + "'",
	} {
		writeExecutable(t, filepath.Join(bin, name), "#!/bin/sh\necho \""+name+" $*\" >> "+strconv.Quote(calls)+"\n"+then+"\n")
	}
	f.env = append(f.env, "CLAUDE_CODE_SESSION_ID="+id, "CLAUDE_PID="+pid)
	return f, calls
}

// boardPRSupersededNone fails the test when a refused command called git or gh, or left a worktree.
func (f boardPRFx) boardPRSupersededNone(t *testing.T, calls string) {
	t.Helper()
	if got, err := os.ReadFile(calls); !os.IsNotExist(err) {
		t.Errorf("a superseded lead's command called %q (%v); want no git and no gh call", got, err)
	}
	if _, err := os.Stat(filepath.Join(f.root, "proj-wt")); !os.IsNotExist(err) {
		t.Errorf("a superseded lead's command left %s/proj-wt (%v); want no worktree", f.root, err)
	}
}

// boardPRSupersededNoPaths is f with no board paths in its frame, which boardPRDeps refuses: a check
// made after it would give that refusal in place of the superseded: line.
func (f boardPRFx) boardPRSupersededNoPaths() boardPRFx {
	f.env = slices.DeleteFunc(slices.Clone(f.env), func(kv string) bool { return strings.HasPrefix(kv, frameEnvBoardPaths+"=") })
	return f
}

// Each step in a superseded session refuses with the superseded: line, before the name, the frame, git
// or gh is looked at. If a step ran, or the check came after boardPRDeps, this goes red.
func TestBoardPRSuperseded(t *testing.T) {
	f, calls := boardPRSetup(t).boardPRSupersededBy(t, "sess-a", "999")
	for _, args := range [][]string{{"start", "x"}, {"open", "x", "T", filepath.Join(f.root, "body.md")}, {"done", "x"}, {"start", "Bad"}} {
		f.boardPRWant(t, 1, "", "swarm: "+nextLeadTestLine+"\n", nextLeadTestLine+"\n", args...)
	}
	f.boardPRSupersededNoPaths().boardPRWant(t, 1, "", "swarm: "+nextLeadTestLine+"\n", nextLeadTestLine+"\n", "start", "x")
	f.boardPRSupersededNone(t, calls)
}

// board-pr, finish and drop run as before for the lead's own process under its old id, an id the file
// does not mark, no id, and no lead file. A lead file that cannot be read warns once in each command,
// naming board-pr, and stops none. If any were refused, or finish or drop warned again as its board PR
// opened, a row goes red.
func TestBoardPRNotSuperseded(t *testing.T) {
	warning := "warning: board-pr does not check for a superseded session, as the lead file cannot be read: " +
		"<root>/proj/.swarm/lead/leads.tsv: line 1: pid \"bad\" is not a number\n"
	cases := []struct{ name, id, pid, rows, warn string }{
		{"the lead's own process", "sess-a", "4343", nextLeadTestRows, ""},
		{"an id not marked", "sess-c", "999", nextLeadTestRows, ""},
		{"no id", "", "999", nextLeadTestRows, ""},
		{"no lead file", "sess-a", "999", "", ""},
		{"an unreadable lead file", "sess-a", "999", "claim\tsess-a\tbad\t-\t2026-12-13T10:00:00Z\n", warning},
	}
	// One fixture serves every case: case n has the stories done<n> and esc<n> of its own.
	f := boardPRSetup(t)
	for n := range cases {
		pullBoardWrite(t, filepath.Join(f.proj, "stories", "done"+strconv.Itoa(n)+".md"), "done\n")
		pullBoardWrite(t, filepath.Join(f.proj, "stories", "esc"+strconv.Itoa(n)+".md"), dropTestEscalated)
	}
	refsGit(t, f.proj, "add", "-A")
	refsGit(t, f.proj, "commit", "-q", "-m", "stories")
	refsGit(t, f.proj, "push", "-q", "origin", "main")
	f, _ = f.boardPRSupersededBy(t, "", "")
	leads := filepath.Join(f.proj, ".swarm", "lead", "leads.tsv")
	landed := " in the board PR " + boardPRTestURL + "\nland it: swarm.sh merge --board " + boardPRTestURL + "\n"
	for n, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, x, done, esc := f, "x"+strconv.Itoa(n), "done"+strconv.Itoa(n), "esc"+strconv.Itoa(n)
			f.env = append(slices.Clone(f.env), "CLAUDE_CODE_SESSION_ID="+tc.id, "CLAUDE_PID="+tc.pid)
			if tc.rows != "" {
				pullBoardWrite(t, leads, tc.rows)
			} else if err := os.Remove(leads); err != nil {
				t.Fatal(err)
			}
			f.boardPRWant(t, 0, "<root>/proj-wt/_board-"+x+"\n", tc.warn, "gone", "start", x)
			f.finishWant(t, 0, "deleted: stories/"+done+".md"+landed, tc.warn+"board-pr: finish-"+done+" is a finish PR: no codex-review\n",
				"gone", "finish", done)
			f.finishWant(t, 0, "deleted: stories/"+esc+".md"+landed+"dropped: "+esc+"\n",
				tc.warn+"board-pr: drop-"+esc+" is a finish PR: no codex-review\n", "gone", "drop", esc, "why")
		})
	}
}
