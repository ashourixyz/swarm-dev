package main

// What eight deleted bash tests of the board's reads (status, next, reconcile, finish, unblock and where)
// held and no other Go test does: that each command uses the rule its package tests. The commands run as
// main() runs them, on moved_reports_test.go's helpers.

import (
	"bytes"
	"io"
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

// movedBoardReadsItem is an item file's text: its front matter lines, then body.
func movedBoardReadsItem(body string, lines ...string) string {
	return "---\n" + strings.Join(lines, "\n") + "\n---\n\n" + body
}

// movedBoardReadsWrite writes each of files, a path under dir to its text.
func movedBoardReadsWrite(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for path, text := range files {
		tellWrite(t, filepath.Join(dir, path), text)
	}
}

// movedBoardReadsFile is path's text, "none" when it is not there.
func movedBoardReadsFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "none"
	}
	tellMust(t, err)
	return string(b)
}

// If status handed its Stacked section no agent list, a child whose builder is gone would lose its
// `(no builder)`; if it called a builder gone outside herdr, where no list is read, that run would have it.
// If its idle check gave no line, or counted a story other than the index does (an after: lead story of its
// own epic counts in none, by its file's kind: or its state's; one that names another epic counts, and so
// does an epic: in the body), or missed one made since the report began, the idle epics would differ. If it
// read its stdin, the caller would lose it.
func TestMovedBoardReadsStatus(t *testing.T) {
	t.Parallel()
	const stdin = "left for the caller\n"
	root := movedReportsRoot(t)
	p := movedReportsStatusProject(t, root)
	// Its agent list, read once the report has taken its snapshot, makes story g, the one story of epic vf.
	writeExecutable(t, root+"/bin/herdr", `#!/bin/sh
case "$1 $2" in "agent list") echo '{"result":{"agents":[]}}'
  printf -- '---\nkind: code\nepic: vf\nstatus: ready\n---\n' > "`+p+`/docs/stories/g.md" ;;
esac
`)
	files := map[string]string{
		"docs/stories/a1.md":           movedBoardReadsItem("", "kind: code", "epic: ve", "status: ready"),
		"docs/stories/b-after.md":      movedBoardReadsItem("", "kind: lead", "epic: va", "after: va", "status: ready"),
		"docs/stories/c_other.md":      movedBoardReadsItem("", "kind: lead", "epic: vb", "after: [ve]", "status: ready"),
		"docs/stories/e.md":            movedBoardReadsItem("", "kind: code", "epic: vc", "after: vc", "status: ready"),
		".swarm/board-state/stories/e": "kind: lead\nkind@base: code\n",
		"docs/stories/f.md":            movedBoardReadsItem("epic: vd\n", "kind: code", "status: ready"),
		"stdin":                        stdin,
	}
	for _, e := range []string{"va", "vb", "vc", "vd", "ve", "vf"} {
		files["docs/epics/"+e+".md"] = movedBoardReadsItem("", "status: active")
	}
	movedBoardReadsWrite(t, p, files)
	in, err := os.Open(p + "/stdin")
	tellMust(t, err)
	defer func() { _ = in.Close() }()
	// status gives the run's Stacked rows and the epics its idle: lines name.
	status := func(env ...string) (stacked, idle string) {
		cmd := exec.Command(os.Args[0], "status", "--all")
		cmd.Dir, cmd.Stdin = p, in
		cmd.Env = movedReportsEnv(t, root, append(env, nextEnvSeconds+"=3600", "STATUS_LOG="+root+"/log")...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("status --all: %v\n%s", err, out)
		}
		var rows, epics []string
		for _, l := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(l, "  child: ") {
				rows = append(rows, strings.TrimSpace(l))
			}
			if rest, ok := strings.CutPrefix(l, "  idle: epic "); ok {
				slug, _, _ := strings.Cut(rest, " ")
				epics = append(epics, slug)
			}
		}
		return strings.Join(rows, "\n"), strings.Join(epics, " ")
	}
	stacked, idle := status("HERDR_ENV=1", "HERDR_PANE_ID=w:me")
	movedReportsIs(t, "a child whose builder herdr does not list", stacked, "child: merge origin/story/p (no builder)")
	movedReportsIs(t, "the idle epics", idle, "va vc")
	stacked, _ = status()
	movedReportsIs(t, "outside herdr no builder is called gone", stacked, "child: merge origin/story/p")
	left, err := io.ReadAll(in)
	tellMust(t, err)
	movedReportsIs(t, "stdin is left to the caller", string(left), stdin)
}

// If next took an epic it could not read for one with no depends_on, it would name it for planning; if the
// step's error were dropped and no reader's warning written, nothing would say why there is no step.
func TestMovedBoardReadsNextUnreadable(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with mode 000")
	}
	root := movedReportsRoot(t)
	p := root + "/proj"
	epic := p + "/docs/epics/e-new.md"
	movedBoardReadsWrite(t, p, map[string]string{
		".claude/swarm/config":   "",
		"docs/stories/README.md": "# the board\n",
		"docs/epics/e-new.md":    movedBoardReadsItem("", "status: active"),
	})
	movedReportsGit(t, p, "init", "-q")
	next := func() (string, string) {
		var stdout, stderr bytes.Buffer
		cmd := exec.Command(os.Args[0], "next")
		cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = p, movedReportsEnv(t, root, nextEnvSeconds+"=3600"), &stdout, &stderr
		_ = cmd.Run() // a read that stops the step stops next, and a readable board's run is checked by its step
		return stdout.String(), stderr.String()
	}
	if out, errs := next(); !strings.HasPrefix(out, "plan-epic e-new\n") || errs != "" {
		t.Fatalf("with its epic readable, next printed %q, %q; want the step plan-epic e-new and no warning", out, errs)
	}
	tellMust(t, os.Chmod(epic, 0))
	out, errs := next()
	if strings.Contains(out, "plan-epic") {
		t.Errorf("with its epic unreadable, next names an epic to plan:\n%s", out)
	}
	if want := "open " + epic + ": permission denied"; !strings.Contains(errs, want) {
		t.Errorf("with its epic unreadable, next's stderr is %q; want %q in it", errs, want)
	}
}

// If reconcile did not read the PRs of the board worktrees, or not in its one gh call, a merged board PR
// would leave no row for tidy; if it kept the row once the PR is open again, tidy would remove a worktree in
// use; and a file made for an open PR would read as a record.
func TestMovedBoardReadsReconcileEnds(t *testing.T) {
	t.Parallel()
	const url = "https://github.com/o/r/pull/7"
	root := movedReportsRoot(t)
	p := root + "/proj"
	movedBoardReadsWrite(t, p, map[string]string{".gitignore": ".swarm/\n", "docs/stories/README.md": "# the board\n"})
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "init"},
		{"remote", "add", "origin", "https://github.com/o/r.git"},
		{"worktree", "add", "-q", "-b", "board/x", root + "/proj-wt/_board-x"},
		{"worktree", "add", "-q", "-b", "story/s", root + "/proj-wt/s"}} {
		movedReportsGit(t, p, args...)
	}
	head := movedReportsGit(t, p, "rev-parse", "board/x")
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", `#!/bin/sh
echo call >> "$GH_LOG"
case "$*" in
  "api graphql "*' e0: pullRequests(headRefName: "board/x"'*)
    printf '{"data":{"repository":{"e0":{"nodes":[{"url":"`+url+`","state":"%s","headRefOid":"`+head+`"}]}}}}\n' "$PR_STATE" ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
`)
	for i, c := range []struct{ name, state, want string }{
		{"an open PR makes no file", "OPEN", "none"},
		{"a merged PR has its row", "MERGED", "board/x\tMERGED\t" + url + "\t" + head + "\n"},
		{"the PR open again has none", "OPEN", ""},
	} {
		log := root + "/gh-" + strconv.Itoa(i)
		code, out := movedReportsRun(t, p, movedReportsEnv(t, root, "GH_LOG="+log, "PR_STATE="+c.state), "reconcile")
		got, calls := movedBoardReadsFile(t, p+"/.swarm/pr-ends.tsv"), movedBoardReadsFile(t, log)
		if code != 0 || got != c.want || calls != "call\n" {
			t.Errorf("%s: exit %d, pr-ends.tsv %q, gh's calls %q; want 0, %q and one, in:\n%s", c.name, code, got, calls, c.want, out)
		}
	}
}

// If finish took a board outside a git repo for one in it, it would not move a finished item to done/; if
// unblock read a dependency that finish moved there as open, the story that waited on it would stay blocked.
func TestMovedBoardReadsOutsideTheRepo(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	p := root + "/proj"
	const merged = "status: review\nstatus@base: ready\n"
	movedBoardReadsWrite(t, p, map[string]string{
		".claude/swarm/config":          "",
		"docs/epics/e0.md":              movedBoardReadsItem("", "status: active"),
		"docs/epics/e1.md":              movedBoardReadsItem("", "status: active", "depends_on: [e0]"),
		"docs/stories/d1.md":            movedBoardReadsItem("", "status: ready", "epic: e1"),
		"docs/stories/d2.md":            movedBoardReadsItem("", "status: ready", "epic: e1"),
		"docs/stories/open1.md":         movedBoardReadsItem("", "status: blocked", "epic: e1"),
		"docs/stories/s.md":             movedBoardReadsItem("", "status: blocked", "epic: e1", "depends_on: [d1, d2]"),
		"docs/stories/w.md":             movedBoardReadsItem("", "status: blocked", "epic: e1", "depends_on: [d1, open1]"),
		".swarm/board-state/stories/d1": merged,
		".swarm/board-state/stories/d2": merged,
		".swarm/board-state/epics/e0":   "status: done\nstatus@base: active\n",
	})
	env := movedReportsEnv(t, root)
	for _, slug := range []string{"d1", "d2", "e0"} {
		if code, out := movedReportsRun(t, p, env, "finish", slug); code != 0 {
			t.Errorf("finish %s exited %d: %s", slug, code, out)
		}
	}
	done, err := filepath.Glob(p + "/docs/*/done/*")
	tellMust(t, err)
	want := []string{p + "/docs/epics/done/e0.md", p + "/docs/stories/done/d1.md", p + "/docs/stories/done/d2.md"}
	if !slices.Equal(done, want) {
		t.Errorf("done/ holds %q; want %q", done, want)
	}
	code, out := movedReportsRun(t, p, env, "unblock")
	movedReportsIs(t, "unblock readies s alone", strconv.Itoa(code)+" "+out, "0 ready: s")
	state := movedBoardReadsFile(t, p+"/.swarm/board-state/stories/s")
	if file := movedBoardReadsFile(t, p+"/docs/stories/s.md"); !strings.Contains(state, "status: ready\n") || !strings.Contains(file, "status: blocked\n") {
		t.Errorf("s's state is %q and its file %q; want ready in the state alone", state, file)
	}
}

// If where killed only herdr at its cut, the child of a herdr that is a wrapper script would run on after
// where, holding its list. The wait grows until herdr had the time to start its child, on a slow machine.
func TestMovedBoardReadsWhereCut(t *testing.T) {
	t.Parallel()
	const sleep, gone = 120, 10 * time.Second
	root := movedReportsRoot(t)
	p, pidFile := root+"/proj", root+"/child.pid"
	movedBoardReadsWrite(t, p, map[string]string{".claude/swarm/config": "", "docs/stories/README.md": "# the board\n", ".swarm/state/t1": "w1:p1 s1\n"})
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/herdr", "#!/bin/sh\n[ $# -gt 0 ] || exit 1\nsleep "+strconv.Itoa(sleep)+" &\necho $! > '"+pidFile+"'\nwait\n")
	tellFirstRun(t, root+"/bin/herdr")
	pid := 0
	for _, wait := range []string{"1", "5", "25"} {
		began := time.Now()
		// mainRunIn kills no process group, so a child that where leaves is still there to see.
		out := mainRunIn(t, p, movedReportsEnv(t, root, whereWaitEnv+"="+wait), os.Args[0], whereEntry, "s1")
		if took := time.Since(began); out != "swarm: where: "+whereNoList+"\nexit 1\n" || took > sleep/2*time.Second {
			t.Fatalf("where took %v and gave %q; want its cut's line and exit 1", took, out)
		}
		if pid, _ = strconv.Atoi(strings.TrimSpace(movedBoardReadsFile(t, pidFile))); pid != 0 {
			break
		}
	}
	if pid == 0 {
		t.Fatal("herdr never started its child")
	}
	for end := time.Now().Add(gone); syscall.Kill(pid, 0) == nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("herdr's child %d still runs %v after where's cut", pid, gone)
		}
	}
}

// If where, or an entry that close's rules run in, were taken for a command to log, each run would add a line
// of its own to events.tsv.
func TestMovedBoardReadsReadOnly(t *testing.T) {
	for _, name := range []string{whereEntry, "_review-pass", "_impossible-story", "_held-story", "_escalate-story"} {
		if !isReadOnly(store.Files{}, readOnlyHome, name) {
			t.Errorf("isReadOnly(%q) = false; want true, so its run logs no event", name)
		}
	}
}
