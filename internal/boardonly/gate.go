// Package boardonly holds the rules of CI's board-only gate: whether the jobs that run it may skip
// the rest of their steps for a pull request. cmd/boardonly runs it. No workflow does yet: until one
// does, scripts/board-only.sh is the gate CI runs, and the two give the same verdicts.
package boardonly

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// ReadLimit is how long one read of GitHub may take: one gh call, or one whole read of main's CI.
const ReadLimit = 60 * time.Second

const (
	gateEvent      = "pull_request" // the one event whose diff is judged
	gateBoard      = "board/"
	gateReadme     = "/README.md"
	gatePlugin     = ".claude-plugin/plugin.json"
	gateMain       = "main"
	gateOriginMain = "refs/remotes/origin/" + gateMain
	gateGitLimit   = 60 * time.Second  // how long one git call may take
	gatePoll       = 240 * time.Second // between reads of main's CI on the base
	gateTries      = 5                 // reads of main's CI on the base
	// gateMaxItems is how many check runs, and how many statuses, the base may have: a count that grows
	// while CI adds jobs then stays in one page of 100.
	gateMaxItems = 80
	gateShort    = 7 // the characters of a SHA a reason names
)

// The exits of merge.CIGate's gate mode (internal/merge/head.go) that are a verdict on main's CI.
const (
	gateGreen   = 0
	gateRed     = 1
	gateWaiting = 2
)

var (
	gateSHA   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	gateCount = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})$`)
)

// Deps is what the gate works through.
type Deps struct {
	Repo  iface.Repo // the checkout is the folder the process runs in
	Host  iface.CodeHost
	Sleep func(time.Duration)
	// ReadLimit bounds each read of GitHub: the package's ReadLimit, or less in a test.
	ReadLimit time.Duration
	Stdout    io.Writer // the lines that say what the gate compares with and what it waits for
	Stderr    io.Writer // what a git or gh that failed wrote to its own
}

// In is the run the gate judges.
type In struct {
	Event   string // GITHUB_EVENT_NAME, "" for a local run
	BaseSHA string // the pull request event's base SHA
	Repo    string // owner/name
}

// gate is one run past its first checks: base is the commit the pull request's changes count from.
type gate struct {
	Deps
	repo, base string
}

// Gate says whether the jobs' later steps may skip, and why. A pull request may skip when every path
// it changes (a renamed file's old path too) is under board/ and is no board README, which a test
// checks. It may skip too when the only other path is plugin.json, changed in nothing but a greater
// version, and the base is main's latest commit with green CI: the code released is then the code main
// tested. A read that fails, and anything the gate does not know, runs everything.
func Gate(d Deps, in In) (skip bool, why string) {
	if in.Event != gateEvent {
		event := in.Event
		if event == "" {
			event = "local"
		}
		return false, "a " + event + " run tests everything"
	}
	if !gateSHA.MatchString(in.BaseSHA) {
		return false, "no base SHA"
	}
	g := gate{Deps: d, repo: in.Repo}
	g.base = g.newerBase(in.BaseSHA)
	paths, ok := g.git("diff", "--name-only", "--no-renames", g.base+"...HEAD")
	if !ok {
		return false, "git diff against " + gateCut(g.base) + " failed"
	}
	bump, why := gatePaths(paths)
	if why != "" {
		return false, why
	}
	if !bump {
		return true, "every path is under " + gateBoard
	}
	for _, refusal := range []func() string{g.bump, g.onMain, g.fewItems, g.green, g.stillOnMain} {
		if why := refusal(); why != "" {
			return false, why
		}
	}
	return true, "a version-only release on " + gateMain + "'s latest, green commit"
}

// newerBase is where HEAD meets main's latest fetched commit when that commit holds the event's base,
// else the event's base. The event's base can lag main: GitHub checks out a merge onto main's newer
// tip, or the branch has main merged in, and a diff from the older base counts main's own changes as
// the pull request's. A base main does not hold, such as a stacked one, is kept.
func (g gate) newerBase(event string) string {
	newer, ok := g.gitQuiet("merge-base", gateOriginMain, "HEAD")
	if !ok || newer == event {
		return event
	}
	if _, ok := g.gitQuiet("merge-base", "--is-ancestor", event, newer); !ok {
		return event
	}
	g.say("comparing with %s, where HEAD meets %s, not the event's older base %s", gateCut(newer), gateMain, gateCut(event))
	return newer
}

// gatePaths judges a diff's paths, one to a line: whether plugin.json is among them, or why one of
// them runs everything.
func gatePaths(paths string) (bump bool, why string) {
	if paths == "" {
		return false, "the diff is empty"
	}
	for _, p := range strings.Split(paths, "\n") {
		switch board := strings.HasPrefix(p, gateBoard); {
		case board && strings.HasSuffix(p, gateReadme):
			return false, p + " is a board README, which a test checks"
		case board:
		case p == gatePlugin:
			bump = true
		default:
			return false, p + " is outside " + gateBoard
		}
	}
	return bump, ""
}

// bump is why plugin.json's change is more than a greater version, or "".
func (g gate) bump() string {
	old, ok := g.git("show", g.base+":"+gatePlugin)
	if !ok {
		return "cannot read " + gatePlugin + " on the base"
	}
	head, ok := g.git("show", "HEAD:"+gatePlugin)
	if !ok {
		return "cannot read " + gatePlugin + " on the PR"
	}
	if why := release.CheckCompare(old, head, gateMain); why != "" {
		return gatePlugin + ": " + why
	}
	return ""
}

// onMain is why the base is not main's latest commit, or "".
func (g gate) onMain() string {
	tip, ok := g.tip()
	if !ok {
		return "gh cannot read " + gateMain + "'s latest commit"
	}
	if tip != g.base {
		return "the base " + gateCut(g.base) + " is not " + gateMain + "'s latest commit " + gateCut(tip)
	}
	return ""
}

// stillOnMain is onMain once main's CI was green, for a main that moved during the wait.
func (g gate) stillOnMain() string {
	tip, ok := g.tip()
	if !ok {
		return "gh cannot read " + gateMain + "'s latest commit again once its CI on " + gateCut(g.base) + " was green"
	}
	if tip != g.base {
		return gateMain + " moved from " + gateCut(g.base) + " to " + gateCut(tip) + " while its CI ran"
	}
	return ""
}

// fewItems is why the base's check runs or statuses are too many to read on each try, or "".
func (g gate) fewItems() string {
	for _, kind := range []string{"check-runs", "status"} {
		n, ok := g.gh("api", "repos/"+g.repo+"/commits/"+g.base+"/"+kind+"?per_page=1", "--jq", ".total_count")
		if !ok {
			return "gh cannot count the " + kind + " items on " + gateCut(g.base)
		}
		count, err := strconv.Atoi(n)
		if !gateCount.MatchString(n) || err != nil {
			return fmt.Sprintf("the %s count on %s, '%s', is not a whole number", kind, gateCut(g.base), n)
		}
		if count > gateMaxItems {
			return fmt.Sprintf("%s has %d %s items, over the %d the gate reads", gateCut(g.base), count, kind, gateMaxItems)
		}
	}
	return ""
}

// green waits a bounded time for main's CI on the base, and is why it did not end green, or "".
func (g gate) green() string {
	on := gateMain + "'s CI on " + gateCut(g.base)
	for try := 1; ; try++ {
		code, why := g.readCI()
		switch {
		case code == gateGreen:
			return ""
		case code == gateRed:
			return on + " is red: " + why
		case code != gateWaiting:
			return on + " cannot be read: " + why
		case try == gateTries:
			return fmt.Sprintf("%s still runs after %d reads %.0f s apart, the cap: %s", on, try, gatePoll.Seconds(), why)
		}
		g.say("%s still runs (%s); read %d of %d, the next in %.0f s", on, why, try, gateTries, gatePoll.Seconds())
		g.Sleep(gatePoll)
	}
}

// readCI is one read of main's CI on the base: merge.CIGate's exit and what it printed, or that the
// read ran past its limit. Its environment is empty, so no poll cache answers for GitHub.
func (g gate) readCI() (code int, why string) {
	ctx, cancel := context.WithTimeout(context.Background(), g.ReadLimit)
	defer cancel()
	var out bytes.Buffer
	code = merge.CIGate(merge.Deps{Host: g.Host, Getenv: func(string) string { return "" }, Stdout: &out, Context: ctx},
		[]string{"gate", g.repo, g.base})
	why = strings.TrimRight(out.String(), "\n")
	if code > gateWaiting && ctx.Err() != nil {
		why = fmt.Sprintf("the read took over %v s (%s)", g.ReadLimit.Seconds(), why)
	}
	return code, why
}

// tip is main's latest commit on GitHub.
func (g gate) tip() (string, bool) {
	return g.gh("api", "repos/"+g.repo+"/commits/"+gateMain, "--jq", ".sha")
}

// gh is what one gh call printed, and whether it exited 0 within the limit.
func (g gate) gh(args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), g.ReadLimit)
	defer cancel()
	r := g.Host.Run(ctx, args...)
	if r.Exit != 0 {
		_, _ = g.Stderr.Write(r.Stderr)
		return "", false
	}
	return strings.TrimRight(string(r.Stdout), "\n"), true
}

// git is gitQuiet, with what a git that failed wrote to its stderr passed on.
func (g gate) git(args ...string) (string, bool) {
	r, err := g.Repo.Run(iface.GitCall{Dir: ".", Bound: gateGitLimit, Args: args})
	if err != nil || r.TimedOut || r.Code != 0 {
		_, _ = io.WriteString(g.Stderr, r.Stderr)
		return "", false
	}
	return strings.TrimRight(r.Stdout, "\n"), true
}

// gitQuiet is what one git call printed, and whether it exited 0 within its limit, for a call whose
// failure is an answer: no origin/main, or a commit that is no ancestor.
func (g gate) gitQuiet(args ...string) (string, bool) {
	g.Stderr = io.Discard
	return g.git(args...)
}

// say prints a line that is no verdict.
func (g gate) say(format string, args ...any) {
	_, _ = fmt.Fprintf(g.Stdout, "board-only: "+format+"\n", args...)
}

// gateCut is a SHA's first characters, as a reason names it.
func gateCut(sha string) string { return sha[:min(len(sha), gateShort)] }
