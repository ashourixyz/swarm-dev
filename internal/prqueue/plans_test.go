package prqueue

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
)

// plansTestDir holds the cases record.sh ran the bash's plan_lines on.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/prqueue/testdata/plans/record.sh
const plansTestDir = "testdata/plans"

// plansTestGrace is the PLAN_START_GRACE record.sh gives the bash.
const plansTestGrace = 600

// plansTestNow is the pinned time each case's ages count back from.
var plansTestNow = time.Unix(1765500000, 0)

// plansTestEntry is one line of a case's setup: a file, or a folder (dir), age seconds old.
type plansTestEntry struct {
	dir     bool
	age     int64
	path    string
	content string
}

// plansTestSetup reads a case's setup as record.sh's `read -r kind age path content` does.
func plansTestSetup(t *testing.T, file string) []plansTestEntry {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var out []plansTestEntry
	for _, line := range strings.Split(string(data), "\n") {
		// The first three words, then the rest less its outer blanks, as read gives its last name.
		rest := line
		var w []string
		for len(w) < 3 {
			rest = strings.TrimLeft(rest, " \t")
			word, tail, _ := strings.Cut(rest, " ")
			if word == "" {
				break
			}
			w, rest = append(w, word), tail
		}
		if len(w) == 0 {
			continue
		}
		if len(w) < 3 {
			t.Fatalf("%s: a line with no path: %q", file, line)
		}
		age, err := strconv.ParseInt(w[1], 10, 64)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		out = append(out, plansTestEntry{dir: w[0] == "d", age: age, path: w[2],
			content: plansTestUnescape(t, strings.Trim(rest, " \t"))})
	}
	return out
}

// plansTestUnescape is printf's %b over the escapes the cases use: \n, \t, \\ and \xHH.
func plansTestUnescape(t *testing.T, s string) string {
	t.Helper()
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case '\\':
			b.WriteByte('\\')
		case 'x':
			v, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
			if err != nil {
				t.Fatalf("a bad \\x in %q: %v", s, err)
			}
			b.WriteByte(byte(v))
			i += 2
		default:
			t.Fatalf("an escape the cases do not use in %q", s)
		}
	}
	return b.String()
}

// plansTestOptional is a case's file, and whether it has one.
func plansTestOptional(t *testing.T, dir, name string) (string, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b), true
}

// plansTestLabel is label_record <file> <label>: file is STATE_DIR/<label>, or <label>-<digits>.
func plansTestLabel(state string) func(file, label string) bool {
	return func(file, label string) bool {
		rest, ok := strings.CutPrefix(file, state+"/"+label)
		if !ok {
			return false
		}
		if rest == "" {
			return true
		}
		d, ok := strings.CutPrefix(rest, "-")
		if !ok || d == "" {
			return false
		}
		for i := 0; i < len(d); i++ {
			if d[i] < '0' || d[i] > '9' {
				return false
			}
		}
		return true
	}
}

// plansTestReads makes a case's world in a temp folder, as record.sh makes it, and the reads over it.
func plansTestReads(t *testing.T, dir string) PlanReads {
	t.Helper()
	root := t.TempDir()
	entries := plansTestSetup(t, filepath.Join(dir, "setup"))
	for _, e := range entries {
		p := filepath.Join(root, e.path)
		if e.dir {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(e.content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range entries {
		at := plansTestNow.Add(-time.Duration(e.age) * time.Second)
		if err := os.Chtimes(filepath.Join(root, e.path), at, at); err != nil {
			t.Fatal(err)
		}
	}
	proj := filepath.Join(root, "proj")
	r := PlanReads{
		Store: store.Files{}, Project: proj, Board: proj + "/docs", BoardInRepo: true,
		StateDir: proj + "/.swarm/state", Seen: filepath.Join(root, "seen"),
		StartGrace: plansTestGrace, Now: func() time.Time { return plansTestNow },
	}
	if _, ok := plansTestOptional(t, dir, "outside"); ok {
		r.Board, r.BoardInRepo = filepath.Join(root, "board"), false
	}
	if seen, ok := plansTestOptional(t, dir, "seen"); ok {
		if err := os.WriteFile(r.Seen, []byte(seen), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if list, ok := plansTestOptional(t, dir, "agents"); ok {
		// record.sh reads the list through $( ), which drops its trailing newlines.
		r.Agents, r.AgentsOK = []byte(strings.TrimRight(list, "\n")), true
	}
	bg, _ := plansTestOptional(t, dir, "bg")
	running := map[string]bool{}
	for _, n := range strings.Split(bg, "\n") {
		running[n] = n != ""
	}
	r.BgRunning = func(name string) bool { return running[name] }
	r.LabelRecord = plansTestLabel(r.StateDir)
	r.PlanPROpen = func(epic string) bool {
		_, err := os.Stat(boardstate.WorktreeFor(proj, "_board-scope-"+epic))
		return err == nil
	}
	return r
}

// If PlanLines dropped or added a line the bash prints, or printed one in another order, its case
// goes red. The cases are plan_names_test.sh's and those of the bash test this one replaced, and these rules each
// have a case that turns on them: a swarm from each record, from an overflow record alone, from started
// marks no record names, and none for a record of no epic or a dotted one (records, overflow_only,
// many, marks_no_record); a
// record line that is no `<pane> <name>` (records); the -<epic> suffix and bare names (names); a
// mark from an earlier attempt and one inside the start grace (many); an output older than its
// reference, one that does not parse, a BOM and bad UTF-8, which Python refuses, and NaN and
// Infinity, which it takes (output_*, bom_output, bad_utf8_output, nan_output); the split critic's
// worktree reference (split_critic); an HLD's base-rev, and its HLD file on a board outside the repo
// (hld_*); the plan board PR's worktree (worktree, hld_worktree); herdr idle, done and working, a
// pane no record of the swarm has, and an idle agent with a background task (many); a working agent
// quiet PlanStallMinutes (many); no herdr list, or one Python could not read, keeping LEAD_SEEN's
// lines (many_no_list, many_list_*); and herdr names and statuses Python prints oddly
// (many_list_odd_values).
func TestPlanLinesAsBash(t *testing.T) {
	setups, err := filepath.Glob(filepath.Join(plansTestDir, "*", "setup"))
	if err != nil || len(setups) == 0 {
		t.Fatalf("no cases under %s: %v", plansTestDir, err)
	}
	for _, s := range setups {
		dir := filepath.Dir(s)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			want, ok := plansTestOptional(t, dir, "want")
			if !ok {
				t.Fatal("no want")
			}
			got := ""
			for _, l := range PlanLines(plansTestReads(t, dir)) {
				got += l + "\n"
			}
			if got != want {
				t.Errorf("PlanLines gave\n%s\nwant (the bash's)\n%s", got, want)
			}
		})
	}
}

// If PlanLines read the start grace as a fixed number, not the one passed in, this goes red: with
// a grace past the marks' age, the many case's plan-missing: lines all go, and the stalled one too.
func TestPlanLinesStartGrace(t *testing.T) {
	r := plansTestReads(t, filepath.Join(plansTestDir, "many"))
	r.StartGrace = 100000
	if got := PlanLines(r); len(got) != 0 {
		t.Errorf("PlanLines with a grace of %d s gave %q; want no line", r.StartGrace, got)
	}
}
