package rung

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/boardlock"
)

// startTestSince is the date stub's clock in testdata/start/record.sh.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/rung/testdata/start/record.sh
const startTestSince = 1766400000

// startTestDead is a pid startTestStore says no longer runs.
const startTestDead = 424242

// startTestStore is the real store, logging the take and release of agents.tsv's lock as record.sh's
// state_lock and state_unlock stubs do, with startTestDead as a pid that no longer runs and a hook
// before each replace of agents.tsv.
type startTestStore struct {
	store.Files
	lock      string
	calls     *[]string
	onReplace func()
}

func (s startTestStore) MakeDir(path string) error {
	err := s.Files.MakeDir(path)
	if err == nil && path == s.lock {
		*s.calls = append(*s.calls, "lock "+path)
	}
	return err
}

func (s startTestStore) RemoveDir(path string) error {
	err := s.Files.RemoveDir(path)
	if err == nil && path == s.lock {
		*s.calls = append(*s.calls, "unlock "+path)
	}
	return err
}

func (s startTestStore) WriteAtomic(path string, data []byte) error {
	if s.onReplace != nil && path+startLockSuffix == s.lock {
		s.onReplace()
	}
	return s.Files.WriteAtomic(path, data)
}

func (s startTestStore) Alive(pid int) bool { return pid != startTestDead && s.Files.Alive(pid) }

// startTestRig is one case's project, its fakes' output and what Start returned.
type startTestRig struct {
	t                    *testing.T
	c                    map[string]string
	root, briefs, log    string
	out, err             bytes.Buffer
	events, calls, broke []string
	held                 []string
	now                  time.Time
	st                   startTestStore
}

// startTestDefaults are record.sh's defaults, which a cases.tsv row overrides.
var startTestDefaults = map[string]string{"trigger": "rounds", "from": "sonnet", "to": "opus", "role": "code",
	"findings": "0", "gd": "ok", "repo": "ok", "base": "ok", "start": "ok", "rec": "1", "other": "0",
	"warn": "0", "stop": "0", "late": "1", "kept": "0", "goal": "none"}

// startTestNew makes the case's project as record.sh does.
func startTestNew(t *testing.T, kv []string) *startTestRig {
	t.Helper()
	r := &startTestRig{t: t, c: map[string]string{}, root: t.TempDir(), now: time.Unix(startTestSince, 0)}
	maps.Copy(r.c, startTestDefaults)
	for _, f := range kv {
		k, v, _ := strings.Cut(f, "=")
		r.c[k] = v
	}
	r.briefs = r.root + "/p/.swarm/briefs"
	r.log = r.root + "/p/.swarm/agents.tsv"
	r.st = startTestStore{lock: r.log + startLockSuffix, calls: &r.calls}
	for _, d := range []string{r.briefs, r.root + "/gd"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	marker := strings.Join([]string{r.c["trigger"], r.c["from"], r.c["to"], r.c["role"]}, " ")
	if r.c["tail"] != "" {
		marker += " " + r.c["tail"]
	}
	r.write(r.briefs+"/s1.step-up", marker+"\npid 4242\nclosed\n")
	if r.c["findings"] == "1" {
		r.write(r.briefs+"/s1.findings.md", "- a finding\n")
	}
	if r.c["step"] != "" {
		r.write(r.root+"/gd/"+r.c["step"], "")
	}
	r.write(r.log, "2026-12-20\tcode-sonnet\ts1\tclaude\tsonnet\thigh\tsess-1\n2026-12-21\tconductor\tconduct-e1\tclaude\topus\thigh\tsess-0\n")
	return r
}

func (r *startTestRig) write(path, text string) {
	r.t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *startTestRig) append(path, line string) {
	r.t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err == nil {
		_, err = f.WriteString(line + "\n")
		err = errors.Join(err, f.Close())
	}
	if err != nil {
		r.t.Fatal(err)
	}
}

// deps are record.sh's stubs as fakes, cancel being what a stop during the start runs.
func (r *startTestRig) deps(cancel func()) StartDeps {
	return StartDeps{
		Store: r.st,
		Lock: boardlock.Deps{Store: r.st, Now: func() time.Time { return r.now }, Sleep: func(d time.Duration) { r.now = r.now.Add(d) },
			Pid: os.Getpid(), Command: "step-up s1", Self: os.Getpid(),
			Broke: func(dir string, pid int, command string) {
				r.broke = append(r.broke, dir+" "+strconv.Itoa(pid)+" "+command)
			}},
		LockWait: 10 * time.Second,
		Held:     func(_ boardlock.Deps, dir string) { r.held = append(r.held, dir) },
		Now:      func() time.Time { return time.Unix(startTestSince, 0) },
		Out:      &r.out, Err: &r.err,
		Briefs: r.briefs, AgentsLog: r.log,
		Story: func(slug string) (StartStory, error) {
			if r.c["repo"] == "fail" {
				return StartStory{}, errors.New("step-up: " + slug + ": no repo at o/r")
			}
			return StartStory{Src: r.root + "/repo", Names: "FOO_TOKEN", Epic: "e1", Worktree: r.root + "/repo-wt/" + slug}, nil
		},
		GitDir: func(wt string) (string, error) {
			if r.c["gd"] == "fail" {
				fmt.Fprintf(&r.err, "fatal: not a git repository: %s\n", wt)
				return "", errors.New("exit status 128")
			}
			return r.root + "/gd", nil
		},
		Base: func(string) (string, error) {
			if r.c["base"] == "fail" {
				r.err.WriteString("swarm: origin's default branch: unreachable\n")
				return "", errors.New("exit status 1")
			}
			return "main", nil
		},
		Brief: func(a StartBriefArgs) ([]byte, error) {
			return []byte("brief " + strings.Join([]string{a.Slug, a.Src, a.Base, a.Trigger, a.From, a.To, a.Findings}, " ") + "\n"), nil
		},
		Start: func(_ context.Context, a StartArgs) error {
			_, _ = fmt.Fprintln(a.Out, "start_agent", a.Group, a.Slug, a.Worktree, a.Role, a.Brief, a.Slug, a.Names, a.Model)
			_, _ = fmt.Fprintln(a.Err, "start: opening "+a.Slug)
			if r.c["rec"] == "1" {
				r.append(r.log, "2026-12-22\tcode-opus\t"+a.Slug+"\tclaude\topus\thigh\tsess-2")
			}
			if r.c["other"] == "1" {
				r.append(r.log, "2026-12-22\tconductor\tconduct-e2\tclaude\topus\thigh\tsess-3")
			}
			if r.c["warn"] == "1" {
				_, _ = fmt.Fprintln(a.Err, "swarm: warning: herdr did not show the turn start for "+a.Slug)
			}
			if r.c["stop"] == "1" {
				cancel()
			}
			if r.c["start"] == "fail" {
				_, _ = fmt.Fprintln(a.Err, "swarm: start failed: herdr refused")
				return errors.New("exit status 1")
			}
			return nil
		},
		Late: func(slug, model, stderr string) int {
			fmt.Fprintf(&r.err, "rung_late %s %s [%s]\n", slug, model, stderr)
			n, _ := strconv.Atoi(r.c["late"])
			return n
		},
		Shut: func(slug string) bool {
			r.calls = append(r.calls, "shut_agent "+slug)
			return r.c["kept"] == "1"
		},
		Event: func(command, target, outcome string, fields ...string) {
			r.events = append(r.events, strings.Join(append([]string{command, target, outcome}, fields...), "\t"))
		},
		SendGoal: func(slug, file string, since int64) error {
			fmt.Fprintf(&r.err, "send_goal %s %s brief %d\n", slug, file, since)
			if r.c["goal"] != "set" {
				fmt.Fprintf(&r.err, "swarm: %s: the /goal did not set\n", slug)
				return errors.New("exit status 1")
			}
			return nil
		},
		Die: func(why, msg string) error {
			r.events = append(r.events, "step-up:failed\ts1\tok ("+why+")")
			return errors.New(msg)
		},
	}
}

// run runs Start over the case and gives what record.sh wrote for it.
func (r *startTestRig) run() string {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	goal := ""
	if r.c["goal"] != "none" {
		goal = "/goal finish s1's story"
	}
	err := Start(ctx, r.deps(cancel), StartRung{Slug: "s1", Agent: "s1", Goal: goal})
	status, die := 0, ""
	switch {
	case errors.Is(err, ErrStartStopped):
		status = 143
	case err != nil:
		status, die = 1, err.Error()+"\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "status %d\n", status)
	section := func(name, text string) { b.WriteString("== " + name + "\n" + strings.ReplaceAll(text, r.root, "ROOT")) }
	lines := func(l []string) string {
		if len(l) == 0 {
			return ""
		}
		return strings.Join(l, "\n") + "\n"
	}
	section("stdout", r.out.String())
	section("stderr", r.err.String())
	section("die", die)
	section("events", lines(r.events))
	section("calls", lines(r.calls))
	section("agents.tsv", r.read(r.log))
	b.WriteString("== briefs\n")
	entries, rerr := os.ReadDir(r.briefs)
	if rerr != nil {
		r.t.Fatal(rerr)
	}
	for _, e := range entries {
		section(e.Name(), r.read(r.briefs+"/"+e.Name()))
	}
	return b.String()
}

func (r *startTestRig) read(path string) string {
	r.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		r.t.Fatal(err)
	}
	return string(b)
}

// TestStartRecorded runs each cases.tsv row through Start and compares what it did with what bash's
// start_rung did, as record.sh recorded it: stdout, stderr, the die text, the events, the calls,
// agents.tsv and the briefs folder.
func TestStartRecorded(t *testing.T) {
	rows, err := os.ReadFile("testdata/start/cases.tsv")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range startLines(rows) {
		f := strings.Split(row, "\t")
		t.Run(f[0], func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join("testdata/start", f[0]+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			if got := startTestNew(t, f[1:]).run(); got != string(want) {
				t.Errorf("Start did not do what start_rung did\n--- got\n%s--- want (bash)\n%s", got, want)
			}
		})
	}
}

// startTestHolder plants agents.tsv's lock as a holder pid left it, a minute ago.
func (r *startTestRig) startTestHolder(pid int) {
	r.t.Helper()
	lock := r.log + startLockSuffix
	if err := os.Mkdir(lock, 0o755); err != nil {
		r.t.Fatal(err)
	}
	r.write(lock+"/"+boardlock.HolderName, strconv.Itoa(pid)+" 2026-12-22T09:00:00Z conduct e2\n")
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(lock, old, old); err != nil {
		r.t.Fatal(err)
	}
}

// notTaken is the case whose drop takes the lock: a failed start, recorded, whose brief was not taken up.
var notTaken = []string{"start=fail", "late=1", "other=1"}

// TestStartDropLiveHolder holds agents.tsv's lock by a process that runs: once the wait is over, the
// drop fails with state_lock's die text, says the lock is held, and leaves agents.tsv as it was.
func TestStartDropLiveHolder(t *testing.T) {
	r := startTestNew(t, notTaken)
	r.startTestHolder(os.Getppid())
	before := ""
	r.st.onReplace = func() { t.Error("agents.tsv was replaced while another held its lock") }
	ctx := context.Background()
	d := r.deps(func() {})
	d.LockWait = time.Second
	d.Start = func(_ context.Context, a StartArgs) error {
		r.append(r.log, "2026-12-22\tcode-opus\ts1\tclaude\topus\thigh\tsess-2")
		before = r.read(r.log)
		return errors.New("exit status 1")
	}
	err := Start(ctx, d, StartRung{Slug: "s1", Agent: "s1"})
	lock := r.log + startLockSuffix
	want := "board state: " + r.log + " is locked (" + lock + " is still there after 1s); if no swarm.sh is writing it, remove " + lock + " and run this again"
	if err == nil || err.Error() != want {
		t.Errorf("Start's error = %v, want %q", err, want)
	}
	if got := r.read(r.log); got != before {
		t.Errorf("agents.tsv = %q, want it as the start left it, %q", got, before)
	}
	if len(r.held) != 1 || r.held[0] != lock {
		t.Errorf("held notes = %q, want one for %s", r.held, lock)
	}
	if _, err := os.Stat(lock + "/" + boardlock.HolderName); err != nil {
		t.Errorf("the live holder's lock was not kept: %v", err)
	}
}

// TestStartDropGoneHolder leaves agents.tsv's lock by a holder that no longer runs: the drop breaks
// it, says so, takes it, drops the agent's line and lets go.
func TestStartDropGoneHolder(t *testing.T) {
	r := startTestNew(t, notTaken)
	r.startTestHolder(startTestDead)
	err := Start(context.Background(), r.deps(func() {}), StartRung{Slug: "s1", Agent: "s1"})
	if err == nil || !strings.Contains(err.Error(), "did not start") {
		t.Errorf("Start's error = %v, want the start failed die", err)
	}
	lock := r.log + startLockSuffix
	if want := lock + " " + strconv.Itoa(startTestDead) + " conduct e2"; len(r.broke) != 1 || r.broke[0] != want {
		t.Errorf("broken locks = %q, want [%q]", r.broke, want)
	}
	if strings.Contains(r.read(r.log), "sess-2") {
		t.Errorf("agents.tsv kept the unstarted agent's line:\n%s", r.read(r.log))
	}
	if _, err := os.Stat(lock); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the lock is still there after the drop: %v", err)
	}
}

// TestStartDropHolderFile checks that the drop's take writes a holder file naming its pid and command,
// there while agents.tsv is replaced, and that its release removes it with the lock.
func TestStartDropHolderFile(t *testing.T) {
	r := startTestNew(t, notTaken)
	lock := r.log + startLockSuffix
	holder := ""
	r.st.onReplace = func() {
		b, _ := os.ReadFile(lock + "/" + boardlock.HolderName)
		holder = string(b)
	}
	_ = Start(context.Background(), r.deps(func() {}), StartRung{Slug: "s1", Agent: "s1"})
	if f := strings.Fields(holder); len(f) != 4 || f[0] != strconv.Itoa(os.Getpid()) || f[2] != "step-up" || f[3] != "s1" {
		t.Errorf("holder file during the replace = %q, want <%d> <time> step-up s1", holder, os.Getpid())
	}
	if _, err := os.Stat(lock); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the lock is still there after the release: %v", err)
	}
}
