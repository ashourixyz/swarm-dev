package screen

import "strings"

// The kinds LeadKind gives beyond StuckKind's, and the mark it adds.
const (
	// KindSleep is an API error stop that is Claude Code's SleepStop: wait --lead resumes it.
	KindSleep = "sleep"
	// KindManualPrompt is a prompt with the manual-mode footer below the last reply.
	KindManualPrompt = "manual-prompt"
	// KindNone is a pane stuck on nothing.
	KindNone = "-"
	// ManualMark follows the kind when the manual-mode footer shows below the last reply.
	ManualMark = ":m"
)

// SleepStop is what Claude Code says when the machine slept through a reply.
const SleepStop = "Your computer went to sleep mid-response"

// LeadKind is what wait --lead's prompt_lines (bin/lib/lifecycle.sh) reads a pane as: its StuckKind,
// KindSleep for an API error stop whose stop line (the last StopLine in turnLines) holds SleepStop,
// KindManualPrompt for a prompt with a ManualMode line below the last reply, and KindNone for none.
// ManualMark follows whatever the kind when a ManualMode line shows below the last reply (a command
// running, a login or an API error stop come first), so the caller drops a manual mark only once the
// footer is gone.
func LeadKind(text string) string {
	k := StuckKind(text)
	ls := lines(text)
	if k == KindAPIError && strings.Contains(turnStop(ls), SleepStop) {
		k = KindSleep
	}
	footer := false
	for _, l := range ls[lastReply(ls)+1:] {
		footer = footer || ManualMode.MatchString(l)
	}
	switch {
	case k == KindPrompt && footer:
		k = KindManualPrompt
	case k == "":
		k = KindNone
	}
	if footer {
		return k + ManualMark
	}
	return k
}

// turnStop is the last StopLine in turnLines(ls), or "" when there is none.
func turnStop(ls []string) string {
	stop := ""
	for _, l := range turnLines(ls) {
		if StopLine.MatchString(l) {
			stop = l
		}
	}
	return stop
}
