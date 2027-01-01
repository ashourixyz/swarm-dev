package tidy

import (
	"bytes"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// The fixtures' sessions: old is the superseded one, whose root is pid 100, and new leads as pid 900.
const (
	oldleadTestEarly = "Sat Dec 26 09:00:00 2026"
	oldleadTestRoot  = "Sat Dec 26 10:00:00 2026"
	oldleadTestLater = "Sat Dec 26 11:00:00 2026"
	oldleadTestBin   = "/plugin/swarm wait --lead 60000"
)

// oldleadTestStore is a store that holds the lead file alone; err, when set, fails its read.
type oldleadTestStore struct {
	iface.Store
	text string
	err  error
}

func (s oldleadTestStore) ReadFile(path string) ([]byte, error) {
	if path != "/p/.swarm/lead/leads.tsv" {
		return nil, fs.ErrNotExist
	}
	return []byte(s.text), s.err
}

// oldleadTestRow is one claim row; the time only has to parse.
func oldleadTestRow(session, pid, start string) string {
	return strings.Join([]string{leadfile.KindClaim, session, pid, start, "2026-12-26T12:00:00Z"}, "\t") + "\n"
}

// oldleadTestPs is one ps line, padded as ps pads it.
func oldleadTestPs(pid, ppid, start, command string) string {
	return "  " + pid + "  " + ppid + " " + start + "     " + command + "\n"
}

// oldleadTestRun is OldLeads over a lead file and a ps output: what it printed, and its ps reads.
func oldleadTestRun(st oldleadTestStore, ps string, psErr error) (string, []string) {
	var out bytes.Buffer
	var reads []string
	OldLeads(Deps{Store: st, Out: &out, Project: "/p", ProcessesWide: func(columns string, bound time.Duration) (string, error) {
		reads = append(reads, columns+" "+bound.String())
		return ps, psErr
	}})
	return out.String(), reads
}

var (
	oldleadTestRows = oldleadTestRow("old", "100", oldleadTestRoot) + oldleadTestRow("new", "900", oldleadTestRoot)
	oldleadTestTree = oldleadTestPs("1", "0", oldleadTestEarly, "/sbin/launchd") +
		oldleadTestPs("50", "1", oldleadTestEarly, "-zsh") +
		oldleadTestPs("100", "50", oldleadTestRoot, "/home/u/.local/bin/claude --resume old") +
		oldleadTestPs("900", "1", oldleadTestRoot, "claude --session-id new") +
		oldleadTestPs("901", "900", oldleadTestLater, "swarm.sh wait --lead")
)

// Each case is the section after its heading, for the lead file rows (oldleadTestRows when "") and
// oldleadTestTree with ps's extra lines. A shared case also holds a wait --lead under the root, so a
// rule that lost its shared check would list it.
func TestOldLeads(t *testing.T) {
	wait := oldleadTestPs("101", "100", oldleadTestLater, "bash /plugin/bin/swarm.sh wait --lead 60000")
	shared := func(why string) string {
		return "  session old, pid 100: shared, so nothing under it is listed (" + why + ")\n"
	}
	other := "not a wait --lead or watch\n"
	for _, c := range []struct{ name, rows, tree, extra, want string }{
		{name: "bash wait --lead, its binary child and a watch grandchild",
			extra: wait + oldleadTestPs("102", "101", oldleadTestLater, oldleadTestBin) +
				oldleadTestPs("103", "100", oldleadTestLater, "/bin/zsh -c run") +
				oldleadTestPs("104", "103", oldleadTestLater, "/plugin/bin/swarm.sh watch --epic e"),
			want: "  session old, pid 100:\n    target  102  wait --lead\n    target  101  wait --lead\n" +
				"    target  104  watch\n    keep    103  other  " + other},
		{name: "one exec'd wait --lead, started in the root's own second",
			extra: oldleadTestPs("101", "100", oldleadTestRoot, "swarm.sh wait --lead") +
				oldleadTestPs("102", "101", oldleadTestLater, "gh api graphql"),
			want: "  session old, pid 100:\n    target  102  wait --lead\n    target  101  wait --lead\n"},
		{name: "day-first starts, as en_GB prints them",
			rows: oldleadTestRow("old", "100", "Sat 26 Dec 10:00:00 2026") + oldleadTestRow("new", "900", oldleadTestRoot),
			extra: oldleadTestPs("101", "100", "Sat 26 Dec 11:00:00 2026", "swarm.sh watch") +
				oldleadTestPs("102", "100", "Sat 26 Dec 09:00:00 2026", "swarm.sh watch"),
			want: "  session old, pid 100:\n    target  101  watch\n    keep    102  watch  its start is unknown or before the session's\n"},
		{name: "a merge and its child",
			extra: oldleadTestPs("101", "100", oldleadTestLater, "swarm.sh merge https://github.com/o/r/pull/7") +
				oldleadTestPs("102", "101", oldleadTestLater, "swarm.sh watch"),
			want: "  session old, pid 100:\n    keep    102  merge  a running merge\n    keep    101  merge  a running merge\n"},
		{name: "a wait --lead with a merge under it, two levels down",
			extra: wait + oldleadTestPs("102", "101", oldleadTestLater, oldleadTestBin) +
				oldleadTestPs("103", "102", oldleadTestLater, "bash /plugin/bin/swarm.sh merge https://github.com/o/r/pull/7") +
				oldleadTestPs("104", "103", oldleadTestLater, "sleep 5"),
			want: "  session old, pid 100:\n    keep    104  merge  a running merge\n    keep    103  merge  a running merge\n" +
				"    keep    102  other  " + other + "    keep    101  wait --lead  a merge runs under it\n"},
		{name: "a root whose own command line names a wait --lead is no target",
			tree: strings.Replace(oldleadTestTree, "--resume old", "swarm.sh wait --lead", 1),
			want: "  session old, pid 100: nothing runs under it\n"},
		{name: "a root whose pid lives on with another start",
			tree: strings.Replace(oldleadTestTree, "50 "+oldleadTestRoot, "50 "+oldleadTestLater, 1), extra: wait,
			want: "  sessions whose process is gone: 1\n"},
		{name: "a superseded row with pid 0", rows: oldleadTestRow("old", "0", oldleadTestRoot) + oldleadTestRow("new", "900", oldleadTestRoot),
			extra: wait, want: "  session old: its pid was not recorded, so nothing is listed\n"},
		{name: "a superseded row with no start", rows: oldleadTestRow("old", "100", "-") + oldleadTestRow("new", "900", oldleadTestRoot),
			extra: wait, want: "  session old: its pid was not recorded, so nothing is listed\n"},
		{name: "a superseded row whose start is in no known form", rows: oldleadTestRow("old", "100", "Sa 26 Dez 10:00:00 2026") + oldleadTestRow("new", "900", oldleadTestRoot),
			extra: wait, want: "  session old, pid 100: its recorded start could not be read, so nothing is listed\n"},
		{name: "lookalikes",
			extra: oldleadTestPs("101", "100", oldleadTestLater, "swarm.sh wait --leader") +
				oldleadTestPs("102", "100", oldleadTestLater, "swarm_sh watch") +
				oldleadTestPs("103", "100", oldleadTestLater, "swarm.sh wait --stall s --lead"),
			want: "  session old, pid 100:\n    keep    101  other  " + other + "    keep    102  other  " + other + "    keep    103  other  " + other},
		{name: "a command that only names one is no target, and what a zsh -c starts is its own",
			extra: oldleadTestPs("101", "100", oldleadTestLater, "rg swarm.sh watch README.md") +
				oldleadTestPs("102", "101", oldleadTestLater, "sleep 5") +
				oldleadTestPs("103", "100", oldleadTestLater, "codex exec never run bash /plugin/bin/swarm.sh wait --lead here") +
				oldleadTestPs("104", "100", oldleadTestLater, "/bin/zsh -c /plugin/bin/swarm.sh watch && make") +
				oldleadTestPs("105", "104", oldleadTestLater, "/bin/sh /plugin/bin/swarm.sh watch"),
			want: "  session old, pid 100:\n    keep    102  other  " + other + "    keep    101  other  " + other + "    keep    103  other  " + other +
				"    target  105  watch\n    keep    104  other  " + other},
		{name: "a merge named anywhere is kept, as a zsh -c that runs one is",
			extra: oldleadTestPs("101", "100", oldleadTestLater, "/bin/zsh -c /plugin/bin/swarm.sh merge u") +
				oldleadTestPs("102", "101", oldleadTestLater, "swarm.sh watch"),
			want: "  session old, pid 100:\n    keep    102  merge  a running merge\n    keep    101  merge  a running merge\n"},
		{name: "a child that started before the root, and one with no start ps gives",
			extra: oldleadTestPs("101", "100", oldleadTestEarly, "swarm.sh wait --lead") +
				oldleadTestPs("102", "100", "Sa 26 Dez 11:00:00 2026", "swarm.sh watch"),
			want: "  session old, pid 100:\n    keep    101  wait --lead  its start is unknown or before the session's\n" +
				"    keep    102  watch  its start is unknown or before the session's\n"},
		{name: "shared: another session's row names the root",
			rows:  oldleadTestRow("older", "100", oldleadTestRoot) + oldleadTestRow("old", "100", oldleadTestRoot) + oldleadTestRow("new", "900", oldleadTestRoot),
			extra: wait, want: strings.Replace(shared(oldleadOtherRow), "old", "older", 1) + shared(oldleadOtherRow)},
		{name: "shared: another session's row names the root's pid with no start",
			rows:  oldleadTestRow("older", "100", "-") + oldleadTestRow("old", "100", oldleadTestRoot) + oldleadTestRow("new", "900", oldleadTestRoot),
			extra: wait, want: "  session older: its pid was not recorded, so nothing is listed\n" + shared(oldleadOtherRow)},
		{name: "shared: the current lead runs under the root", tree: strings.Replace(oldleadTestTree, "900  1 ", "900  100 ", 1),
			extra: wait, want: shared(oldleadLeadTree)},
		{name: "shared: the root runs under the current lead", tree: strings.Replace(oldleadTestTree, "50  1 ", "50  900 ", 1),
			extra: wait, want: shared(oldleadLeadTree)},
		{name: "shared: a second claude by argv[0]", extra: wait + oldleadTestPs("102", "101", oldleadTestLater, "/usr/local/bin/claude -p hi"),
			want: shared(oldleadOtherClaude)},
		{name: "shared: a second claude by its npm package", extra: wait + oldleadTestPs("102", "100", oldleadTestLater, "node /lib/node_modules/@anthropic-ai/claude-code/start.js"),
			want: shared(oldleadOtherClaude)},
		{name: "shared: a second claude by its cli.js", extra: wait + oldleadTestPs("102", "100", oldleadTestLater, "node /opt/claude-code/cli.js"),
			want: shared(oldleadOtherClaude)},
		{name: "shared: a second claude in the desktop app",
			extra: wait + oldleadTestPs("102", "100", oldleadTestLater, "/Users/u/Library/Application Support/Claude/claude-code/2.1/claude.app/Contents/MacOS/claude --resume x"),
			want:  shared(oldleadOtherClaude)},
		{name: "a file inside Claude.app as an argument is no claude",
			extra: oldleadTestPs("102", "100", oldleadTestLater, "/bin/cat /Applications/Claude.app/Contents/Info.plist"),
			want:  "  session old, pid 100:\n    keep    102  other  " + other},
		{name: "shared: the root is no claude", tree: strings.Replace(oldleadTestTree, "/home/u/.local/bin/claude --resume old", "node /opt/daemon.js", 1),
			extra: wait, want: shared(oldleadNoClaude)},
		{name: "shared: the current lead's pid was not recorded", rows: oldleadTestRow("old", "100", oldleadTestRoot) + oldleadTestRow("new", "0", oldleadTestRoot),
			extra: wait, want: shared(oldleadLeadUnknown)},
		{name: "shared: the current lead's start was not recorded", rows: oldleadTestRow("old", "100", oldleadTestRoot) + oldleadTestRow("new", "900", "-"),
			extra: wait, want: shared(oldleadLeadUnknown)},
		{name: "shared: the current lead's process is gone", rows: oldleadTestRow("old", "100", oldleadTestRoot) + oldleadTestRow("new", "900", oldleadTestEarly),
			extra: wait, want: shared(oldleadLeadGone)},
		{name: "shared: a rekeyed old id of the lead's own process", rows: oldleadTestRow("old", "100", oldleadTestRoot) + oldleadTestRow("new", "100", oldleadTestRoot),
			extra: wait, want: shared(oldleadLeadPid)},
		{name: "the last row of a session that took the lead back names its root",
			rows: oldleadTestRow("old", "77", oldleadTestEarly) + oldleadTestRow("new", "900", oldleadTestRoot) +
				strings.Replace(oldleadTestRow("old", "100", oldleadTestRoot), leadfile.KindClaim, leadfile.KindTakeBack, 1) +
				strings.Replace(oldleadTestRow("new", "900", oldleadTestRoot), leadfile.KindClaim, leadfile.KindTakeBack, 1),
			extra: wait, want: "  session old, pid 100:\n    target  101  wait --lead\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			rows, tree := c.rows, c.tree
			if rows == "" {
				rows = oldleadTestRows
			}
			if tree == "" {
				tree = oldleadTestTree
			}
			got, reads := oldleadTestRun(oldleadTestStore{text: rows}, tree+c.extra, nil)
			if got != oldleadHead+c.want {
				t.Errorf("OldLeads printed:\n%s\nwant:\n%s", got, oldleadHead+c.want)
			}
			if strings.Join(reads, ";") != oldleadPsColumns+" "+oldleadPsBound.String() {
				t.Errorf("ps reads %q; want one, of %s within %s", reads, oldleadPsColumns, oldleadPsBound)
			}
		})
	}
}

// The lead new resumed in pid 950, and its row says so: --stop-old-lead stops the superseded session's wait and
// nothing of the lead's. If the lead row still named 900, which has gone, the root would read as shared and 101
// would get no TERM; if the lead's own session were listed, 951 would get one: red either way.
func TestStopOldLeadsAfterAResume(t *testing.T) {
	tree := strings.Replace(strings.Replace(oldleadTestTree, "900  1 "+oldleadTestRoot, "950  1 "+oldleadTestLater, 1), "901  900 ", "951  950 ", 1)
	w := &oldstopTestWorld{reads: []oldstopTestRead{{ps: tree + oldleadTestPs("101", "100", oldleadTestLater, "swarm.sh wait --lead")}}}
	got, err := oldstopTestRun(oldleadTestStore{text: oldleadTestRows + oldleadTestRow("new", "950", oldleadTestLater)}, w)
	want := oldstopHead + "  session old, pid 100:\n    target  101  wait --lead  sent TERM, still running\n"
	if err != nil || got != want {
		t.Errorf("StopOldLeads: error %v, printed:\n%s\nwant no error and:\n%s", err, got, want)
	}
	if log, want := strings.Join(w.log, ", "), "ps, ps, TERM 101, sleep 2s, ps"; log != want {
		t.Errorf("calls: %s; want %s", log, want)
	}
}

// No text of a command line reaches the output, whatever the process is: a target, one kept, one in a
// merge, or the root. If a line printed the command, the token or the escape byte would show.
func TestOldLeadsPrintsNoCommandLine(t *testing.T) {
	const secret = " Authorization: token x \x1b[31m"
	ps := strings.ReplaceAll(oldleadTestTree, "--resume old", "--resume old"+secret) +
		oldleadTestPs("101", "100", oldleadTestLater, "swarm.sh wait --lead"+secret) +
		oldleadTestPs("102", "100", oldleadTestLater, "curl -H"+secret) +
		oldleadTestPs("103", "100", oldleadTestLater, "swarm.sh merge"+secret)
	got, _ := oldleadTestRun(oldleadTestStore{text: oldleadTestRows}, ps, nil)
	if !strings.Contains(got, "target  101") || !strings.Contains(got, "keep    102") || !strings.Contains(got, "keep    103") {
		t.Fatalf("the section is %q; want 101, 102 and 103 in it", got)
	}
	for _, s := range []string{"Authorization", "token", "\x1b", "curl"} {
		if strings.Contains(got, s) {
			t.Errorf("the section holds %q: %q", s, got)
		}
	}
}

// With nobody superseded there is no section and no ps read; a lead file or a ps that cannot be read
// is one line. If a failed read read as an empty one, the section would call the live root gone.
func TestOldLeadsReads(t *testing.T) {
	bad := errors.New("cut short")
	for _, c := range []struct {
		name  string
		st    oldleadTestStore
		ps    string
		psErr error
		want  string
		reads int
	}{
		{"no lead file", oldleadTestStore{err: fs.ErrNotExist}, oldleadTestTree, nil, "", 0},
		{"one lead, superseding nobody", oldleadTestStore{text: oldleadTestRow("new", "900", oldleadTestRoot)}, oldleadTestTree, nil, "", 0},
		{"a lead file that fails", oldleadTestStore{err: bad}, oldleadTestTree, nil, oldleadNoFile, 0},
		{"a lead file with a bad line", oldleadTestStore{text: "claim\told\n"}, oldleadTestTree, nil, oldleadNoFile, 0},
		{"a ps cut short", oldleadTestStore{text: oldleadTestRows}, oldleadTestTree, bad, oldleadNoPs, 1},
		{"a ps that prints nothing", oldleadTestStore{text: oldleadTestRows}, "", nil, oldleadNoPs, 1},
	} {
		if got, reads := oldleadTestRun(c.st, c.ps, c.psErr); got != c.want || len(reads) != c.reads {
			t.Errorf("%s: printed %q with %d ps reads; want %q with %d", c.name, got, len(reads), c.want, c.reads)
		}
	}
}
