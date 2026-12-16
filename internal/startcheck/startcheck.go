// Package startcheck holds the checks an agent's start makes on the programs it runs on: bash's
// require_claude, require_listed, version_at_least and require_herdr_version (bin/lib/agents.sh),
// which the binary's _require-claude and _require-herdr-version entries run (cmd/swarm/startcheck.go).
// Each check gives nil when it passes, and otherwise an error whose text is bash's die line.
package startcheck

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// MinClaude is the oldest Claude Code with both `--session-id` and `claude agents --json`, which
// every Claude agent's state is read through (pinned by experiment; README's Requirements names it
// too). It is RequireClaude's min when its caller names none.
const MinClaude = "2.1.145"

// MinHerdr is the oldest herdr that keeps the resume command an agent reports (0.9.2's release
// notes). An older one takes the report and drops the command, so a restart would bring the agent
// back without its guards.
const MinHerdr = "0.9.2"

// The bounds on each program a check runs. bash's reads had none.
const (
	versionBound = 30 * time.Second // claude --version and herdr --version
	agentsBound  = 30 * time.Second // claude agents --json
	herdrBound   = 10 * time.Second // herdr agent list, as _session-for-pane bounds it
)

// Runner is what RequireClaude runs: the version reads and herdr's agent list.
type Runner interface {
	iface.Versions
	Agents(bound time.Duration) ([]byte, error)
}

// AtLeast is version_at_least: whether text starts, after any blanks, with an x.y.z that is min or
// later, each part compared as a number. Text that starts with anything else, such as a warning that
// names another version, is not. min is an x.y.z.
func AtLeast(text, min string) bool {
	have, ok := leadingVersion(strings.TrimLeftFunc(text, isSpace))
	if !ok {
		return false
	}
	want := strings.Split(min, ".")
	for i := range have {
		if i == len(want) {
			return true
		}
		if c := compareDigits(have[i], want[i]); c != 0 {
			return c > 0
		}
	}
	return len(have) >= len(want)
}

// leadingVersion reads the x.y.z digit runs at the start of s, as Python's
// re.match(r"(\d+)\.(\d+)\.(\d+)") did; what follows them is not read.
func leadingVersion(s string) ([]string, bool) {
	parts := make([]string, 0, 3)
	for i := range 3 {
		if i > 0 {
			if !strings.HasPrefix(s, ".") {
				return nil, false
			}
			s = s[1:]
		}
		n := strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' })
		if n < 0 {
			n = len(s)
		}
		if n == 0 {
			return nil, false
		}
		parts, s = append(parts, s[:n]), s[n:]
	}
	return parts, true
}

// compareDigits compares two runs of ASCII digits as the numbers they name, of any length, as
// Python's int() read them: -1, 0 or 1.
func compareDigits(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// isSpace is Python's \s and str.strip() for a str: Go's unicode.IsSpace and the four separators
// U+001C to U+001F, which Python counts as whitespace too.
func isSpace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }

// output is a program's stdout as bash's $( ) read it with `|| have=""`: empty when the program
// failed, and with its trailing newlines cut.
func output(out string, err error) string {
	if err != nil {
		return ""
	}
	return strings.TrimRight(out, "\n")
}

// firstLine is ${have%%$'\n'*}.
func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// versionCut is the die line for a <program> --version that ran past versionBound: its version is not
// known, so the line says so and asks for no update. bash's read had no bound, so it has no such line.
func versionCut(program string) error {
	return errors.New(program + " --version did not answer within " + versionBound.String() +
		", so its version is not known. Check that " + program + " runs here, then try again.")
}

// RequireHerdrVersion is require_herdr_version: herdr --version (`herdr 0.9.5`), past its "herdr "
// prefix, must name MinHerdr or later; one that names no version fails too.
func RequireHerdrVersion(v iface.Versions) error {
	out, err := v.HerdrVersion(versionBound)
	if errors.Is(err, context.DeadlineExceeded) {
		return versionCut("herdr")
	}
	have := output(out, err)
	if AtLeast(strings.TrimPrefix(have, "herdr "), MinHerdr) {
		return nil
	}
	return errors.New("swarm.sh needs herdr " + MinHerdr + " or later, or a restart brings agents back without their guards, and herdr --version says '" +
		firstLine(have) + "'. Update it (herdr update), then try again.")
}

// RequireClaude is require_claude: the installed Claude Code (`claude --version` prints
// `2.1.145 (Claude Code)`) must be min (MinClaude when empty) or later. herdr's agent list is then
// read for pane's session, as session_for_pane read it for HERDR_PANE_ID, even when pane is empty;
// when pane has one, RequireListed must pass for it too.
func RequireClaude(r Runner, min, pane string) error {
	if min == "" {
		min = MinClaude
	}
	out, err := r.ClaudeVersion(versionBound)
	if errors.Is(err, iface.ErrNotOnPath) {
		return errors.New("Claude Code (claude) is not on PATH; swarm.sh needs " + min + " or later.")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return versionCut("claude")
	}
	if have := output(out, err); !AtLeast(have, min) {
		return errors.New("swarm.sh needs Claude Code " + min + " or later, and claude --version says '" +
			firstLine(have) + "'. Update it (claude update), then try again.")
	}
	list, err := r.Agents(herdrBound)
	if err != nil {
		return nil
	}
	session, found, err := panes.SessionForPane(list, pane)
	if err != nil || !found || session == "" {
		return nil
	}
	return RequireListed(r, session)
}

// RequireListed is require_listed: session must be in claude agents --json. A list that cannot be
// read fails too, and says so: its first error line, or what it printed in place of a JSON list.
func RequireListed(v iface.Versions, session string) error {
	call := v.ClaudeAgentsWithin(agentsBound)
	if call.Exit != 0 {
		return errors.New("could not read claude agents --json (" + listedWhy(call) + "), so this session (" + session +
			") cannot be found in it. Check that the command works here, then try again.")
	}
	switch found := listedFound([]byte(strings.TrimRight(call.Stdout, "\n")), session); found {
	case "yes":
		return nil
	case "no":
		return errors.New("this session (" + session + ") is not in claude agents --json: the interactive listing every agent's state is read from is missing. Restart Claude Code on " +
			MinClaude + " or later, then try again.")
	default:
		return errors.New("could not read claude agents --json (" + found + "), so this session (" + session +
			") cannot be found in it. Check that the command works here, then try again.")
	}
}

// listedWhy is why a read of claude agents --json failed: its first stderr line, as head -1 gave it,
// else its exit, else the cut or the start's error.
func listedWhy(call iface.HerdrCall) string {
	if why := firstLine(call.Stderr); why != "" {
		return why
	}
	switch {
	case call.Exit > 0:
		return "it exited " + strconv.Itoa(call.Exit)
	case errors.Is(call.Err, context.DeadlineExceeded):
		return "it ran past its " + agentsBound.String() + " bound"
	default:
		return call.Err.Error()
	}
}

// listedFound is require_listed's Python read of the list text: yes or no for whether an object in
// the list has sessionId session, else why it is no JSON list. Text Python could not read at all
// (not UTF-8, or nested past its recursion limit) is "python3 could not parse it", as bash said when
// the Python printed nothing.
func listedFound(text []byte, session string) string {
	if !utf8.Valid(text) {
		return "python3 could not parse it"
	}
	v, err := pyjson.Decode(text)
	if errors.Is(err, pyjson.ErrTooDeep) {
		return "python3 could not parse it"
	}
	entries, ok := v.([]any)
	if err != nil || !ok {
		if strings.TrimFunc(string(text), isSpace) == "" {
			return "empty output"
		}
		return "not a JSON list"
	}
	for _, e := range entries {
		if o, ok := e.(pyjson.Object); ok {
			if id, _ := o.Get("sessionId"); id == session {
				return "yes"
			}
		}
	}
	return "no"
}
