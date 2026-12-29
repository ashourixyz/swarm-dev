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

// unpushedDir holds one folder per case and expected.tsv, which record.sh wrote from the bash: one
// row a case, <case> TAB <stdout> TAB <calls>, the last two Go-quoted without their quotes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/leadagents/testdata/unpushed/record.sh
const unpushedDir = "testdata/unpushed"

// unpushedTestKinds is build.sh's AGENT_KINDS, which record.sh read when it recorded the rows.
const unpushedTestKinds = "code docs chore"

// unpushedCases are the cases expected.tsv must hold, so a re-recording that drops one fails.
var unpushedCases = []string{
	"unpushed-commits", "unpushed-uncommitted", "unpushed-minute-short", "unpushed-pushed",
	"unpushed-findings", "unpushed-read-fails", "unpushed-refspec", "unpushed-board",
	"unpushed-bad-stamp", "unpushed-no-list", "unpushed-no-events",
}

// unpushedRow is one recorded case.
type unpushedRow struct{ name, stdout, calls string }

func unpushedLoad(t *testing.T) []unpushedRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(unpushedDir, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []unpushedRow
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 3 {
			t.Fatalf("expected.tsv row %q has %d fields, want 3", l, len(f))
		}
		for i := 1; i < 3; i++ {
			v, err := strconv.Unquote(`"` + f[i] + `"`)
			if err != nil {
				t.Fatalf("expected.tsv row %q field %d: %v", l, i, err)
			}
			f[i] = v
		}
		rows = append(rows, unpushedRow{name: f[0], stdout: f[1], calls: f[2]})
	}
	return rows
}

// unpushedFake answers the reads UnpushedLines takes as funcs from the case's stub file and its own
// files, as record.sh's stubs do, and logs each call in the stubs' words.
type unpushedFake struct {
	root  string
	stub  [][]string
	calls []string
}

func unpushedNewFake(t *testing.T, name string) *unpushedFake {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.CopyFS(root, os.DirFS(filepath.Join(unpushedDir, name))); err != nil {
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
	f := &unpushedFake{root: root}
	for _, l := range strings.Split(string(b), "\n") {
		f.stub = append(f.stub, strings.SplitN(l, " ", 3))
	}
	return f
}

func (f *unpushedFake) log(s string) { f.calls = append(f.calls, s) }

func (f *unpushedFake) rel(p string) string { return strings.TrimPrefix(p, f.root+"/") }

// value is the rest of the stub's `<key> <arg> ...` line, "" when there is none.
func (f *unpushedFake) value(key, arg string) string {
	for _, s := range f.stub {
		if len(s) == 3 && s[0] == key && s[1] == arg {
			return s[2]
		}
	}
	return ""
}

// arg is the argument of the stub's first `<key> <arg>` line, "" when there is none.
func (f *unpushedFake) arg(key string) string {
	for _, s := range f.stub {
		if len(s) >= 2 && s[0] == key {
			return s[1]
		}
	}
	return ""
}

// fm is the story's first <key>: line's value, as record.sh's fm reads it, and logs the call.
func (f *unpushedFake) fm(story, key string) string {
	f.log("fm " + f.rel(story) + " " + key)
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

func (f *unpushedFake) pane(name string) string {
	f.log("pane " + name + " pane_id")
	return f.value("pane", name)
}

func (f *unpushedFake) repoDir(story string) (string, error) {
	v := f.fm(story, "repo")
	f.log("repo " + v)
	if v == "" {
		return "", errors.New("no repo")
	}
	return f.root + "/" + v, nil
}

func unpushedWorktreeFor(repo, slug string) string {
	return filepath.Dir(repo) + "/" + filepath.Base(repo) + "-wt/" + slug
}

func (f *unpushedFake) git(call iface.GitCall) (iface.GitResult, error) {
	lock := "unset"
	for _, e := range call.Env {
		if v, ok := strings.CutPrefix(e, "GIT_OPTIONAL_LOCKS="); ok {
			lock = v
		}
	}
	f.log("git " + f.rel(call.Dir) + " " + strings.Join(call.Args, " ") + " lock=" + lock)
	if _, err := os.Stat(filepath.Join(call.Dir, "git-"+call.Args[0]+".fail")); err == nil {
		return iface.GitResult{Code: 1}, nil
	}
	b, err := os.ReadFile(filepath.Join(call.Dir, "git-"+call.Args[0]))
	if err != nil {
		return iface.GitResult{Code: 1}, nil
	}
	return iface.GitResult{Stdout: string(b)}, nil
}

// run is UnpushedLines over the case, its rounds read by UnpushedRounds as the switch will pass them.
func (f *unpushedFake) run() []string {
	s := store.Files{}
	events := f.root + "/.swarm/events.tsv"
	now, _ := strconv.ParseInt(f.arg("now"), 10, 64)
	queue, _ := strconv.ParseInt(f.arg("queue"), 10, 64)
	return UnpushedLines(UnpushedDeps{
		Store: s, EventsLog: events, LeadSeen: f.root + "/.swarm/lead/seen", Board: f.root + "/board",
		AgentsOK: f.arg("agents-ok") != "", AgentKinds: unpushedTestKinds, QueueMinutes: queue, Now: now,
		Rounds: func() []UnpushedRound { return UnpushedRounds(s, events) },
		Fm:     f.fm, Pane: f.pane, RepoDir: f.repoDir, Worktree: unpushedWorktreeFor, Git: f.git,
	})
}

// TestUnpushedMatchesBash goes red if the unpushed: lines differ from what bin/lib/lifecycle.sh's
// unpushed_lines printed over the same case, or ask for other reads in another order: a round a
// minute or a second short of queue_minutes flagged, or one exactly that old left off; work pushed
// in or after the round's second still flagged; a round with findings, no verdict or findings=00
// counted, or an earlier round read in place of the last; a failed or empty git read that drops a
// line LEAD_SEEN has, or keeps one it does not; a refspec that maps no story/<slug> ref, or excludes
// it, read as mapped; a done, lead, paneless or worktreeless story flagged; a long slug's pane looked
// up uncut; a stamp that is no real date that does not stop the read.
func TestUnpushedMatchesBash(t *testing.T) {
	rows := unpushedLoad(t)
	var names []string
	for _, r := range rows {
		names = append(names, r.name)
		t.Run(r.name, func(t *testing.T) {
			f := unpushedNewFake(t, r.name)
			var got strings.Builder
			for _, l := range f.run() {
				got.WriteString(l + "\n")
			}
			if got.String() != r.stdout {
				t.Errorf("UnpushedLines printed\n%q\nwant the bash's\n%q", got.String(), r.stdout)
			}
			if calls := strings.Join(f.calls, "\n"); calls != r.calls {
				t.Errorf("UnpushedLines called\n%q\nwant the bash's\n%q", calls, r.calls)
			}
		})
	}
	for _, want := range unpushedCases {
		if !slices.Contains(names, want) {
			t.Errorf("expected.tsv has no case %q", want)
		}
	}
}
