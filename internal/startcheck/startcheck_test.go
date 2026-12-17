package startcheck

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// fake answers each read RequireClaude and RequireHerdrVersion make, and counts the list reads.
type fake struct {
	herdr, claude  string
	herdrErr, cErr error
	agents         string
	agentsErr      error
	list           iface.HerdrCall
	listed, herdrs int
}

func (f *fake) HerdrVersion(time.Duration) (string, error)  { return f.herdr, f.herdrErr }
func (f *fake) ClaudeVersion(time.Duration) (string, error) { return f.claude, f.cErr }
func (f *fake) ClaudeAgentsWithin(time.Duration) iface.HerdrCall {
	f.listed++
	return f.list
}
func (f *fake) Agents(time.Duration) ([]byte, error) {
	f.herdrs++
	return []byte(f.agents), f.agentsErr
}

// If AtLeast compared the parts as strings, 2.1.99 would pass 2.1.145 and 2.1.1000 would fail it; if
// it read past leading blanks into later text, a warning naming another version would pass.
func TestAtLeast(t *testing.T) {
	for _, c := range []struct {
		text, min string
		want      bool
	}{
		{"2.1.145 (Claude Code)", "2.1.145", true},
		{"2.1.144 (Claude Code)", "2.1.145", false},
		{"2.1.99 (Claude Code)", "2.1.145", false},
		{"2.1.1000 (Claude Code)", "2.1.145", true},
		{"3.0.0", "2.1.145", true},
		{"2.01.145", "2.1.145", true},
		{" \t\n2.1.145", "2.1.145", true},
		{"\x1c2.1.145", "2.1.145", true},
		{"(node:42) DeprecationWarning: x 9.9.9", "2.1.145", false},
		{"2.1", "2.1.145", false},
		{"2.1.x", "2.1.145", false},
		{"", "0.9.2", false},
		{"0.9.2-rc1", "0.9.2", true},
		{"0.9.1", "0.9.2", false},
		{"2.1.0", "2.1", true},
		{"2.1.0", "2.1.0.1", false},
	} {
		if got := AtLeast(c.text, c.min); got != c.want {
			t.Errorf("AtLeast(%q, %q) = %v; want %v", c.text, c.min, got, c.want)
		}
	}
}

// If RequireHerdrVersion kept the "herdr " prefix, every herdr would fail; if it quoted more than the
// first line, the die line would run on.
func TestRequireHerdrVersion(t *testing.T) {
	if err := RequireHerdrVersion(&fake{herdr: "herdr 0.9.5\n"}); err != nil {
		t.Errorf("herdr 0.9.5: %v; want a pass", err)
	}
	err := RequireHerdrVersion(&fake{herdr: "herdr 0.9.1\nmore\n"})
	want := "swarm.sh needs herdr 0.9.2 or later, or a restart brings agents back without their guards, and herdr --version says 'herdr 0.9.1'. Update it (herdr update), then try again."
	if err == nil || err.Error() != want {
		t.Errorf("herdr 0.9.1: %v; want %q", err, want)
	}
	cut := "herdr --version did not answer within 30s, so its version is not known. Check that herdr runs here, then try again."
	if err := RequireHerdrVersion(&fake{herdrErr: context.DeadlineExceeded}); err == nil || err.Error() != cut {
		t.Errorf("a herdr cut at its bound: %v; want %q", err, cut)
	}
	if err := RequireHerdrVersion(&fake{herdr: "herdr 0.9.5\n", herdrErr: errors.New("exit 1")}); err == nil || !strings.Contains(err.Error(), "says ''") {
		t.Errorf("a failed herdr: %v; want its output dropped, as bash's || have=\"\"", err)
	}
}

const (
	paneList = `{"result":{"agents":[{"pane_id":"w:0","agent_session":{"value":"s1"}}]}}`
	okClaude = "2.1.145 (Claude Code)\n"
)

// Each way require_claude stops, with bash's die text, and its pass with and without a session.
func TestRequireClaude(t *testing.T) {
	for _, c := range []struct {
		name, pane string
		f          fake
		want       string // "" for a pass
		listed     int
	}{
		{name: "no claude", f: fake{cErr: iface.ErrNotOnPath},
			want: "Claude Code (claude) is not on PATH; swarm.sh needs 2.1.145 or later."},
		{name: "old", f: fake{claude: "2.1.144 (Claude Code)\n"},
			want: "swarm.sh needs Claude Code 2.1.145 or later, and claude --version says '2.1.144 (Claude Code)'. Update it (claude update), then try again."},
		{name: "warning first", f: fake{claude: "(node:42) Warning 9.9.9\n2.1.200\n"},
			want: "swarm.sh needs Claude Code 2.1.145 or later, and claude --version says '(node:42) Warning 9.9.9'. Update it (claude update), then try again."},
		{name: "version cut", f: fake{cErr: context.DeadlineExceeded},
			want: "claude --version did not answer within 30s, so its version is not known. Check that claude runs here, then try again."},
		{name: "no session", pane: "w:9", f: fake{claude: okClaude, agents: paneList}},
		{name: "herdr fails", pane: "w:0", f: fake{claude: okClaude, agents: paneList, agentsErr: errors.New("x")}},
		{name: "listed", pane: "w:0", listed: 1, f: fake{claude: okClaude, agents: paneList, list: iface.HerdrCall{Stdout: `[{"sessionId":"s1"}]` + "\n"}}},
		{name: "not listed", pane: "w:0", listed: 1, f: fake{claude: okClaude, agents: paneList, list: iface.HerdrCall{Stdout: `[{"sessionId":"s2"}, 3, "s1"]`}},
			want: "this session (s1) is not in claude agents --json: the interactive listing every agent's state is read from is missing. Restart Claude Code on 2.1.145 or later, then try again."},
		{name: "list fails", pane: "w:0", listed: 1, f: fake{claude: okClaude, agents: paneList, list: iface.HerdrCall{Stderr: "boom\nmore\n", Exit: 2, Err: errors.New("exit 2")}},
			want: "could not read claude agents --json (boom), so this session (s1) cannot be found in it. Check that the command works here, then try again."},
		{name: "list fails quietly", pane: "w:0", listed: 1, f: fake{claude: okClaude, agents: paneList, list: iface.HerdrCall{Exit: 2, Err: errors.New("exit 2")}},
			want: "could not read claude agents --json (it exited 2), so this session (s1) cannot be found in it. Check that the command works here, then try again."},
		{name: "list cut", pane: "w:0", listed: 1, f: fake{claude: okClaude, agents: paneList, list: iface.HerdrCall{Exit: -1, Err: context.DeadlineExceeded}},
			want: "could not read claude agents --json (it ran past its 30s bound), so this session (s1) cannot be found in it. Check that the command works here, then try again."},
		{name: "empty list", pane: "w:0", listed: 1, f: fake{claude: okClaude, agents: paneList, list: iface.HerdrCall{Stdout: " \n"}},
			want: "could not read claude agents --json (empty output), so this session (s1) cannot be found in it. Check that the command works here, then try again."},
		{name: "not a list", pane: "w:0", listed: 1, f: fake{claude: okClaude, agents: paneList, list: iface.HerdrCall{Stdout: `{"sessionId":"s1"}`}},
			want: "could not read claude agents --json (not a JSON list), so this session (s1) cannot be found in it. Check that the command works here, then try again."},
		{name: "not UTF-8", pane: "w:0", listed: 1, f: fake{claude: okClaude, agents: paneList, list: iface.HerdrCall{Stdout: "[\"\xff\"]"}},
			want: "could not read claude agents --json (python3 could not parse it), so this session (s1) cannot be found in it. Check that the command works here, then try again."},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := RequireClaude(&c.f, "", c.pane)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != c.want {
				t.Errorf("RequireClaude() = %q; want %q", got, c.want)
			}
			if c.f.listed != c.listed {
				t.Errorf("claude agents --json read %d times; want %d", c.f.listed, c.listed)
			}
		})
	}
}

// If RequireClaude skipped herdr's agent list with no pane, the differential run would miss the call
// session_for_pane made; if it dropped min, goal = N would build on a Claude Code with no /goal.
func TestRequireClaudeMinAndHerdrRead(t *testing.T) {
	f := &fake{claude: okClaude, agents: paneList}
	if err := RequireClaude(f, "", ""); err != nil || f.herdrs != 1 {
		t.Errorf("no pane: %v, %d herdr reads; want a pass and one read", err, f.herdrs)
	}
	err := RequireClaude(&fake{claude: okClaude}, "2.1.269", "")
	if err == nil || !strings.Contains(err.Error(), "needs Claude Code 2.1.269 or later") {
		t.Errorf("min 2.1.269 on 2.1.145: %v; want it refused", err)
	}
}
