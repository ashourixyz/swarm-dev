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

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// linesDir holds one folder per case and expected.tsv, which record.sh wrote from the bash: one row a
// case, <function> TAB <case> TAB <stdout> TAB <calls> TAB <restack files after>, the last three
// Go-quoted without their quotes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/leadagents/testdata/lines/record.sh
const linesDir = "testdata/lines"

// The functions a row names, each the bash function its Go replaces.
const (
	linesReported = "reported_lines"
	linesSign     = "sign_blocked_lines"
	linesRestack  = "restack_lines"
	linesUnsent   = "unsent_lines"
)

// linesCases are the cases expected.tsv must hold, so a re-recording that drops one fails.
var linesCases = []string{
	"reported-left", "reported-none-left", "reported-fix-main", "reported-blank-epic", "reported-no-report",
	"sign-blocked", "sign-committed-since", "sign-clean-worktree", "sign-read-fails", "sign-two-builders",
	"sign-no-list", "sign-no-events",
	"restack-lead", "restack-pushed", "restack-new-head", "restack-older-pass", "restack-done",
	"unsent-builders", "unsent-review", "unsent-conductors", "unsent-skipped", "unsent-no-list",
}

// linesRow is one recorded case.
type linesRow struct{ fn, name, stdout, calls, after string }

func linesLoad(t *testing.T) []linesRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(linesDir, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []linesRow
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 5 {
			t.Fatalf("expected.tsv row %q has %d fields, want 5", l, len(f))
		}
		for i := 2; i < 5; i++ {
			v, err := strconv.Unquote(`"` + f[i] + `"`)
			if err != nil {
				t.Fatalf("expected.tsv row %q field %d: %v", l, i, err)
			}
			f[i] = v
		}
		rows = append(rows, linesRow{fn: f[0], name: f[1], stdout: f[2], calls: f[3], after: f[4]})
	}
	return rows
}

// linesFake answers the reads the functions take as funcs from the case's stub file and its own
// files, as record.sh's stubs do, and logs each call in the stubs' words.
type linesFake struct {
	root  string
	stub  [][]string
	calls []string
}

func linesNewFake(t *testing.T, name string) *linesFake {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.CopyFS(root, os.DirFS(filepath.Join(linesDir, name))); err != nil {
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
	f := &linesFake{root: root}
	for _, l := range strings.Split(string(b), "\n") {
		f.stub = append(f.stub, strings.SplitN(l, " ", 3))
	}
	return f
}

func (f *linesFake) log(s string) { f.calls = append(f.calls, s) }

func (f *linesFake) rel(p string) string { return strings.TrimPrefix(p, f.root+"/") }

// value is the rest of the stub's `<key> <arg> ...` line, "" when there is none.
func (f *linesFake) value(key, arg string) string {
	for _, s := range f.stub {
		if len(s) >= 2 && s[0] == key && s[1] == arg {
			if len(s) == 3 {
				return s[2]
			}
			return ""
		}
	}
	return ""
}

func (f *linesFake) has(key string) bool {
	return slices.ContainsFunc(f.stub, func(s []string) bool { return s[0] == key })
}

// fm is the story's first <key>: line's value, as record.sh's fm reads it.
func (f *linesFake) fm(story, key string) string {
	b, err := os.ReadFile(story)
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, key+":"); ok {
			return strings.TrimLeft(v, " ")
		}
	}
	return ""
}

func (f *linesFake) workCount(group string) int {
	f.log("work-left " + group + " count")
	n, _ := strconv.Atoi(f.value("work-left", group))
	return n
}

func (f *linesFake) pane(name string) string {
	f.log("pane " + name + " pane_id")
	return f.value("pane", name)
}

func (f *linesFake) repoDir(story string) (string, error) {
	f.log("fm " + f.rel(story) + " repo")
	v := f.fm(story, "repo")
	f.log("repo " + v)
	if v == "" {
		return "", errors.New("no repo")
	}
	return f.root + "/" + v, nil
}

func linesWorktree(repo, slug string) string {
	return filepath.Dir(repo) + "/" + filepath.Base(repo) + "-wt/" + slug
}

func (f *linesFake) git(call iface.GitCall) (iface.GitResult, error) {
	env := map[string]string{"GIT_OPTIONAL_LOCKS": "unset", "TZ": "unset"}
	for _, e := range call.Env {
		k, v, _ := strings.Cut(e, "=")
		env[k] = v
	}
	f.log("git " + f.rel(call.Dir) + " " + strings.Join(call.Args, " ") + " lock=" + env["GIT_OPTIONAL_LOCKS"] + " tz=" + env["TZ"])
	if _, err := os.Stat(filepath.Join(call.Dir, "git-"+call.Args[0]+".fail")); err == nil {
		return iface.GitResult{Code: 1}, nil
	}
	b, err := os.ReadFile(filepath.Join(call.Dir, "git-"+call.Args[0]))
	if err != nil {
		return iface.GitResult{Code: 1}, nil
	}
	return iface.GitResult{Stdout: string(b)}, nil
}

func (f *linesFake) open(item string) bool {
	f.log("open " + f.rel(item))
	_, err := os.Stat(item)
	return err == nil && f.fm(item, "status") != "done"
}

func (f *linesFake) status(story string) string {
	f.log("fm " + f.rel(story) + " status")
	return f.fm(story, "status")
}

func (f *linesFake) noAgentExit(slug string) string {
	f.log("exit " + slug)
	return "swarm.sh restart " + slug
}

func (f *linesFake) storyPRs(story string) string {
	f.log("prs " + f.rel(story))
	return f.value("prs", strings.TrimSuffix(filepath.Base(story), ".md"))
}

// run is the row's function in Go over the case.
func (f *linesFake) run(t *testing.T, fn string) []string {
	t.Helper()
	s := store.Files{}
	board := f.root + "/board"
	prsAt, _ := strconv.ParseInt(f.firstArg("prs-at"), 10, 64)
	switch fn {
	case linesReported:
		return ReportedLines(ReportedDeps{Store: s, ProjectDir: f.root, Board: board, WorkCount: f.workCount})
	case linesSign:
		return SignBlockedLines(SignDeps{
			Store: s, EventsLog: f.root + "/.swarm/events.tsv", LeadSeen: f.root + "/.swarm/lead/seen", Board: board,
			AgentsOK: f.has("agents-ok"), Pane: f.pane, RepoDir: f.repoDir, Worktree: linesWorktree, Git: f.git,
		})
	case linesRestack:
		return RestackLines(RestackDeps{
			Store: s, Dir: f.root + "/.swarm/restack", Board: board, LeadPRs: f.root + "/.swarm/lead/prs",
			PRsAt: prsAt, Open: f.open,
		})
	case linesUnsent:
		return UnsentLines(UnsentDeps{
			Store: s, ProjectDir: f.root, Board: board, AgentsOK: f.has("agents-ok"),
			Status: f.status, NoAgentExit: f.noAgentExit, StoryPRs: f.storyPRs,
		})
	}
	t.Fatalf("expected.tsv names no function %q", fn)
	return nil
}

// firstArg is the argument of the stub's first `<key> <arg>` line: prs-at's epoch.
func (f *linesFake) firstArg(key string) string {
	for _, s := range f.stub {
		if len(s) >= 2 && s[0] == key {
			return s[1]
		}
	}
	return ""
}

// restackAfter is each file left in .swarm/restack, as record.sh's restack_after prints them.
func (f *linesFake) restackAfter(t *testing.T) string {
	t.Helper()
	entries, err := os.ReadDir(f.root + "/.swarm/restack")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(f.root, ".swarm/restack", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString("== " + e.Name() + "\n" + string(data))
	}
	return b.String()
}

// TestLinesMatchBash goes red if the reported:, sign-blocked:, restack: or unsent brief: lines differ
// from what bin/lib/lifecycle.sh printed over the same case, or ask for other reads, or leave
// .swarm/restack other than the bash left it: an unsorted sign-blocked: line, a pushed line appended
// for a pass older than the lead line, a backlog conductor closed by its stem, a report counted for a
// group no story names, a failed git read that drops a builder LEAD_SEEN names.
func TestLinesMatchBash(t *testing.T) {
	rows := linesLoad(t)
	var names []string
	for _, r := range rows {
		names = append(names, r.name)
		t.Run(r.name, func(t *testing.T) {
			f := linesNewFake(t, r.name)
			var got strings.Builder
			for _, l := range f.run(t, r.fn) {
				got.WriteString(l + "\n")
			}
			if got.String() != r.stdout {
				t.Errorf("%s printed\n%q\nwant the bash's\n%q", r.fn, got.String(), r.stdout)
			}
			slices.Sort(f.calls)
			if calls := strings.Join(f.calls, "\n"); calls != r.calls {
				t.Errorf("%s called\n%q\nwant the bash's\n%q", r.fn, calls, r.calls)
			}
			if r.fn == linesRestack {
				if after := f.restackAfter(t); after != r.after {
					t.Errorf("%s left .swarm/restack\n%q\nwant the bash's\n%q", r.fn, after, r.after)
				}
			}
		})
	}
	for _, want := range linesCases {
		if !slices.Contains(names, want) {
			t.Errorf("expected.tsv has no case %q", want)
		}
	}
}

// TestRestackFieldsReadsAsBash goes red if restackFields splits a line other than `read -r` with the
// default IFS does: runs of blanks as one, the last field the rest of the line with its outer blanks
// trimmed, and "" for each field a short line runs out before.
func TestRestackFieldsReadsAsBash(t *testing.T) {
	for _, c := range []struct {
		line string
		want []string
	}{
		{"a b c", []string{"a", "b", "c"}},
		{"  a \t b  ", []string{"a", "b", ""}},
		{"a b c d  e ", []string{"a", "b", "c d  e"}},
		{"", []string{"", "", ""}},
	} {
		if got := restackFields(c.line, 3); !slices.Equal(got, c.want) {
			t.Errorf("restackFields(%q) = %q, want %q", c.line, got, c.want)
		}
	}
}
