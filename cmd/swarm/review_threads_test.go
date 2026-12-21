package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/review"
)

const reviewThreadsTestURL = "https://github.com/o/svc/pull/10"

// reviewThreadsTestPage is a page of PR 10's threads: a bot's open one on a.go:12, and an open one the
// login "machine" opened, a user account.
const reviewThreadsTestPage = `{"data":{"repository":{"pullRequest":{"headRefOid":"1111111111111111111111111111111111111111",` +
	`"reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[` +
	`{"id":"T1","isResolved":false,"path":"a.go","line":12,"comments":{"nodes":[{"body":"Leaks a pid.","author":{"__typename":"Bot","login":"coderabbitai"}}]}},` +
	`{"id":"T2","isResolved":false,"path":"b.go","line":3,"comments":{"nodes":[{"body":"Rename?","author":{"__typename":"User","login":"machine"}}]}}]}}}}}`

// reviewThreadsTestGh answers each threads read with page, or fails every call with fail, answers a
// reply as posted and a resolve as resolved, and logs each call's last argument.
type reviewThreadsTestGh struct {
	page, fail string
	calls      *[]string
}

func (h reviewThreadsTestGh) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, args[len(args)-1])
	switch {
	case h.fail != "":
		return iface.GhResult{Exit: 1, Stderr: []byte(h.fail)}
	case strings.Contains(strings.Join(args, " "), "resolveReviewThread"):
		return iface.GhResult{Stdout: []byte(`{"data":{"resolveReviewThread":{"thread":{"isResolved":true}}}}`)}
	case strings.Contains(strings.Join(args, " "), "addPullRequestReviewThreadReply"):
		return iface.GhResult{Stdout: []byte(`{"data":{}}`)}
	}
	return iface.GhResult{Stdout: []byte(h.page)}
}

// reviewThreadsTestRun runs the _review-threads entry with args and bot_logins set to bots, through
// h, and gives its exit code, stdout, stderr and the calls' last arguments.
func reviewThreadsTestRun(t *testing.T, h reviewThreadsTestGh, bots string, args ...string) (int, string, string, []string) {
	t.Helper()
	var out, errs strings.Builder
	var calls []string
	h.calls = &calls
	c := &call{args: args, stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: t.TempDir(), settings: []setting{{key: reviewThreadsBotsKey, value: bots}}}}
	return reviewThreads(c, h), out.String(), errs.String(), calls
}

// The review brief acts on _review-threads' exit and lines. If an open bot thread stopped exiting 1, a
// person's thread started to (or bot_logins stopped making one a bot's), a failed read exited 0 as
// none, or a line stopped naming the thread's path, line, first line, bot and id, the review agent
// would pass with a bot's point open or never pass, and a row goes red.
func TestReviewThreadsExitsSayWhatIsOpen(t *testing.T) {
	bot := "open review-bot thread: a.go:12: Leaks a pid. (coderabbitai, thread T1)\n"
	for _, c := range []struct {
		name, page, fail, bots, out string
		code                        int
	}{
		{"a bot's open thread", reviewThreadsTestPage, "", "", bot, reviewThreadsOpen},
		{"and one bot_logins names", reviewThreadsTestPage, "", "machine", bot + "open review-bot thread: b.go:3: Rename? (machine, thread T2)\n", reviewThreadsOpen},
		{"none open", strings.Replace(reviewThreadsTestPage, `"Bot"`, `"User"`, 1), "", "", "no open review-bot thread on " + reviewThreadsTestURL + "\n", 0},
		{"a failed read", "", "HTTP 502", "", "could not read the review threads of " + reviewThreadsTestURL + ": gh api graphql failed (exit 1): HTTP 502\n", reviewThreadsFailed},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, out, _, _ := reviewThreadsTestRun(t, reviewThreadsTestGh{page: c.page, fail: c.fail}, c.bots, reviewThreadsTestURL)
			if code != c.code || out != c.out {
				t.Errorf("_review-threads gave %d, %q; want %d, %q", code, out, c.code, c.out)
			}
		})
	}
	if code, _, _, calls := reviewThreadsTestRun(t, reviewThreadsTestGh{}, "", "not-a-url"); code != exitUsage || len(calls) != 0 {
		t.Errorf("a bad URL gave %d after %d gh calls; want %d after none", code, len(calls), exitUsage)
	}
}

// If --resolve wrote to a thread a person opened, or with an empty reply, a person's review could be
// dismissed with no word, and a row goes red: each is refused with exitUsage before any write. One
// open bot thread is answered with the file's text and resolved.
func TestReviewThreadsResolveRefusesAPersonsThread(t *testing.T) {
	dir := t.TempDir()
	reply, empty := filepath.Join(dir, "reply.md"), filepath.Join(dir, "empty.md")
	for p, text := range map[string]string{reply: "Fixed in abc1234.\n", empty: "\n"} {
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, id, file, out string
		code, writes        int
	}{
		{"a bot's thread", "T1", reply, "resolved: " + reviewThreadsTestURL + " thread T1, a.go:12: Leaks a pid.\n", 0, 2},
		{"a person's thread", "T2", reply, "", exitUsage, 0},
		{"an empty reply", "T1", empty, "", exitUsage, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, out, _, calls := reviewThreadsTestRun(t, reviewThreadsTestGh{page: reviewThreadsTestPage}, "",
				reviewThreadsResolve, reviewThreadsTestURL, c.id, c.file)
			writes := 0 // the calls past the read of the PR's threads, which ends on its number
			for _, a := range calls {
				if !strings.HasPrefix(a, "number=") {
					writes++
				}
			}
			if code != c.code || out != c.out || writes != c.writes {
				t.Errorf("--resolve gave %d, %q with %d writes (%q); want %d, %q with %d", code, out, writes, calls, c.code, c.out, c.writes)
			}
		})
	}
}

// _review-gate prints each gate's text, as the review brief gives it. If a form stopped printing its
// gate, or the bot gate stopped reading codex_minutes, a lead's run of it would lose that step, and this
// goes red.
func TestReviewGatePrintsEachGate(t *testing.T) {
	run := func(args ...string) (int, string) {
		var out, errs strings.Builder
		c := &call{args: args, stdout: &out, stderr: &errs, store: store.Files{},
			frame: frame{settings: []setting{{key: reviewThreadsMinutesKey, value: "9"}}}}
		return reviewThreadsGates(c), out.String()
	}
	head := strings.Repeat("1", 40)
	code, out := run(reviewThreadsGateBot, reviewThreadsTestURL, head, "sw", "every story", "codex = off")
	gate := review.BotGate{URL: reviewThreadsTestURL, Head: head, Swarm: "sw", OffFor: "every story", Off: "codex = off", Minutes: 9}
	if want := gate.Text() + "\n"; code != 0 || out != want {
		t.Errorf("bot gave %d:\n%s\nwant 0:\n%s", code, out, want)
	}
	code, out = run(reviewThreadsGateOne, reviewThreadsTestURL, "sw")
	if want := review.ThreadsGate(reviewThreadsTestURL, "sw") + "\n"; code != 0 || out != want {
		t.Errorf("threads gave %d:\n%s\nwant 0:\n%s", code, out, want)
	}
	if code, _ := run(reviewThreadsGateOne, "not-a-url", "sw"); code != exitUsage {
		t.Errorf("a bad URL gave %d; want %d", code, exitUsage)
	}
}
