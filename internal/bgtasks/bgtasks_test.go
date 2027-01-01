package bgtasks

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// heldRunner answers FileHeld from held (a path missing from it gives err), and logs each path asked.
type heldRunner struct {
	iface.AgentRunner
	held  map[string]bool
	err   error
	asked []string
}

func (r *heldRunner) FileHeld(path string, bound time.Duration) (bool, error) {
	r.asked = append(r.asked, path)
	if bound != TaskBound {
		return false, errors.New("wrong bound")
	}
	h, ok := r.held[path]
	if !ok {
		return false, r.err
	}
	return h, nil
}

// now is the clock the tests run at: 2026-12-08T12:00:00Z.
const now = 1796731200

// at is a timestamp minutes before now.
func at(minutes int) string {
	return time.Unix(now-int64(minutes)*60, 0).UTC().Format("2006-01-02T15:04:05.000Z")
}

func bashCall(id string, minutes int, command string) string {
	return `{"type":"assistant","timestamp":"` + at(minutes) + `","message":{"content":[{"type":"tool_use","id":"` + id +
		`","name":"Bash","input":{"command":` + quote(command) + `,"run_in_background":true}}]}}`
}

func launch(useID, task string, minutes int, out string) string {
	text := "Command running in background with ID: " + task
	if out != "" {
		text += ". Output is being written to: " + out + ". You will be notified when it completes"
	}
	return `{"type":"user","timestamp":"` + at(minutes) + `","message":{"content":[{"type":"tool_result","tool_use_id":"` + useID +
		`","content":` + quote(text) + `}]},"toolUseResult":{"backgroundTaskId":"` + task + `"}}`
}

func toolCall(id, name string, minutes int) string {
	return `{"type":"assistant","timestamp":"` + at(minutes) + `","message":{"content":[{"type":"tool_use","id":"` + id + `","name":"` + name + `"}]}}`
}

func result(useID string, minutes int, r string) string {
	return `{"type":"user","timestamp":"` + at(minutes) + `","message":{"content":[{"type":"tool_result","tool_use_id":"` + useID +
		`","content":"ok"}]},"toolUseResult":` + r + `}`
}

func notice(task, status string) string {
	return `{"type":"user","message":{"content":"<task-notification>\n<task-id>` + task + `</task-id>` + status + `\n</task-notification>"}}`
}

func quote(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

// running scans lines and asks Running with stall_minutes 30 at now.
func running(t *testing.T, r *heldRunner, stall string, lines ...string) bool {
	t.Helper()
	tasks, err := Scan(lines)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	got, err := tasks.Running(stall, "", now, r)
	if err != nil {
		t.Fatalf("Running: %v", err)
	}
	return got
}

// Each row is one rule of the transcript read. If someone drops the <status> check, counts a
// TaskUpdate's taskId, reads sidechain entries, loses the cap, or holds a swarm.sh wait to it, the row
// for that rule goes red.
func TestRunningRules(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines []string
		stall string
		want  bool
	}{
		{"a shell launched 60 minutes ago with no end counts", []string{launch("t1", "b1", 60, "")}, "30", true},
		{"its end, a notification with a status, ends it", []string{launch("t1", "b1", 60, ""), notice("b1", "<status>completed</status>")}, "30", false},
		{"a check-in with no status ends nothing", []string{launch("t1", "b1", 60, ""), notice("b1", "")}, "30", true},
		{"an end delivered as an attachment's prompt ends it", []string{launch("t1", "b1", 60, ""),
			`{"type":"attachment","attachment":{"prompt":"<task-notification><task-id>b1</task-id><status>killed</status></task-notification>"}}`}, "30", false},
		{"a shell launched 95 minutes ago is past 3 x 30 minutes", []string{launch("t1", "b1", 95, "")}, "30", false},
		{"with stall_minutes 40 the same shell counts", []string{launch("t1", "b1", 95, "")}, "40", true},
		{"with no stall_minutes any live task counts, at any age", []string{launch("t1", "b1", 500, "")}, "", true},
		{"a launch with no Z on its timestamp is long ago", []string{strings.Replace(launch("t1", "b1", 5, ""), "Z\"", "\"", 1)}, "30", false},
		{"a background swarm.sh watch counts past the cap", []string{bashCall("t1", 200, "swarm.sh watch --epic e1"), launch("t1", "b1", 200, "")}, "30", true},
		{"a watch with #891's line after it is held to the cap", []string{bashCall("t1", 200, "swarm.sh watch; x=1; $=x 2>/dev/null"), launch("t1", "b1", 200, "")}, "30", false},
		{"a wait whose call was not run in the background is held to the cap", []string{
			strings.Replace(bashCall("t1", 200, "swarm.sh watch"), `"run_in_background":true`, `"run_in_background":false`, 1), launch("t1", "b1", 200, "")}, "30", false},
		{"an async subagent counts", []string{result("a1", 60, `{"status":"async_launched","agentId":"ag1"}`)}, "30", true},
		{"a Monitor's taskId counts", []string{toolCall("m1", "Monitor", 60), result("m1", 60, `{"taskId":"mon1"}`)}, "30", true},
		{"a TaskUpdate's taskId is no task", []string{toolCall("u1", "TaskUpdate", 60), result("u1", 60, `{"taskId":"7"}`)}, "30", false},
		{"a sidechain launch is skipped", []string{strings.Replace(launch("t1", "b1", 60, ""), "{", `{"isSidechain":true,`, 1)}, "30", false},
		{"a relaunch after its end counts again", []string{launch("t1", "b1", 60, ""), notice("b1", "<status>completed</status>"), launch("t2", "b1", 50, "")}, "30", true},
		{"a line that is no JSON is skipped", []string{`{"backgroundTaskId": nope`}, "30", false},
	} {
		if got := running(t, &heldRunner{}, tc.stall, tc.lines...); got != tc.want {
			t.Errorf("%s: running %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A shell whose output file no process holds has ended, notified or not; a file that cannot be
// checked leaves it counting. FileHeld is asked only for a task that would count, so a task past the
// cap is never checked. If someone inverts the held answer, counts an error as ended, or asks for every
// task, a row goes red.
func TestRunningOutputFile(t *testing.T) {
	const out = "/w/tasks/b1.output"
	for _, tc := range []struct {
		name    string
		minutes int
		held    map[string]bool
		want    bool
		asked   []string
	}{
		{"held by a process: counts", 60, map[string]bool{out: true}, true, []string{out}},
		{"held by none: ended", 60, map[string]bool{out: false}, false, []string{out}},
		{"not known (a file that is gone): counts", 60, nil, true, []string{out}},
		{"past the cap: no check at all", 95, map[string]bool{out: true}, false, nil},
	} {
		r := &heldRunner{held: tc.held, err: errors.New("not known")}
		got := running(t, r, "30", bashCall("t1", tc.minutes, "make test"), launch("t1", "b1", tc.minutes, out))
		if got != tc.want || !slices.Equal(r.asked, tc.asked) {
			t.Errorf("%s: running %v, asked %q; want %v, %q", tc.name, got, r.asked, tc.want, tc.asked)
		}
	}
}

// The output file is the one the launch text names for its own task id, the greedy match on its line.
// If the pattern took another task's file, or stopped at the first /tasks/ on the line, the asked path
// would differ.
func TestOutputFileNamed(t *testing.T) {
	r := &heldRunner{held: map[string]bool{}}
	line := launch("t1", "b1", 5, "/a/tasks/b9.output/x/tasks/b1.output")
	running(t, r, "30", line)
	if want := []string{"/a/tasks/b9.output/x/tasks/b1.output"}; !slices.Equal(r.asked, want) {
		t.Errorf("asked %q, want %q", r.asked, want)
	}
}

// SwarmWait's rows are commands agents run in the background, #891's among them, and the shlex forms. If a part
// that is not a wait passed, or the glue words, assignments or redirections stopped being dropped, a
// row goes red.
func TestSwarmWait(t *testing.T) {
	for _, tc := range []struct {
		cmd  any
		want bool
	}{
		{"swarm.sh watch --epic e1", true},
		{`SWARM_PROJECT=/p /x/bin/swarm.sh wait-github`, true},
		{`unset GITHUB_TOKEN; /x/bin/swarm.sh wait-pr --head abc https://github.com/o/r/pull/1 > /tmp/w.out 2>&1; echo "rc=$?" >> /tmp/w.out`, true},
		{"swarm.sh wait --stall --idle s1 && swarm.sh tell s1 nudge /tmp/n.md", true},
		{"cd /x || exit 1 && SWARM_X=1 FOO=2 swarm.sh merge https://x", true},
		{"swarm.sh wait s1 &>> /tmp/log", true},
		{`'swarm.sh' "wait" s1`, true},
		{"swarm.sh watch --epic e1; x=1; $=x 2>/dev/null", false},
		{"grep swarm.sh watch", false},
		{"swarm.sh tell s1 nudge /tmp/n.md", false},
		{"swarm.sh wait s1 | tee /tmp/x", false},
		{"swarm.sh", false},
		{"swarm.sh 'watch", false},
		{`swarm.sh wait \`, false},
		{"", false},
		{nil, false},
		{int64(5), false},
	} {
		if got := SwarmWait(tc.cmd); got != tc.want {
			t.Errorf("SwarmWait(%q) = %v, want %v", tc.cmd, got, tc.want)
		}
	}
}

// shlexSplit is shlex.split in POSIX mode. If quotes stopped joining a word, a quoted empty string
// stopped being a word, or a backslash in double quotes kept or dropped the wrong bytes, a row goes red.
func TestShlexSplit(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string
		ok   bool
	}{
		{`a "b c"  d`, []string{"a", "b c", "d"}, true},
		{`''`, []string{""}, true},
		{`a\ b`, []string{"a b"}, true},
		{`"a\"b\\c\d"`, []string{`a"b\c\d`}, true},
		{`'a\b'`, []string{`a\b`}, true},
		{`a"b"c`, []string{"abc"}, true},
		{"  ", nil, true},
		{`"a`, nil, false},
		{`a\`, nil, false},
	} {
		got, ok := shlexSplit(tc.in)
		if ok != tc.ok || !slices.Equal(got, tc.want) {
			t.Errorf("shlexSplit(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

// LoggedAt reads only a string ending in Z, by its first 19 characters. If it read local time, took a
// timestamp with no Z, or a day the month lacks, a row goes red.
func TestLoggedAt(t *testing.T) {
	for _, tc := range []struct {
		line string
		want int64
	}{
		{`{"timestamp":"2026-12-08T12:00:00.000Z"}`, now},
		{`{"timestamp":"2026-12-08T12:00:00Z"}`, now},
		{`{"timestamp":"2026-12-08T12:00:00.000"}`, 0},
		{`{"timestamp":"2026-02-30T12:00:00.000Z"}`, 0},
		{`{"timestamp":5}`, 0},
		{`{}`, 0},
	} {
		tasks, err := Scan([]string{strings.Replace(tc.line, "{", `{"toolUseResult":{"backgroundTaskId":"b1"},`, 1)})
		if err != nil {
			t.Fatalf("Scan(%s): %v", tc.line, err)
		}
		if got := tasks.at["b1"]; got != tc.want {
			t.Errorf("LoggedAt(%s) = %d, want %d", tc.line, got, tc.want)
		}
	}
}

// Where the Python raised (and so exited 1), Scan errs, unless any() stopped first. If someone made a
// message that is no object read as {}, or let an unhashable id pass, a row goes red.
func TestScanErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		line []string
		want error
	}{
		{"a message that is a string", []string{`{"type":"user","message":"taskId"}`}, ErrNoGet},
		{"an attachment that is a list", []string{`{"type":"user","attachment":[1],"x":"<task-notification>"}`}, ErrNoGet},
		{"a tool_use_id that is a list", []string{
			`{"type":"user","message":{"content":[{"tool_use_id":[1]}]},"toolUseResult":{"backgroundTaskId":"b1"}}`}, ErrHash},
		{"a match before the unhashable id stops any()", []string{toolCall("m1", "Monitor", 5),
			`{"type":"user","message":{"content":[{"tool_use_id":"m1"},{"tool_use_id":[1]}]},"toolUseResult":{"taskId":"x"}}`}, nil},
		{"a text block whose text is a number", []string{
			`{"type":"user","message":{"content":[{"content":[{"text":5}]}]},"toolUseResult":{"backgroundTaskId":"b1"}}`}, ErrJoinText},
	} {
		_, err := Scan(tc.line)
		if !errors.Is(err, tc.want) && (err != nil || tc.want != nil) {
			t.Errorf("%s: error %v, want %v", tc.name, err, tc.want)
		}
	}
}

// A Monitor's id matches its result's tool_use_id as Python's set does: 1, 1.0 and true are one key.
// If hashKey kept the types apart, the task would not count.
func TestMonitorIDsMatchAsPythonDoes(t *testing.T) {
	line := strings.Replace(toolCall("m1", "Monitor", 5), `"id":"m1"`, `"id":1`, 1)
	res := `{"type":"user","timestamp":"` + at(5) + `","message":{"content":[{"tool_use_id":1.0}]},"toolUseResult":{"taskId":"x"}}`
	if !running(t, &heldRunner{}, "30", line, res) {
		t.Error("a Monitor id 1 and a tool_use_id 1.0 did not match")
	}
	nan := `{"type":"user","timestamp":"` + at(5) + `","message":{"content":[{"tool_use_id":NaN}]},"toolUseResult":{"taskId":"x"}}`
	if running(t, &heldRunner{}, "30", strings.Replace(line, `"id":1`, `"id":NaN`, 1), nan) {
		t.Error("two NaN ids matched, where Python's set finds a fresh NaN in none")
	}
}

// now and stall_minutes are read as float() and int() read them. If either parse were dropped (a bad
// value read as 0, say), the error row goes red; if now were ignored, the 95-minute task would count.
func TestRunningArguments(t *testing.T) {
	tasks, err := Scan([]string{launch("t1", "b1", 60, "")})
	if err != nil {
		t.Fatal(err)
	}
	later := " 1796736900.5 " // 95 minutes and a half after the launch's clock
	if got, err := tasks.Running("30", later, now, &heldRunner{}); err != nil || got {
		t.Errorf("Running at a later now: %v, %v; want false, nil", got, err)
	}
	if got, err := tasks.Running(" +30 ", "", now, &heldRunner{}); err != nil || !got {
		t.Errorf("Running with stall_minutes ' +30 ': %v, %v; want true, nil", got, err)
	}
	if _, err := tasks.Running("x", "", now, &heldRunner{}); err == nil {
		t.Error("stall_minutes x: no error")
	}
	if _, err := tasks.Running("30", "soon", now, &heldRunner{}); !errors.Is(err, ErrFloat) {
		t.Errorf("now soon: error %v, want ErrFloat", err)
	}
}

// ParseFloat's rows are float()'s ASCII forms. If underscores, specials or white space stopped
// reading, or a hex form started to, a row goes red.
func TestParseFloat(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want float64
		ok   bool
	}{
		{"12", 12, true}, {" 1_000.5 ", 1000.5, true}, {".5", 0.5, true}, {"1.", 1, true}, {"1e3", 1000, true},
		{"-Infinity", math.Inf(-1), true}, {"inf", math.Inf(1), true}, {"1e999", math.Inf(1), true},
		{"0x10", 0, false}, {"1__0", 0, false}, {"_1", 0, false}, {"", 0, false}, {"1 2", 0, false},
	} {
		got, err := ParseFloat(tc.in)
		if (err == nil) != tc.ok || tc.ok && got != tc.want {
			t.Errorf("ParseFloat(%q) = %v, %v; want %v, ok %v", tc.in, got, err, tc.want, tc.ok)
		}
	}
	if got, err := ParseFloat("-NaN"); err != nil || !math.IsNaN(got) {
		t.Errorf("ParseFloat(-NaN) = %v, %v; want NaN", got, err)
	}
}
