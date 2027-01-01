package reconcile

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// buildTestData holds the cases of record.sh, the rows the bash gave for them and the git fixture both
// sides run.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/reconcile/testdata/build/record.sh
const buildTestData = "testdata/build/"

// buildTestURL is the merged PR of every case, in the repo o/r.
const buildTestURL = "https://github.com/o/r/pull/7"

// buildTestMax is AGENT_NAME_MAX.
const buildTestMax = 32

// buildCase is one cases.tsv row over record.sh's defaults.
type buildCase struct {
	rule, name string
	v          map[string]string
}

// buildTestCase is a case with record.sh's defaults and the given <key>=<value> fields over them.
func buildTestCase(rule, name string, fields ...string) buildCase {
	c := buildCase{rule, name, map[string]string{"slug": "s", "wt": "at", "upstream": "current", "batch": "unasked",
		"gh_open": "0", "gh_row": "merged", "in_repo": "1", "env": "1", "pane": "w:p9", "roles": "review",
		"records": "w:p1 review-s;w:p2 s", "agents": "review-s w:p1 idle", "list": "ok", "state": "idle",
		"close": "closed", "clear": "ok", "shut": "closed", "retire": "ok", "idle": "0"}}
	for _, f := range fields {
		k, v, _ := strings.Cut(f, "=")
		c.v[k] = v
	}
	return c
}

// buildRig is one case's project, its BuildDeps, and what the fakes saw.
type buildRig struct {
	t          *testing.T
	c          buildCase
	root, head string
	d          BuildDeps
	out, err   strings.Builder
	ghStderr   string                    // what a gh that fails says
	ghCut      bool                      // a gh that fails is cut short in place of exiting 1
	reset      string                    // what gh api rate_limit prints
	rest       map[string]iface.GhResult // REST's list of the branch's PRs by state; one it lacks is refused
	deadlines  []time.Duration
	herdrWaits []time.Duration
}

func newBuildRig(t *testing.T, c buildCase) *buildRig {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := &buildRig{t: t, c: c, root: t.TempDir(), ghStderr: "HTTP 502\n"}
	project := r.root + "/project"
	if strings.Contains("bkuh", c.rule) {
		out, err := exec.Command("bash", buildTestData+"fixture.sh", r.root, c.v["wt"], c.v["upstream"]).CombinedOutput()
		if err != nil {
			t.Fatalf("fixture.sh: %v\n%s", err, out)
		}
		r.head = strings.TrimSpace(string(out))
	}
	r.write("project/board/stories/"+c.v["slug"]+".md", "---\nrepo: "+c.v["repo"]+"\n---\n")
	r.write("state/tab", strings.ReplaceAll(c.v["records"], ";", "\n")+"\n")
	if c.v["tmp"] != "" {
		r.write("state/tab.tmp", c.v["tmp"]+"\n")
	}
	session, log := "sid", ""
	if c.v["state"] == "herdr" {
		session = "-"
	}
	for _, role := range strings.FieldsFunc(c.v["roles"], func(c rune) bool { return c == ',' }) {
		log += "t\t" + role + "\t" + agentnames.Cut("review-"+c.v["slug"], buildTestMax) + "\tclaude\tm\te\t" + session + "\n"
	}
	r.write("agents.tsv", log)
	r.d = BuildDeps{
		FM:          frontmatter.Reader{Store: store.Files{}, Board: project + "/board", ProjectDir: project},
		ReposDir:    r.root + "/repos",
		BoardInRepo: c.v["in_repo"] == "1",
		Repo:        git.Repo{}, Host: r, Branch: r.branch,
		InHerdr: c.v["env"] == "1", PaneID: c.v["pane"], Herdr: r.herdr,
		Names: agentnames.Deps{Names: r, Sessions: r.sessions, State: r.root + "/state", Panes: r.root + "/panes",
			Retired: r.root + "/retired.tsv", Agents: r.root + "/agents.tsv", Max: buildTestMax},
		CloseBuilder: func(slug string) (bool, error) {
			r.say("close_agent " + slug)
			return c.v["close"] == "kept", r.dies("close")
		},
		ClearBuild: func(slug, why, prs string) error {
			r.say("clear_build " + slug + "|" + why + "|" + prs)
			return r.dies("clear")
		},
		Shut:    r.shut,
		Archive: func(name string) { r.say("archive_session " + name) },
		CloseWhenIdle: func(name, pane string) int {
			r.say("close_when_idle " + name + " " + pane)
			code, _ := strconv.Atoi(c.v["idle"])
			return code
		},
		Out: &r.out, Err: &r.err,
	}
	return r
}

func (r *buildRig) write(rel, text string) {
	r.t.Helper()
	p := filepath.Join(r.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *buildRig) say(line string) { _, _ = fmt.Fprintln(&r.out, line) }

// dies is the die of the stub key names, when the case has it die.
func (r *buildRig) dies(key string) error {
	if r.c.v[key] == "die" {
		return errors.New(key + " died")
	}
	return nil
}

func (r *buildRig) shut(name string) (closeagent.ShutResult, error) {
	r.say("shut_agent " + name)
	ends := map[string]closeagent.ShutResult{"closed": closeagent.ShutClosed, "kept": closeagent.ShutKept,
		"refused": closeagent.ShutRefused, "die": closeagent.ShutKept}
	return ends[r.c.v["shut"]], r.dies("shut")
}

// branch is what the batch read of the story's branch.
func (r *buildRig) branch(slug string) (url, head, nwo string) {
	switch r.c.v["batch"] {
	case "asked":
		return "", "", "o/r"
	case "dash":
		return "-", "-", "o/r"
	case "merged":
		return buildTestURL, r.head, "o/r"
	}
	return "", "", ""
}

// herdr is herdr agent list as record.sh's stub prints it.
func (r *buildRig) herdr(bound time.Duration) ([]byte, error) {
	r.herdrWaits = append(r.herdrWaits, bound)
	switch r.c.v["list"] {
	case "fail":
		return nil, errors.New("exit status 1")
	case "bad":
		return []byte(`{"result":{}}`), nil
	case "object":
		return []byte(`{"result":{"agents":{}}}`), nil
	}
	var agents []string
	for _, a := range strings.Split(r.c.v["agents"], ";") {
		if w := strings.Fields(a); len(w) == 3 {
			agents = append(agents, fmt.Sprintf(`{"name":%q,"pane_id":%q,"agent_status":%q}`, w[0], w[1], w[2]))
		}
	}
	return []byte(`{"result":{"agents":[` + strings.Join(agents, ",") + `]}}`), nil
}

func (r *buildRig) RenameAgent(_, _ string, bound time.Duration) error {
	r.herdrWaits = append(r.herdrWaits, bound)
	if r.c.v["retire"] == "fail" {
		return errors.New("exit status 1")
	}
	return nil
}

// sessions is claude agents --json with the case's state for the review agent's session.
func (r *buildRig) sessions() (string, bool) {
	status, why, _ := strings.Cut(r.c.v["state"], ": ")
	switch status {
	case "unknown":
		return "", false
	case "gone", "herdr":
		return "[]", true
	}
	return fmt.Sprintf(`[{"sessionId":"sid","status":%q,"waitingFor":%q}]`, status, why), true
}

// Run is gh as record.sh's stub answers it, and gh api rate_limit, which prints reset.
func (r *buildRig) Run(ctx context.Context, args ...string) iface.GhResult {
	left := time.Duration(-1)
	if at, ok := ctx.Deadline(); ok {
		left = time.Until(at)
	}
	r.deadlines = append(r.deadlines, left)
	what, say := "", ""
	switch strings.Join(args, " ") {
	case "pr list -R o/r --head story/s --state open --json url --jq length":
		what, say = "open", r.c.v["gh_open"]+"\n"
	case `pr list -R o/r --head story/s --state merged --json url,headRefOid --jq .[0] // empty | "\(.url) \(.headRefOid)"`:
		what = "merged"
		if r.c.v["gh_row"] != "none" {
			say = buildTestURL + " " + r.head + "\n"
		}
	case `api rate_limit --jq .resources.graphql | select(.remaining == 0) | "\(.reset) \(.reset | todate)"`:
		return iface.GhResult{Stdout: []byte(r.reset)}
	case `api rate_limit --jq .resources.core | select(.remaining == 0) | "\(.reset) \(.reset | todate)"`:
		return iface.GhResult{}
	case "api repos/o/r/pulls?state=open&head=o%3Astory%2Fs&per_page=100":
		return r.restList("open")
	case "api repos/o/r/pulls?state=closed&head=o%3Astory%2Fs&per_page=100":
		return r.restList("closed")
	default:
		r.t.Errorf("unexpected gh %q", args)
	}
	if r.c.v["gh_fail"] != what {
		return iface.GhResult{Stdout: []byte(say)}
	}
	if r.ghCut {
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return iface.GhResult{Exit: 1, Stderr: []byte(r.ghStderr)}
}

// restList is REST's list of the branch's PRs in state.
func (r *buildRig) restList(state string) iface.GhResult {
	if res, ok := r.rest[state]; ok {
		return res
	}
	return iface.GhResult{Exit: 1, Stderr: []byte("gh: API rate limit exceeded for user ID 1. (HTTP 403)\n")}
}

// item is the case's story file.
func (r *buildRig) item() string { return r.d.FM.Board + "/stories/" + r.c.v["slug"] + ".md" }

// run runs the case's rule and gives it as record.sh wrote a row: the status, stdout and stderr.
func (r *buildRig) run() string {
	status := "0"
	truth := func(ok bool) {
		if !ok {
			status = "1"
		}
	}
	slug := r.c.v["slug"]
	switch r.c.rule {
	case "b":
		url, err := r.d.BranchMerged(r.item())
		truth(err == nil)
		if url != "" {
			r.say(url)
		}
	case "k":
		why, err := r.d.KeptBuild(r.item())
		truth(why != "")
		if errors.Is(err, ErrBuildUnread) {
			status = "2"
		}
		if why != "" {
			r.say(why)
		}
	case "u":
		truth(r.d.HasUpstream())
	case "h":
		truth(r.d.BehindUpstream())
	case "m":
		kept, err := r.d.MergedBuild(slug)
		truth(err == nil)
		if err != nil {
			r.err.WriteString("swarm: " + err.Error() + "\n")
		}
		if kept {
			status += " kept"
		}
	case "r":
		r.d.MergedReview(slug)
	case "n":
		r.d.HandedReview(slug)
	}
	return status + "\t" + r.quote(r.out.String()) + "\t" + r.quote(buildTestOwn(r.err.String()))
}

// quote is text Go-quoted without its quotes, the case's root written ROOT.
func (r *buildRig) quote(text string) string {
	q := strconv.Quote(strings.ReplaceAll(text, r.root, "ROOT"))
	return q[1 : len(q)-1]
}

// buildTestOwn is stderr without git's own lines, as record.sh leaves them out: fatal: and what follows.
func buildTestOwn(stderr string) string {
	var b strings.Builder
	skip := false
	for line := range strings.Lines(stderr) {
		skip = skip || strings.HasPrefix(line, "fatal: ")
		for _, own := range []string{"reconcile: ", "review-", "swarm: "} {
			skip = skip && !strings.HasPrefix(line, own)
		}
		if !skip {
			b.WriteString(line)
		}
	}
	return b.String()
}

// TestBuildRecorded runs each rule over each case record.sh ran the bash over, on the same git repos,
// and wants the bash's status, stdout and stderr.
func TestBuildRecorded(t *testing.T) {
	cases, want := buildTestLines(t, "cases.tsv"), buildTestLines(t, "expected.tsv")
	if len(cases) == 0 || len(cases) != len(want) {
		t.Fatalf("cases.tsv has %d cases and expected.tsv %d rows", len(cases), len(want))
	}
	for i, line := range cases {
		f := strings.Split(line, "\t")
		t.Run(f[0]+"-"+f[1], func(t *testing.T) {
			r := newBuildRig(t, buildTestCase(f[0], f[1], f[2:]...))
			if got := f[0] + "\t" + f[1] + "\t" + r.run(); got != want[i] {
				t.Errorf("got  %s\nbash %s", got, want[i])
			}
		})
	}
}

func buildTestLines(t *testing.T, name string) []string {
	t.Helper()
	data, err := os.ReadFile(buildTestData + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// TestBuildRateLimit holds a gh pr list GitHub's rate limit refused, and its REST form too, as its own error,
// naming the reset when GitHub gives one, from BranchMerged and through KeptBuild, and never as an unread branch.
func TestBuildRateLimit(t *testing.T) {
	const spent = "GraphQL: API rate limit already exceeded for user ID 1.\n"
	cases := []struct{ name, fail, stderr, reset, want string }{
		{"open read", "open", spent, "1797170700 2026-12-13T14:05:00Z\n",
			"GitHub's rate limit refused a read of the PRs; the budget resets at 2026-12-13T14:05:00Z, so run it again after that"},
		{"merged read", "merged", spent, "1797170700 2026-12-13T14:05:00Z\n",
			"GitHub's rate limit refused a read of the PRs; the budget resets at 2026-12-13T14:05:00Z, so run it again after that"},
		{"secondary", "open", "HTTP 403: You have exceeded a secondary rate limit.\n", "",
			"GitHub's rate limit refused a read of the PRs, and gave no reset time; run it again in a few minutes"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newBuildRig(t, buildTestCase("b", c.name, "batch=asked", "gh_fail="+c.fail))
			r.ghStderr, r.reset = c.stderr, c.reset
			_, merged := r.d.BranchMerged(r.item())
			_, kept := r.d.KeptBuild(r.item())
			for rule, err := range map[string]error{"BranchMerged": merged, "KeptBuild": kept} {
				var limit *RateLimitError
				if !errors.As(err, &limit) || errors.Is(err, ErrBuildUnread) || err.Error() != c.want {
					t.Errorf("%s = %v; want the rate-limit error %q", rule, err, c.want)
				}
			}
		})
	}
}

// TestBuildGhDeadline holds each gh call's deadline: no later than RECONCILE_READ_WAIT, or than ReadWait
// when that is set, the read of the reset included. A gh cut at it is an unread branch.
func TestBuildGhDeadline(t *testing.T) {
	for _, wait := range []time.Duration{0, 5 * time.Second} {
		most := wait
		if wait == 0 {
			most = 60 * time.Second
		}
		r := newBuildRig(t, buildTestCase("b", "deadline", "batch=asked", "gh_fail=merged"))
		r.d.ReadWait, r.ghStderr = wait, "API rate limit exceeded\n"
		_, _ = r.d.BranchMerged(r.item())
		if len(r.deadlines) != 6 {
			t.Fatalf("gh ran %d times; want the open, merged and rate_limit reads, then REST's open one and both budgets'", len(r.deadlines))
		}
		for i, left := range r.deadlines {
			if left <= 0 || left > most {
				t.Errorf("ReadWait %s: gh call %d had %s left; want a deadline within %s", wait, i, left, most)
			}
		}
	}
	r := newBuildRig(t, buildTestCase("b", "cut", "batch=asked", "gh_fail=open"))
	r.ghCut = true
	if url, err := r.d.BranchMerged(r.item()); url != "" || !errors.Is(err, ErrBuildUnread) {
		t.Errorf("BranchMerged with gh cut short = %q, %v; want ErrBuildUnread", url, err)
	}
}

// If REST's read of a branch takes a closed PR for a merged one, goes by the open PR's branch, takes a list
// that may be cut or that failed for an answer, or runs when it was not the rate limit that refused
// GraphQL, a worktree with unmerged work can go, or a merged one is never finished: this goes red.
func TestBuildBranchREST(t *testing.T) {
	const closed = `{"html_url":"https://github.com/o/r/pull/8","merged_at":null,"head":{"sha":"HEAD"}}`
	const merged = `{"html_url":"` + buildTestURL + `","merged_at":"2026-12-13T14:05:00Z","head":{"sha":"HEAD"}}`
	const older = `{"html_url":"https://github.com/o/r/pull/6","merged_at":"2026-12-01T00:00:00Z","head":{"sha":"HEAD"}}`
	page := func(first string) string { return "[" + first + strings.Repeat(","+closed, 99) + "]" }
	said := func(body string) iface.GhResult { return iface.GhResult{Stdout: []byte(body)} }
	none := said("[]")
	for name, c := range map[string]struct {
		open, closed iface.GhResult
		stderr       string // what the refused gh pr list said, the rate limit's when ""
		want         string
		unread       bool
	}{
		"merged":                    {open: none, closed: said("[" + merged + "," + older + "]"), want: buildTestURL},
		"a closed PR is newer":      {open: none, closed: said("[" + closed + "," + merged + "]"), want: buildTestURL},
		"only closed unmerged":      {open: none, closed: said("[" + closed + "]")},
		"no PR":                     {open: none, closed: none},
		"one is open":               {open: said("[" + closed + "]"), closed: said("[" + merged + "]")},
		"99 PRs":                    {open: none, closed: said("[" + merged + strings.Repeat(","+closed, 98) + "]"), want: buildTestURL},
		"a full page":               {open: none, closed: said(page(merged)), unread: true},
		"a full page of open ones":  {open: said(page(closed)), closed: none, unread: true},
		"the open read failed":      {open: iface.GhResult{Exit: 1, Stdout: []byte("[]"), Stderr: []byte("HTTP 502\n")}, closed: said("[" + merged + "]"), unread: true},
		"the closed read failed":    {open: none, closed: iface.GhResult{Exit: 1, Stdout: []byte("[]"), Stderr: []byte("HTTP 502\n")}, unread: true},
		"the closed read was cut":   {open: none, closed: iface.GhResult{Exit: -1, CutShort: true, Stdout: []byte("[" + merged + "]")}, unread: true},
		"an answer that is no list": {open: none, closed: said(`{"message":"Moved"}`), unread: true},
		"a null answer":             {open: said("null"), closed: said("[" + merged + "]"), unread: true},
		"GraphQL failed otherwise":  {open: none, closed: said("[" + merged + "]"), stderr: "HTTP 502\n", unread: true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newBuildRig(t, buildTestCase("b", name, "batch=asked", "gh_fail=open"))
			r.ghStderr = cmp.Or(c.stderr, "GraphQL: API rate limit already exceeded for user ID 1.\n")
			c.closed.Stdout = []byte(strings.ReplaceAll(string(c.closed.Stdout), "HEAD", r.head))
			r.rest = map[string]iface.GhResult{"open": c.open, "closed": c.closed}
			got, err := r.d.BranchMerged(r.item())
			if got != c.want || errors.Is(err, ErrBuildUnread) != c.unread || !c.unread && err != nil {
				t.Errorf("BranchMerged = %q, %v; want %q, unread %v", got, err, c.want, c.unread)
			}
		})
	}
}

// TestBuildHerdrBound holds each herdr call, the rename included, to HERDR_LIST_WAIT, or to HerdrWait
// when that is set.
func TestBuildHerdrBound(t *testing.T) {
	for _, wait := range []time.Duration{0, 7 * time.Second} {
		want := wait
		if wait == 0 {
			want = 30 * time.Second
		}
		for _, rule := range []string{"m", "r", "n"} {
			r := newBuildRig(t, buildTestCase(rule, "bound", "pane=w:p1", "agents=s w:p2 idle;review-s w:p1 idle"))
			r.d.HerdrWait = wait
			r.run()
			if !strings.Contains(r.out.String(), "retired review-s") {
				t.Fatalf("%s retired nothing: %q", rule, r.out.String())
			}
			if slices.ContainsFunc(r.herdrWaits, func(w time.Duration) bool { return w != want }) {
				t.Errorf("%s: herdr calls were given %v; want %s each", rule, r.herdrWaits, want)
			}
		}
	}
}

// buildTestRepo is a git that gives status, or fetch, its result and lets every other run succeed.
type buildTestRepo struct {
	iface.Repo
	status, fetch iface.GitResult
}

func (g buildTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	switch call.Args[0] {
	case "status":
		return g.status, nil
	case "fetch":
		return g.fetch, nil
	}
	return iface.GitResult{}, nil
}

// TestBuildGitCut holds a git status cut at its bound as unread, never as a clean worktree whose build
// may go, and a fetch's stderr passed on before bash's line.
func TestBuildGitCut(t *testing.T) {
	r := newBuildRig(t, buildTestCase("k", "cut", "batch=merged"))
	r.d.Repo = buildTestRepo{status: iface.GitResult{Code: -9, TimedOut: true}}
	if why, err := r.d.KeptBuild(r.item()); why != "" || !errors.Is(err, ErrBuildUnread) {
		t.Errorf("KeptBuild with git status cut = %q, %v; want ErrBuildUnread", why, err)
	}
	r.d.Repo = buildTestRepo{fetch: iface.GitResult{Code: 128, Stderr: "fatal: no route\n"}}
	want := "fatal: no route\nreconcile: cannot fetch " + r.root + "/project, so it may be behind its upstream\n"
	if r.d.BehindUpstream() || r.err.String() != want {
		t.Errorf("BehindUpstream's stderr = %q; want %q and false", r.err.String(), want)
	}
}
