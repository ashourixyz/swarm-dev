package main

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

// retroTestReviewers is the frame's reviewer list in the test. The environment holds none, so a
// section that prints it, or reads findings.tsv, can only have it from the frame.
const retroTestReviewers = "codex lead"

// retroTestProject is a project at <root>/proj with one commit tagged v0.1.0, a findings log with one
// open decline, and a temp folder <root>/tmp. git reads no config of the user's.
func retroTestProject(t *testing.T) (root, proj string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root = t.TempDir()
	proj = filepath.Join(root, "proj")
	for _, d := range []string{proj + "/.swarm", proj + "/docs/stories", root + "/tmp", root + "/memory"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	baseGit(t, proj, "init", "-q", "-b", "main")
	baseGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "one")
	baseGit(t, proj, "tag", "v0.1.0")
	row := "2999-01-01\tdocs\to/r#1\tthe README names a gone flag\tdeclined\tcodex\tout-of-scope\n"
	if err := os.WriteFile(proj+"/.swarm/findings.tsv", []byte(row), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, proj
}

// If the entry stops answering the reviewer list from the frame (the fixture section prints it, and
// the recurring section's findings read fails without it), stops handing the sections the open
// findings, drops a failing section's code, or leaves its temp file under TMPDIR after a clean run or
// a failing one, this goes red.
func TestRetroCmdRunsTheSections(t *testing.T) {
	root, proj := retroTestProject(t)
	t.Setenv(sections.EnvFindingReviewers, "")
	if err := os.Unsetenv(sections.EnvFindingReviewers); err != nil {
		t.Fatal(err)
	}
	env := []string{"SWARMDEV_HOME=" + markerTree(t, []string{"fixture", "recurring"}), "SWARMDEV_PROJECT=" + proj,
		"SWARMDEV_BOARD=" + proj + "/docs", "SWARMDEV_FINDINGS_LOG=" + proj + "/.swarm/findings.tsv",
		"SWARMDEV_FINDING_REVIEWERS=" + retroTestReviewers, "TMPDIR=" + root + "/tmp",
		reportBudgetEnv + "=" + reportBudgetOff} // the budget check has its own tests (report_budget_test.go)
	args := []string{"retro", "--since", "v0.1.0", "--memory", root + "/memory"}
	for _, exit := range []string{"", "3"} {
		if exit != "" {
			if err := os.WriteFile(root+"/memory/fixture-exit", []byte(exit+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		code, out, stderr := runMain(t, env, "", args...)
		want := 0
		if exit != "" {
			want = 1
		}
		if code != want {
			t.Errorf("fixture exiting %q: retro exited %d, want %d; stderr %q", exit, code, want, stderr)
		}
		for _, line := range []string{"## fixture", "reviewers = " + retroTestReviewers,
			"open = out-of-scope\t2999-01-01 docs o/r#1: the README names a gone flag"} {
			if !strings.Contains(out, "\n"+line+"\n") {
				t.Errorf("fixture exiting %q: stdout lacks the line %q:\n%s", exit, line, out)
			}
		}
		if strings.Contains(out, "error: recurring") || !strings.Contains(out, "\n## recurring\n") {
			t.Errorf("fixture exiting %q: the recurring section did not run clean:\n%s\nstderr %q", exit, out, stderr)
		}
		ents, err := os.ReadDir(root + "/tmp")
		if err != nil || len(ents) != 0 {
			t.Errorf("fixture exiting %q: TMPDIR holds %d entries (%v), want none", exit, len(ents), err)
		}
	}
}

// A retro over this checkout's own markers runs its five lists in name order, each clean, and hands
// reaped the project's events.tsv and the day of the tag's commit: the reap line after that day counts,
// the one before it does not. It hands recurring git, which finds a kind's merged checks: story. If a marker under bin/sections/retro/ goes, or names no section, this goes
// red.
func TestRetroCmdOwnSections(t *testing.T) {
	t.Setenv("GIT_COMMITTER_DATE", "2026-02-10T12:00:00Z")
	t.Setenv(reportBudgetEnv, reportBudgetOff) // the budget check has its own tests (report_budget_test.go)
	root, proj := retroTestProject(t)
	t.Setenv("TMPDIR", root+"/tmp")
	events := proj + "/.swarm/events.tsv"
	tellWrite(t, events, "2026-02-08T12:00:00Z\treap\ttests/old_test.sh\t-\tTIMEOUT after 600s\n"+
		"2026-02-13T12:00:00Z\treap\ttests/slow_test.sh\t-\tTIMEOUT after 612s ~~ slug=s1 role=builder\n")
	// A kind fixed on 3 PRs whose checks: story a merge on origin/HEAD deleted: only git can say so. The
	// README keeps the board's folder there once the story goes.
	tellWrite(t, proj+"/docs/stories/README.md", "# Stories\n")
	tellWrite(t, proj+"/docs/stories/gap-check.md", "---\nkind: code\nstatus: ready\nchecks: gap\n---\n")
	commit := []string{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "gap-check"}
	baseGit(t, proj, "add", "docs")
	baseGit(t, proj, commit...)
	baseGit(t, proj, "rm", "-q", "docs/stories/gap-check.md")
	baseGit(t, proj, commit...)
	baseGit(t, proj, "update-ref", "refs/remotes/origin/main", "HEAD")
	baseGit(t, proj, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	tellWrite(t, proj+"/.swarm/findings.tsv", "2026-02-11\tgap\to/r#1\ta\tfixed\tcodex\n"+
		"2026-02-12\tgap\to/r#2\tb\tfixed\tcodex\n2026-02-13\tgap\to/r#3\tc\tfixed\tcodex\n")
	var out, errs bytes.Buffer
	code := retroCmd(&call{args: []string{"--since", "v0.1.0", "--memory", root + "/memory"}, stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{home: tellRepo(t), project: proj, board: proj + "/docs", eventsLog: events,
			findingsLog: proj + "/.swarm/findings.tsv", findingReviewers: retroTestReviewers}})
	if code != 0 || errs.Len() != 0 || strings.Contains(out.String(), "\nerror: ") {
		t.Errorf("retro exited %d, stderr %q, stdout:\n%s\nwant 0, no stderr and no error line", code, errs.String(), out.String())
	}
	var heads []string
	for line := range strings.Lines(out.String()) {
		if name, ok := strings.CutPrefix(line, "## "); ok {
			heads = append(heads, strings.TrimSpace(name))
		}
	}
	if want := []string{"findings", "incidents", "memories", "reaped", "recurring"}; !slices.Equal(heads, want) {
		t.Errorf("the headings are %q, want %q", heads, want)
	}
	_, reaped, _ := strings.Cut(out.String(), "\n## reaped\n")
	reaped, _, _ = strings.Cut(reaped, "\n\n## ")
	want := "2026-02-13  tests/slow_test.sh  TIMEOUT after 612s  slug=s1 role=builder\n\n1  tests/slow_test.sh\n" +
		"a fallback reviewer killed on its timeout writes no reap line, so this list is not every kill"
	if reaped != want {
		t.Errorf("reaped prints:\n%s\nwant:\n%s", reaped, want)
	}
	if none := "\n## recurring\nno recurring kind without a check: "; !strings.Contains(out.String(), none) {
		t.Errorf("stdout lacks %q, though gap's checks: story merged:\n%s", none, out.String())
	}
}

// If a bad flag stops dying with retro's usage line, as bash's die did, or prints the head first, this
// goes red.
func TestRetroCmdUsage(t *testing.T) {
	_, proj := retroTestProject(t)
	code, out, stderr := runMain(t, []string{"SWARMDEV_PROJECT=" + proj}, "", "retro", "--until", "v0.1.0")
	if want := "swarm: usage: swarm.sh retro [--since <tag>] [--memory <dir>]\n"; code != 1 || out != "" || stderr != want {
		t.Errorf("retro --until: exit %d, stdout %q, stderr %q; want 1, nothing, %q", code, out, stderr, want)
	}
}

// If the sections' output reaches stdout while the temp file is still there, a reader that closes the
// pipe after the head lines (swarm.sh retro | head -n 3) makes the next write end the process with
// the file left: this goes red. The fixture section prints, then blocks reading <memory>/fixture-exit,
// a FIFO, until the test has closed the pipe; the memories section after it then writes to the
// closed pipe.
func TestRetroCmdClosedPipeLeavesNoTempFile(t *testing.T) {
	root, proj := retroTestProject(t)
	fifo := root + "/memory/fixture-exit"
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "retro", "--since", "v0.1.0", "--memory", root+"/memory")
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	cmd.Env = append(base, runMainEnv+"=1", "SWARMDEV_HOME="+markerTree(t, []string{"fixture", "memories"}),
		"SWARMDEV_PROJECT="+proj, "SWARMDEV_BOARD="+proj+"/docs", "SWARMDEV_FINDINGS_LOG="+proj+"/.swarm/findings.tsv",
		"SWARMDEV_FINDING_REVIEWERS="+retroTestReviewers, "TMPDIR="+root+"/tmp",
		reportBudgetEnv+"="+reportBudgetOff) // the budget check has its own tests (report_budget_test.go)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewReader(out)
	for i := 0; i < 3; i++ {
		if _, err := lines.ReadString('\n'); err != nil {
			t.Fatalf("reading the head line %d: %v", i+1, err)
		}
	}
	_ = out.Close()
	// Opening the FIFO to write waits for the fixture section to open it to read; the 0 lets it pass.
	written := make(chan struct{})
	go func() {
		defer close(written)
		if w, err := os.OpenFile(fifo, os.O_WRONLY, 0); err == nil {
			_, _ = w.WriteString("0\n")
			_ = w.Close()
		}
	}()
	_ = cmd.Wait()
	// A run that ended before the section opened the FIFO leaves that open waiting: a reader frees it.
	if r, err := os.OpenFile(fifo, os.O_RDONLY|syscall.O_NONBLOCK, 0); err == nil {
		<-written
		_ = r.Close()
	}
	if ents, err := os.ReadDir(root + "/tmp"); err != nil || len(ents) != 0 {
		t.Errorf("after the pipe closed, TMPDIR holds %d entries (%v), want none", len(ents), err)
	}
}
