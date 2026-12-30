package watch

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants under testdata/reads are the bash's: each graphql_*.json is a reply GitHub gave to
// WATCH_GRAPHQL (graphql_list.json as recorded, the rest edited from it), and its .want is
// WATCH_GRAPHQL_ROWS (jq) and pr_poll_graphql's awk over it at readsTestNow, with `budget <line>` first
// and `error <why>` last on a failure. graphql_prs101's why is gh's own line for that jq error, as gh
// printed it. graphql_norate's is the one want that is not the bash's: there the bash's jq failed on
// the null reset with its own text, and the story reads it as an unreadable answer. rest_*.out are
// watch_rows' gh output, and their .want its awk at readsTestNow. runs_error.* is a check-runs read
// that failed, as gh wrote it.

// readsTestNow is the clock the wants were made at: past every PR's update but story/pull-bounds',
// which is 770 s ahead of it, so its age floors at 0.
const readsTestNow = 1797419000

// readsTestRepo is the repo every read here is of.
const readsTestRepo = "ashourixyz/swarm-dev"

// readsTestHost answers each run with answer and records its arguments. A host no read should use
// fails the test when run.
type readsTestHost struct {
	t      *testing.T
	name   string
	answer iface.GhResult
	never  bool
	calls  [][]string
	ctx    context.Context
}

func (h *readsTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if h.never {
		h.t.Errorf("the %s host ran gh %q", h.name, args)
	}
	h.calls = append(h.calls, args)
	h.ctx = ctx
	return h.answer
}

// readsTestRig is Reads over two test hosts, the real store and a poll cache folder in a temp dir,
// with the share on and the clock at readsTestNow.
type readsTestRig struct {
	plain, cond *readsTestHost
	r           Reads
}

func readsTestNew(t *testing.T) *readsTestRig {
	t.Helper()
	g := &readsTestRig{plain: &readsTestHost{t: t, name: "plain"}, cond: &readsTestHost{t: t, name: "conditional"}}
	g.r = Reads{
		Plain: g.plain, Conditional: g.cond, Store: store.Files{}, Pid: os.Getpid(),
		Pause:     func(time.Duration) { t.Errorf("a read waited on another reader's lock; none holds one") },
		PollCache: filepath.Join(t.TempDir(), "poll-cache"), Share: 59,
		Now: func() int64 { return readsTestNow },
	}
	return g
}

// readsTestFile is testdata/reads/name.
func readsTestFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "reads", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// readsTestList is l as a .want holds it.
func readsTestList(l GraphQLList) string {
	var b strings.Builder
	if l.Budget != nil {
		b.WriteString("budget " + strings.Join(l.Budget, " ") + "\n")
	}
	for _, row := range l.Rows {
		b.WriteString(row.String() + "\n")
	}
	if l.Why != "" {
		b.WriteString("error " + l.Why + "\n")
	}
	return b.String()
}

// readsTestRows is rows as a .want holds them.
func readsTestRows(rows []Row) string {
	var b strings.Builder
	for _, row := range rows {
		b.WriteString(row.String() + "\n")
	}
	return b.String()
}

// If the GraphQL list counted checks on a last commit that is not the head, or on a head with more
// checks than one page, the heads or checks101 case goes red. If it listed a non-story PR or counted a
// status context as a check run, the list or heads case does. If it took a list past one page as the
// whole list, or dropped its budget, the prs101 case does; if it read an answer with no budget as no
// open PRs, the norate case does. If gh's notice on stderr beside an answer failed the read, each does. If an age went below 0, every case with story/pull-bounds does.
func TestReadsGraphQLGivesTheBashsRows(t *testing.T) {
	query := strings.TrimSuffix(string(readsTestFile(t, "graphql.query")), "\n")
	for _, name := range []string{"list", "heads", "checks101", "prs101", "norate"} {
		t.Run(name, func(t *testing.T) {
			g := readsTestNew(t)
			g.cond.never = true
			g.plain.answer = iface.GhResult{Stdout: readsTestFile(t, "graphql_"+name+".json"), Stderr: []byte("A new release of gh is available: 2.102.0\n")}
			got, err := g.r.GraphQL(context.Background(), readsTestRepo, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			if want := string(readsTestFile(t, "graphql_"+name+".want")); readsTestList(got) != want {
				t.Errorf("GraphQL gave\n%s\nwant the bash's\n%s", readsTestList(got), want)
			}
			wantArgs := []string{"api", "graphql", "-f", "query=" + query, "-f", "o=ashourixyz", "-f", "r=swarm-dev"}
			if len(g.plain.calls) != 1 || !slices.Equal(g.plain.calls[0], wantArgs) {
				t.Errorf("gh ran %q, want once with %q", g.plain.calls, wantArgs)
			}
			if _, ok := g.plain.ctx.Deadline(); !ok {
				t.Error("the GraphQL read ran with no bound")
			}
		})
	}
}

// If a failed GraphQL read gave anything but gh's last stderr line, its exit, or the bound it was cut
// at, as its reason, or a reason past WhyChars, a case goes red; if a read cut by the caller's context
// gave a reason in place of the context's error, the canceled case does.
func TestReadsGraphQLSaysWhyItFailed(t *testing.T) {
	long := strings.Repeat("é", WhyChars+5)
	for _, c := range []struct {
		name   string
		answer iface.GhResult
		want   string
	}{
		{"gh's last stderr line", iface.GhResult{Exit: 1, Stdout: []byte(`{"errors":[]}`), Stderr: []byte("first\ngh: Could not resolve to a Repository (HTTP 200)\n\n")}, "gh: Could not resolve to a Repository (HTTP 200)"},
		{"no stderr", iface.GhResult{Exit: 4}, "gh exited 4"},
		{"a signal", iface.GhResult{Exit: -1, Signal: 9}, "gh exited 137"},
		{"cut at the bound", iface.GhResult{Exit: -1, CutShort: true}, "no answer within 60s"},
		{"cut to WhyChars", iface.GhResult{Exit: 1, Stderr: []byte(long + "\n")}, strings.Repeat("é", WhyChars)},
		{"nothing, exit 0", iface.GhResult{}, readsUnreadable},
		{"not JSON", iface.GhResult{Stdout: []byte("3505 5000 1797422225\n")}, readsUnreadable},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := readsTestNew(t)
			g.plain.answer = c.answer
			got, err := g.r.GraphQL(context.Background(), readsTestRepo, time.Minute)
			if err != nil || got.Why != c.want || got.Rows != nil || got.Budget != nil {
				t.Errorf("GraphQL gave %+v, %v; want why %q alone", got, err, c.want)
			}
		})
	}
	t.Run("canceled", func(t *testing.T) {
		g := readsTestNew(t)
		g.plain.answer = iface.GhResult{Exit: -1, CutShort: true}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if got, err := g.r.GraphQL(ctx, readsTestRepo, time.Minute); err == nil || got.Why != "" {
			t.Errorf("GraphQL under an ended context gave %+v, %v; want the context's error", got, err)
		}
	})
}

// If the REST list stopped going through the poll cache, the second read runs gh and the cached case
// goes red; if it read the cache with the share off, the uncached case does. If an age went below 0
// (story/pull-bounds is ahead of the clock), or a line that does not parse made a row, the wants do.
func TestReadsRESTFromThePollCacheThenGh(t *testing.T) {
	g := readsTestNew(t)
	g.plain.never = true
	g.cond.answer = iface.GhResult{Stdout: readsTestFile(t, "rest_cached.out")}
	wantArgs := []string{"api", "--paginate", "repos/" + readsTestRepo + "/pulls?state=open&per_page=100&sort=updated&direction=desc", "-q", readsListJQ}
	cached := string(readsTestFile(t, "rest_cached.want"))
	for _, read := range []string{"first", "cached"} {
		rows, err := g.r.REST(readsTestRepo)
		if err != nil || readsTestRows(rows) != cached {
			t.Errorf("the %s read gave\n%s%v\nwant\n%s", read, readsTestRows(rows), err, cached)
		}
		g.cond.answer = iface.GhResult{Stdout: readsTestFile(t, "rest_gh.out")}
	}
	if len(g.cond.calls) != 1 || !slices.Equal(g.cond.calls[0], wantArgs) {
		t.Errorf("gh ran %q, want once with %q", g.cond.calls, wantArgs)
	}
	g.r.Share = 0
	rows, err := g.r.REST(readsTestRepo)
	if want := string(readsTestFile(t, "rest_gh.want")); err != nil || readsTestRows(rows) != want {
		t.Errorf("the uncached read gave\n%s%v\nwant\n%s", readsTestRows(rows), err, want)
	}
	if len(g.cond.calls) != 2 {
		t.Errorf("gh ran %d times, want 2: the uncached read runs it", len(g.cond.calls))
	}
}

// If a failed REST list gave anything but its output's last line, or kept the failure, the next read
// would not run gh: this goes red. gh writes an error body with no newline after it, so that line is
// the body and gh's own line together, as watch_rows' 2>&1 caught them.
func TestReadsRESTFailureGivesTheLastLine(t *testing.T) {
	g := readsTestNew(t)
	g.cond.answer = iface.GhResult{Exit: 1, Stdout: []byte(`{"message":"Bad credentials"}`), Stderr: []byte("gh: Bad credentials (HTTP 401)\n")}
	for range 2 {
		if rows, err := g.r.REST(readsTestRepo); err == nil || err.Error() != `{"message":"Bad credentials"}gh: Bad credentials (HTTP 401)` || rows != nil {
			t.Errorf("a failed list gave %q, %v; want gh's last line", rows, err)
		}
	}
	if len(g.cond.calls) != 2 {
		t.Errorf("gh ran %d times, want 2: a failure is never kept", len(g.cond.calls))
	}
}

// If the check-runs read gave a failure's last line where its body has a message, the error-body case
// goes red; if it took a failed read's counts, or one that is not two counts, a failure case does.
func TestReadsCheckRuns(t *testing.T) {
	sha := "0000000000000000000000000000000000000000"
	for _, c := range []struct {
		name    string
		answer  iface.GhResult
		want    Runs
		wantErr string
	}{
		{"counts", iface.GhResult{Stdout: []byte("29 1\n")}, Runs{Total: 29, Unrun: 1}, ""},
		{"an error body", iface.GhResult{Exit: 1, Stdout: readsTestFile(t, "runs_error.out"), Stderr: readsTestFile(t, "runs_error.err")}, Runs{}, "No commit found for SHA: " + sha},
		{"no message", iface.GhResult{Exit: 1, Stderr: []byte("gh: Bad Gateway (HTTP 502)\n")}, Runs{}, "gh: Bad Gateway (HTTP 502)"},
		{"not two counts", iface.GhResult{Stdout: []byte("29 1\nwarning: odd\n")}, Runs{}, "warning: odd"},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := readsTestNew(t)
			g.plain.never = true
			g.cond.answer = c.answer
			got, err := g.r.CheckRuns(readsTestRepo, sha)
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if got != c.want || gotErr != c.wantErr {
				t.Errorf("CheckRuns gave %+v, %q; want %+v, %q", got, gotErr, c.want, c.wantErr)
			}
			wantArgs := []string{"api", "repos/" + readsTestRepo + "/commits/" + sha + "/check-runs?per_page=100", "-q", readsRunsJQ}
			if len(g.cond.calls) != 1 || !slices.Equal(g.cond.calls[0], wantArgs) {
				t.Errorf("gh ran %q, want once with %q", g.cond.calls, wantArgs)
			}
		})
	}
}

// If the mergeable read went through the poll cache, the second read would take the first's kept
// MERGEABLE and hide the conflict: this goes red. If a null state read as anything but UNKNOWN, or a
// failed read gave a state, a case does.
func TestReadsMergeableIsNeverShared(t *testing.T) {
	g := readsTestNew(t)
	g.plain.never = true
	for _, c := range []struct {
		answer iface.GhResult
		want   string
		ok     bool
	}{
		{iface.GhResult{Stdout: []byte("MERGEABLE\n")}, Mergeable, true},
		{iface.GhResult{Stdout: []byte("CONFLICTING\n")}, Conflicting, true},
		{iface.GhResult{Stdout: []byte("UNKNOWN\n")}, Unknown, true},
		{iface.GhResult{Exit: 1, Stdout: []byte("MERGEABLE\n")}, "", false},
		{iface.GhResult{Stdout: []byte("null\n")}, "", false},
	} {
		g.cond.answer = c.answer
		if got, ok := g.r.Mergeable(readsTestRepo, 2301); got != c.want || ok != c.ok {
			t.Errorf("Mergeable of %s gave %q, %v; want %q, %v", c.answer.Stdout, got, ok, c.want, c.ok)
		}
	}
	if len(g.cond.calls) != 5 {
		t.Errorf("gh ran %d times, want 5: each mergeable read runs it", len(g.cond.calls))
	}
	if !slices.Equal(g.cond.calls[0], []string{"api", "repos/" + readsTestRepo + "/pulls/2301", "-q", readsPullJQ}) {
		t.Errorf("gh ran %q", g.cond.calls[0])
	}
}

// readsTestShare is g's Reads with the GraphQL share on in a fresh folder, its clock at *at.
func readsTestShare(t *testing.T, g *readsTestRig, at *time.Time) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "shared")
	g.r.Shared = func() string { return dir }
	g.r.ShareNow = func() time.Time { return *at }
	return dir
}

// If GraphQL stopped keying its call by ListArgv, the two could drift and a kept reply would answer
// another query: this goes red.
func TestReadsGraphQLRunsListArgv(t *testing.T) {
	g := readsTestNew(t)
	at := time.Unix(readsTestNow, 0)
	readsTestShare(t, g, &at)
	g.plain.answer = iface.GhResult{Stdout: readsTestFile(t, "graphql_list.json")}
	if _, err := g.r.GraphQL(context.Background(), readsTestRepo, time.Minute); err != nil {
		t.Fatal(err)
	}
	if want := ListArgv("ashourixyz", "swarm-dev"); len(g.plain.calls) != 1 || !slices.Equal(g.plain.calls[0], want) {
		t.Errorf("gh ran %q, want once with ListArgv's %q", g.plain.calls, want)
	}
}

// If the GraphQL list kept no reply, a second watch within Share seconds would run gh again; if it took
// one Share seconds old, a stale list would never be read again; if a taker decoded the copy
// differently, its rows or budget would differ from the reader's: a step goes red.
func TestReadsGraphQLSharesOneReplyForShareSeconds(t *testing.T) {
	g := readsTestNew(t)
	at := time.Unix(readsTestNow, 0)
	readsTestShare(t, g, &at)
	g.cond.never = true
	g.plain.answer = iface.GhResult{Stdout: readsTestFile(t, "graphql_list.json")}
	read, err := g.r.GraphQL(context.Background(), readsTestRepo, time.Minute)
	if err != nil || read.Why != "" {
		t.Fatalf("the first read gave %+v, %v", read, err)
	}
	g.plain.answer = iface.GhResult{Exit: 1, Stderr: []byte("gh: a second read ran\n")}
	at = at.Add(time.Duration(g.r.Share-1) * time.Second)
	took, err := g.r.GraphQL(context.Background(), readsTestRepo, time.Minute)
	if err != nil || readsTestList(took) != readsTestList(read) {
		t.Errorf("a read %d s later gave\n%s%v\nwant the reader's\n%s", g.r.Share-1, readsTestList(took), err, readsTestList(read))
	}
	if len(g.plain.calls) != 1 {
		t.Errorf("gh ran %d times within %d s, want 1: the second takes the copy", len(g.plain.calls), g.r.Share)
	}
	at = time.Unix(readsTestNow, 0).Add(time.Duration(g.r.Share) * time.Second)
	again, _ := g.r.GraphQL(context.Background(), readsTestRepo, time.Minute)
	if len(g.plain.calls) != 2 || again.Why != "gh: a second read ran" {
		t.Errorf("a read %d s on ran gh %d times and gave %+v; want it read again", g.r.Share, len(g.plain.calls), again)
	}
}

// If a run that gh did not exit 0 on, or one the bound cut, were kept, the next watch would take the
// failure in place of reading: a case goes red. With no Shared folder (a GH_TOKEN) the read is
// uncached and writes nothing, in neither that folder nor PollCache: the no-login case goes red
// otherwise.
func TestReadsGraphQLKeepsNoFailure(t *testing.T) {
	for _, c := range []struct {
		name   string
		answer iface.GhResult
		login  bool
	}{
		{"gh exited 1", iface.GhResult{Exit: 1, Stderr: []byte("gh: Bad Gateway (HTTP 502)\n")}, true},
		{"cut at the bound", iface.GhResult{Exit: -1, CutShort: true}, true},
		{"no login", iface.GhResult{Stdout: readsTestFile(t, "graphql_list.json")}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := readsTestNew(t)
			at := time.Unix(readsTestNow, 0)
			dir := readsTestShare(t, g, &at)
			if !c.login {
				g.r.Shared = func() string { return "" }
			}
			g.plain.answer = c.answer
			for range 2 {
				if _, err := g.r.GraphQL(context.Background(), readsTestRepo, time.Minute); err != nil {
					t.Fatal(err)
				}
			}
			if len(g.plain.calls) != 2 {
				t.Errorf("gh ran %d times, want 2: nothing was kept", len(g.plain.calls))
			}
			for _, d := range []string{dir, g.r.PollCache} {
				if got, _ := filepath.Glob(filepath.Join(d, "*")); len(got) != 0 {
					t.Errorf("%s holds %q, want nothing kept", d, got)
				}
			}
		})
	}
}
