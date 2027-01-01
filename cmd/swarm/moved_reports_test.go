package main

// What status prints at its time limit, and what the moved_reports_*_test.go files share. The
// commands run as main() runs them: this test binary is the command (TestMain), and it builds its own
// frame from the folder it runs in.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// movedReportsRoot is a new temp folder by its real path, as a run's own cwd names it.
func movedReportsRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	tellMust(t, err)
	return root
}

// movedReportsEnv is the whole environment of a command run on a project under root, with env last:
// root/bin first on PATH, this checkout as the plugin, no cache, no budget check and UTC days.
func movedReportsEnv(t *testing.T, root string, env ...string) []string {
	t.Helper()
	return append(mainEnv(root, "PATH="+root+"/bin:"+os.Getenv("PATH"), "SWARMDEV_HOME="+tellRepo(t), envDispatched+"=1",
		"CLAUDE_CONFIG_DIR="+root+"/claude-config", "CLAUDE_PROJECTS_DIR="+root+"/projects", "TZ=UTC",
		"SWARM_GH_CACHE=", "SWARM_REPORT_CACHE_SECONDS=0", mainWorkflowCacheVar+"=", ghEnvSharedCache+"=",
		reportBudgetEnv+"="+reportBudgetOff), env...)
}

// movedReportsRun runs the command args in dir with env and gives its exit code and its stdout and
// stderr as one text. The run leads a process group, which is KILLed once it has ended, so no stub it
// left sleeping outlives it.
func movedReportsRun(t *testing.T, dir string, env []string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir, cmd.Env = dir, env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	tellMust(t, cmd.Start())
	err := cmd.Wait()
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("running %q: %v", args, err)
	}
	return cmd.ProcessState.ExitCode(), out.String()
}

// movedReportsIs is the subtest name: got is want, but for line ends at their ends.
func movedReportsIs(t *testing.T, name, got, want string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		t.Helper()
		if got, want := strings.TrimRight(got, "\n"), strings.TrimRight(want, "\n"); got != want {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	})
}

// movedReportsGit runs git in dir as user t with no signing, and gives its output's text.
func movedReportsGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return movedReportsGitIn(t, dir, nil, "", args...)
}

// movedReportsGitIn is movedReportsGit with env added and stdin given.
func movedReportsGitIn(t *testing.T, dir string, env []string, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env, cmd.Stdin = append(mainEnv(filepath.Dir(dir)), env...), strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// movedReportsAppend adds text to the end of path.
func movedReportsAppend(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	tellMust(t, err)
	_, err = f.WriteString(text)
	tellMust(t, errors.Join(err, f.Close()))
}

// The status fixture's stubs. herdr sleeps HERDR_SLEEP first, gh GH_SLEEP and herdr's agent read alone
// HERDR_READ_SLEEP. gh keeps the second it was first called in, in STATUS_LOG.gh, and herdr logs each
// agent read in STATUS_LOG.reads.
const (
	movedReportsStatusHerdr = `#!/bin/sh
sleep "${HERDR_SLEEP:-0}"
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"child","agent_status":"idle","pane_id":"w:1"}]}}' ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w:1"}]}}' ;;
  "agent read") echo read >> "$STATUS_LOG.reads"
    [ -z "${HERDR_READ_SLEEP:-}" ] || exec sleep "$HERDR_READ_SLEEP"
    echo 'child is working' ;;
esac
`
	movedReportsStatusGh = `#!/bin/sh
sleep "${GH_SLEEP:-0}"
[ -e "$STATUS_LOG.gh" ] || date +%s > "$STATUS_LOG.gh"
case "$1 $2" in "pr list") echo '[{"state":"OPEN"}]' ;; esac
`
	movedReportsStatusClaude = `#!/bin/sh
case "$*" in --version) echo '2.1.296 (Claude Code)' ;; "agents --json") echo '[]' ;; *) exit 1 ;; esac
`
)

// movedReportsStatusProject makes the fixture under root and gives the project: story p in review with a
// PR, and child, blocked on p and stacked on its branch, which moved on since; child's agent is idle.
func movedReportsStatusProject(t *testing.T, root string) string {
	t.Helper()
	p, up := root+"/proj", root+"/upstream"
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	for name, body := range map[string]string{"herdr": movedReportsStatusHerdr, "gh": movedReportsStatusGh, "claude": movedReportsStatusClaude} {
		writeExecutable(t, root+"/bin/"+name, body)
	}
	tellWrite(t, p+"/.swarm/state/child", "w:1 child\n")
	tellWrite(t, p+"/.swarm/events.tsv", "2026-10-01T00:00:00Z\tstacked\tchild\tw:9\tok (on p)\n")
	tellWrite(t, p+"/docs/stories/p.md", "---\nstatus: review\nkind: code\nprs: https://github.com/o/r/pull/1\n---\n\n# p\n")
	tellWrite(t, p+"/docs/stories/child.md", "---\nstatus: blocked\nkind: code\ndepends_on: [p]\n---\n\n# child\n")
	movedReportsGit(t, root, "init", "-q", "--bare", "-b", "main", "origin.git")
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", root + "/origin.git"},
		{"commit", "-q", "--allow-empty", "-m", "init"}, {"push", "-q", "origin", "HEAD:refs/heads/main"}} {
		movedReportsGit(t, p, args...)
	}
	movedReportsGit(t, root, "clone", "-q", root+"/origin.git", up)
	for _, args := range [][]string{{"checkout", "-q", "-b", "story/p"}, {"commit", "-q", "--allow-empty", "-m", "p1"}, {"push", "-q", "origin", "story/p"}} {
		movedReportsGit(t, up, args...)
	}
	movedReportsGit(t, p, "fetch", "-q", "origin")
	movedReportsGit(t, p, "worktree", "add", "-q", "-b", "story/child", root+"/proj-wt/child", "origin/story/p")
	movedReportsGit(t, up, "commit", "-q", "--allow-empty", "-m", "p2")
	movedReportsGit(t, up, "push", "-q", "origin", "story/p")
	return p
}

// movedReportsStatusWant is what status prints on the fixture when no read is cut.
const movedReportsStatusWant = `Agents: 0 need a look or are working, 1 idle or done
  (swarm.sh status --all lists them all)

Stacked
  child: merge origin/story/p

Waiting on you
  awaiting your merge: p https://github.com/o/r/pull/1, age not known (ready: not checked)
  1 blocked stories wait on others (swarm.sh status --all lists them)
  swarm.sh waits prints this list alone

Next
  gate
  only you can move the board now:
    blocked: child (by p)
    awaiting your merge: p https://github.com/o/r/pull/1
`

// How long a slowed stub sleeps, far past every bound; the deadline a slowed run gets past the reads
// before the slow one; and what it may take past the fast run's time and its deadline.
const (
	movedReportsStatusSleep    = 120
	movedReportsStatusDeadline = 6
	movedReportsStatusSlack    = 20 * time.Second
)

// status's herdr and gh reads, those of the functions it calls too, share one deadline. If status waited
// out a read that sleeps past it, its run would take the stub's sleep; if a cut read were not named, the
// last line would not start with it; if the sections after it ran on, Waiting on you's heading would not
// say skipped. If Stacked dropped the child whose gh read was cut, the gh case would find no row for it.
// If the Agents rows' own read ignored the deadline, the run with herdr's agent read alone
// slow would log a second read. If a fast run named a skipped read or lost a line, the first case fails.
func TestMovedReportsStatusTimeLimit(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	p := movedReportsStatusProject(t, root)
	status := func(name string, env ...string) (string, int, time.Duration) {
		log := root + "/" + name
		began := time.Now()
		_, out := movedReportsRun(t, p, movedReportsEnv(t, root, append(env, "HERDR_ENV=1", "HERDR_PANE_ID=w:me", "STATUS_LOG="+log)...), "status")
		reads, _ := os.ReadFile(log + ".reads")
		return out, strings.Count(string(reads), "\n"), time.Since(began)
	}
	began := time.Now()
	fast, reads, took := status("fast", nextEnvSeconds+"=3600")
	movedReportsIs(t, "with fast stubs status's output is whole, with no skipped line", fast, movedReportsStatusWant)
	movedReportsIs(t, "with fast stubs herdr agent read runs twice", strconv.Itoa(reads), "2")
	b, err := os.ReadFile(root + "/fast.gh")
	tellMust(t, err)
	ghAt, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	tellMust(t, err)
	// gh's run gets the time gh was first called at besides, so the reads before it are not cut.
	untilGh := int(ghAt-began.Unix()) + 1
	for _, c := range []struct {
		name, env, read string
		deadline, reads int
	}{
		{"herdr", "HERDR_SLEEP", "herdr agent list", movedReportsStatusDeadline, 0},
		{"gh", "GH_SLEEP", "gh pr list", movedReportsStatusDeadline + untilGh, 2},
		{"herdr agent read alone", "HERDR_READ_SLEEP", "herdr agent read", movedReportsStatusDeadline, 1},
	} {
		t.Run(c.name+" sleeping past the deadline", func(t *testing.T) {
			t.Parallel()
			out, reads, slow := status(c.env, nextEnvSeconds+"="+strconv.Itoa(c.deadline), c.env+"="+strconv.Itoa(movedReportsStatusSleep))
			if bound := took*2 + time.Duration(c.deadline)*time.Second + movedReportsStatusSlack; slow > bound {
				t.Errorf("status took %v; want it to end within %v", slow, bound)
			}
			skipped := fmt.Sprintf("skipped (over %d s)", c.deadline)
			lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
			if first, _, _ := strings.Cut(lines[len(lines)-1], ","); first != skipped+": "+c.read {
				t.Errorf("the last line starts %q; want %q", first, skipped+": "+c.read)
			}
			if n := strings.Count("\n"+out, "\nWaiting on you: "+skipped+"\n"); n != 1 {
				t.Errorf("%d headings Waiting on you: %s; want 1, in:\n%s", n, skipped, out)
			}
			// The gh case's deadline passes at gh's read, so Stacked had started.
			if row := "\nStacked\n  child: could not check p\n"; c.env == "GH_SLEEP" && !strings.Contains(out, row) {
				t.Errorf("no Stacked section with the row of the child whose read was cut, %q, in:\n%s", row, out)
			}
			if reads != c.reads {
				t.Errorf("herdr agent read ran %d times; want %d", reads, c.reads)
			}
			if agents, _, _ := strings.Cut(movedReportsStatusWant, "\n"); c.reads == 1 && lines[0] != agents {
				t.Errorf("the Agents line is %q; want it as with fast stubs, %q", lines[0], agents)
			}
		})
	}
}
