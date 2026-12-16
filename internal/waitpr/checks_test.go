package waitpr

import (
	"context"
	"io"
	"io/fs"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The replies below are recorded from the binary's _ci-gate (ci_gate, Go since helpers-ci-gate) at
// a683138a, run with a gh stub on PATH that answers each read from a file:
//
//	swarm _ci-gate head o/r <H>                         (check-runs and statuses)
//	swarm _ci-gate head o/r <H> main 7 1 <memo>          (one workflow whose triggers are not read)
//	SWARM_POLL_CACHE=<dir> SWARM_POLL_CACHE_SECONDS=5 SWARM_POLL_CACHE_AGE=<age> swarm _ci-gate head o/r <H>
//	                                                     (twice, 2 s apart: the second took the entry)
//	swarm _ci-gate poll o/r 7 <H> - -                    (a GraphQL answer, judged)
//	swarm _ci-gate poll o/r 7 - 2222222 -                (a first read whose head is not --head's)
//	swarm _ci-gate poll o/r 7 <H> - -                    (101 checks; and gh failing on a rate limit)
const (
	checksTestH       = "1111111111111111111111111111111111111111"
	checksTestBudget  = "4990 5000 1893456000"
	checksTestFields  = checksTestH + " MERGEABLE main OPEN 3 story/x"
	checksTestNote    = "not waited on: .github/workflows/bad.yml (triggers not read: {pull_request: {branches: [main]}}: a {flow mapping} or a [list] over several lines is not read)"
	checksTestMemo    = `[[], [".github/workflows/bad.yml (triggers not read: {pull_request: {branches: [main]}}: a {flow mapping} or a [list] over several lines is not read)"]]`
	checksTestLimit   = "gh: API rate limit already exceeded for user ID 1."
	checksTestOnePage = "error 101 checks or check suites on 1111111, past one page"
)

// checksReply is one recorded ci_gate run: what it printed and its exit.
type checksReply struct {
	out  string
	code int
}

var checksHeadReplies = map[string]checksReply{
	"green":   {"test (success); lint (success)\n", 0},
	"red":     {"test (failure) None\n", 1},
	"pending": {"test (in_progress); lint (queued)\n", 2},
	"none":    {"no check runs\n", 2},
	"note":    {"test (in_progress)\n" + checksTestNote + "\n", 2},
}

var checksPollReplies = map[string]checksReply{
	"green":     {checksTestBudget + "\n" + checksTestFields + "\nlint (success); test (success)\n", 0},
	"red":       {checksTestBudget + "\n" + checksTestFields + "\ntest (failure) https://github.com/o/r/runs/1\n", 1},
	"pending":   {checksTestBudget + "\n" + checksTestFields + "\ntest (in_progress)\n", 2},
	"unjudged":  {checksTestBudget + "\n" + checksTestFields + "\n", checksUnjudged},
	"one page":  {checksTestBudget + "\n" + checksTestOnePage + "\n", checksREST},
	"limit":     {"error " + checksTestLimit + "\n", checksREST},
	"no binary": {"", 127},
}

// checksStore is a Store of files in a map, which counts its reads of each.
type checksStore struct {
	iface.Store
	files map[string]string
	reads map[string]int
}

func newChecksStore() *checksStore {
	return &checksStore{files: map[string]string{}, reads: map[string]int{}}
}

func (s *checksStore) ReadFile(path string) ([]byte, error) {
	s.reads[path]++
	b, ok := s.files[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(b), nil
}

func (s *checksStore) WriteFile(path string, data []byte) error {
	s.files[path] = string(data)
	return nil
}

// checksGateLog is what a fake CIGate saw of each call.
type checksGateLog struct {
	args   [][]string
	envs   []string
	hosts  []iface.CodeHost
	ctxErr []bool
}

// checksFake gives ChecksDeps whose CIGate replays reply and logs each call, with the process's
// environment and the overlay each answering "plain" and "overlay <seconds> <age file>" for any name.
func checksFake(st *checksStore, reply checksReply) (ChecksDeps, *checksGateLog) {
	log := &checksGateLog{}
	d := ChecksDeps{
		Host:   checksHost{},
		Store:  st,
		Getenv: func(string) string { return "plain" },
		PollGetenv: func(seconds int, age string) func(string) string {
			return func(string) string { return "overlay " + strconv.Itoa(seconds) + " " + age }
		},
		CIGate: func(ctx context.Context, run ChecksGate, stdout io.Writer) int {
			log.args = append(log.args, run.Args)
			log.envs = append(log.envs, run.Getenv("k"))
			log.hosts = append(log.hosts, run.Host)
			log.ctxErr = append(log.ctxErr, ctx.Err() != nil)
			_, _ = io.WriteString(stdout, reply.out)
			return reply.code
		},
	}
	return d, log
}

// checksHost is a CodeHost no fake CIGate here runs.
type checksHost struct{}

func (checksHost) Run(context.Context, ...string) iface.GhResult { return iface.GhResult{Exit: 1} }

func TestChecksVerdicts(t *testing.T) {
	for _, tc := range []struct {
		reply string
		want  ChecksRead
	}{
		{"green", ChecksRead{Code: 0, Why: "test (success); lint (success)"}},
		{"red", ChecksRead{Code: 1, Why: "test (failure) None"}},
		{"pending", ChecksRead{Code: 2, Why: "test (in_progress); lint (queued)"}},
		{"none", ChecksRead{Code: 2, Why: "no check runs"}},
		{"note", ChecksRead{Code: 2, Why: "test (in_progress)", Note: checksTestNote}},
	} {
		d, log := checksFake(newChecksStore(), checksHeadReplies[tc.reply])
		got := d.Checks(ChecksCall{Repo: "o/r", Head: checksTestH, Left: 10e9})
		if got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.reply, got, tc.want)
		}
		if want := []string{"head", "o/r", checksTestH}; !reflect.DeepEqual(log.args[0], want) {
			t.Errorf("%s: ci_gate args %q, want %q", tc.reply, log.args[0], want)
		}
	}
}

// The expected workflows are read once a wait: every check read passes the same memo, so ci_gate head
// reads GitHub on the first and the memo after. The fake reads "GitHub" only while the memo is missing.
func TestChecksMemoReadOnce(t *testing.T) {
	st := newChecksStore()
	githubReads := 0
	d, log := checksFake(st, checksHeadReplies["note"])
	replay := d.CIGate
	d.CIGate = func(ctx context.Context, run ChecksGate, stdout io.Writer) int {
		memo := run.Args[len(run.Args)-1]
		if _, err := st.ReadFile(memo); err != nil {
			githubReads++
			_ = st.WriteFile(memo, []byte(checksTestMemo))
		}
		return replay(ctx, run, stdout)
	}
	c := ChecksCall{Repo: "o/r", Head: checksTestH, Expect: []string{"main", "7", "1", "/t/wait.expected"}, Left: 10e9}
	for range 3 {
		if got := d.Checks(c); got.Note != checksTestNote {
			t.Fatalf("note %q, want %q", got.Note, checksTestNote)
		}
	}
	if githubReads != 1 {
		t.Errorf("expected workflows read from GitHub %d times over 3 reads, want 1", githubReads)
	}
	want := []string{"head", "o/r", checksTestH, "main", "7", "1", "/t/wait.expected"}
	for i, a := range log.args {
		if !reflect.DeepEqual(a, want) {
			t.Errorf("read %d: ci_gate args %q, want %q", i+1, a, want)
		}
	}
}

func TestChecksShare(t *testing.T) {
	for _, tc := range []struct {
		poll, retry int
		fresh       bool
		want        int
	}{
		{10, 60, false, 9}, {60, 10, false, 9}, {1, 60, false, 0}, {0, 0, false, 0}, {10, 60, true, 0},
	} {
		if got := ChecksShare(tc.poll, tc.retry, tc.fresh); got != tc.want {
			t.Errorf("ChecksShare(%d, %d, %v) = %d, want %d", tc.poll, tc.retry, tc.fresh, got, tc.want)
		}
	}
}

// The overlay goes to ci_gate only while the share is on, and only then is the age note emptied
// before the read and read back after it.
func TestChecksOverlayOnlyWhileShared(t *testing.T) {
	st := newChecksStore()
	st.files["/t/age"] = "7\n"
	d, log := checksFake(st, checksHeadReplies["pending"])
	got := d.Checks(ChecksCall{Repo: "o/r", Head: checksTestH, Left: 10e9, Share: 0, AgeFile: "/t/age"})
	if log.envs[0] != "plain" {
		t.Errorf("share off: ci_gate's environment %q, want the process's", log.envs[0])
	}
	if got.Aged != 0 || st.reads["/t/age"] != 0 || st.files["/t/age"] != "7\n" {
		t.Errorf("share off: aged %d, age note read %d times and now %q, want 0, 0 and untouched",
			got.Aged, st.reads["/t/age"], st.files["/t/age"])
	}
	d.Checks(ChecksCall{Repo: "o/r", Head: checksTestH, Left: 10e9, Share: 9, AgeFile: "/t/age"})
	if log.envs[1] != "overlay 9 /t/age" {
		t.Errorf("share on: ci_gate's environment %q, want the overlay at 9 s", log.envs[1])
	}
	if st.files["/t/age"] != "" {
		t.Errorf("share on: age note %q after a read that took no entry, want it emptied", st.files["/t/age"])
	}
}

// An age note the poll cache wrote (the second recorded run took a 2 s old entry) is read back, so
// the loop's pause can be that much shorter; one that is not a whole number is 0.
func TestChecksAgeNoteReadBack(t *testing.T) {
	for _, tc := range []struct {
		note string
		want int
	}{{"2\n", 2}, {" 12 \n", 12}, {"", 0}, {"x\n", 0}, {"-3\n", 0}} {
		st := newChecksStore()
		d, _ := checksFake(st, checksHeadReplies["pending"])
		replay := d.CIGate
		d.CIGate = func(ctx context.Context, run ChecksGate, stdout io.Writer) int {
			_ = st.WriteFile("/t/age", []byte(tc.note))
			return replay(ctx, run, stdout)
		}
		got := d.Checks(ChecksCall{Repo: "o/r", Head: checksTestH, Left: 10e9, Share: 9, AgeFile: "/t/age"})
		if got.Aged != tc.want {
			t.Errorf("age note %q: aged %d, want %d", tc.note, got.Aged, tc.want)
		}
	}
}

func TestChecksGraphQLJudged(t *testing.T) {
	for _, tc := range []struct {
		reply   string
		verdict int
		why     string
	}{
		{"green", 0, "lint (success); test (success)"},
		{"red", 1, "test (failure) https://github.com/o/r/runs/1"},
		{"pending", 2, "test (in_progress)"},
	} {
		d, log := checksFake(newChecksStore(), checksPollReplies[tc.reply])
		got := d.GraphQL(ChecksCall{Repo: "o/r", N: "7", Head: checksTestH, Left: 10e9})
		want := ChecksPass{Code: ChecksAnswered, Head: checksTestFields, Verdict: tc.verdict, Why: tc.why, Rate: checksTestBudget}
		if got != want {
			t.Errorf("%s: got %+v, want %+v", tc.reply, got, want)
		}
		if want := []string{"poll", "o/r", "7", checksTestH, "-", "-"}; !reflect.DeepEqual(log.args[0], want) {
			t.Errorf("%s: ci_gate args %q, want %q", tc.reply, log.args[0], want)
		}
		if log.envs[0] != "plain" {
			t.Errorf("%s: the GraphQL pass's environment %q, want the process's: a GraphQL read is never shared", tc.reply, log.envs[0])
		}
	}
}

// Each form of the pass's arguments, as wait_pr's pargs builds them.
func TestChecksGraphQLArgs(t *testing.T) {
	for _, tc := range []struct {
		c    ChecksCall
		want []string
	}{
		{ChecksCall{Repo: "o/r", N: "7", Want: "2222222", Memo: "/t/e"}, []string{"poll", "o/r", "7", "-", "2222222", "/t/e"}},
		{ChecksCall{Repo: "o/r", N: "7", Head: checksTestH, Memo: "/t/e", Expect: []string{"main", "7", "3", "/t/e"}},
			[]string{"poll", "o/r", "7", checksTestH, "-", "/t/e", "main", "3"}},
		{ChecksCall{Repo: "o/r", N: "7", Head: checksTestH, Memo: "/t/e"}, []string{"poll", "o/r", "7", checksTestH, "-", "-"}},
	} {
		d, log := checksFake(newChecksStore(), checksPollReplies["pending"])
		tc.c.Left = 10e9
		d.GraphQL(tc.c)
		if !reflect.DeepEqual(log.args[0], tc.want) {
			t.Errorf("%+v: ci_gate args %q, want %q", tc.c, log.args[0], tc.want)
		}
	}
}

func TestChecksGraphQLJudgedNothing(t *testing.T) {
	d, _ := checksFake(newChecksStore(), checksPollReplies["unjudged"])
	got := d.GraphQL(ChecksCall{Repo: "o/r", N: "7", Want: "2222222", Memo: "/t/e", Left: 10e9})
	want := ChecksPass{Code: ChecksAnswered, Head: checksTestFields, Verdict: ChecksNoVerdict, Rate: checksTestBudget}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// A reply past one page falls back, its budget still returned and counted (Replied); GraphQL is not
// marked spent.
func TestChecksGraphQLPastOnePage(t *testing.T) {
	d, _ := checksFake(newChecksStore(), checksPollReplies["one page"])
	got := d.GraphQL(ChecksCall{Repo: "o/r", N: "7", Head: checksTestH, Left: 10e9})
	want := ChecksPass{Code: ChecksFellBack, Verdict: ChecksNoVerdict, Rate: checksTestBudget, Replied: true,
		FellBack: "101 checks or check suites on 1111111, past one page"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// A rate limit falls back with GraphQL marked spent, and no budget.
func TestChecksGraphQLRateLimit(t *testing.T) {
	d, _ := checksFake(newChecksStore(), checksPollReplies["limit"])
	got := d.GraphQL(ChecksCall{Repo: "o/r", N: "7", Head: checksTestH, Left: 10e9})
	want := ChecksPass{Code: ChecksFellBack, Verdict: ChecksNoVerdict, Spent: true, FellBack: checksTestLimit}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Any exit past poll's own is no answer, said as the exit.
func TestChecksGraphQLNoBinary(t *testing.T) {
	d, _ := checksFake(newChecksStore(), checksPollReplies["no binary"])
	got := d.GraphQL(ChecksCall{Repo: "o/r", N: "7", Head: checksTestH, Left: 10e9})
	want := ChecksPass{Code: ChecksFellBack, Verdict: ChecksNoVerdict, FellBack: "ci_gate poll exited 127"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// The reason is cut to 200 characters, not bytes, and a rate limit past the cut does not mark it spent.
func TestChecksGraphQLWhyCut(t *testing.T) {
	long := strings.Repeat("é", 250)
	d, _ := checksFake(newChecksStore(), checksReply{"error " + long + " rate limit\n", checksREST})
	got := d.GraphQL(ChecksCall{Repo: "o/r", N: "7", Head: checksTestH, Left: 10e9})
	if want := strings.Repeat("é", checksWhyChars); got.FellBack != want {
		t.Errorf("reason %d characters (%d bytes), want %d characters", len([]rune(got.FellBack)), len(got.FellBack), checksWhyChars)
	}
	if got.Spent {
		t.Errorf("a rate limit past the 200-character cut marked GraphQL spent")
	}
}
