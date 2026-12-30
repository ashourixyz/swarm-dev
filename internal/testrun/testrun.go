// Package testrun decides whether a test suite runs under an agent's pane, as bin/lib/panes.py's
// test_running did: one ps read, and a walk up each test run's parents to the pane's shell. swarm.sh wait
// (cmd/swarm/wait.go) and wait --lead's stuck: lines (cmd/swarm/lead_stuck.go) call Running in-process. A run counts however long ago it
// started: a builder's own full suite can run for hours, so the ps read's etime column is read and
// never asked.
package testrun

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// Columns is the ps read's columns, as `ps -A -o` takes them: pid, parent pid, elapsed time and the
// command line.
const Columns = "pid=,ppid=,etime=,command="

// Bound is how long the ps read may take before ps is killed and the read counts as no run.
const Bound = 10 * time.Second

// psFields is how many fields a ps line splits into: pid, ppid and etime, then the command line.
const psFields = 4

// space is the characters Python's \s and str.split() read as white space: Go's unicode.IsSpace set
// and ASCII's \x1c to \x1f. Go's own \s is ASCII's \t, \n, \f, \r and space alone.
const space = `\t\n\v\f\r \x{1c}-\x{1f}\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`

// ws and word are Python's \s and \S, over space.
const (
	ws   = `[` + space + `]`
	word = `[^` + space + `]`
)

// testRun matches a command line that runs a test suite: make (or gmake) with a test or check
// argument, a shell (sh, bash, zsh, dash or ksh) running scripts/test.sh, the script run as itself, or
// go test, with go's own -C <dir> between the two or not.
// A word that only names one (grep scripts/test.sh, cat test, go tool test2json) is none. It is anchored at the start,
// as Python's re.match is, and its $ is the end of the line, which is stripped.
var testRun = regexp.MustCompile(`^(?:` +
	`(` + word + `*/)?g?make(` + ws + `+` + word + `+)*?` + ws + `+(test|check)(` + ws + `|$)` +
	`|(` + word + `*/)?(ba|z|da|k)?sh(` + ws + `+-` + word + `+)*` + ws + `+(` + word + `*/)?scripts/test\.sh(` + ws + `|$)` +
	`|(` + word + `*/)?scripts/test\.sh(` + ws + `|$)` +
	`|(` + word + `*/)?go(` + ws + `+--?C(=|` + ws + `+)` + word + `+)?` + ws + `+test(` + ws + `|$)` +
	`)`)

// IsTestRun reports whether command, a ps command line, runs a test suite (testRun), once Python's
// white space is stripped from either end.
func IsTestRun(command string) bool {
	return testRun.MatchString(strings.TrimFunc(command, isSpace))
}

// Running reports whether a process under the pane's shell runs a test suite. info is herdr pane
// process-info's JSON for the pane, whose result.process_info.shell_pid names the shell. ps is read
// once, through runner.Processes, only when info gives a shell. Info that is not that JSON, a shell
// pid that int() would refuse, and a ps read that fails, is cut short by Bound or is not UTF-8, are
// each no run.
func Running(info string, runner iface.AgentRunner) bool {
	shell, ok := shellPID(info)
	if !ok {
		return false
	}
	out, err := runner.Processes(Columns, Bound)
	if err != nil {
		return false
	}
	text, err := pytext.Strict([]byte(out))
	if err != nil {
		return false
	}
	return Under(shell, text)
}

// Under reports whether ps, the text of a `ps -A -o pid=,ppid=,etime=,command=` read, lists a process
// that runs a test suite (IsTestRun) with shell among its ancestors. Each line is split on white space
// into its pid, ppid, etime and command; a line with fewer fields, or a pid or ppid that is not
// digits, is skipped. Each run's walk goes up one parent a step, at most as many steps as ps listed
// pids, so a parent cycle ends it, and so does a parent ps did not list. The run itself is never its
// own shell: the walk starts at its parent.
func Under(shell int64, ps string) bool {
	parent := map[int64]int64{}
	var runs []int64
	for _, line := range strings.FieldsFunc(ps, isLineBreak) {
		f := splitFields(line)
		if len(f) != psFields {
			continue
		}
		pid, ok := digits(f[0])
		if !ok {
			continue
		}
		ppid, ok := digits(f[1])
		if !ok {
			continue
		}
		parent[pid] = ppid
		if IsTestRun(f[3]) {
			runs = append(runs, pid)
		}
	}
	for _, p := range runs {
		if reaches(parent, p, shell) {
			return true
		}
	}
	return false
}

// reaches reports whether the walk up from p's parent comes to shell within len(parent) steps.
func reaches(parent map[int64]int64, p, shell int64) bool {
	for range parent {
		next, listed := parent[p]
		if !listed {
			return false
		}
		if next == shell {
			return true
		}
		p = next
	}
	return false
}

// shellPID is int(json.loads(info)["result"]["process_info"]["shell_pid"]), and false where that
// raises. An int past int64 reads as false too: no ps lists such a pid, so the walk could never reach it.
func shellPID(info string) (int64, bool) {
	v, err := pyjson.Decode([]byte(info))
	if err != nil {
		return 0, false
	}
	for _, key := range []string{"result", "process_info", "shell_pid"} {
		o, ok := v.(pyjson.Object)
		if !ok {
			return 0, false
		}
		if v, ok = o.Get(key); !ok {
			return 0, false
		}
	}
	return pyInt(v)
}

// pyInt is Python's int() of a JSON value: a bool is 0 or 1, a float is cut toward zero (NaN and the
// infinities refused), and a string is read as int() reads one (pyfmt.Int). Anything else is refused.
func pyInt(v any) (int64, bool) {
	switch n := v.(type) {
	case bool:
		if n {
			return 1, true
		}
		return 0, true
	case int64:
		return n, true
	case float64:
		t := math.Trunc(n)
		if math.IsNaN(t) || t < math.MinInt64 || t >= math.MaxInt64 {
			return 0, false
		}
		return int64(t), true
	case string:
		i, err := pyfmt.Int(n)
		return int64(i), err == nil
	}
	return 0, false
}

// digits is a ps column of ASCII digits as its value; false for any other column, or one past int64.
// Python's str.isdigit also takes other scripts' digits, which ps never prints in its pid columns.
func digits(s string) (int64, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

// splitFields is line.split(None, 3): at most psFields fields, split on runs of white space with none
// at the start, the last field the rest of the line as it is.
func splitFields(line string) []string {
	var f []string
	rest := strings.TrimLeftFunc(line, isSpace)
	for rest != "" && len(f) < psFields-1 {
		i := strings.IndexFunc(rest, isSpace)
		if i < 0 {
			return append(f, rest)
		}
		f = append(f, rest[:i])
		rest = strings.TrimLeftFunc(rest[i:], isSpace)
	}
	if rest != "" {
		f = append(f, rest)
	}
	return f
}

// isSpace is Python's str.isspace() for one character: space's set.
func isSpace(r rune) bool { return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f' }

// isLineBreak is a character str.splitlines() ends a line on. The text has had \r turned to \n.
func isLineBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', '\x1c', '\x1d', '\x1e', '\x85', '\u2028', '\u2029':
		return true
	}
	return false
}
