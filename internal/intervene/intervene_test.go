package intervene

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// interveneLog is an Appender that keeps each line it is given, or fails every write with fail set.
type interveneLog struct {
	lines []string
	fail  bool
}

func (l *interveneLog) Append(_ time.Time, command, target, outcome string, fields ...string) error {
	if l.fail {
		return errors.New("read-only")
	}
	l.lines = append(l.lines, strings.Join(append([]string{command, target, outcome}, fields...), "|"))
	return nil
}

// TestIntervene pins each check's line and their order (kind, cause, line, write), the line written
// and the logged: line, and that a refusal writes nothing.
func TestIntervene(t *testing.T) {
	causes := strings.Join(Causes, " ")
	cases := []struct {
		name, kind, cause, line string
		fail                    bool
		written, logged, err    string
	}{
		{"logged", "lead-hand", "flaky-test", "typed into a pane", false,
			"incident|-|lead-hand: typed into a pane|cause=flaky-test", "logged: lead-hand: typed into a pane (cause=flaky-test)", ""},
		{"user-caught other", "user-caught", "other", " found it ", false,
			"incident|-|user-caught:  found it |cause=other", "logged: user-caught:  found it  (cause=other)", ""},
		{"unknown kind before the cause", "lead-typo", "nope", "x", false, "", "",
			"intervene: the kind must be one of lead-hand user-caught, not 'lead-typo'"},
		{"a kind is one word of the list", "lead-hand user-caught", "other", "x", false, "", "",
			"intervene: the kind must be one of lead-hand user-caught, not 'lead-hand user-caught'"},
		{"unknown cause before the line", "lead-hand", "flaky-tests", "", false, "", "",
			"intervene: the cause must be one of " + causes + ", not 'flaky-tests': swarm.sh intervene lead-hand <cause> \"<one line>\""},
		{"blank line", "user-caught", "other", " \t\n", false, "", "",
			"intervene: say in one line what happened: swarm.sh intervene user-caught other \"<one line>\""},
		{"a line of Unicode spaces is blank", "user-caught", "other", "\u3000\u00a0", false, "", "",
			"intervene: say in one line what happened: swarm.sh intervene user-caught other \"<one line>\""},
		{"unwritable log", "user-caught", "other", "found", true, "", "",
			"intervene: could not write /p/.swarm/events.tsv; nothing was logged"},
	}
	for _, c := range cases {
		log := &interveneLog{fail: c.fail}
		logged, err := Intervene(log, time.Time{}, "/p/.swarm/events.tsv", c.kind, c.cause, c.line)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if logged != c.logged || got != c.err {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", c.name, logged, got, c.logged, c.err)
		}
		if written := strings.Join(log.lines, "\n"); written != c.written {
			t.Errorf("%s: wrote %q, want %q", c.name, written, c.written)
		}
	}
}
