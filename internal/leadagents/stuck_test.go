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
)

// stuckDir holds one folder per case and expected.tsv, which record.sh wrote from the bash: one row a
// case, <function> TAB <case> TAB <status> TAB <stdout> TAB <stderr> TAB <calls> TAB <pr-heads after>
// TAB <STUCK_PRS>, the last five Go-quoted without their quotes.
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
