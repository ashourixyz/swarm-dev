package goal

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/startcheck"
)

// SendMax is the longest /goal message story sends (bash's GOAL_SEND_MAX). Claude Code collapses a
// longer paste into a "[Pasted text]" block and queues it as a prompt, so the /goal never runs.
const SendMax = 700 // Claude Code 2.1.301, measured in a herdr pane: 800 ran, 801 pasted

// MinClaude is the oldest Claude Code with /goal, which goal = N needs (bash's GOAL_MIN_CLAUDE: the
// epic's floor; the spike ran 2.1.299).
const MinClaude = "2.1.269"

// goalOff is the goal setting's value that turns the /goal off.
const goalOff = "off"

// goalSpaces are the bytes tr's [:space:] class holds in the C locale, which Message squeezes.
const goalSpaces = " \t\n\v\f\r"

// Goal is what a story's /goal condition is made of: the story's slug, its path as the builder's
// brief names it (story_path), its text (an empty text has no Done when), the reply sentence its brief
// asks for, and the goal setting's turn bound.
type Goal struct {
	Slug, Path, Text, Reply, Turns string
}

// Condition is goal_condition: the builder's /goal on one line. It names the story's **Done when**
// and **From review** items by Path (inlined, a long Done when made the /goal arrive as pasted text),
// then the reply sentence, an escape for a story that cannot be done, and the turn bound. It fails,
// saying why, when Text has no **Done when** with an item under it: a blank line under the heading is
// skipped, and a bold line before any item ends it.
func Condition(g Goal) (string, error) {
	if !goalHasItem(g.Text) {
		return "", errors.New(g.Slug + " has no **Done when** with an item under it, so its goal would have nothing to meet")
	}
	return "Every item under **Done when:** and **From review**, if any, in " + g.Path +
		" (your brief's story, already in this session) holds and is shown in this session. " + g.Reply +
		" If the story cannot be done, reply `IMPOSSIBLE: <why>` and stop; that reply meets this goal." +
		" The goal is met once all of the above holds and you have replied, or stop after " + g.Turns + " more turns.", nil
}

// goalHasItem is goal_condition's awk scan: a line starting **Done when turns the scan on, and counts
// as an item itself when anything is left after its bold heading and the blanks that follow; while on,
// a line starting ** turns it off, and a line with anything but blanks is an item.
func goalHasItem(text string) bool {
	on := false
	for line := range strings.SplitSeq(text, "\n") {
		switch {
		case strings.HasPrefix(line, "**Done when"):
			if goalAfterBold(line) != "" {
				return true
			}
			on = true
		case on && strings.HasPrefix(line, "**"):
			on = false
		case on && strings.Trim(line, goalSpaces) != "":
			return true
		}
	}
	return false
}

// goalAfterBold is line with awk's sub(/^\*\*[^*]*\*\*[[:space:]]*/, "") applied: a leading bold span
// and the blanks after it removed. A line whose bold span does not close is left as it is.
func goalAfterBold(line string) string {
	rest := line[len("**"):]
	end := strings.IndexByte(rest, '*')
	if end < 0 || !strings.HasPrefix(rest[end:], "**") {
		return line
	}
	return strings.TrimLeft(rest[end+len("**"):], goalSpaces)
}

// Message is goal_message: the line send_goal types, /goal and the condition with each run of
// whitespace squeezed to one space and none at either end.
func Message(condition string) string {
	return "/goal " + strings.Join(strings.FieldsFunc(condition, func(r rune) bool {
		return r < utf8.RuneSelf && strings.ContainsRune(goalSpaces, r)
	}), " ")
}

// PreflightIn is goal_preflight's input: the story's Goal (Turns is the goal setting, off or N),
// whether require_claude already passed in this run (CLAUDE_CHECKED), the pane the caller runs in
// (HERDR_PANE_ID) and the runner the Claude Code check reads through.
type PreflightIn struct {
	Goal
	Checked bool
	Pane    string
	Claude  startcheck.Runner
}

// Preflight is goal_preflight, before a builder starts: with goal off, the Claude Code check
// (startcheck.RequireClaude, unless Checked) and no condition; else the story's Condition, refused
// when its Message is over SendMax characters or Claude Code is older than MinClaude. Each error is
// the line bash's die printed, without its "swarm: ".
func Preflight(in PreflightIn) (string, error) {
	if in.Turns == goalOff {
		return "", preflightClaude(in, "")
	}
	cond, err := Condition(in.Goal)
	if err != nil {
		return "", err
	}
	if n := utf8.RuneCountInString(Message(cond)); n > SendMax {
		return "", errors.New(in.Slug + ": its /goal message is " + strconv.Itoa(n) + " characters, over GOAL_SEND_MAX (" +
			strconv.Itoa(SendMax) + "), past which Claude Code pastes it as text and never runs it; shorten its board path or slug")
	}
	return cond, preflightClaude(in, MinClaude)
}

// preflightClaude is require_claude [min]: nothing once a check passed in this run.
func preflightClaude(in PreflightIn, min string) error {
	if in.Checked {
		return nil
	}
	return startcheck.RequireClaude(in.Claude, min, in.Pane)
}
