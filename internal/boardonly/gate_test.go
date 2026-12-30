package boardonly

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	gateTestStory  = "board/stories/a.md"
	gateTestScript = "bin/x.sh"
	gateTestPlugin = `{"name": "p", "version": "1.0.0", "description": "d"}`
	gateTestBump   = `{"name": "p", "version": "1.1.0", "description": "d"}`
	gateTestOther  = "1111111111111111111111111111111111111111"
	gateTestBoard  = "every path is under board/"
	// gateTestHung is a read limit for the case whose gh never answers.
	gateTestHung = 50 * time.Millisecond
)

// gateTestRepo is a real git repo the test runs in, checked out as CI has it.
type gateTestRepo struct {
	t    *testing.T
	base string // main's one commit: a story, a board README, a script and plugin.json
}

func gateTestNew(t *testing.T) gateTestRepo {
	t.Helper()
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t",
		"GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"} {
		t.Setenv(k, v)
	}
	t.Chdir(t.TempDir())
	r := gateTestRepo{t: t}
	r.git("init", "-q", "-b", "main")
	for path, text := range map[string]string{gateTestStory: "story", "board/stories/README.md": "readme", gateTestScript: "echo x", gatePlugin: gateTestPlugin} {
		r.write(path, text)
	}
	r.base = r.commit("base")
	return r
}

func (r gateTestRepo) git(args ...string) string {
	r.t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r gateTestRepo) write(path, text string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text+"\n"), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// commit commits everything, nothing at all included, and gives the commit.
func (r gateTestRepo) commit(message string) string {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", message)
	return r.git("rev-parse", "HEAD")
}

// branch checks a new branch out at from and commits change's edits on it.
func (r gateTestRepo) branch(name, from string, change func()) string {
	r.t.Helper()
	r.git("checkout", "-q", "-B", name, from)
	if change != nil {
		change()
	}
	return r.commit(name)
}

// gateTestHost is a GitHub whose main has the commits tips and whose base has the check runs ci says,
// read by read; the last of each answers every read after it.
type gateTestHost struct {
	t              *testing.T
	base           string
	tips, ci       []string // a tip of "502" fails its read; ci is green, red, pending, 502 or hangs
	runs, statuses string   // the counts
	reads          int
}

func gateTestGreen(r gateTestRepo) *gateTestHost {
	return &gateTestHost{t: r.t, base: r.base, tips: []string{r.base}, ci: []string{"green"}, runs: "1", statuses: "0"}
}

func gateTestNext(answers *[]string) string {
	a := (*answers)[0]
	if len(*answers) > 1 {
		*answers = (*answers)[1:]
	}
	return a
}

func (h *gateTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.reads++
	if _, bounded := ctx.Deadline(); !bounded {
		h.t.Errorf("gh %v runs with no limit", args)
	}
	commit := "repos/o/r/commits/" + h.base
	answer := ""
	switch call := strings.Join(args, " "); call {
	case "api repos/o/r/commits/main --jq .sha":
		answer = gateTestNext(&h.tips)
	case "api " + commit + "/check-runs?per_page=1 --jq .total_count":
		answer = h.runs
	case "api " + commit + "/status?per_page=1 --jq .total_count":
		answer = h.statuses
	case "api --paginate " + commit + "/status?per_page=100":
		answer = `{"total_count": 0, "statuses": []}`
	case "api " + commit + "/check-runs?per_page=100":
		answer = gateTestNext(&h.ci)
		if answer == "hangs" {
			<-ctx.Done()
			return iface.GhResult{Exit: -1, CutShort: true}
		}
		if state, ok := map[string]string{"green": `"completed", "conclusion": "success"`, "red": `"completed", "conclusion": "failure"`,
			"pending": `"in_progress", "conclusion": null`}[answer]; ok {
			answer = `{"total_count": 1, "check_runs": [{"name": "test", "status": ` + state + `}]}`
		}
	default:
		h.t.Errorf("unexpected gh %s", call)
	}
	if answer == "502" {
		return iface.GhResult{Exit: 1, Stderr: []byte("gh: HTTP 502\n")}
	}
	return iface.GhResult{Stdout: []byte(answer + "\n")}
}

// gateTestRun is what the gate says of the checkout: its verdict, its waits and what it printed.
func gateTestRun(h *gateTestHost, in In, limit time.Duration) (skip bool, why string, waits []time.Duration, said string) {
	var out, errs bytes.Buffer
	d := Deps{Repo: git.Repo{}, Host: h, Sleep: func(w time.Duration) { waits = append(waits, w) }, ReadLimit: limit, Stdout: &out, Stderr: &errs}
	skip, why = Gate(d, in)
	return skip, why, waits, out.String() + errs.String()
}

// diff checks a verdict the diff alone gives, with no read of GitHub.
func (r gateTestRepo) diff(name string, in In, want bool, wantWhy string) {
	r.t.Helper()
	h := gateTestGreen(r)
	skip, why, _, said := gateTestRun(h, in, ReadLimit)
	if skip != want || why != wantWhy || h.reads != 0 {
		r.t.Errorf("%s: %t (%s) after %d gh reads; want %t (%s) after none\n%s", name, skip, why, h.reads, want, wantWhy, said)
	}
}

func (r gateTestRepo) in(base string) In { return In{Event: gateEvent, BaseSHA: base, Repo: "o/r"} }

// If a PR that changes anything but board files skipped CI's jobs, code would merge untested; if a
// board-only one did not, each story's plan would pay for a full run. Each goes red.
func TestGateDiff(t *testing.T) {
	r := gateTestNew(t)
	edit := func(paths ...string) func() {
		return func() {
			for _, p := range paths {
				r.write(p, "more")
			}
		}
	}
	for _, c := range []struct {
		name   string
		change func()
		want   bool
		why    string
	}{
		{"board paths only", edit(gateTestStory, "board/stories/b.md"), true, gateTestBoard},
		{"a mixed diff", edit(gateTestStory, gateTestScript), false, "bin/x.sh is outside board/"},
		{"a rename out of board/", func() { r.git("mv", gateTestStory, "bin/a.md") }, false, "bin/a.md is outside board/"},
		{"a rename into board/", func() { r.git("mv", gateTestScript, "board/x.sh") }, false, "bin/x.sh is outside board/"},
		{"an empty diff", nil, false, "the diff is empty"},
		{"a board README", edit("board/stories/README.md"), false, "board/stories/README.md is a board README, which a test checks"},
		{"a new board README", edit("board/epics/README.md"), false, "board/epics/README.md is a board README, which a test checks"},
		{"the board's own README", edit("board/README.md"), false, "board/README.md is a board README, which a test checks"},
		{"a folder that starts with board", edit("boards/a.md"), false, "boards/a.md is outside board/"},
		{"ci.yml", edit(gateTestStory, ".github/workflows/ci.yml"), false, ".github/workflows/ci.yml is outside board/"},
		{"the gate's command", edit(gateTestStory, "cmd/boardonly/main.go"), false, "cmd/boardonly/main.go is outside board/"},
		{"the gate's rules", edit(gateTestStory, "internal/boardonly/gate.go"), false, "internal/boardonly/gate.go is outside board/"},
	} {
		r.branch("pr", r.base, c.change)
		r.diff(c.name, r.in(r.base), c.want, c.why)
	}
	r.branch("pr", r.base, edit(gateTestStory))
	r.diff("a push", In{Event: "push", BaseSHA: r.base, Repo: "o/r"}, false, "a push run tests everything")
	r.diff("a local run", In{BaseSHA: r.base}, false, "a local run tests everything")
	r.diff("no base", r.in(""), false, "no base SHA")
	r.diff("a base that is no SHA", r.in("main"), false, "no base SHA")
	r.diff("a failed diff", r.in("dead"+strings.Repeat("0", 36)), false, "git diff against dead000 failed")
}

// If the gate counted main's own later changes as the PR's, a board-only PR behind main would run
// everything; if it compared a stacked PR with main, or missed the PR's own change beside main's, it
// would give the wrong verdict too. Each goes red.
func TestGateBase(t *testing.T) {
	r := gateTestNew(t)
	story, script := func() { r.write(gateTestStory, "more") }, func() { r.write("bin/y.sh", "y") }
	later := map[string]string{
		"bin":   r.branch("later-bin", r.base, func() { r.write(gateTestScript, "later") }),
		"board": r.branch("later-board", r.base, func() { r.write("board/stories/c.md", "later") }),
	}
	on := func(main string) { r.git("update-ref", gateOriginMain, main) }
	merge := func(ref string) { r.git("merge", "-q", "--no-edit", "--no-ff", ref) }

	on(later["bin"])
	r.branch("pr", r.base, story)
	merge("later-bin")
	r.diff("a board PR with a later main merged in", r.in(r.base), true, gateTestBoard)
	r.branch("pr", r.base, story)
	r.git("checkout", "-q", "--detach", "later-bin")
	merge("pr")
	r.diff("a board PR as GitHub merges it onto a later main", r.in(r.base), true, gateTestBoard)
	for kind, main := range later {
		on(main)
		r.branch("pr", r.base, script)
		merge(main)
		r.diff("a bin/ PR with a later "+kind+" main merged in", r.in(r.base), false, "bin/y.sh is outside board/")
	}
	stack := r.branch("stack", r.base, script)
	r.branch("pr", stack, story)
	r.diff("a board PR stacked on a base main does not hold", r.in(stack), true, gateTestBoard)
}

// If plugin.json's change could carry more than a greater version, a release PR would merge a
// manifest no job tested: each goes red.
func TestGatePlugin(t *testing.T) {
	r := gateTestNew(t)
	bare := r.branch("bare", r.base, func() { r.git("rm", "-q", gatePlugin) })
	for _, c := range []struct{ name, base, text, why string }{
		{"another field changed", r.base, `{"name": "p", "version": "1.1.0", "description": "e"}`, "it changes more of " + gatePlugin + " than its version; " +
			"if main changed plugin.json after the release branch was cut, merge origin/main into it and retry"},
		{"a version of two fields", r.base, `{"name": "p", "version": "1.2", "description": "d"}`, "its version '1.2' is not MAJOR.MINOR.PATCH"},
		{"an older version", r.base, `{"name": "p", "version": "0.9.0", "description": "d"}`, "its version 0.9.0 is not greater than '1.0.0' on main"},
		{"no JSON", r.base, "{", "cannot read " + gatePlugin + " as JSON"},
		{"text after the object", r.base, gateTestBump + " more", "cannot read " + gatePlugin + " as JSON"},
	} {
		r.branch("pr", c.base, func() { r.write(gatePlugin, c.text) })
		r.diff(c.name, r.in(c.base), false, gatePlugin+": "+c.why)
	}
	r.branch("pr", r.base, func() { r.git("rm", "-q", gatePlugin) })
	r.diff("plugin.json deleted", r.in(r.base), false, "cannot read "+gatePlugin+" on the PR")
	r.branch("pr", bare, func() { r.write(gatePlugin, gateTestBump) })
	r.diff("plugin.json added", r.in(bare), false, "cannot read "+gatePlugin+" on the base")
}

// A release may skip CI's jobs only when main's CI passed on the very commit it releases. If the gate
// took anything else for green, a broken main would ship; if it read or waited past its bound, 22
// runners would hold. Each case names the reads and the waits that led to its verdict.
func TestGateRelease(t *testing.T) {
	r := gateTestNew(t)
	r.branch("pr", r.base, func() {
		r.write(gatePlugin, gateTestBump)
		r.git("rm", "-q", gateTestStory)
	})
	short := r.base[:7]
	on := "main's CI on " + short
	for _, c := range []struct {
		name         string
		set          func(h *gateTestHost)
		want         bool
		reads, waits int
		why, said    string // what the reason, and what the gate printed, holds
	}{
		{name: "a green, current base", want: true, reads: 6, why: "a version-only release on main's latest, green commit"},
		{name: "a base behind main", set: func(h *gateTestHost) { h.tips = []string{gateTestOther} }, reads: 1,
			why: "the base " + short + " is not main's latest commit 1111111"},
		{name: "a tip that cannot be read", set: func(h *gateTestHost) { h.tips = []string{"502"} }, reads: 1,
			why: "gh cannot read main's latest commit", said: "gh: HTTP 502"},
		{name: "pending, then green", set: func(h *gateTestHost) { h.ci = []string{"pending", "green"} }, want: true, reads: 8, waits: 1,
			why: "green commit", said: on + " still runs (test (in_progress)); read 1 of 5, the next in 240 s"},
		{name: "green after main moved", set: func(h *gateTestHost) { h.ci, h.tips = []string{"pending", "green"}, []string{r.base, gateTestOther} },
			reads: 8, waits: 1, why: "main moved from " + short + " to 1111111 while its CI ran"},
		{name: "green, then a tip that cannot be read", set: func(h *gateTestHost) { h.ci, h.tips = []string{"pending", "green"}, []string{r.base, "502"} },
			reads: 8, waits: 1, why: "gh cannot read main's latest commit again once its CI on " + short + " was green"},
		{name: "pending, then red", set: func(h *gateTestHost) { h.ci = []string{"pending", "red"} }, reads: 7, waits: 1, why: on + " is red: test (failure)"},
		{name: "pending, then a failed read", set: func(h *gateTestHost) { h.ci = []string{"pending", "502"} }, reads: 6, waits: 1,
			why: on + " cannot be read: error "},
		{name: "a read cut at its limit", set: func(h *gateTestHost) { h.ci = []string{"hangs"} }, reads: 4,
			why: on + " cannot be read: the read took over 0.05 s"},
		{name: "pending on every try", set: func(h *gateTestHost) { h.ci = []string{"pending"} }, reads: 13, waits: 4,
			why: on + " still runs after 5 reads 240 s apart, the cap: test (in_progress)"},
		{name: "81 check runs", set: func(h *gateTestHost) { h.runs = "81" }, reads: 2, why: short + " has 81 check-runs items, over the 80 the gate reads"},
		{name: "80 of each", set: func(h *gateTestHost) { h.runs, h.statuses = "80", "80" }, want: true, reads: 6, why: "green commit"},
		{name: "81 statuses", set: func(h *gateTestHost) { h.statuses = "81" }, reads: 3, why: short + " has 81 status items, over the 80 the gate reads"},
		{name: "a count that is no number", set: func(h *gateTestHost) { h.runs = "null" }, reads: 2,
			why: "the check-runs count on " + short + ", 'null', is not a whole number"},
		{name: "a count that cannot be read", set: func(h *gateTestHost) { h.runs = "502" }, reads: 2, why: "gh cannot count the check-runs items on " + short},
	} {
		h, limit := gateTestGreen(r), ReadLimit
		if c.set != nil {
			c.set(h)
		}
		if slices.Contains(h.ci, "hangs") {
			limit = gateTestHung
		}
		skip, why, waits, said := gateTestRun(h, r.in(r.base), limit)
		if skip != c.want || !strings.Contains(why, c.why) || !strings.Contains(said, c.said) {
			t.Errorf("%s: %t (%s), printing %q; want %t (%s), printing %q", c.name, skip, why, said, c.want, c.why, c.said)
		}
		if h.reads != c.reads || len(waits) != c.waits || slices.ContainsFunc(waits, func(w time.Duration) bool { return w != 240*time.Second }) {
			t.Errorf("%s: %d gh reads and waits of %v; want %d reads and %d waits of 240 s", c.name, h.reads, waits, c.reads, c.waits)
		}
	}
}
