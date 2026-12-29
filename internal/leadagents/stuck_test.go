package leadagents

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
)

// stuckDir holds one folder per case and expected.tsv, which record.sh wrote from the bash: one row a
// case, <function> TAB <case> TAB <status> TAB <stdout> TAB <stderr> TAB <calls> TAB <pr-heads after>
// TAB <STUCK_PRS>, the last five Go-quoted without their quotes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/leadagents/testdata/stuck/record.sh
const stuckDir = "testdata/stuck"

// The functions a row names, each the bash function its Go replaces.
const (
	stuckFn = "stuck_lines"
	queueFn = "lead_queue"
)

// stuckCases are the cases expected.tsv must hold, so a re-recording that drops one fails.
var stuckCases = []string{
	"stuck-findings", "stuck-findings-short", "stuck-conflict-head", "stuck-conflict-new-head",
	"stuck-tell-before-build", "stuck-before-first-seen", "stuck-tell-tail", "stuck-review-passed",
	"stuck-working", "stuck-bg-task", "stuck-test-run", "stuck-herdr-done", "stuck-unknown", "stuck-no-list",
	"stuck-no-state", "stuck-closed-pr", "stuck-repo-unread", "stuck-no-prs", "stuck-bad-date",
	"queue-order", "queue-holds-once", "queue-holds-twice", "queue-heldfor-fail", "queue-idle-fail",
	"queue-noagent-fail", "queue-review-fail", "queue-stop-fail", "queue-plans-fail", "queue-prs-fail",
	"queue-main-red-fail", "queue-stuck-die", "queue-sign-die",
}

// stuckRow is one recorded case.
type stuckRow struct {
	fn, name                          string
	status                            int
	stdout, stderr, calls, heads, prs string
}

func stuckLoad(t *testing.T) []stuckRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(stuckDir, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []stuckRow
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 8 {
			t.Fatalf("expected.tsv row %q has %d fields, want 8", l, len(f))
		}
		for i := 3; i < 8; i++ {
			v, err := strconv.Unquote(`"` + f[i] + `"`)
			if err != nil {
				t.Fatalf("expected.tsv row %q field %d: %v", l, i, err)
			}
			f[i] = v
		}
		rc, err := strconv.Atoi(f[2])
		if err != nil {
			t.Fatalf("expected.tsv row %q status: %v", l, err)
		}
		rows = append(rows, stuckRow{fn: f[0], name: f[1], status: rc, stdout: f[3], stderr: f[4], calls: f[5],
			heads: f[6], prs: f[7]})
	}
	return rows
}

// stuckFake answers the reads from the case's stub file, as record.sh's stubs do, and logs each call
// in the stubs' words.
type stuckFake struct {
	root   string
	stub   []string
	calls  []string
	stderr strings.Builder
	holds  int
}

func stuckNewFake(t *testing.T, name string) *stuckFake {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.CopyFS(root, os.DirFS(filepath.Join(stuckDir, name))); err != nil {
		t.Fatal(err)
	}
	// git ignores every .swarm folder, so a case keeps its own as swarm/, as record.sh reads it too.
	if err := os.Rename(filepath.Join(root, "swarm"), filepath.Join(root, ".swarm")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "stub"))
	if err != nil {
		t.Fatal(err)
	}
	return &stuckFake{root: root, stub: strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")}
}

func (f *stuckFake) log(s string) { f.calls = append(f.calls, s) }

func (f *stuckFake) rel(p string) string { return strings.TrimPrefix(p, f.root+"/") }

// rest is the text after `<key> ` on stub's first <key> line, as record.sh's stub_rest gives it.
func (f *stuckFake) rest(key string) string {
	for _, l := range f.stub {
		if k, v, _ := strings.Cut(l, " "); k == key {
			return v
		}
	}
	return ""
}

// value is the text after `<key> <arg> ` on stub's first such line, as record.sh's stub_value gives it.
func (f *stuckFake) value(key, arg string) string {
	for _, l := range f.stub {
		s := strings.SplitN(l, " ", 3)
		if len(s) >= 2 && s[0] == key && s[1] == arg {
			if len(s) == 3 {
				return s[2]
			}
			return ""
		}
	}
	return ""
}

func (f *stuckFake) has(key string) bool { return f.rest(key) != "" || slices.Contains(f.stub, key) }

func (f *stuckFake) all(key string) []string {
	var out []string
	for _, l := range f.stub {
		if k, v, _ := strings.Cut(l, " "); k == key {
			out = append(out, v)
		}
	}
	return out
}

func (f *stuckFake) deps() StuckDeps {
	now, _ := strconv.ParseInt(f.rest("now"), 10, 64)
	minutes := 60
	if m := f.rest("minutes"); m != "" {
		minutes, _ = strconv.Atoi(m)
	}
	lead := f.root + "/.swarm/lead/"
	return StuckDeps{
		Store: store.Files{}, EventsLog: f.root + "/.swarm/events.tsv", LeadPRs: lead + "prs",
		PRHeads: lead + "pr-heads", LeadSeen: lead + "seen", Now: now, Minutes: minutes, AgentsOK: f.has("agents-ok"),
		Rows: func() []string {
			f.log("rows")
			b, _ := os.ReadFile(filepath.Join(f.root, "rows"))
			return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
		},
		ReviewPass: func(slug, head string) bool { f.log("pass " + slug + " " + head); return f.value("pass", slug) == head },
		Name: func(slug string) string {
			f.log("name " + slug)
			if v := f.value("name", slug); v != "" {
				return v
			}
			return slug
		},
		Pane: func(name string) string { f.log("field " + name + " pane_id"); return f.value("pane_id", name) },
		ClaudeAgents: func(bound time.Duration) (string, error) {
			f.log("within " + strconv.Itoa(int(bound/time.Second)) + " claude")
			f.log("claude agents --json")
			if f.has("claude-fail") {
				return "", errors.New("claude failed")
			}
			return f.rest("claude") + "\n", nil
		},
		State: func(name, claude string) string {
			f.log("state " + name + " " + claude)
			if v := f.value("state", name); v != "" {
				return v
			}
			return stuckNoState
		},
		AgentStatus: func(name string) string {
			f.log("field " + name + " agent_status")
			return f.value("agent_status", name)
		},
		BgRunning: func(name string) bool { f.log("bg " + name); return f.value("bg", name) != "" },
		TestRun: func(pane string, bound time.Duration) bool {
			f.log("test-run " + pane + " " + strconv.Itoa(int(bound/time.Second)))
			return f.value("test-run", pane) != ""
		},
	}
}

// heads is pr-heads' text after the run, - when there is none.
func (f *stuckFake) heads() string {
	b, err := os.ReadFile(f.root + "/.swarm/lead/pr-heads")
	if err != nil {
		return "-"
	}
	return string(b)
}

// TestStuckMatchesBash goes red if the stuck: lines, the PR URLs handed on, the calls made or the
// pr-heads file left differ from what stuck_lines did over the same case: a line that prints the
// minutes elapsed, a conflict on a new head that keeps its old time, a tell outcome whose tail is not
// cut, a tell before the build or the head counted, a passed review, a working builder, a background
// task or a test run that does not stop the line, LEAD_SEEN's line dropped for an UNKNOWN mergeable,
// no list or no state, a closed PR left in pr-heads. Its lead_queue rows run Queue (queue_test.go).
func TestStuckMatchesBash(t *testing.T) {
	rows := stuckLoad(t)
	var names []string
	for _, r := range rows {
		names = append(names, r.name)
		t.Run(r.name, func(t *testing.T) {
			f := stuckNewFake(t, r.name)
			var lines, prs []string
			status := 0
			switch r.fn {
			case stuckFn:
				out := StuckLines(f.deps())
				lines, prs = out.Lines, out.PRs
			case queueFn:
				lines, status = Queue(f.queueDeps())
			default:
				t.Fatalf("expected.tsv names no function %q", r.fn)
			}
			var got strings.Builder
			for _, l := range lines {
				got.WriteString(l + "\n")
			}
			if got.String() != r.stdout {
				t.Errorf("%s printed\n%q\nwant the bash's\n%q", r.fn, got.String(), r.stdout)
			}
			if status != r.status {
				t.Errorf("%s ended %d, want the bash's %d", r.fn, status, r.status)
			}
			if f.stderr.String() != r.stderr {
				t.Errorf("%s said on stderr\n%q\nwant the bash's\n%q", r.fn, f.stderr.String(), r.stderr)
			}
			slices.Sort(f.calls)
			if calls := strings.Join(f.calls, "\n"); calls != r.calls {
				t.Errorf("%s called\n%q\nwant the bash's\n%q", r.fn, calls, r.calls)
			}
			var handed strings.Builder
			for _, u := range prs {
				handed.WriteString(" " + u)
			}
			if handed.String() != r.prs {
				t.Errorf("%s handed on %q, want the bash's STUCK_PRS %q", r.fn, handed.String(), r.prs)
			}
			if h := f.heads(); h != r.heads {
				t.Errorf("%s left pr-heads\n%q\nwant the bash's\n%q", r.fn, h, r.heads)
			}
		})
	}
	for _, want := range stuckCases {
		if !slices.Contains(names, want) {
			t.Errorf("expected.tsv has no case %q", want)
		}
	}
}

// TestStuckEpochReadsAsTimegm goes red if stuckEpoch reads a time other than perl's timegm does: a
// date it rejects (month 13, 30 February, 31 April, hour 24, second 60) must end the read, a field of
// another form must skip, and a leap day must read.
func TestStuckEpochReadsAsTimegm(t *testing.T) {
	for _, c := range []struct {
		in      string
		e       int64
		ok, bad bool
	}{
		{"2024-02-29T00:00:00Z", 1709164800, true, false},
		{"2026-13-01T00:00:00Z", 0, false, true},
		{"2026-02-29T00:00:00Z", 0, false, true},
		{"2026-04-31T00:00:00Z", 0, false, true},
		{"2026-01-01T24:00:00Z", 0, false, true},
		{"2026-01-01T00:00:60Z", 0, false, true},
		{"2026-01-00T00:00:00Z", 0, false, true},
		{"2026-01-01 00:00:00Z", 0, false, false},
		{"2026-01-01T00:00:00", 0, false, false},
		{"", 0, false, false},
	} {
		e, ok, bad := stuckEpoch(c.in)
		if e != c.e || ok != c.ok || bad != c.bad {
			t.Errorf("stuckEpoch(%q) = %d, %v, %v; want %d, %v, %v", c.in, e, ok, bad, c.e, c.ok, c.bad)
		}
	}
}

// stuckPassScene is a project under a temp folder whose LEAD_PRS has story s1's PR on head, with
// mergeable mg, LEAD_SEEN holding seen, and the stuck and PR lines read over it as one poll does.
type stuckPassScene struct {
	t                  *testing.T
	dir, prs, heads    string
	stories            []prqueue.PRStory
	seenFile, conflict string
}

func stuckNewPassScene(t *testing.T) *stuckPassScene {
	t.Helper()
	dir := t.TempDir()
	return &stuckPassScene{t: t, dir: dir, prs: filepath.Join(dir, "prs"), heads: filepath.Join(dir, "pr-heads"),
		seenFile: filepath.Join(dir, "seen"), stories: []prqueue.PRStory{{Slug: "s1", Status: "ready", Kind: "code"}},
		conflict: "conflict: s1 " + settleURL("1") + ", exit: tell its builder to merge the base in"}
}

// poll writes LEAD_PRS with s1's PR on head with mergeable mg and LEAD_SEEN with seen, and runs Queue
// with StuckLines at now, with LEAD_PRS_AT at, and PRLines as its stuck and PR producers: the queue's
// lines and the set StuckLines gave.
func (s *stuckPassScene) poll(head, mg string, now, at int64, seen string) ([]string, []string) {
	s.t.Helper()
	text := "= . o/r\n+ o/r s1 " + settleURL("1") + " " + head + " " + mg + " green 1\n"
	for p, b := range map[string]string{s.prs: text, s.seenFile: seen} {
		if err := os.WriteFile(p, []byte(b), 0o644); err != nil {
			s.t.Fatal(err)
		}
	}
	var set []string
	d := queueToLeadDeps(s.dir)
	d.Stuck = func() (Stuck, int) {
		st := s.stuck(text, now, at)
		set = st.Unsettled
		return st, 0
	}
	d.PRs = func(stuck, unsettled []string) ([]string, int) {
		return prqueue.PRLines(prqueue.PRLinesInput{Store: store.Files{}, Project: s.dir, PRs: s.prs, Seen: s.seenFile,
			Stories: s.stories, Kinds: "code", Stuck: stuck, Unsettled: unsettled,
			ReviewPass: func(string, string) bool { return false }}), 0
	}
	lines, rc := Queue(d)
	if rc != 0 {
		s.t.Fatalf("Queue ended %d", rc)
	}
	return lines, set
}

// stuck is StuckLines over LEAD_PRS' text at now, with LEAD_PRS_AT at.
func (s *stuckPassScene) stuck(text string, now, at int64) Stuck {
	none := func(string) string { return "" }
	return StuckLines(StuckDeps{
		Store: store.Files{}, EventsLog: filepath.Join(s.dir, "events.tsv"), LeadPRs: s.prs, PRHeads: s.heads,
		LeadSeen: s.seenFile, Now: now, Minutes: 60, PRsAt: at,
		Rows:         func() []string { return prqueue.StoryPRRows(s.stories, text, "code") },
		ReviewPass:   func(string, string) bool { return false },
		Name:         func(slug string) string { return slug },
		Pane:         none,
		ClaudeAgents: func(time.Duration) (string, error) { return "", nil },
		State:        func(string, string) string { return stuckNoState },
		AgentStatus:  none,
		BgRunning:    func(string) bool { return false },
		TestRun:      func(string, time.Duration) bool { return false },
	})
}

// want checks one poll's PR lines and set.
func (s *stuckPassScene) want(what string, lines, set, wantLines, wantSet []string) {
	s.t.Helper()
	if !slices.Equal(lines, wantLines) || !slices.Equal(set, wantSet) {
		s.t.Errorf("%s: PR lines %q, unsettled %q; want %q, %q", what, lines, set, wantLines, wantSet)
	}
}

// If StuckLines did not hand on stuckUnsettled's set over the pr-heads it wrote, or read it before
// that write, a head read CONFLICTING on one heads pass alone would wake the lead with a conflict:
// line that GitHub may take back a minute later; if it kept the set past a MERGEABLE read or a new
// head, a conflict that comes back would print at once; if it held back one first seen before this
// run's first pass, a real conflict would wait a pass longer than it must: this goes red.
func TestStuckUnsettledOverPasses(t *testing.T) {
	url := []string{settleURL("1")}
	s := stuckNewPassScene(t)
	// Pass one reads the conflict: no line, and LEAD_SEEN's line stays, on that poll and the next.
	lines, set := s.poll("h1", "CONFLICTING", 1000, 1000, "")
	s.want("the first pass", lines, set, nil, url)
	lines, set = s.poll("h1", "CONFLICTING", 1100, 1000, s.conflict+"\n")
	s.want("a poll before the next pass, LEAD_SEEN's line kept", lines, set, []string{s.conflict}, url)
	// Pass two reads it again: settled, the line prints.
	lines, set = s.poll("h1", "CONFLICTING", 1300, 1300, "")
	s.want("the second pass", lines, set, []string{s.conflict}, nil)

	// A MERGEABLE pass in between restarts the count.
	s = stuckNewPassScene(t)
	s.poll("h1", "CONFLICTING", 1000, 1000, "")
	lines, set = s.poll("h1", "MERGEABLE", 1300, 1300, "")
	s.want("a MERGEABLE pass", lines, set, nil, nil)
	lines, set = s.poll("h1", "CONFLICTING", 1600, 1600, "")
	s.want("a conflict after a MERGEABLE pass", lines, set, nil, url)
	lines, set = s.poll("h1", "CONFLICTING", 1900, 1900, "")
	s.want("that conflict read again", lines, set, []string{s.conflict}, nil)

	// A new head restarts the count.
	s = stuckNewPassScene(t)
	s.poll("h1", "CONFLICTING", 1000, 1000, "")
	lines, set = s.poll("h2", "CONFLICTING", 1300, 1300, "")
	s.want("a new head", lines, set, nil, url)

	// A conflict first seen before this run's first pass prints on its first read.
	s = stuckNewPassScene(t)
	if err := os.WriteFile(s.heads, []byte("s1 h1 100 200\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lines, set = s.poll("h1", "CONFLICTING", 1000, 1000, "")
	s.want("a conflict an earlier run saw", lines, set, []string{s.conflict}, nil)
}
