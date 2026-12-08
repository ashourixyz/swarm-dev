package longestchild

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// psRunner is a herdr whose ps prints tree for the tree read and comm for the name read, and logs
// each read's columns and bound. Its other methods panic through the nil AgentRunner it embeds.
type psRunner struct {
	iface.AgentRunner
	tree, comm string
	calls      *[]string
}

func (r psRunner) Processes(columns string, bound time.Duration) (string, error) {
	*r.calls = append(*r.calls, columns+" "+bound.String())
	if columns == CommColumns {
		return r.comm, nil
	}
	return r.tree, nil
}

// testNow is the time every case reads at, a whole second so a last own work compares exactly.
var testNow = time.Unix(1_800_000_000, 0)

// fixedNow is the clock every case reads but TestTimeIsReadAfterPs's.
func fixedNow() time.Time { return testNow }

// ago is the last own work, as bash passes it, s seconds before testNow.
func ago(s int64) string { return strconv.FormatInt(testNow.Unix()-s, 10) }

// testInfo is herdr's process info for the builder's pane, whose shell is pid 100.
const testInfo = `{"result":{"process_info":{"pane_id":"w:7","shell_pid":100}}}`

// The four lines that name none, written out here, not built from longestchild.go's reasons, so a
// changed word in a reason goes red: the stalled line and events.tsv carry them as the Python wrote them.
const (
	noneInfo       = "longest-running: none named (herdr's process info for its pane could not be read)"
	nonePs         = "longest-running: none named (ps could not be read)"
	noneTool       = "longest-running: none named (no Bash tool call is running a command)"
	noneForeground = "longest-running: none named (no foreground Bash call: every tool shell running a command started before its last own work)"
)

// snap starts a Bash tool shell's command line.
const snap = "/bin/zsh -c source /Users/u/.claude/shell-snapshots/snapshot-zsh-1.sh 2>/dev/null || true && eval "

// paneTree is the pane's processes: its shell (100) and the agent (200), and under the agent an MCP
// server and its worker, caffeinate and a hook's MCP server under sh -c, all with no tool shell.
var paneTree = []string{
	"  100     1  02:00:00 -zsh", "  200   100  02:00:00 claude --session-id s",
	"  250   200  01:59:30 node mcp-server.js", "  260   250  01:50:00 node worker.js",
	"  270   200     02:00 caffeinate -i -t 300", "  280   200  01:59:50 sh -c start-mcp.sh",
	"  281   280  01:59:49 node mcp2.js",
}

// hungTree is paneTree with two Bash tool shells: 330, a run_in_background server started 90 minutes
// ago, and the newer 300, the foreground call 45 minutes old, whose make test (given a token) runs
// scripts/test.sh, which runs the hung sleep (400). Another pane's tool shell runs an older sleep (590).
var hungTree = append(append([]string{}, paneTree...),
	"  300   200     45:03 "+snap+"'make test GH_TOKEN=SEKRIT'", "  310   300     45:02 make test GH_TOKEN=SEKRIT",
	"  320   310     45:01 bash scripts/test.sh", "  400   320     45:00 sleep 2700",
	"  330   200  01:30:00 "+snap+"'node server.js'", "  331   330  01:29:59 node server.js",
	"  590   999  1-03:00:01 "+snap+"'sleep 9999'", "  591   590  1-03:00:00 sleep 9999")

// hungLine names the sleep under make test under the foreground tool shell, by program name only.
const hungLine = "longest-running: pid 400, 45 min: sleep (under pid 310, 45 min: make > pid 320, 45 min: bash)"

// commOf is ps's name read for lines: each pid and its command's first word, as a stub ps gives it.
func commOf(lines []string) string {
	var b strings.Builder
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) < 4 {
			continue
		}
		b.WriteString(f[0] + " " + f[3] + "\n")
	}
	return b.String()
}

// lineFor is Line over a ps that prints lines (and their names, from commOf), with info and last.
func lineFor(t *testing.T, lines []string, info, last string) string {
	t.Helper()
	var calls []string
	got, err := Line(psRunner{tree: strings.Join(lines, "\n") + "\n", comm: commOf(lines), calls: &calls}, info, last, fixedNow)
	if err != nil {
		t.Fatalf("Line: %v", err)
	}
	return got
}

// with is hungTree with extra lines after it.
func with(extra ...string) []string { return append(append([]string{}, hungTree...), extra...) }

// If Line stops taking the oldest child at each step (naming make or bash), walks from the
// background server's shell, reads ps with other columns or no bound, or names an argument (the
// token, or the sleep's 2700), a row goes red.
func TestNamesTheHungLeaf(t *testing.T) {
	for _, c := range []struct{ name, last string }{
		{"no own work on record", ""},
		{"own work 46 minutes ago, just before the foreground shell started", ago(46 * 60)},
		{"a last own work that is no epoch", "17e8"},
	} {
		var calls []string
		lines := strings.Join(hungTree, "\n") + "\n"
		got, err := Line(psRunner{tree: lines, comm: commOf(hungTree), calls: &calls}, testInfo, c.last, fixedNow)
		if err != nil || got != hungLine {
			t.Errorf("%s: Line = %q, %v; want %q", c.name, got, err, hungLine)
		}
		want := []string{"pid=,ppid=,etime=,command= 10s", "pid=,comm= 10s"}
		if strings.Join(calls, "|") != strings.Join(want, "|") {
			t.Errorf("%s: ps reads %q; want %q", c.name, calls, want)
		}
	}
}

// If Line drops the check against the session's last own work, a builder hung outside Bash (its last
// own work came after every tool shell started) gets the old background server or the old foreground
// call named in place of none.
func TestShellBeforeLastWorkIsNotNamed(t *testing.T) {
	want := noneForeground
	if got := lineFor(t, hungTree, testInfo, ago(40*60)); got != want {
		t.Errorf("own work 40 minutes ago: Line = %q; want %q", got, want)
	}
}

// etime counts whole seconds, so a tool shell may seem to start up to Slack (2) seconds before the
// tool call it runs. If Line drops Slack, the shell that seems 2 seconds early is not named; if it
// grows it, the one 3 seconds early is.
func TestSlack(t *testing.T) {
	if got := lineFor(t, hungTree, testInfo, ago(45*60+1)); got != hungLine {
		t.Errorf("a shell that seems to start 2 s before the last own work: Line = %q; want %q", got, hungLine)
	}
	want := noneForeground
	if got := lineFor(t, hungTree, testInfo, ago(45*60)); got != want {
		t.Errorf("a shell that seems to start 3 s before the last own work: Line = %q; want %q", got, want)
	}
}

// ps's etime is in seconds, so siblings started in one second cannot be told apart: the newest pid is
// taken, for the tool shell and for each child. If Line takes the first listed or the lower pid, or
// a younger child over an older one, a row goes red.
func TestSiblingsTakeTheNewestPid(t *testing.T) {
	for _, c := range []struct {
		name  string
		lines []string
		want  string
	}{
		{"a second sleep started in the same second, listed first",
			append([]string{"  399   320     45:00 sleep 1"}, with("  401   320     45:00 cat")...),
			"longest-running: pid 401, 45 min: cat (under pid 310, 45 min: make > pid 320, 45 min: bash)"},
		{"a younger child beside the hung sleep",
			with("  402   320     10:00 tail -f log"), hungLine},
		{"a second foreground tool shell started in the same second",
			with("  305   200     45:03 "+snap+"'make lint'", "  306   305     44:00 make lint"),
			"longest-running: pid 306, 44 min: make"},
	} {
		if got := lineFor(t, c.lines, testInfo, ""); got != c.want {
			t.Errorf("%s: Line = %q; want %q", c.name, got, c.want)
		}
	}
}

// Each process is its program name only, the basename of ps's comm, never its arguments, which may
// hold a token. If Line prints the command, its first word's path, or a login shell's leading -, a
// row goes red.
func TestNamesTheProgramOnly(t *testing.T) {
	lines := with("  500   200     01:00 "+snap+"'curl -H token:SEKRIT x'", "  510   500     00:59 /usr/bin/curl -H token:SEKRIT x")
	if got, want := lineFor(t, lines, testInfo, ""), "longest-running: pid 510, 0 min: curl"; got != want {
		t.Errorf("a command holding a token: Line = %q; want %q", got, want)
	}
	var calls []string
	comm := commOf(hungTree) + "400 /Applications/Visual Studio Code.app/Contents/MacOS/Electron\n310 -make\n"
	got, err := Line(psRunner{tree: strings.Join(hungTree, "\n"), comm: comm, calls: &calls}, testInfo, "", fixedNow)
	want := "longest-running: pid 400, 45 min: Electron (under pid 310, 45 min: make > pid 320, 45 min: bash)"
	if err != nil || got != want {
		t.Errorf("a program whose path holds a space: Line = %q, %v; want %q", got, err, want)
	}
	// A leaf gone between the two reads is named by its command's first word, its path cut.
	got, err = Line(psRunner{tree: strings.Join(lines, "\n"), comm: commOf(hungTree), calls: &calls}, testInfo, "", fixedNow)
	if want := "longest-running: pid 510, 0 min: curl"; err != nil || got != want {
		t.Errorf("a leaf with no name read: Line = %q, %v; want %q", got, err, want)
	}
}

// Each reason a line names none. If Line names a process for any of these, gives another reason, or
// reads ps when herdr's process info gives no shell, a row goes red.
func TestNoneNamedReasons(t *testing.T) {
	tool := []string{"  300   200     45:03 " + snap + "'make lint'"}
	other := []string{"  700   1  01:00:00 -zsh", "  710   700  01:00:00 " + snap + "'sleep 9'", "  711   710  01:00:00 sleep 9"}
	for _, c := range []struct {
		name, info string
		lines      []string
		want       string
		psReads    int
	}{
		{"no process info", "", hungTree, noneInfo, 0},
		{"process info that is not JSON", "herdr: no pane", hungTree, noneInfo, 0},
		{"no result", `{"error":{"code":"not_found"}}`, hungTree, noneInfo, 0},
		{"a result that is a list", `{"result":[]}`, hungTree, noneInfo, 0},
		{"a null shell_pid", `{"result":{"process_info":{"shell_pid":null}}}`, hungTree, noneInfo, 0},
		{"a shell_pid int() refuses", `{"result":{"process_info":{"shell_pid":"1.5"}}}`, hungTree, noneInfo, 0},
		{"a shell_pid of NaN", `{"result":{"process_info":{"shell_pid":NaN}}}`, hungTree, noneInfo, 0},
		{"ps printing nothing", testInfo, nil, nonePs, 1},
		{"ps printing no line of four fields with a numeric pid and ppid", testInfo,
			[]string{"  PID  PPID ELAPSED COMMAND", "  100  1 02:00:00"}, nonePs, 1},
		{"no tool shell, only caffeinate and MCP servers", testInfo, paneTree, noneTool, 2},
		{"a tool shell running no command", testInfo, append(append([]string{}, paneTree...), tool...), noneTool, 2},
		{"a tool shell in another pane only", testInfo, append(append([]string{}, paneTree...), other...), noneTool, 2},
		{"a shell_pid past Go's int", `{"result":{"process_info":{"shell_pid":99999999999999999999}}}`, hungTree, noneTool, 2},
		{"a shell_pid string past Go's int", `{"result":{"process_info":{"shell_pid":"99999999999999999999"}}}`, hungTree, noneTool, 2},
		{"a shell_pid of false, pid 0", `{"result":{"process_info":{"shell_pid":false}}}`, hungTree, noneTool, 2},
		{"every tool shell older than the last own work", testInfo, hungTree, noneForeground, 2},
	} {
		var calls []string
		last := ""
		if c.want == noneForeground {
			last = ago(40 * 60)
		}
		text := ""
		if c.lines != nil {
			text = strings.Join(c.lines, "\n") + "\n"
		}
		got, err := Line(psRunner{tree: text, comm: commOf(c.lines), calls: &calls}, c.info, last, fixedNow)
		if err != nil || got != c.want {
			t.Errorf("%s: Line = %q, %v; want %q", c.name, got, err, c.want)
		}
		if len(calls) != c.psReads {
			t.Errorf("%s: %d ps reads %q; want %d", c.name, len(calls), calls, c.psReads)
		}
	}
}

// herdr's shell_pid is read as Python's int() reads it: a string with spaces or underscores, a whole
// float, or true (pid 1, the pane shell's parent here). If Line reads only a JSON int, a row goes red.
func TestShellPidForms(t *testing.T) {
	for _, pid := range []string{`"100"`, `" 100 "`, `"1_00"`, `100.0`, `100.7`, `true`} {
		info := `{"result":{"process_info":{"shell_pid":` + pid + `}}}`
		if got := lineFor(t, hungTree, info, ""); got != hungLine {
			t.Errorf("shell_pid %s: Line = %q; want %q", pid, got, hungLine)
		}
	}
}

// ps's etime in the days form, dd-hh:mm:ss, counts each day: if Line drops the days, the minutes go
// red.
func TestDaysEtime(t *testing.T) {
	lines := append(append([]string{}, paneTree...),
		"  300   200  2-00:00:05 "+snap+"'make lint'", "  310   300  2-00:00:04 make lint", "  320   310  1-23:59:59 sleep 9")
	if got, want := lineFor(t, lines, testInfo, ""), "longest-running: pid 320, 2879 min: sleep (under pid 310, 2880 min: make)"; got != want {
		t.Errorf("Line = %q; want %q", got, want)
	}
}

// Where longest_child.py raised an error it did not catch, Line gives an error and no line: a
// shell_pid of Infinity, ps output that is not UTF-8, or an etime int() refuses on a process it
// reads. An etime it never reads (another pane's) is no error. If Line names a process or none in
// place of the error, or reads every etime, a row goes red.
func TestErrorsWherePythonRaised(t *testing.T) {
	var calls []string
	inf := `{"result":{"process_info":{"shell_pid":Infinity}}}`
	if got, err := Line(psRunner{tree: strings.Join(hungTree, "\n"), calls: &calls}, inf, "", fixedNow); err == nil || got != "" {
		t.Errorf("a shell_pid of Infinity: Line = %q, %v; want an error", got, err)
	}
	bad := strings.Join(hungTree, "\n") + "\n  600   1  01:00 \xff\n"
	if got, err := Line(psRunner{tree: bad, calls: &calls}, testInfo, "", fixedNow); err == nil || got != "" {
		t.Errorf("ps output that is not UTF-8: Line = %q, %v; want an error", got, err)
	}
	broken := append(append([]string{}, hungTree[:len(hungTree)-5]...), "  400   320     45:xx sleep 2700")
	if got, err := Line(psRunner{tree: strings.Join(broken, "\n"), comm: commOf(broken), calls: &calls}, testInfo, "", fixedNow); err == nil || got != "" {
		t.Errorf("an etime int() refuses on the leaf: Line = %q, %v; want an error", got, err)
	}
	unread := append(append([]string{}, hungTree...), "  592   590     zz:zz sleep 1")
	if got := lineFor(t, unread, testInfo, ""); got != hungLine {
		t.Errorf("an etime int() refuses on a process never read: Line = %q; want %q", got, hungLine)
	}
}

// A parent chain that loops (pid 310 listed twice, the second time under 320) ends, where the Python
// looped for ever. If Line loses its bound, this test hangs until go test's timeout.
func TestLoopingChainEnds(t *testing.T) {
	lines := with("  310   320     45:02 make test")
	if got := lineFor(t, lines, testInfo, ""); !strings.HasPrefix(got, "longest-running: pid ") {
		t.Errorf("Line = %q; want a named line", got)
	}
}

// psCounter is psRunner with its ps reads counted in reads.
type psCounter struct {
	psRunner
	reads *int
}

func (r psCounter) Processes(columns string, bound time.Duration) (string, error) {
	*r.reads++
	return r.psRunner.Processes(columns, bound)
}

// The Python read time.time() after both ps reads. If Line reads the clock before them, a ps that takes
// 10 seconds leaves the time read 10 seconds stale, and the foreground shell, which seems to start 2
// seconds before the last own work, looks older than Slack allows: none is named in place of the sleep.
func TestTimeIsReadAfterPs(t *testing.T) {
	var calls []string
	reads := 0
	now := func() time.Time {
		if reads < 2 {
			return testNow.Add(-10 * time.Second)
		}
		return testNow
	}
	r := psCounter{psRunner{tree: strings.Join(hungTree, "\n"), comm: commOf(hungTree), calls: &calls}, &reads}
	if got, err := Line(r, testInfo, ago(45*60+1), now); err != nil || got != hungLine {
		t.Errorf("Line = %q, %v; want %q", got, err, hungLine)
	}
}
