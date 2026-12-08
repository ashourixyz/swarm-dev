// Package longestchild names the command a builder's foreground Bash tool call runs, for wait
// --stall's stalled line, as bin/lib/longest_child.py named it. Its one line is
//
//	longest-running: pid <PID>, <N> min: <program> (under <its parents, outermost first, the same way>)
//
// or, when it names none, `longest-running: none named (<why>)`.
//
// Of Claude Code's Bash tool shells (`... -c source .../shell-snapshots/...`) under the pane's shell
// (herdr's shell_pid), the newest that runs a command is the foreground call: a run_in_background one
// started earlier lives on beside it. One started before the session's last own work (less Slack)
// cannot be: that entry came after it, so the builder is hung elsewhere (an MCP call, a Task subagent,
// the API), and none is named. From the foreground shell it takes the oldest child at each step down
// to the leaf: the hung `sleep`, not the `make test` above it. Nothing else counts (caffeinate, an MCP
// or LSP server, a hook). Each process is its program name only, the basename of ps's comm (a path
// may hold spaces), never its arguments, which may hold a token. ps's etime is in seconds, so
// siblings started in the same second cannot be told apart: the newest pid is taken.
//
// It reads Python's values as longest_child.py did: herdr's shell_pid as int() reads it, ps's output
// as subprocess's text=True decodes it, and each line split as str.split splits it. Where the Python
// raised an error it caught nothing for, Line gives an error, and the caller prints no line, as the
// Python printed none. Three inputs read otherwise, none of which ps or bash gives: a pid or last own
// work in digits outside ASCII is no pid or none, where the Python read it, and a parent chain that
// loops ends after as many steps as ps listed processes, where the Python looped for ever.
package longestchild

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// Slack is how many seconds a tool shell may seem to start before the tool call it runs: etime counts
// whole seconds.
const Slack = 2

// PsBound is how long each ps read may run before it is killed and read as empty.
const PsBound = 10 * time.Second

// TreeColumns and CommColumns are the two ps reads: the process tree, then each program's name.
const (
	TreeColumns = "pid=,ppid=,etime=,command="
	CommColumns = "pid=,comm="
)

// The reasons a line names no process, word for word as the stalled line gives them.
const (
	WhyNoInfo       = "herdr's process info for its pane could not be read"
	WhyNoPs         = "ps could not be read"
	WhyNoTool       = "no Bash tool call is running a command"
	WhyNoForeground = "no foreground Bash call: every tool shell running a command started before its last own work"
)

// linePrefix starts every line.
const linePrefix = "longest-running: "

// snapshotMark is in the command line of each Bash tool shell Claude Code starts.
const snapshotMark = "/shell-snapshots/"

// treeFields and commFields are how many fields each ps line is cut into, the last taking the rest.
const (
	treeFields = 4
	commFields = 2
)

// noPid is a shell pid that matches no process: an int past Go's, which Python would read and match
// to nothing.
const noPid = -1

// Secs per minute, hour and day, for ps's etime.
const (
	secsPerMinute = 60
	secsPerHour   = 3600
	secsPerDay    = 86400
)

// lineBreaks are the breaks Python's str.splitlines cuts at, after text mode has made \r\n and a lone
// \r a \n.
const lineBreaks = "\n\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029"

// bigIntText ends pyfmt.Int's error for digits past Go's int, which Python reads as a big int.
const bigIntText = "which Python would give as a big int"

// errInfinite is a shell_pid of Infinity, where Python's int() raised OverflowError.
var errInfinite = errors.New("cannot convert float infinity to integer")

// proc is one process from ps's tree read.
type proc struct {
	ppid    int64
	etime   string
	command string
}

// tree is ps's tree read: each process by pid, the pids in the order ps first gave them, and each
// pid's children, a child listed once for each line that named it.
type tree struct {
	procs map[int64]proc
	order []int64
	kids  map[int64][]int64
	comm  map[int64]string
}

// Line is the longest-running line, without its line end, for the pane whose herdr process info is
// info (the JSON of `herdr pane process-info`), whose session's last own work is last (epoch seconds,
// or anything else for none on record). It reads ps through runner, twice, each read bounded by
// PsBound, and only once info gives a shell pid. It reads the time from now after both ps reads, as the
// Python read time.time(), so a slow ps does not age every tool shell past the last own work. The
// error is for input longest_child.py raised on
// and caught nothing for: a shell_pid of Infinity, ps output that is not UTF-8, or an etime it cannot
// read.
func Line(runner iface.AgentRunner, info, last string, now func() time.Time) (string, error) {
	shell, ok, err := shellPid(info)
	if err != nil {
		return "", err
	}
	if !ok {
		return none(WhyNoInfo), nil
	}
	lastAt, haveLast := lastWork(last)
	t, err := readTree(runner)
	if err != nil {
		return "", err
	}
	if len(t.procs) == 0 {
		return none(WhyNoPs), nil
	}
	if t.comm, err = readComm(runner); err != nil {
		return "", err
	}
	var tools []int64
	for _, p := range t.order {
		if _, has := t.kids[p]; has && strings.Contains(t.procs[p].command, snapshotMark) && t.under(p, shell) {
			tools = append(tools, p)
		}
	}
	if len(tools) == 0 {
		return none(WhyNoTool), nil
	}
	at := now()
	fg, err := t.foreground(tools, haveLast, lastAt, float64(at.UnixNano())/float64(time.Second))
	if err != nil {
		return "", err
	}
	if len(fg) == 0 {
		return none(WhyNoForeground), nil
	}
	chain, err := t.chain(fg)
	if err != nil {
		return "", err
	}
	return t.named(chain)
}

// none is the line that names no process, saying why.
func none(why string) string { return linePrefix + "none named (" + why + ")" }

// shellPid is herdr's shell_pid under result.process_info in info, as int() read it. ok is false where
// the Python caught the error and named none: info that is not JSON, a key missing or under a value
// that is no object, or a value int() refuses. A value past Go's int is noPid. The error is for a
// shell_pid of Infinity, which the Python did not catch.
func shellPid(info string) (pid int64, ok bool, err error) {
	v, err := pyjson.Decode([]byte(info))
	if err != nil {
		return 0, false, nil
	}
	for _, key := range []string{"result", "process_info", "shell_pid"} {
		o, isObject := v.(pyjson.Object)
		if !isObject {
			return 0, false, nil
		}
		if v, isObject = o.Get(key); !isObject {
			return 0, false, nil
		}
	}
	switch n := v.(type) {
	case int64:
		return n, true, nil
	case pyjson.BigInt:
		return noPid, true, nil
	case bool:
		if n {
			return 1, true, nil
		}
		return 0, true, nil
	case float64:
		return floatPid(n)
	case string:
		i, err := pyfmt.Int(n)
		if err == nil {
			return int64(i), true, nil
		}
		if strings.HasSuffix(err.Error(), bigIntText) {
			return noPid, true, nil
		}
	}
	return 0, false, nil
}

// floatPid is int() of a JSON float: cut toward zero, NaN refused, and Infinity an error.
func floatPid(f float64) (int64, bool, error) {
	switch {
	case math.IsNaN(f):
		return 0, false, nil
	case math.IsInf(f, 0):
		return 0, false, errInfinite
	case f >= math.MaxInt64 || f < math.MinInt64:
		return noPid, true, nil
	}
	return int64(f), true, nil
}

// lastWork is the last own work bash passed, when it is ASCII digits; have is false for anything else.
func lastWork(s string) (at float64, have bool) {
	if s == "" || strings.TrimLeft(s, "0123456789") != "" {
		return 0, false
	}
	// Digits past a float64's range read as +Inf, as float() reads them; no tool shell then counts.
	at, _ = strconv.ParseFloat(s, 64)
	return at, true
}

// psText is one ps read as the Python got it: stdout decoded as strict UTF-8, its newlines as text
// mode reads them. A ps that failed still gives what it printed, and one that could not start or ran
// past PsBound gives nothing.
func psText(runner iface.AgentRunner, columns string) (string, error) {
	out, _ := runner.Processes(columns, PsBound)
	text, err := pytext.Strict([]byte(out))
	if err != nil {
		return "", fmt.Errorf("ps -o %s printed text that is not UTF-8: %w", columns, err)
	}
	return text, nil
}

// readTree is ps's tree read: each line of four fields whose pid and ppid are digits.
func readTree(runner iface.AgentRunner) (tree, error) {
	t := tree{procs: map[int64]proc{}, kids: map[int64][]int64{}}
	text, err := psText(runner, TreeColumns)
	if err != nil {
		return t, err
	}
	for _, l := range splitlines(text) {
		f := splitN(l, treeFields)
		if len(f) != treeFields {
			continue
		}
		pid, okPid := digits(f[0])
		ppid, okPpid := digits(f[1])
		if !okPid || !okPpid {
			continue
		}
		if _, seen := t.procs[pid]; !seen {
			t.order = append(t.order, pid)
		}
		t.procs[pid] = proc{ppid: ppid, etime: f[2], command: strip(f[3])}
		t.kids[ppid] = append(t.kids[ppid], pid)
	}
	return t, nil
}

// readComm is ps's program names by pid: each line of two fields whose pid is digits.
func readComm(runner iface.AgentRunner) (map[int64]string, error) {
	comm := map[int64]string{}
	text, err := psText(runner, CommColumns)
	if err != nil {
		return nil, err
	}
	for _, l := range splitlines(text) {
		f := splitN(strip(l), commFields)
		if len(f) != commFields {
			continue
		}
		if pid, ok := digits(f[0]); ok {
			comm[pid] = strip(f[1])
		}
	}
	return comm, nil
}

// under reports whether p is under the pane's shell, following parents at most once for each process.
func (t tree) under(p, shell int64) bool {
	for range t.order {
		pr, ok := t.procs[p]
		if !ok {
			return false
		}
		if p = pr.ppid; p == shell {
			return true
		}
	}
	return false
}

// foreground is each tool shell that started no earlier than the last own work less Slack, or every
// one when there is no last own work on record.
func (t tree) foreground(tools []int64, haveLast bool, last, now float64) ([]int64, error) {
	if !haveLast {
		return tools, nil
	}
	var fg []int64
	for _, p := range tools {
		s, err := t.secs(p)
		if err != nil {
			return nil, err
		}
		if now-float64(s) >= last-Slack {
			fg = append(fg, p)
		}
	}
	return fg, nil
}

// chain is the newest foreground shell, then the oldest child at each step down to the leaf, a tie in
// age going to the higher pid. It stops after as many steps as there are processes.
func (t tree) chain(fg []int64) ([]int64, error) {
	top, err := t.pick(fg, false)
	if err != nil {
		return nil, err
	}
	chain := []int64{top}
	for range t.order {
		kids, has := t.kids[chain[len(chain)-1]]
		if !has {
			break
		}
		kid, err := t.pick(kids, true)
		if err != nil {
			return nil, err
		}
		chain = append(chain, kid)
	}
	return chain, nil
}

// pick is the oldest of ps (the newest when oldest is false), a tie in age going to the higher pid.
func (t tree) pick(ps []int64, oldest bool) (int64, error) {
	best, bestSecs := int64(0), int64(0)
	for i, p := range ps {
		s, err := t.secs(p)
		if err != nil {
			return 0, err
		}
		older := s > bestSecs
		if !oldest {
			older = s < bestSecs
		}
		if i == 0 || older || s == bestSecs && p > best {
			best, bestSecs = p, s
		}
	}
	return best, nil
}

// named is the line for chain: its leaf, then the processes between the tool shell and the leaf.
func (t tree) named(chain []int64) (string, error) {
	shown := make([]string, 0, len(chain)-1)
	for _, p := range chain[1:] {
		s, err := t.show(p)
		if err != nil {
			return "", err
		}
		shown = append(shown, s)
	}
	line := linePrefix + shown[len(shown)-1]
	if up := shown[:len(shown)-1]; len(up) > 0 {
		line += " (under " + strings.Join(up, " > ") + ")"
	}
	return line, nil
}

// show is one process as the line names it: pid, whole minutes running, and program name only.
func (t tree) show(p int64) (string, error) {
	name, ok := t.comm[p]
	if !ok || name == "" {
		// Gone between the two reads: the command's first word.
		name = fields(t.procs[p].command)[0]
	}
	s, err := t.secs(p)
	if err != nil {
		return "", err
	}
	name = strings.TrimLeft(name[strings.LastIndex(name, "/")+1:], "-")
	return fmt.Sprintf("pid %d, %d min: %s", p, floorDiv(s, secsPerMinute), name), nil
}

// secs is p's etime, [[dd-]hh:]mm:ss, in seconds, each part read as int() reads it. The error is for
// an etime int() refuses, which the Python did not catch.
func (t tree) secs(p int64) (int64, error) {
	etime := t.procs[p].etime
	days, hms := "", etime
	if i := strings.LastIndex(etime, "-"); i >= 0 {
		days, hms = etime[:i], etime[i+1:]
	}
	parts := []int64{0, 0}
	for _, x := range strings.Split(hms, ":") {
		n, err := pyfmt.Int(x)
		if err != nil {
			return 0, fmt.Errorf("ps gave pid %d the etime %q: %w", p, etime, err)
		}
		parts = append(parts, int64(n))
	}
	var d int64
	if days != "" {
		n, err := pyfmt.Int(days)
		if err != nil {
			return 0, fmt.Errorf("ps gave pid %d the etime %q: %w", p, etime, err)
		}
		d = int64(n)
	}
	k := len(parts)
	return d*secsPerDay + parts[k-3]*secsPerHour + parts[k-2]*secsPerMinute + parts[k-1], nil
}

// floorDiv is Python's a // b for a positive b.
func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

// digits is s as a pid, when s is ASCII digits that fit an int64.
func digits(s string) (int64, bool) {
	if strings.TrimLeft(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

// space is what Python's str.isspace takes as whitespace: Go's unicode.IsSpace and the four
// separators U+001C to U+001F.
func space(r rune) bool { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f }

// strip is Python's str.strip().
func strip(s string) string { return strings.TrimFunc(s, space) }

// fields is Python's str.split().
func fields(s string) []string { return strings.FieldsFunc(s, space) }

// splitN is Python's str.split(None, n-1): s cut at runs of whitespace into at most n fields, the last
// holding the rest of s from its first character that is not whitespace, its trailing whitespace kept.
func splitN(s string, n int) []string {
	var out []string
	for i := 0; ; {
		for i < len(s) {
			r, w := utf8.DecodeRuneInString(s[i:])
			if !space(r) {
				break
			}
			i += w
		}
		if i >= len(s) {
			return out
		}
		if len(out) == n-1 {
			return append(out, s[i:])
		}
		j := i
		for j < len(s) {
			r, w := utf8.DecodeRuneInString(s[j:])
			if space(r) {
				break
			}
			j += w
		}
		out = append(out, s[i:j])
		i = j
	}
}

// splitlines is Python's str.splitlines(): s cut at each line break, with no empty line after a last
// break.
func splitlines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		if !strings.ContainsRune(lineBreaks, r) {
			i += w
			continue
		}
		lines = append(lines, s[start:i])
		i += w
		if r == '\r' && i < len(s) && s[i] == '\n' {
			i++
		}
		start = i
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
