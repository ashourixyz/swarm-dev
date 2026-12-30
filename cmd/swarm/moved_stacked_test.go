package main

// The tests of stacked builds, of unblock's deadline and of the writers' bounds that were bash until this
// file. Each checks a call that wires a rule into its command; the rules have their own tests in internal/.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/handover"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadwait"
)

// If the start on the parents' branches starts nothing, or merges the second parent unsigned under
// sign_commits = true; if review does not hold c while its parents are on the board, or keeps held_by: once
// they are gone; or if unblock readies the held child as a new build, this goes red.
func TestMovedStackedHoldClears(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), "sign_commits = true\n", "sonnet")
	key := filepath.Join(r.root, "signkey")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "moved-stacked", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}
	r.sh(`g -C "$P" checkout -q -b story/q main; echo q > "$P/q.txt"; g -C "$P" add q.txt; g -C "$P" commit -qm q
g -C "$P" push -q origin story/q; g -C "$P" checkout -q main
story q "kind: code"; story c "kind: code" "depends_on: [s, q]"; sed -i.x 's/^status: ready/status: blocked/' "$P/docs/stories/c.md"; rm "$P/docs/stories/c.md.x"
g -C "$P" add docs; g -C "$P" commit -qm board; g -C "$P" push -q origin main
echo busy > "$R/after"
` + movedAgentsQuick)
	env := []string{"SWARM_PROMPT_TIMEOUT_MS=20000", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=gpg.format", "GIT_CONFIG_VALUE_0=ssh", "GIT_CONFIG_KEY_1=user.signingkey", "GIT_CONFIG_VALUE_1=" + key}
	const url = "https://github.com/o/proj/pull/9"
	// state is c's status, held_by and prs as the commands read them.
	state := func() string {
		var got []string
		for _, key := range []string{"status", "held_by", "prs"} {
			v, _, err := frontmatter.Reader{Store: store.Files{}, Board: r.proj + "/docs", ProjectDir: r.proj}.FM(r.proj+"/docs/stories/c.md", key)
			if err != nil {
				t.Error(err)
			}
			got = append(got, strings.TrimSpace(string(v)))
		}
		return strings.Join(got, "|")
	}

	_, out := r.run(env, "unblock")
	r.says(out, "ready: c (stacked on s q)\n")
	if code, out := r.run(env, "story", "c"); code != 0 {
		t.Fatalf("story c: exit %d: %s", code, out)
	}
	r.is("c's worktree merges q's branch into s's, signed",
		r.sh(`cd "$P-wt/c"; git rev-parse HEAD^1 HEAD^2; git cat-file commit HEAD | grep -c '^gpgsig ' || true`),
		r.sh(`git -C "$P" rev-parse story/s story/q`)+"\n1")

	code, out := r.run(env, "review", "c", url)
	if code == 0 {
		t.Errorf("review c with its parents on the board: exit 0; want it held: %s", out)
	}
	r.says(out, "held: c waits for s q to merge")
	r.is("c, held", state(), "blocked|s q|"+url)

	r.sh(`rm "$P/docs/stories/s.md" "$P/docs/stories/q.md"`)
	_, out = r.run(env, "unblock")
	r.says(out, "ready: c (held: merge origin/main, review again)\n")
	if code, out := r.run(env, "review", "c", url); code != 0 {
		t.Errorf("review c with its parents gone: exit %d: %s", code, out)
	}
	r.is("c, reviewed again", state(), "review||"+url)
}

// If the restack's nudge makes no tell, or its line does not say so, the builder never merges the base in. If
// wait --lead hands the restack: lines no heads pass's start, a pushed child's line never goes; if it hands
// them a time past that start, a push from before the merge clears the line. Each goes red.
func TestMovedStackedRestack(t *testing.T) {
	t.Run("an idle builder is told", func(t *testing.T) {
		f, _ := reconcileArmsRestacked(t, "idle", "")
		for _, slug := range []string{"c", "d"} {
			if line := "restacked: " + slug + " " + reconcileArmsPR + "2 (parent s merged): told " + slug + "\n"; !strings.Contains(f.out.String(), line) {
				t.Errorf("stdout %q lacks %q", f.out.String(), line)
			}
		}
		calls, _ := os.ReadFile(f.c.frame.home + "/calls")
		if n := strings.Count(string(calls), "agent prompt\n"); n != 2 {
			t.Errorf("herdr took %d prompts, want c's and d's:\n%s", n, calls)
		}
	})
	t.Run("wait --lead's heads pass", func(t *testing.T) {
		m := movedLeadQueueNew(t, movedLeadQueueMins)
		record := func(at int64) string {
			return fmt.Sprintf("p %s %s %s lead %d\n", movedLeadQueueURL(1), movedLeadQueueURL(12), movedLeadQueueH, at)
		}
		const rel = ".swarm/restack/c"
		m.item("c", "status: blocked", "kind: code", "depends_on: [p]", "held_by: p")
		m.open("r", movedLeadQueuePR{n: 12, branch: "story/c", head: movedLeadQueueOlderH, mergeable: "MERGEABLE"})
		m.put(rel, record(time.Now().Add(-time.Hour).Unix()))
		poll, cleared := 0, ""
		// The second poll runs no heads pass, and finds a merge from the second the first one's started in.
		m.pollsWith(3, func(d *leadwait.Deps) {
			queue := d.Queue
			d.Queue = func(prsAt int64) (string, int) {
				if poll++; poll == 2 {
					cleared = m.read(rel)
					m.put(rel, record(prsAt))
				}
				return queue(prsAt)
			}
		})
		m.check("a push the heads pass saw after the merge is recorded", strings.Contains(cleared, " pushed"))
		m.says("a heads pass no later than the merge leaves the line", 0,
			"restack: c "+movedLeadQueueURL(12)+" (parent p merged), exit: start a builder in c's worktree to merge the base in and push, as its Stacked line in swarm.sh status says")
	})
}

// movedStackedHang is a stub's line that says its pid and hangs.
const movedStackedHang = `echo $$ > "$MOVED_AGENTS_ROOT/hung"; exec sleep 60`

// If the deadline does not end a gh or git call in flight, or a walk that was waiting on a lock when it
// passed says only that the lock is held, unblock runs on past its deadline or hides that it did. If the stop
// leaves a lock, a process or a half-readied story, or takes a live holder's lock, the next write waits or
// two write at once. Each goes red.
func TestMovedStackedUnblockDeadline(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, gh, git, deps string }{
		{"in a gh read", movedStackedHang, "", "s"},
		{"in a git read", "", `case " $* " in *" show-ref "*) ` + movedStackedHang + " ;; esac\n", "s"},
		{"in a wait for a held lock", "", "", "gone"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := movedAgentsNew(t, bin, "", "sonnet")
			const item = "proj/docs/stories/c.md"
			r.write(item, "---\nstatus: blocked\nkind: code\ndepends_on: ["+tc.deps+"]\n---\n# c\n")
			if tc.gh != "" {
				r.write("on-gh", tc.gh+"\n")
			}
			env := []string{unblockSecondsVar + "=2", unblockWaitVar + "=50", stateLockWaitVar + "=3"}
			if tc.git != "" {
				own := t.TempDir()
				writeExecutable(t, filepath.Join(own, "git"), "#!/bin/sh\n"+tc.git+"exec '"+git+"' \"$@\"\n")
				env = append(env, "PATH="+own+":"+bin+":"+os.Getenv("PATH"))
			}
			const state = "proj/.swarm/board-state/stories/c"
			lock, held := filepath.Join(r.root, state+".lock"), tc.deps == "gone"
			if held {
				stateHeldLock(t, lock, os.Getpid(), "hold c")
			}
			began := time.Now()
			code, out := r.run(env, "unblock")
			took := time.Since(began)
			line := "unblock: stopped after 2s at " + filepath.Join(r.root, item)
			if code != 1 || !strings.Contains(out, "swarm: "+line+"\n") || took > 30*time.Second {
				t.Errorf("unblock: exit %d after %s: %q; want 1 within 30s, and %q", code, took, out, line)
			}
			r.says(r.events("unblock", "-"), line)
			r.is("c's state", r.read(state), "")
			if held {
				if !strings.HasPrefix(r.read(state+".lock/holder"), strconv.Itoa(os.Getpid())+" ") {
					t.Error("the lock is no longer its holder's")
				}
				return
			}
			if _, err := os.Stat(lock); !os.IsNotExist(err) {
				t.Errorf("c's lock is left: %v", err)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(r.read("hung")))
			if err != nil {
				t.Fatalf("the read never hung: %v", err)
			}
			if statusTestAlive(pid) {
				t.Errorf("the hung read, pid %d, still runs", pid)
			}
		})
	}
}

// movedStackedRepo is git for handover: it keeps each call's bound, and fails the first read past the ones
// that find the board's checkout, which have a bound of their own.
type movedStackedRepo struct {
	iface.Repo
	bound time.Duration
}

func (r *movedStackedRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	r.bound = c.Bound
	if slices.Contains(c.Args, "--verify") {
		return iface.GitResult{}, errors.New("no git")
	}
	return iface.GitResult{Stdout: "/b\n"}, nil
}

// If an entry passes its default bound, or another entry's, in place of the one its own variable sets, that
// variable does nothing: this goes red.
func TestMovedStackedWaitsReachTheirCalls(t *testing.T) {
	proj, board := unblockTestProject(t)
	c := &call{args: []string{filepath.Join(t.TempDir(), "h")}, stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, store: store.Files{},
		frame: frame{project: proj, board: board, env: map[string]string{frameEnvBoardPaths: "docs/stories/"}}}
	t.Setenv(unblockWaitVar, "7")
	t.Setenv(finishWaitVar, "8")
	t.Setenv(handoverWaitEnv, "9")
	b, err := c.unblockBoard()
	if err != nil || b.Wait != 7*time.Second {
		t.Errorf("unblock's bound is %s, %v; want 7s", b.Wait, err)
	}
	if got := finishBoard(c, context.Background()).Bound; got != 8*time.Second {
		t.Errorf("finish's and drop's bound is %s; want 8s", got)
	}
	repo := &movedStackedRepo{}
	if code := handoverCmd(c, handover.ReportDeps{Repo: repo}, os.Getenv); code == 0 || repo.bound != 9*time.Second {
		t.Errorf("handover's git ran under %s and it exited %d; want 9s and a failure", repo.bound, code)
	}
}
