package optimise

import (
	"strings"
	"testing"
	"time"
)

// stackNow is a time just after stackLog's last line.
var stackNow = time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)

// stackLog is events.tsv lines recorded on swarm-dev's own board on 2026-12-05 and 2026-12-08, the PR
// URLs cut to o/r: three clash holds on one open PR (by its URL, by "open", and by "which is open")
// that ended in a build, two made up (by #<n>): a short wait that ends after the longest, and one whose
// clash holds alternate with load holds, and holds stack_on_clash would not have started: a clash with a build, a load
// hold, a clash with two PRs, a second clash, and a story dropped before its build.
var stackLog = strings.Join([]string{
	"2026-12-05T10:22:56Z\tstory\tmerge-list-union\tw7S:p2\tmerge-list-union: merge-gh-transient-retry (epic none) is open and touches docs/reference-merging.md:merge",
	"2026-12-05T10:23:03Z\thold\tmerge-list-union\tw7S:p2\tok (clashes with merge-gh-transient-retry, which is open: both touch docs/reference-merging.md:merge; start after it merges) ~~ version=0.34.0",
	"2026-12-05T10:33:17Z\tstory\tmerge-list-union\tw55:p1\tok ~~ version=0.34.0",
	"2026-12-05T11:43:16Z\thold\tlead-stop-setting\tw7S:p2\tok (clashes with codex-setting (PR https://github.com/o/r/pull/1259, open): both touch bin/swarm.sh:CONFIG_KEYS; start after it merges) ~~ version=0.34.0",
	"2026-12-05T15:52:16Z\thold\tlead-stop-setting\tw7S:p2\tok (clashes with merge-costs-setting (PR https://github.com/o/r/pull/1311, open): both touch bin/swarm.sh:CONFIG_KEYS; start after it merges) ~~ version=0.34.0",
	"2026-12-05T16:13:49Z\tstory\tlead-stop-setting\tw7S:p2\tok ~~ version=0.34.0",
	"2026-12-06T13:47:17Z\thold\tmin-model-setting\tw89:pN\tok (clashes with registry-one-file-per-entry (building) on bin/swarm.sh:CONFIG_KEYS; starts once that PR merges) ~~ version=0.37.0",
	"2026-12-06T13:47:17Z\thold\trun-times-by-load\tw5R:p2\tok (held for load: lead paused new builds; also clashes with model-fit-by-effort (PR #816) on docs/reference-logs.md:Commands) ~~ version=0.30.0",
	"2026-12-06T13:47:17Z\thold\tflow-panes\tw5J:p2\tok (clashes with PR #816 on docs/reference-logs.md:Commands, and its parent pane-close-event (PR #826) is held for the user) ~~ version=0.30.0",
	"2026-12-06T13:47:17Z\thold\tsleep-resume\tw7S:p2\tok (clashes with bedrock-login-exit (PR #1284, in review) on bin/lib/lifecycle.sh:prompt_lines and with flow-test-runs on bin/lib/reports.sh:flow) ~~ version=0.34.0",
	"2026-12-06T13:47:17Z\thold\tgone\tw7S:p2\tok (clashes with oj-go-join, open: both touch bin/swarm.sh:READ_ONLY_COMMANDS)",
	"2026-12-06T23:00:00Z\tdrop\tgone\tw7S:p2\tok (dropped by the lead)",
	"2026-12-07T13:47:17Z\tstory\tmin-model-setting\tw89:pN\tok ~~ version=0.37.0",
	"2026-12-07T13:47:17Z\tstory\trun-times-by-load\tw89:pN\tok ~~ version=0.37.0",
	"2026-12-07T13:47:17Z\tstory\tflow-panes\tw89:pN\tok ~~ version=0.37.0",
	"2026-12-07T13:47:17Z\tstory\tsleep-resume\tw89:pN\tok ~~ version=0.37.0",
	"2026-12-07T13:47:17Z\tstory\tgone\tw89:pN\tok ~~ version=0.37.0",
	"2026-12-08T03:43:42Z\tstory\treadonly-folder\tw8G:p2\treadonly-folder: oj-go-join (epic helpers-reports) is open and touches bin/swarm.sh:READ_ONLY_COMMANDS line and its comment",
	"2026-12-08T03:45:05Z\thold\treadonly-folder\tw8G:p2\tok (clashes with oj-go-join (epic helpers-reports), open: both touch bin/swarm.sh:READ_ONLY_COMMANDS and tests/events_test.sh:RO_EXPECTED; start after it merges) ~~ version=0.40.0",
	"2026-12-08T14:39:30Z\tstory\treadonly-folder\tw8G:p2\tok ~~ version=0.40.0",
	"2026-12-08T15:00:00Z\thold\tlast-short\tw8G:p2\tok (clashes with x (PR #9, in review) on lib/a.go:f)",
	"2026-12-08T15:20:00Z\tstory\tlast-short\tw8G:p2\tok",
	"2026-12-08T16:00:00Z\thold\tthen-load\tw8G:p2\tok (clashes with x (PR #9, in review) on lib/a.go:f)",
	"2026-12-08T16:05:00Z\thold\tthen-load\tw8G:p2\tok (held for load: lead paused new builds)",
	"2026-12-08T16:30:00Z\thold\tthen-load\tw8G:p2\tok (clashes with x (PR #9, in review) on lib/a.go:f)",
	"2026-12-08T18:05:00Z\thold\tthen-load\tw8G:p2\tok (held for load: lead paused new builds)",
	"2026-12-08T18:10:00Z\thold\tthen-load\tw8G:p2\tok (clashes with x (PR #9, in review) on lib/a.go:f)",
	"2026-12-08T18:30:00Z\tstory\tthen-load\tw8G:p2\tok",
}, "\n") + "\n"

// stackWant is the finding stackLog gives with stack_on_clash off: readonly-folder's 654 min wait,
// lead-stop-setting's 271, then-load's 5 + 95 + 20 (less its load holds' 25 and 5), last-short's 20 and
// merge-list-union's 10.
const stackWant = "1. settings: stack_on_clash is off, but 5 clash holds on one open PR in 30 days kept their stories from building: " +
	"the longest for 654 min, the median 120 min, past the 60 min a wait may take. " +
	"Fix: set stack_on_clash = on (a story that clashes with one open PR starts stacked on it)."

// stackSettings is Findings' settings lines for in, numbered from 1: the log's clash holds also give
// clashes findings, which TestClashFindings covers.
func stackSettings(in Input) string {
	var kept []Finding
	for _, f := range Findings(in) {
		if f.Kind == KindSettings {
			kept = append(kept, f)
		}
	}
	return lines(kept)
}

// If optimise stops suggesting stack_on_clash for long clash holds on one open PR, miscounts them or
// their longest wait, counts a hold stack_on_clash would not have started, suggests it for short waits
// only, or suggests it on a board that has it on, this goes red.
func TestStackFindings(t *testing.T) {
	off := map[string]string{"stack_on_clash": "off"}
	if got := stackSettings(Input{Now: stackNow, Events: []byte(stackLog), Settings: off}); got != stackWant {
		t.Errorf("long clash holds with stack_on_clash off:\n%s\nwant:\n%s", got, stackWant)
	}
	short := strings.Join(strings.Split(stackLog, "\n")[:3], "\n") + "\n" // merge-list-union's 10 min only
	if got := stackSettings(Input{Now: stackNow, Events: []byte(short), Settings: off}); got != "" {
		t.Errorf("one 10 min clash hold: %q, want none", got)
	}
	on := map[string]string{"stack_on_clash": "on"}
	if got := stackSettings(Input{Now: stackNow, Events: []byte(stackLog), Settings: on}); got != "" {
		t.Errorf("long clash holds with stack_on_clash on: %q, want none", got)
	}
	if got := stackSettings(Input{Now: stackNow.AddDate(0, 0, WindowDays), Events: []byte(stackLog), Settings: off}); got != "" {
		t.Errorf("clash holds before the window: %q, want none", got)
	}
}

// If a hold reason's file, part or story name decides whether it is a clash with one open PR, or a clash
// with two stories that names no PR (joined by "and" or a comma) counts as one, this goes red.
func TestStackOnePR(t *testing.T) {
	for reason, want := range map[string]bool{
		"ok (clashes with x (PR #1, open) on docs/reference-building.md:Building)":               true,
		"ok (clashes with run-times-by-load (PR https://github.com/o/r/pull/7, in review))":      true,
		"ok (clashes with x, which is open: both touch lib/load.go and lib/building.go)":         true,
		"ok (clashes with x (PR #1, open) on docs/reference-building.md:§ Building)":             true,
		"ok (clashes with x (open): both touch ci.yml:load step; y (building) waits too)":        false,
		"ok (clashes with x (open) and y (open) on lib/a.go:f)":                                  false,
		"ok (clashes with x (PR #1) on a:f; clashes with y (open) on b:g)":                       false,
		"ok (clashes with x (PR #1) on docs/a.md:§ when a story clashes with main)":              true,
		"ok (clashes with name-clash-all-starts (PR #1, open) on internal/start/start.go:Start)": true,
		"ok (clashes with zzao (epic zzap), open, on .github/workflows/ci.yml:shellcheck step)":  true,
		"ok (clashes with x (open) on a.go:f; y (open) on b.go:g)":                               false,
		"ok (clashes with a (PR #1, open) on lib/a.go:f and b (building) on lib/b.go:g)":         false,
		"ok (clashes with x (PR #1, in review) on lib/a.go:f; it is stacked on that story)":      true,
		"ok (clashes with x (open), y (open) on lib/a.go:f)":                                     false,
		"ok (clashes with x, y, which is open: both touch lib/a.go:f)":                           false,
		"ok (clashes with x (building) on lib/a.go:f)":                                           false,
		"ok (held for load; also clashes with x (PR #1) on lib/a.go:f)":                          false,
		"ok (clashes with x (PR #1) on lib/a.go:f and with y (PR #1) on lib/b.go:g)":             false,
		"ok (clashes with x (PR #1) and its parent (PR #2) on lib/a.go:f)":                       false,
		"ok (clashes with x on lib/a.go:f)":                                                      false,
		"ok (clashes with x on lib/a.go:f; the lead keeps it open)":                              false,
		"ok (the give-up rule; PR #1 is open)":                                                   false,
		"ok (closed this wave; clashes with x (PR #1, open) on a.go:f)":                          false,
		"ok (clashes with x (PR #1, open) on a.go:f; not held: the lead's)":                      false,
		"ok (clashes with x (PR #1, open) on a.go:f; the give-up rule says wait)":                false,
	} {
		if got := stackOnePR(reason); got != want {
			t.Errorf("stackOnePR(%q) = %v, want %v", reason, got, want)
		}
	}
}
