// Package startretry holds the rules for a start that failed: which ones may have sent the brief.
package startretry

import "strings"

// unclearPhrases are the words of deliver_prompt's sent or unread tries (internal/prompt's die lines
// and SentNote) that say the brief may have gone out.
var unclearPhrases = []string{
	"may or may not have the brief",
	"herdr sent it the brief",
	"reply to the brief could not be read",
}

// Unclear is bash's start_unclear: true when err, start_agent's stderr, says the brief may have gone
// out. Something else that could not be read (its pane, origin's default branch) says nothing about it.
func Unclear(err string) bool {
	for _, p := range unclearPhrases {
		if strings.Contains(err, p) {
			return true
		}
	}
	return false
}
