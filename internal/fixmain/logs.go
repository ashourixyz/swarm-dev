package fixmain

// logs.go is bin/lib/merge.sh's run_fail_lines, main_notes, red_names_only, ci_data and main_key, rule
// for rule: the FAIL lines of a failed Actions run, what merge prints and logs of a green main's
// warnings and flaky runs, and CI output made fit to quote. cmd/swarm/fix_main.go and fix_reads.go run
// it, all but MainNotes, which cmd/swarm/fix_notes.go's _main-notes runs for merge.
//
// Text is read as a UTF-8 locale reads it: a cut counts characters, and a letter past ASCII is part
// of a word. CIData writes U+FFFD for a byte that is not UTF-8, where macOS's tr stops.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	logsPoll      = 20                // MERGE_POLL, in seconds, before the sleep scale
	logsWait      = 600 * time.Second // how long MainNotes' log reads share, with no setting
	logsLines     = 20                // the most FAIL lines a flaky: line or a fix-main story keeps
	logsLineChars = 300               // the most characters CIData keeps of a line
	logsCompleted = "completed"       // gh's status for a run that has finished
	logsIFS       = " \t"             // what read splits a line on
	logsWarning   = "warning:"        // starts a warning line of ci_gate main's ok
	logsFlaky     = "flaky "          // starts a flaky line: flaky <run id> <attempt that failed> <its checks>
	logsFlake     = "flake"           // the event a flaky line logs
	logsNoFail    = "no FAIL line read"
	logsTextField = 3 // the tab field of a gh log line its text starts at

	// logsConclusions is CI_CONCLUSIONS.
	logsConclusions = `failure|cancelled|timed_out|action_required|startup_failure|stale|error|skipped|neutral|success`
)

var (
	logsANSI  = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	logsStamp = regexp.MustCompile(`^[0-9]{4}-[0-9-]+T[0-9:.]+Z `)
	logsFAIL  = regexp.MustCompile(`(^|[^\pL\pN_])FAIL([^\pL\pN_]|$)`)
	logsRed   = regexp.MustCompile(` \((` + logsConclusions + `)\)[^;]*(;|$)`)
	logsBlank = regexp.MustCompile(`[[:space:]]+$`)
	// logsWaitRE is a wait in whole seconds as bash's $(( )) reads it in every base: no leading 0.
	logsWaitRE = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
	// logsPollRE is a poll as sleep(1) reads it on every platform: a plain decimal of seconds.
	logsPollRE = regexp.MustCompile(`^([0-9]+\.?[0-9]*|\.[0-9]+)$`)
)

// The two ways RunFailLines reads no log: run_fail_lines' exits 1 and 2.
var (
	ErrLogUnread   = errors.New("gh could not read the run")
	ErrLogDeadline = errors.New("the run was not finished or read before the deadline")
)

// Logs reads failed runs' logs and reports what it read.
type Logs struct {
	Host iface.CodeHost
	// Now and Sleep are internal/clock's Real and Sleep; a test gives fakes.
	Now   func() time.Time
	Sleep func(time.Duration)
	// Poll is the merge poll setting's raw value, the seconds between reads of a run's status, slept as
	// they are. Empty is MERGE_POLL times the sleep scale.
	Poll string
	// Wait is the fix-main log setting's raw value, the whole seconds MainNotes' log reads share.
	// Empty is logsWait.
	Wait string
	// Stdout is where MainNotes prints.
	Stdout io.Writer
	// Record is record_event.
	Record func(command, target, outcome string)
}

// RunFailLines is run_fail_lines: the lines of run id's failed jobs that hold FAIL as a word, ANSI
// colour and timestamps taken off, once the run has completed, as gh gives no log for a run in
// progress. With an attempt it reads that attempt's log at once, as an earlier attempt has finished.
// Every gh call is cut at end. The error is ErrLogUnread when gh fails, ErrLogDeadline at end, or a
// Poll that is no number of seconds, where bash's sleep fails and the loop spins.
func (l Logs) RunFailLines(repo, id string, end time.Time, attempt string) ([]string, error) {
	logArgs := []string{"run", "view", id, "--repo", repo}
	if attempt != "" {
		logArgs = append(logArgs, "--attempt", attempt)
	} else if err := l.logsFinished(repo, id, end); err != nil {
		return nil, err
	}
	log, err := l.logsRead(end, append(logArgs, "--log-failed")...)
	if err != nil {
		return nil, err
	}
	var fails []string
	for _, line := range strings.Split(log, "\n") {
		line = logsStamp.ReplaceAllString(logsANSI.ReplaceAllString(logsText(line), ""), "")
		if logsFAIL.MatchString(line) {
			fails = append(fails, line)
		}
	}
	return fails, nil
}

// logsFinished reads run id's status until it is completed, sleeping a poll after each other read.
func (l Logs) logsFinished(repo, id string, end time.Time) error {
	for {
		status, err := l.logsRead(end, "run", "view", id, "--repo", repo, "--json", "status", "--jq", ".status")
		if err != nil {
			return err
		}
		if status == logsCompleted {
			return nil
		}
		gap, err := l.logsGap()
		if err != nil {
			return err
		}
		l.Sleep(gap)
	}
}

// logsRead is one gh call within what is left before end, its stdout as $( ) gives it: no NUL, and
// no trailing newline.
func (l Logs) logsRead(end time.Time, args ...string) (string, error) {
	left := end.Sub(l.Now())
	if left <= 0 {
		return "", ErrLogDeadline
	}
	ctx, cancel := context.WithTimeout(context.Background(), left)
	defer cancel()
	r := l.Host.Run(ctx, args...)
	switch {
	case r.CutShort:
		return "", ErrLogDeadline
	case r.NoStart != nil || r.Signal != 0 || r.Exit != 0:
		return "", ErrLogUnread
	}
	return strings.TrimRight(strings.ReplaceAll(string(r.Stdout), "\x00", ""), "\n"), nil
}

// logsGap is the sleep between two reads of a run's status.
func (l Logs) logsGap() (time.Duration, error) {
	if l.Poll == "" {
		return clock.Scaled(logsPoll)
	}
	if !logsPollRE.MatchString(l.Poll) {
		return 0, fmt.Errorf("the merge poll %q is not a number of seconds", l.Poll)
	}
	return time.ParseDuration(l.Poll + "s")
}

// logsText is cut -f3- over one line: its text from the third tab field on, all of it when it has no
// tab, and nothing when it has one tab.
func logsText(line string) string {
	f := strings.SplitN(line, "\t", logsTextField)
	switch len(f) {
	case 1:
		return line
	case logsTextField:
		return f[logsTextField-1]
	}
	return ""
}

// MainNotes is main_notes: it prints each warning line of ok, ci_gate main's ok, and for each flaky
// line (a run whose failed jobs went green on their rerun) flaky: <jobs> (<the FAIL lines of the
// attempt that failed>), green on rerun, and records a flake event that names target and the run's
// URL. Its log reads share one deadline, Wait from now. The error is a Wait that is no whole number
// of seconds, and then it prints nothing.
func (l Logs) MainNotes(repo, target, ok string) error {
	wait := logsWait
	if l.Wait != "" {
		var err error
		if wait, err = time.ParseDuration(l.Wait + "s"); err != nil || !logsWaitRE.MatchString(l.Wait) {
			return fmt.Errorf("the fix-main log wait %q is not a whole number of seconds", l.Wait)
		}
	}
	end := l.Now().Add(wait)
	for _, line := range strings.Split(ok, "\n") {
		switch {
		case strings.HasPrefix(line, logsWarning):
			_, _ = fmt.Fprintln(l.Stdout, CIData(line))
		case strings.HasPrefix(line, logsFlaky):
			l.logsFlakyNote(repo, target, strings.TrimPrefix(line, logsFlaky), end)
		}
	}
	return nil
}

// logsFlakyNote prints and records one flaky line, given what follows its first word.
func (l Logs) logsFlakyNote(repo, target, line string, end time.Time) {
	id, rest := logsWord(line)
	attempt, rest := logsWord(rest)
	jobs := CIData(strings.Trim(rest, logsIFS))
	// Any failure to read the log reads as no FAIL line: the run is green now, so nothing waits on it.
	lines, _ := l.RunFailLines(repo, id, end, attempt)
	for i, f := range lines {
		lines[i] = CIData(f)
	}
	fails := strings.Join(lines[:min(len(lines), logsLines)], ";")
	if fails == "" {
		fails = logsNoFail
	}
	_, _ = fmt.Fprintf(l.Stdout, "flaky: %s (%s), green on rerun\n", jobs, fails)
	l.Record(logsFlake, target, fmt.Sprintf("%s https://github.com/%s/actions/runs/%s: %s", jobs, repo, id, fails))
}

// logsWord is the first word of s, and what follows it.
func logsWord(s string) (word, rest string) {
	s = strings.TrimLeft(s, logsIFS)
	if i := strings.IndexAny(s, logsIFS); i >= 0 {
		return s[:i], s[i:]
	}
	return s, ""
}

// CIData is ci_data over text as $( ) gives it: CI output (log lines, check names) made fit to quote
// in a story, its control characters but the newline taken off, each line cut to logsLineChars
// characters, and no trailing newline. The code under test writes it.
func CIData(text string) string {
	lines := strings.Split(strings.Map(func(c rune) rune {
		if (c < ' ' && c != '\n') || c == '\x7f' {
			return -1
		}
		return c
	}, text), "\n")
	for i, line := range lines {
		if r := []rune(line); len(r) > logsLineChars {
			lines[i] = string(r[:logsLineChars])
		}
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// RedNamesOnly is red_names_only as $( ) gives it: ci_gate main's "<name> (<conclusion>) <url>; ..."
// with each URL, or whatever follows the conclusion (an empty or non-http target_url, None), taken
// off. Only a CI_CONCLUSIONS word counts as the conclusion, so a name's own "(linux)" stays.
func RedNamesOnly(red string) string {
	lines := strings.Split(red, "\n")
	for i, line := range lines {
		lines[i] = logsBlank.ReplaceAllString(logsRed.ReplaceAllString(line, " ($1)$2"), "")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// MainKey is main_key: what a red main is logged and cleared under, the repo lower-cased (GitHub's
// names ignore case, and a PR URL may not), then the base.
func MainKey(repo, base string) string {
	return strings.ToLower(repo) + " " + base
}
