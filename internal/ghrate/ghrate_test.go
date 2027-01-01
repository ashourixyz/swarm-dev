package ghrate

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ghrateTestNow is the clock the bash ran under when testdata's wants were recorded: the recorder
// pinned `date +%s` to it. Each fixture's resets sit a few minutes either side.
const ghrateTestNow = 1700000000

// ghrateTestNone is a table's mark for an empty field: no fixture file, no via, nothing said.
const ghrateTestNone = "-"

// ghrateTestStore is the real store, counting WriteAtomic calls.
type ghrateTestStore struct {
	store.Files
	writes int
}

func (s *ghrateTestStore) WriteAtomic(path string, data []byte) error {
	s.writes++
	return s.Files.WriteAtomic(path, data)
}

// ghrateTestRows reads the tab-separated table testdata/name, skipping # lines, and fails unless each
// row has width fields.
func ghrateTestRows(t *testing.T, name string, width int) [][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		row := strings.Split(line, "\t")
		if len(row) != width {
			t.Fatalf("%s: %q has %d fields, not %d", name, line, len(row), width)
		}
		rows = append(rows, row)
	}
	return rows
}

// ghrateTestFixture is testdata/rate/name's bytes, nil for ghrateTestNone.
func ghrateTestFixture(t *testing.T, name string) []byte {
	t.Helper()
	if name == ghrateTestNone {
		return nil
	}
	data, err := os.ReadFile(filepath.Join("testdata", "rate", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// ghrateTestFile is a File in a new temp folder, holding fixture's bytes, or missing for ghrateTestNone.
func ghrateTestFile(t *testing.T, fixture string) (File, *ghrateTestStore) {
	t.Helper()
	s := &ghrateTestStore{}
	f := File{Store: s, Path: filepath.Join(t.TempDir(), "gh-rate")}
	if data := ghrateTestFixture(t, fixture); data != nil {
		if err := os.WriteFile(f.Path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return f, s
}

// ghrateTestLoop is a Loop named loop over fixture, its clock at ghrateTestNow, and its stderr.
func ghrateTestLoop(t *testing.T, fixture string) (*Loop, *strings.Builder) {
	t.Helper()
	f, _ := ghrateTestFile(t, fixture)
	var stderr strings.Builder
	return &Loop{Name: "loop", File: f, Stderr: &stderr, Now: func() time.Time { return time.Unix(ghrateTestNow, 0) }}, &stderr
}

// ghrateTestInt is a table's number, 0 for ghrateTestNone.
func ghrateTestInt(t *testing.T, field string) int64 {
	t.Helper()
	if field == ghrateTestNone {
		return 0
	}
	n, err := strconv.ParseInt(field, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// ghrateTestLine is the stderr a table names: its line and a newline, or nothing.
func ghrateTestLine(field string) string {
	if field == "" {
		return ""
	}
	return field + "\n"
}

// Backoff gives what bash's rate_backoff gave over each fixture (testdata/backoff.tsv, whose -lead rows
// with REST spent are this package's own rule): the pause in
// intervals, the wait, the reset said and the line said. If a threshold, a times or the slack moved,
// a row at or across it would differ; if Said were dropped, a second call on one reset would say it
// again.
func TestGhrateBackoff(t *testing.T) {
	for _, row := range ghrateTestRows(t, "backoff.tsv", 8) {
		name, fixture, via, said := row[0], row[1], row[2], row[3]
		t.Run(name, func(t *testing.T) {
			loop, stderr := ghrateTestLoop(t, fixture)
			loop.Said = ghrateTestInt(t, said)
			if via == ghrateTestNone {
				via = ""
			}
			times, wait := loop.Backoff(Via(via))
			if got := []int64{int64(times), wait, loop.Said}; got[0] != ghrateTestInt(t, row[4]) || got[1] != ghrateTestInt(t, row[5]) || got[2] != ghrateTestInt(t, row[6]) {
				t.Errorf("times, wait, said = %v; bash gave %s, %s, %s", got, row[4], row[5], row[6])
			}
			if got, want := stderr.String(), ghrateTestLine(row[7]); got != want {
				t.Errorf("stderr = %q; bash gave %q", got, want)
			}
		})
	}
}

// A loop's second Backoff on one reset says nothing, and its wait still counts down to that reset.
func TestGhrateBackoffSaysOnce(t *testing.T) {
	loop, stderr := ghrateTestLoop(t, "under-2")
	loop.Backoff(ViaREST)
	first := stderr.String()
	times, wait := loop.Backoff(ViaREST)
	if first == "" || stderr.String() != first || times != 1 || wait != 605 {
		t.Errorf("two calls said %q then %q, the second giving %d, %d; want one line, then 1, 605", first, stderr.String(), times, wait)
	}
}

// GraphQLDue gives what bash's poll_graphql_due gave over each fixture (testdata/due.tsv): whether a
// GraphQL poll is due, whether the budget line stands said, and the line said. If the stop threshold
// moved, the 2% row would differ; if SpentSaid were dropped, the said rows would say it again.
func TestGhrateGraphQLDue(t *testing.T) {
	for _, row := range ghrateTestRows(t, "due.tsv", 6) {
		name, fixture := row[0], row[1]
		t.Run(name, func(t *testing.T) {
			loop, stderr := ghrateTestLoop(t, fixture)
			loop.SpentSaid = row[2] == "1"
			due := loop.GraphQLDue()
			if got, want := [2]bool{due, loop.SpentSaid}, [2]bool{row[3] == "1", row[4] == "1"}; got != want {
				t.Errorf("due, said = %v; bash gave %v", got, want)
			}
			if got, want := stderr.String(), ghrateTestLine(row[5]); got != want {
				t.Errorf("stderr = %q; bash gave %q", got, want)
			}
		})
	}
}

// KeepGraphQL leaves the file as bash's rate_keep_graphql left it (testdata/keep.tsv): the REST line,
// then the graphql line. A reading the file holds, or one that does not parse, writes nothing.
func TestGhrateKeepGraphQL(t *testing.T) {
	for _, row := range ghrateTestRows(t, "keep.tsv", 6) {
		name, fixture := row[0], row[1]
		t.Run(name, func(t *testing.T) {
			f, s := ghrateTestFile(t, fixture)
			args := make([]string, 3)
			for i, field := range row[2:5] {
				if field != ghrateTestNone {
					args[i] = field
				}
			}
			f.KeepGraphQL(args[0], args[1], args[2])
			got, err := os.ReadFile(f.Path)
			want := ghrateTestFixture(t, row[5])
			switch {
			case want == nil && err == nil:
				t.Errorf("the file holds %q; bash left none", got)
			case want != nil && string(got) != string(want):
				t.Errorf("the file holds %q, %v; bash left %q", got, err, want)
			}
			if wrote := string(want) != string(ghrateTestFixture(t, fixture)); (s.writes > 0) != wrote {
				t.Errorf("%d writes; want a write %v", s.writes, wrote)
			}
		})
	}
}

// ghrateTestHost is a stub gh giving result, recording each call's arguments and how long its
// context had left.
type ghrateTestHost struct {
	result iface.GhResult
	left   []time.Duration
	args   [][]string
}

func (h *ghrateTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	deadline, _ := ctx.Deadline()
	h.left = append(h.left, time.Until(deadline))
	h.args = append(h.args, args)
	return h.result
}

// Reset asks gh for the budget's reset with rate_reset's --jq, and gives the epoch and time gh printed,
// read as read -r spent at reads them, whatever gh's exit; nothing for no output, a first word that is
// no whole number, a key that names neither budget, or a read that was cut or never started. Its read
// runs under the bound, at least a second.
func TestGhrateReset(t *testing.T) {
	ok := func(out string) iface.GhResult { return iface.GhResult{Stdout: []byte(out)} }
	for _, c := range []struct {
		name   string
		result iface.GhResult
		key    string
		bound  time.Duration
		reset  int64
		at     string
	}{
		{"graphql spent", ok("1700000300 2023-11-14T22:18:20Z\n"), KeyGraphQL, time.Minute, 1700000300, "2023-11-14T22:18:20Z"},
		{"core spent, no bound", ok("1700000600 2023-11-14T22:23:20Z\n"), KeyREST, 0, 1700000600, "2023-11-14T22:23:20Z"},
		{"blanks around and inside", ok(" \t42 \t at noon \nnext\n"), KeyREST, time.Minute, 42, "at noon"},
		{"an epoch alone", ok("42\n"), KeyREST, time.Minute, 42, ""},
		{"failed, its output read", iface.GhResult{Exit: 1, Stdout: []byte("7 then\n")}, KeyREST, time.Minute, 7, "then"},
		{"some left", ok(""), KeyGraphQL, time.Minute, 0, ""},
		{"no epoch", ok("soon 2023\n"), KeyGraphQL, time.Minute, 0, ""},
		{"other key", ok("1 x\n"), "search", time.Minute, 0, ""},
		{"cut", iface.GhResult{Exit: -1, CutShort: true, Stdout: []byte("1 x\n")}, KeyGraphQL, time.Minute, 0, ""},
		{"no start", iface.GhResult{Exit: -1, NoStart: context.Canceled}, KeyGraphQL, time.Minute, 0, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			host := &ghrateTestHost{result: c.result}
			reset, at, got := Reset(context.Background(), host, c.bound, c.key)
			if reset != c.reset || at != c.at || got != (c.reset != 0) {
				t.Errorf("Reset = %d, %q, %v; want %d, %q", reset, at, got, c.reset, c.at)
			}
			bound := max(c.bound, time.Second)
			if c.key != KeyREST && c.key != KeyGraphQL {
				if len(host.left) != 0 {
					t.Errorf("%d reads for key %q; want none", len(host.left), c.key)
				}
				return
			}
			if len(host.left) != 1 || host.left[0] > bound || host.left[0] < bound-time.Second {
				t.Errorf("the read had %v left; want one read with about %v", host.left, bound)
			}
			want := []string{"api", "rate_limit", "--jq", ".resources." + c.key + ` | select(.remaining == 0) | "\(.reset) \(.reset | todate)"`}
			if len(host.args) != 1 || strings.Join(host.args[0], "\x00") != strings.Join(want, "\x00") {
				t.Errorf("gh %q; want gh %q", host.args, want)
			}
		})
	}
}

// UTC writes an epoch as bash's rate_utc did, which every backoff.tsv line holds too.
func TestGhrateUTC(t *testing.T) {
	if got := UTC(1700000600); got != "2023-11-14T22:23:20Z" {
		t.Errorf("UTC = %q", got)
	}
}
