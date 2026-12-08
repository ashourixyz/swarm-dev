package screen

import "strings"

// The clauses ClearWhy gives, each after "its pane shows" in tell's refusal.
const (
	WhyPrompt     = "a prompt or dialog"
	WhyLogin      = "a login stop"
	WhyAPIError   = "an API error stop"
	WhyManual     = "manual mode"
	WhyRunning    = "a running command"
	WhyNoBox      = "no input box"
	WhyTypedInBox = "text in the input box"
)

// stuckWhy is the clause for each kind StuckKind gives.
var stuckWhy = map[string]string{
	KindPrompt:   WhyPrompt,
	KindLogin:    WhyLogin,
	KindAPIError: WhyAPIError,
	KindManual:   WhyManual,
}

// ClearWhy is what keeps the pane's screen from being clear, as a clause for tell's refusal, or ""
// when it is clear: Claude Code's input box empty with nothing over it. It is the first of:
//   - what StuckKind names (WhyPrompt, WhyLogin, WhyAPIError, WhyManual);
//   - WhyRunning: MidCommand after the last reply (⏺ or ● at the margin);
//   - WhyNoBox: no input box (InputBox), or one whose first line is not BoxPrompt. A pane that is not
//     Claude Code's (codex) has none;
//   - WhyTypedInBox: anything but whitespace after the prompt or on a later line of the box. A
//     suggestion Claude Code shows in the box reads as typed, so it is not clear either.
func ClearWhy(text string) string {
	if kind := StuckKind(text); kind != "" {
		if why, ok := stuckWhy[kind]; ok {
			return why
		}
		return kind
	}
	ls := lines(text)
	if midCommand(ls[lastReply(ls)+1:]) {
		return WhyRunning
	}
	box, _ := InputBox(text)
	if len(box) == 0 {
		box = []string{""}
	}
	m := BoxPrompt.FindStringIndex(box[0])
	if m == nil {
		return WhyNoBox
	}
	typed := box[0][m[1]:] + strings.Join(box[1:], "")
	if strings.TrimFunc(typed, pySpace) != "" {
		return WhyTypedInBox
	}
	return ""
}
