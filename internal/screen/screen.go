// Package screen reads what an agent's pane shows: Claude Code's usage-limit dialog, its input box, a
// brief pasted into the box and left unsent, and what a stuck pane is stuck on. It ports bin/lib/panes.py's
// usage_limit, box_borders, input_box, unsent_brief, turn_lines and stuck_kind, and (stop.go)
// bin/lib/agents.sh's pane_stop, stop_id and pane_sum, as pure rules over the pane's text.
//
// Each pattern reads text as Python's re does on a str: \s is Python's whitespace (pySpace below), \d
// any Unicode decimal digit, and re.match anchors at the start of the line. A screen splits into lines
// as Python's str.splitlines splits it (lines below).
package screen

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// The pieces each pattern is built from. pySpaceSet is what Python's re calls \s on a str, written
// for a character class: \t to \r, U+001C to U+001F, U+0085 and the Unicode separators (Z), which are
// U+0020, U+00A0, U+1680, U+2000 to U+200A, U+2028, U+2029, U+202F, U+205F and U+3000.
const (
	pySpaceSet = `\t-\r\x{1c}-\x{1f}\x{85}\p{Z}`
	pyS        = `[` + pySpaceSet + `]`
	pyNotS     = `[^` + pySpaceSet + `]`
	pyD        = `\p{Nd}`
	// lead is what may stand before a menu's option: Python's whitespace and the frame's │.
	lead = `[` + pySpaceSet + `│]*`
)

// UsageTail is how many of the pane's last non-empty lines the live usage-limit dialog's options sit
// in.
const UsageTail = 8

// The two options of Claude Code's usage-limit dialog, each after an optional ❯ and its number.
// usageGo's group is the option's number, the key wait presses.
var (
	usageStop = regexp.MustCompile(`^` + lead + `(?:❯` + pyS + `*)?(` + pyD + `+)\.` + pyS + `*Stop and wait for limit to reset`)
	usageGo   = regexp.MustCompile(`^` + lead + `(?:❯` + pyS + `*)?(` + pyD + `+)\.` + pyS + `*Wait here, then continue automatically`)
)

// usagePrompt is a prompt line, an input box's `> ` or `❯ `, at the start of a line after any
// whitespace or │. usageOptionAhead is what may not follow it: a menu's number, which makes the line
// a selected option, not a prompt. Python reads the two as one pattern with a lookahead, which Go's
// regexp has not; isUsagePrompt joins them.
var (
	usagePrompt      = regexp.MustCompile(`^` + lead + `(?:>|❯)(?:` + pyS + `|$)`)
	usageOptionAhead = regexp.MustCompile(`^` + pyS + `*` + pyD + `+\.`)
)

// Waiting's words: the line Claude Code shows while it waits out a limit by itself.
const (
	usageReached   = "Usage limit reached"
	usageContinues = "Continuing shortly"
	usageResets    = "limit resets"
)

// The kinds UsageLimit gives.
const (
	UsageDialog  = "dialog"
	UsageWaiting = "waiting"
)

// reply is a reply line, ⏺ or ● at the margin.
var reply = regexp.MustCompile(`^(?:⏺|●)`)

// border is a border line at the margin: ─, ╭─ or ╰─.
var border = regexp.MustCompile(`^(?:╭|╰)?─`)

// BriefPaste is how Claude Code shows a collapsed paste, a brief herdr typed into the pane.
var BriefPaste = regexp.MustCompile(`\[Pasted text #` + pyD + `+`)

// PromptOption is the selected option of a live menu, a permission prompt's or a dialog's
// (`❯ 1. Yes`).
var PromptOption = regexp.MustCompile(`^` + lead + `❯` + pyS + `*` + pyD + `+\.` + pyS + `*` + pyNotS)

// BoxPrompt is the input box's first line, its prompt at the margin. A dialog between two border
// lines starts with an indented title, a framed one with │.
var BoxPrompt = regexp.MustCompile(`^(?:>|❯)(?:` + pyS + `|$)`)

// StopLine is a reply (⏺ or ●, at any indent) or a submitted prompt (`> text` or `❯ text` at the
// margin): the lines on which pane_stop (agents.sh) starts or clears a stop. pane_stop's auto-denied
// tool result is no stop here.
var StopLine = regexp.MustCompile(`^(?:` + pyS + `*(?:⏺|●)|(?:>|❯) +` + pyNotS + `)`)

// LoginStop is Claude Code's "<reason> · Please run /login", not a reply that only mentions /login.
var LoginStop = regexp.MustCompile(`^(?:⏺|●)` + pyS + `*(?:[^·]*·` + pyS + `*)?Please run /login` + pyS + `*(?:·|$)`)

// APIStop is an `API Error:` (or `API Error (<model>):`) reply at the margin.
var APIStop = regexp.MustCompile(`^(?:⏺|●)` + pyS + `*API Error(?: \([^)]*\))?:`)

// ManualMode is the footer line under the input box that says manual mode is on.
var ManualMode = regexp.MustCompile(`^` + pyS + `*⏸ manual mode on`)

// MidCommand is what Claude Code shows while a command runs.
const MidCommand = "esc to interrupt"

// The kinds StuckKind gives.
const (
	KindPrompt   = "prompt"
	KindLogin    = "login"
	KindAPIError = "api-error"
	KindManual   = "manual"
)

// pySpace reports whether r is whitespace as Python's str.isspace and its re's \s have it, which
// counts U+001C to U+001F where Go's unicode.IsSpace does not.
func pySpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', 0x1c, 0x1d, 0x1e, 0x1f, ' ',
		0x85, 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// pyBreak reports whether r ends a line as Python's str.splitlines has it.
func pyBreak(r rune) bool {
	switch r {
	case '\n', '\v', '\f', '\r', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

// lines splits text as Python's str.splitlines does: at each pyBreak, \r\n as one, with no line after
// a final break.
func lines(text string) []string {
	var out []string
	for text != "" {
		i := strings.IndexFunc(text, pyBreak)
		if i < 0 {
			return append(out, text)
		}
		out = append(out, text[:i])
		r, size := utf8.DecodeRuneInString(text[i:])
		text = text[i+size:]
		if r == '\r' {
			text = strings.TrimPrefix(text, "\n")
		}
	}
	return out
}

// lastReply is the index of the last reply line in ls, or -1 when there is none.
func lastReply(ls []string) int {
	for i := len(ls) - 1; i >= 0; i-- {
		if reply.MatchString(ls[i]) {
			return i
		}
	}
	return -1
}

// anyReply reports whether a line of ls is a reply.
func anyReply(ls []string) bool {
	for _, l := range ls {
		if reply.MatchString(l) {
			return true
		}
	}
	return false
}

// borders is the index of each border line in ls.
func borders(ls []string) []int {
	var out []int
	for i, l := range ls {
		if border.MatchString(l) {
			out = append(out, i)
		}
	}
	return out
}

// isUsagePrompt reports whether l is a prompt line not followed by a menu's number.
func isUsagePrompt(l string) bool {
	m := usagePrompt.FindStringIndex(l)
	return m != nil && !usageOptionAhead.MatchString(l[m[1]:])
}

// UsageLimit reads Claude Code's usage-limit screen from the lines after the last reply. It gives
// UsageDialog and the number of the option that waits, when the live dialog shows: both options among
// the last UsageTail non-empty lines, and no prompt line (an input box) under the second, which a
// submitted prompt quoting the dialog always has. Else UsageWaiting and "" when Claude Code says it
// waits out the limit itself, and "" and "" for any other screen.
func UsageLimit(text string) (kind, option string) {
	var full []string
	for _, l := range lines(text) {
		if strings.TrimFunc(l, pySpace) != "" {
			full = append(full, l)
		}
	}
	tail := full[lastReply(full)+1:]
	last := tail[max(0, len(tail)-UsageTail):]
	stop, goAt := false, -1
	for i, l := range last {
		if usageStop.MatchString(l) {
			stop = true
		}
		if m := usageGo.FindStringSubmatch(l); m != nil {
			goAt, option = i, m[1]
		}
	}
	if stop && goAt >= 0 {
		prompted := false
		for _, l := range last[goAt+1:] {
			prompted = prompted || isUsagePrompt(l)
		}
		if !prompted {
			return UsageDialog, option
		}
	}
	joined := strings.Join(tail, "\n")
	if strings.Contains(joined, usageReached) && (strings.Contains(joined, usageContinues) || strings.Contains(joined, usageResets)) {
		return UsageWaiting, ""
	}
	return "", ""
}

// boxBorders is the last two border lines at the margin, with no reply from the upper one down: the
// input box pane_stop (agents.sh) reads when the pane has two or more. ok is false when there is no
// such pair. pane_stop also takes a lone border line as the box's top; turnLines reads that.
func boxBorders(ls []string) (top, bottom int, ok bool) {
	b := borders(ls)
	if len(b) < 2 || anyReply(ls[b[len(b)-2]:]) {
		return 0, 0, false
	}
	return b[len(b)-2], b[len(b)-1], true
}

// InputBox is the lines between the input box's borders (boxBorders). ok is false when there is no
// such box.
func InputBox(text string) (box []string, ok bool) {
	ls := lines(text)
	top, bottom, ok := boxBorders(ls)
	if !ok {
		return nil, false
	}
	return ls[top+1 : bottom], true
}

// UnsentBrief reports whether a paste is left in the input box. A submitted one above the box
// (`> [Pasted text #1 ...]`) is not.
func UnsentBrief(text string) bool {
	box, _ := InputBox(text)
	for _, l := range box {
		if BriefPaste.MatchString(l) {
			return true
		}
	}
	return false
}

// turnLines is the lines pane_stop (agents.sh) reads for a stop: those above the input box's top
// border (the second-to-last border line at the margin, or the only one), or every line when a reply
// (⏺ or ● at the margin) sits on or below that border.
func turnLines(ls []string) []string {
	b := borders(ls)
	top := len(ls)
	switch {
	case len(b) > 1:
		top = b[len(b)-2]
	case len(b) == 1:
		top = b[0]
	}
	if anyReply(ls[top:]) {
		return ls
	}
	return ls[:top]
}

// StuckKind is what the pane's last screen is stuck on, else "". It reads the lines after the last
// reply (⏺ or ● at the margin), and the input box: boxBorders' pair when the first line between them
// is BoxPrompt, so a dialog between two border lines is no box.
//
//   - KindPrompt: a live menu, a permission prompt ("Do you want to proceed?") or a dialog ("Teach
//     auto mode about your environment?"): a selected option after the last reply and outside the
//     input box, with no input box and no running command (MidCommand) under it. UsageLimit's dialog
//     is none (wait answers it);
//   - KindLogin: the turn ended (the last StopLine in turnLines) on Claude Code's "<reason> · Please
//     run /login" ("Login expired · Please run /login");
//   - KindAPIError: the turn ended on an `API Error:` (or `API Error (<model>):`) reply at the
//     margin, as pane_stop reads it, a model error (pane_stop's model-error) included;
//   - KindManual: the footer under the input box says manual mode.
//
// Else a pane mid-command (MidCommand after the last reply), at an empty input box or on a menu above
// the input box is none.
func StuckKind(text string) string {
	ls := lines(text)
	from := lastReply(ls) + 1
	top, bottom, box := boxBorders(ls)
	if box && !BoxPrompt.MatchString(ls[top+1]) {
		box = false
	}
	sel := -1
	for i := from; i < len(ls); i++ {
		if PromptOption.MatchString(ls[i]) && !(box && top < i && i < bottom) {
			sel = i
		}
	}
	if sel >= 0 && !(box && top > sel) && !midCommand(ls[sel+1:]) {
		if kind, _ := UsageLimit(text); kind == UsageDialog {
			return ""
		}
		return KindPrompt
	}
	if midCommand(ls[from:]) {
		return ""
	}
	stop := ""
	for _, l := range turnLines(ls) {
		if StopLine.MatchString(l) {
			stop = l
		}
	}
	if LoginStop.MatchString(stop) {
		return KindLogin
	}
	if APIStop.MatchString(stop) {
		return KindAPIError
	}
	if box {
		for _, l := range ls[bottom+1:] {
			if ManualMode.MatchString(l) {
				return KindManual
			}
		}
	}
	return ""
}

// midCommand reports whether a line of ls shows a running command.
func midCommand(ls []string) bool {
	for _, l := range ls {
		if strings.Contains(l, MidCommand) {
			return true
		}
	}
	return false
}
