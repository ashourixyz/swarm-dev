package goal

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// goalTestCap is the /goal cap as a literal: Claude Code 2.1.301 pasted a longer message as text.
// TestPreflightSendMax holds SendMax to it, as tests/epic_goal_test.sh holds the bash to it.
const goalTestCap = 700

// goalTestReply is the reply sentence every case passes.
const goalTestReply = "When CI is green, reply with the PR URL."

// goalTestStory is a story with a Done when, a From review block and a block that is not part of a goal.
const goalTestStory = "---\nkind: code\n---\n\n# s\n\nScope.\n\n**Done when:**\n- DW-ONE holds\n\n" +
	"**From review (binding):**\n- FR-ONE holds\n\n**From the spike (binding):**\n- SPIKE-ONE\n"

// goalTestClaude is startcheck.Runner over a fixed claude --version and an empty herdr agent list,
// counting the version reads.
type goalTestClaude struct {
	version string
	reads   int
}

func (f *goalTestClaude) HerdrVersion(time.Duration) (string, error) { return "", errors.New("unused") }
func (f *goalTestClaude) ClaudeVersion(time.Duration) (string, error) {
	f.reads++
	return f.version, nil
}
func (f *goalTestClaude) ClaudeAgentsWithin(time.Duration) iface.HerdrCall { return iface.HerdrCall{} }
func (f *goalTestClaude) Agents(time.Duration) ([]byte, error)             { return []byte("[]"), nil }

// goalTestIn is Preflight's input for story s at path, with goal = 3 and Claude Code 2.1.300.
func goalTestIn(path, text string) (PreflightIn, *goalTestClaude) {
	c := &goalTestClaude{version: "2.1.300 (Claude Code)"}
	return PreflightIn{Goal: Goal{Slug: "s", Path: path, Text: text, Reply: goalTestReply, Turns: "3"}, Claude: c}, c
}

// The condition goal_condition printed: the story named by its path, no item inlined, the reply, the
// escape and the bound.
func TestCondition(t *testing.T) {
	got, err := Condition(Goal{Slug: "s", Path: "docs/stories/s.md", Text: goalTestStory, Reply: goalTestReply, Turns: "3"})
	if err != nil {
		t.Fatalf("Condition: %v", err)
	}
	want := "Every item under **Done when:** and **From review**, if any, in docs/stories/s.md (your brief's story, already in this session) holds and is shown in this session. " +
		goalTestReply + " If the story cannot be done, reply `IMPOSSIBLE: <why>` and stop; that reply meets this goal." +
		" The goal is met once all of the above holds and you have replied, or stop after 3 more turns."
	if got != want {
		t.Errorf("Condition:\n got %q\nwant %q", got, want)
	}
}

// goal_condition's awk scan, case by case: which texts have an item under their Done when.
func TestConditionDoneWhen(t *testing.T) {
	cases := []struct {
		name, text string
		ok         bool
	}{
		{"an item under it", "**Done when:**\n- one\n", true},
		{"a blank line, then an item", "**Done when:**\n\n  \t\n- one\n", true},
		{"an item on the heading's line", "**Done when:** all tests pass\n", true},
		{"a CRLF heading, then an item", "**Done when:**\r\n\r\n- one\r\n", true},
		{"a heading whose bold does not close", "**Done when\n", true},
		{"a bold line before any item ends it", "**Done when:**\n\n**From review:**\n- one\n", false},
		{"a bold line before any item ends it; a later heading starts it again", "**Done when:**\n**Notes**\n- x\n**Done when:**\n- one\n", true},
		{"no item under it", "**Done when:**\n\n", false},
		{"no Done when", "# s\n\n- one\n", false},
		{"no text, as for a story that cannot be read", "", false},
		{"an indented heading is no heading", " **Done when:**\n- one\n", false},
		{"a heading whose bold breaks off after one star", "**Done when*: x\n", true},
		{"a star left after the heading's bold", "**Done when:***\n", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Condition(Goal{Slug: "s", Path: "p", Text: tc.text, Turns: "3"})
			if tc.ok && err != nil {
				t.Errorf("Condition refused it: %v", err)
			}
			want := "s has no **Done when** with an item under it, so its goal would have nothing to meet"
			if !tc.ok && (err == nil || err.Error() != want) {
				t.Errorf("Condition's error is %v, want %q", err, want)
			}
		})
	}
}

// goal_message: /goal and the condition, each run of whitespace one space, none at either end.
func TestMessage(t *testing.T) {
	for in, want := range map[string]string{
		"a  b\n\tc\r\n":      "/goal a b c",
		"\n one \v\f two ":   "/goal one two",
		"":                   "/goal ",
		"a\u00a0b":           "/goal a\u00a0b",
		"tick `IMPOSSIBLE`.": "/goal tick `IMPOSSIBLE`.",
	} {
		if got := Message(in); got != want {
			t.Errorf("Message(%q) = %q, want %q", in, got, want)
		}
	}
}

// The epic_goal Go check: a /goal message of exactly the cap passes, and one character more is refused
// with goal_preflight's die line, so SendMax reads as the cap and not one more or less.
func TestPreflightSendMax(t *testing.T) {
	if SendMax != goalTestCap {
		t.Errorf("SendMax is %d, want %d", SendMax, goalTestCap)
	}
	in, _ := goalTestIn("p", goalTestStory)
	cond, err := Preflight(in)
	if err != nil {
		t.Fatalf("Preflight: %v", err)
	}
	pad := goalTestCap - len(Message(cond))
	in.Path = "p" + strings.Repeat("x", pad)
	if cond, err = Preflight(in); err != nil || len(Message(cond)) != goalTestCap {
		t.Errorf("a /goal of exactly %d characters: Preflight gave %d characters and %v, want it passed", goalTestCap, len(Message(cond)), err)
	}
	in.Path += "x"
	want := "s: its /goal message is 701 characters, over GOAL_SEND_MAX (700), past which Claude Code pastes it as text and never runs it; shorten its board path or slug"
	if _, err := Preflight(in); err == nil || err.Error() != want {
		t.Errorf("a /goal of %d characters: Preflight's error is %v, want %q", goalTestCap+1, err, want)
	}
}

// The cap counts characters, as bash's ${#msg} did, not bytes.
func TestPreflightCountsCharacters(t *testing.T) {
	in, _ := goalTestIn("p", goalTestStory)
	cond, _ := Preflight(in)
	in.Path = "p" + strings.Repeat("é", goalTestCap-len(Message(cond)))
	if _, err := Preflight(in); err != nil {
		t.Errorf("a /goal of %d characters, more bytes: Preflight refused it: %v", goalTestCap, err)
	}
}

// With goal on, Claude Code must be MinClaude or later; with goal off, startcheck's floor; and once a
// check passed in this run (Checked), none runs.
func TestPreflightClaude(t *testing.T) {
	in, c := goalTestIn("p", goalTestStory)
	c.version = "2.1.268 (Claude Code)"
	want := "swarm.sh needs Claude Code " + MinClaude + " or later, and claude --version says '2.1.268 (Claude Code)'. Update it (claude update), then try again."
	if _, err := Preflight(in); err == nil || err.Error() != want {
		t.Errorf("goal on, Claude Code 2.1.268: Preflight's error is %v, want %q", err, want)
	}
	in.Turns = goalOff
	if cond, err := Preflight(in); err != nil || cond != "" {
		t.Errorf("goal off, Claude Code 2.1.268: Preflight gave %q and %v, want no condition and no error", cond, err)
	}
	in.Turns, in.Checked, c.reads = "3", true, 0
	if _, err := Preflight(in); err != nil || c.reads != 0 {
		t.Errorf("checked already: Preflight read claude --version %d times and gave %v, want none and no error", c.reads, err)
	}
}

// With goal off, nothing of the story is read: a story with no Done when still starts.
func TestPreflightGoalOff(t *testing.T) {
	in, c := goalTestIn("", "")
	in.Turns = goalOff
	if cond, err := Preflight(in); err != nil || cond != "" || c.reads != 1 {
		t.Errorf("goal off: Preflight gave %q and %v and read claude --version %d times, want no condition, no error and one read", cond, err, c.reads)
	}
}
