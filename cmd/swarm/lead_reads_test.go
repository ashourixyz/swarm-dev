package main

// These tests run each lead read on a fixture project of its own files, with claude and herdr stubs first
// on PATH, and check its answer and that a read that fails, or hangs past its bound, is an error naming it.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// leadReadsStub is a runner that records the args and stdin of its one run, prints out and exits code.
type leadReadsStub struct {
	out   string
	code  int
	runs  int
	args  []string
	stdin string
}

// run is the stub's leadReadsRunner.
func (s *leadReadsStub) run(stdin io.Reader, stdout io.Writer, args ...string) int {
	s.runs++
	s.args = args
	if stdin != nil {
		b, _ := io.ReadAll(stdin)
		s.stdin = string(b)
	}
	_, _ = io.WriteString(stdout, s.out)
	return s.code
}

// leadReadsTestURL is the PR of the fixtures below.
const leadReadsTestURL = "https://github.com/o/svc/pull/8"

// leadReadsTestCall is a call in the project under root as an entry with no backlog conductor's name in its
// frame gets it, its die and fields files set, and its stderr.
func leadReadsTestCall(root string) (*call, *bytes.Buffer) {
	c, _, errs := leadStuckTestCall(root, "", "")
	c.frame.agentNameMax, c.frame.builderRoles = "32", "code docs"
	c.frame.dieFile, c.frame.fieldsFile = filepath.Join(root, "die"), filepath.Join(root, "fields")
	return c, errs
}

// leadReadsTestStub puts a program name of the given sh body first on PATH.
func leadReadsTestStub(t *testing.T, name, body string) {
	t.Helper()
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, name), "#!/bin/sh\n"+body+"\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// leadReadsTestLock makes path unreadable until the test ends. Root reads it all the same, so the test is
// skipped for root.
func leadReadsTestLock(t *testing.T, path string) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root reads a file with no read permission")
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
}

// leadReadsTestNames fails the test unless err names what.
func leadReadsTestNames(t *testing.T, read string, err error, what string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), what) {
		t.Errorf("%s: error %v; want one naming %q", read, err, what)
	}
}

// If a hold were lost or changed, or a board-state file that cannot be read gave the holds before it, or
// none, in place of an error, the lead would be told to merge a PR swarm.sh merge holds: this goes red. The
// failed read writes no die file, which is the run's own outcome.
func TestLeadReadsHolds(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "s1.md"), "---\nstatus: review\nkind: code\n---\n")
	state := filepath.Join(root, ".swarm", "board-state", "stories", "s1")
	c, _ := leadReadsTestCall(root)
	if got, err := leadReadsHolds(c); err != nil || got != "" {
		t.Errorf("holds with none on the board = %q, %v; want none", got, err)
	}
	nextTestWrite(t, state, "protected: "+leadReadsTestURL+" aaa 1000 a.sh | "+leadReadsTestURL+"9 bbb 1000 b.sh\n")
	if got, err := leadReadsHolds(c); err != nil || got != leadReadsTestURL+" a.sh\n"+leadReadsTestURL+"9 b.sh" {
		t.Errorf("holds = %q, %v; want both entries", got, err)
	}
	leadReadsTestLock(t, state)
	c, errs := leadReadsTestCall(root)
	got, err := leadReadsHolds(c)
	leadReadsTestNames(t, "holds over a state file with no read permission", err, "protected_holds")
	if _, dieErr := os.Stat(c.frame.dieFile); got != "" || !strings.Contains(errs.String(), state) || dieErr == nil {
		t.Errorf("failed holds = %q, stderr %q, die file written %v; want none, the file named, false", got, errs.String(), dieErr == nil)
	}
}

// If a review of another head read as a pass, or a passing one as none, a PR would get or lose its
// unmerged: line: this goes red.
func TestLeadReadsReviewPass(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, ".swarm", "reviews", "s1.md"), "head: h1\n\n## Findings\n\nnone\n")
	c, _ := leadReadsTestCall(root)
	if !leadReadsReviewPass(c, "s1", "h1") || leadReadsReviewPass(c, "s1", "h2") || leadReadsReviewPass(c, "s2", "h1") {
		t.Error("review_pass: want a pass of s1 at h1 alone")
	}
}

// If a story's conductor were another's, a story with no epic had none in a frame that names no backlog
// conductor, or a failed read gave an empty name, a stopped: line would send the lead to no one: this goes red.
func TestLeadReadsConductor(t *testing.T) {
	root := filepath.Join(t.TempDir(), "proj")
	nextTestWrite(t, filepath.Join(root, "docs", "epics", "e.md"), "---\nstatus: active\n---\n")
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "s1.md"), "---\nstatus: review\nkind: code\nepic: e\n---\n")
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "s2.md"), "---\nstatus: review\nkind: code\n---\n")
	c, _ := leadReadsTestCall(root)
	got, err := leadReadsConductor(c, []string{"s1", "s2"})
	if err != nil || len(got) != 2 || got[0] != "conduct-e" || !strings.HasPrefix(got[1], "conduct-backlog-proj") {
		t.Errorf("conductors = %q, %v; want conduct-e and the backlog's", got, err)
	}
	if c.frame.backlogSet {
		t.Error("the caller's own frame took the backlog conductor's name")
	}
	got, err = leadReadsConductor(c, []string{"s1", ""})
	leadReadsTestNames(t, "a conductor of no slug", err, "story_conductor  exited 2")
	if got != nil {
		t.Errorf("failed conductors = %q; want none", got)
	}
}

// If the model of another agent, or of an older line, came back, or a frame that cannot cut the name read as
// no model, the no-agent: line would offer a restart on another model, or none: this goes red.
func TestLeadReadsBuilderModel(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, ".swarm", "agents.tsv"), "2026-12-01\tcode\ts1\tclaude\tsonnet\thigh\tx\n"+
		"2026-12-02\tcode\ts1\tclaude\topus\thigh\ty\n2026-12-03\treview\treview-s1\tclaude\thaiku\thigh\tz\n")
	c, _ := leadReadsTestCall(root)
	for slug, want := range map[string]string{"s1": "opus", "s2": ""} {
		if got, err := leadReadsBuilderModel(c, slug); err != nil || got != want {
			t.Errorf("builder_model %s = %q, %v; want %q", slug, got, err, want)
		}
	}
	c.frame.agentNameMax = "x"
	_, err := leadReadsBuilderModel(c, "s1")
	leadReadsTestNames(t, "a frame with a bad name limit", err, "builder_model s1")
}

// If an agent that is no builder read as one, a builder of a story that is not ready as ready, two stories
// that share a cut name as one of them, or a story that cannot be read as an answer, the lead
// would restart a builder that must not be: this goes red.
func TestLeadReadsManualSlug(t *testing.T) {
	root := t.TempDir()
	stories, long := filepath.Join(root, "docs", "stories"), strings.Repeat("a", 32)
	for slug, status := range map[string]string{"s1": "ready", "s2": "review", long + "-one": "ready", long + "-two": "ready", "a-very-long-story-name-past-the-cut-of-32": "ready"} {
		nextTestWrite(t, filepath.Join(stories, slug+".md"), "---\nstatus: "+status+"\nkind: code\n---\n")
	}
	var log strings.Builder
	for _, a := range []string{"s1", "s2", "gone", long, "a-very-long-story-name-past-the-"} {
		log.WriteString("2026-12-01\tcode\t" + a + "\tclaude\topus\thigh\tx\n")
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "agents.tsv"), log.String()+"2026-12-01\treview\treview-s1\tclaude\topus\thigh\tx\n")
	c, _ := leadReadsTestCall(root)
	for agent, want := range map[string]leadReadsManual{
		"s1": {"s1", true}, "s2": {"", true}, "gone": {"", true}, long: {"", true}, "review-s1": {}, "nobody": {},
		"a-very-long-story-name-past-the-": {"a-very-long-story-name-past-the-cut-of-32", true},
	} {
		if got, err := leadReadsManualSlug(c, agent); err != nil || got != want {
			t.Errorf("manual_slug %s = %+v, %v; want %+v", agent, got, err, want)
		}
	}
	leadReadsTestLock(t, filepath.Join(stories, "s1.md"))
	got, err := leadReadsManualSlug(c, "s1")
	leadReadsTestNames(t, "a story with no read permission", err, "manual_slug s1")
	if got.Slug != "" {
		t.Errorf("a story it cannot read = %+v; want no slug", got)
	}
}

// If the heads pass's clear dropped an argument, printed what it retired, took an empty why, or left this
// process deaf to TERM, a green main would keep its fix-main story or wait --lead could not be stopped: this
// goes red.
func TestLeadReadsClearRed(t *testing.T) {
	w := fixMainTestSetup(t)
	if code, _, errs := w.run(t, fixMainRunName, ".", "main", fixMainTestRed); code != 0 {
		t.Fatalf("_fix-main: exit %d, stderr %q", code, errs)
	}
	var out, errs bytes.Buffer
	c := &call{stdout: &out, stderr: &errs, frame: readFrame(w.env), store: store.Files{}}
	leadReadsTestNames(t, "an empty why", leadReadsClearRed(c, fixMainTestKey, fixMainTestGreen, ""), "clear_red_main")
	if err := leadReadsClearRed(c, fixMainTestKey, fixMainTestGreen, "CI on main is green"); err != nil || out.Len()+errs.Len() != 0 {
		t.Errorf("clear_red_main: %v, stdout %q, stderr %q; want no error and nothing said", err, out.String(), errs.String())
	}
	want := "main-red " + fixMainTestRed + ", main-green " + fixMainTestGreen + ", fix-main fix-main-" + fixMainTestRed[:7]
	if got := w.logged(t); got != want {
		t.Errorf("events.tsv holds %q, want %q", got, want)
	}
	if _, err := os.Stat(w.story); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the cleared red's story: %v; want it gone", err)
	}
	for _, s := range []os.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT} {
		if signal.Ignored(s) {
			t.Errorf("%v is ignored after a clear", s)
		}
	}
	broken := *c
	broken.frame.env = nil
	leadReadsTestNames(t, "a frame with no board paths", leadReadsClearRed(&broken, fixMainTestKey, fixMainTestGreen, "x"), "clear_red_main "+fixMainTestKey)
}

// If claude's or herdr's answer came back changed, or an exit that is not 0 gave the text before it, a
// stuck: line would be built on a read that said nothing: this goes red. An empty pane starts no herdr.
func TestLeadReadsAgentReads(t *testing.T) {
	c, _ := leadReadsTestCall(t.TempDir())
	leadReadsTestStub(t, "claude", `[ "$*" = "agents --json" ] || exit 9; [ -z "$LR_FAIL" ] || { echo '[]'; exit 3; }; printf '[\n{"a": 1}]\n\n'`)
	leadReadsTestStub(t, "herdr", `[ "$*" = "pane process-info --pane w:p1" ] || exit 9; echo '{"result":{}}'`)
	if got, err := leadReadsClaudeAgents(c, 5*time.Second); err != nil || got != "[\n{\"a\": 1}]" {
		t.Errorf("claude agents = %q, %v", got, err)
	}
	if got, err := leadReadsProcessInfo(c, "w:p1", 5*time.Second); err != nil || got != `{"result":{}}` {
		t.Errorf("process-info = %q, %v", got, err)
	}
	t.Setenv("LR_FAIL", "1")
	got, err := leadReadsClaudeAgents(c, 5*time.Second)
	leadReadsTestNames(t, "a claude that exits 3", err, "claude agents --json")
	if got != "" {
		t.Errorf("a claude that exits 3 gave %q; want nothing", got)
	}
	_, err = leadReadsProcessInfo(c, "w:p2", 5*time.Second)
	leadReadsTestNames(t, "a herdr that exits 9", err, "herdr pane process-info --pane w:p2")
	_, err = leadReadsProcessInfo(c, "", 5*time.Second)
	leadReadsTestNames(t, "an empty pane", err, "given none")
}

// If a claude or herdr that hangs were not cut at the read's bound, or left what it started running, a poll
// would wait on it or leave a process behind each time: this goes red.
func TestLeadReadsAgentReadsHang(t *testing.T) {
	pids := filepath.Join(t.TempDir(), "pids")
	hang := "echo '[]'; sleep 60 & echo $! >> '" + pids + "'; wait"
	leadReadsTestStub(t, "claude", hang)
	leadReadsTestStub(t, "herdr", hang)
	c, _ := leadReadsTestCall(t.TempDir())
	start := time.Now()
	_, claudeErr := leadReadsClaudeAgents(c, 3*time.Second)
	_, paneErr := leadReadsProcessInfo(c, "w:p1", 3*time.Second)
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("two reads bound at 3 s took %s", took)
	}
	leadReadsTestNames(t, "a hung claude", claudeErr, "claude agents --json")
	leadReadsTestNames(t, "a hung herdr", paneErr, "herdr pane process-info")
	if !errors.Is(claudeErr, context.DeadlineExceeded) || !errors.Is(paneErr, context.DeadlineExceeded) {
		t.Errorf("errors %v and %v; want the bound's", claudeErr, paneErr)
	}
	data, err := os.ReadFile(pids)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range slices.Collect(strings.FieldsSeq(string(data))) {
		pid, err := strconv.Atoi(p)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
		for until := time.Now().Add(5 * time.Second); syscall.Kill(pid, 0) == nil && time.Now().Before(until); {
			time.Sleep(20 * time.Millisecond)
		}
		if syscall.Kill(pid, 0) == nil {
			t.Errorf("the hung read's child %d still runs past the bound", pid)
		}
	}
}
