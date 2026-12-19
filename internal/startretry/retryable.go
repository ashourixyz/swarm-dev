package startretry

import (
	"regexp"
	"strings"
)

// paneNotFoundRe is herdr's `pane <id> not found`, with pane a word of its own.
var paneNotFoundRe = regexp.MustCompile(`(^|[^[:alnum:]_])pane [^[:space:]]+ not found`)

// Retryable is bash's start_retryable: the class and true when a start that failed with err
// (start_agent's stderr) ran nothing and left no agent that can hold the brief, so another start loses
// nothing. Either the start was unclear (Unclear) and state, read_state's for its agent, is none, gone
// or herdr: (nothing runs to have the brief), or herdr surely sent nothing and a line of err holds one of
// herdr's texts: pane_not_found or `pane <id> not found`, a pane's shell that did not take the agent's
// environment, or agent_not_found. With no state (build_story's), an unclear start never is. Line by
// line, so words from two lines (a warning, then another failure) never make one of herdr's texts.
func Retryable(err, state string) (string, bool) {
	if Unclear(err) {
		switch state {
		case "none", "gone", "herdr:":
			return "an unclear start with no agent running (" + state + ")", true
		}
		return "", false
	}
	for _, l := range strings.Split(err, "\n") {
		switch {
		case strings.Contains(l, "pane_not_found") || paneNotFoundRe.MatchString(l):
			return "pane not found", true
		case strings.Contains(l, "the pane's shell did not take the agent's environment"):
			return "the pane's shell did not take the agent's environment", true
		case strings.Contains(l, "agent_not_found"):
			return "agent_not_found with nothing sent", true
		}
	}
	return "", false
}
