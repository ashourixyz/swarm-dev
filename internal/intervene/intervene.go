// Package intervene is `swarm.sh intervene <kind> <cause> "<one line>"`: it logs one time a person had
// to step in, as an incident line on events.tsv, with target -, the outcome `<kind>: <line>` and the
// field cause=<cause>. flow's and retro's incidents sections (internal/sections) read Kinds and
// FalseStall from here, so the lists have this one copy. It writes through an Appender and touches no
// file itself.
package intervene

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Kinds are the times a person stepped in that intervene logs: lead-hand (the lead acted by hand where
// a command should have) and user-caught (the user found a problem first).
var Kinds = []string{"lead-hand", "user-caught"}

// FalseStall is the cause flow's incidents section counts among the false stalls.
const FalseStall = "false-stall"

// Causes are why a person stepped in, intervene's cause= field; other is for a cause not listed.
var Causes = []string{"review-rounds", FalseStall, "start-failed", "gpg-locked", "panes-open", "story-gone",
	"pr-no-story", "dropped-lines", "pr-churn", "load-or-logs", "no-conductor", "flaky-test", "classifier",
	"upgrade", "stuck-builder", "red-main", "reported-early", "missing-review", "tell-lost", "review-stopped",
	"hold", "budget", "other"}

// The incident line's command and target, and its cause field's key.
const (
	Command  = "incident"
	Target   = "-"
	causeKey = "cause="
)

// Appender is the one write Intervene makes: events.Appender's Append gives it.
type Appender interface {
	Append(now time.Time, command, target, outcome string, fields ...string) error
}

// Intervene checks kind, cause and line in bash's order (a line of only Unicode spaces is blank),
// appends the incident line at now, and gives the logged: line to print. The error's text is the line to die with, after "swarm: "; nothing is
// written when it is not nil. eventsLog is the path the write failure names. The old form,
// `intervene <kind> "<line>"`, reads the line as an unknown cause.
func Intervene(app Appender, now time.Time, eventsLog, kind, cause, line string) (string, error) {
	if !slices.Contains(Kinds, kind) {
		return "", errors.New("intervene: the kind must be one of " + strings.Join(Kinds, " ") + ", not '" + kind + "'")
	}
	if !slices.Contains(Causes, cause) {
		return "", errors.New("intervene: the cause must be one of " + strings.Join(Causes, " ") + ", not '" + cause +
			"': swarm.sh intervene " + kind + " <cause> \"<one line>\"")
	}
	if strings.TrimFunc(line, unicode.IsSpace) == "" { // bash's [[:space:]] under a UTF-8 locale, U+3000 among them
		return "", errors.New("intervene: say in one line what happened: swarm.sh intervene " + kind + " " + cause + " \"<one line>\"")
	}
	if err := app.Append(now, Command, Target, kind+": "+line, causeKey+cause); err != nil {
		return "", errors.New("intervene: could not write " + eventsLog + "; nothing was logged")
	}
	return "logged: " + kind + ": " + line + " (cause=" + cause + ")", nil
}
