package main

// The reads the lead's PR and agent lines make of bash functions that other epics port stay in bash for
// now, and the binary asks for them through one dispatch arm, `_lead-reads <kind> [args...]`
// (bin/lib/lifecycle.sh's lead_bridge_reads), each kind in one bash start. This file has one func per kind. Each takes the
// runner that starts the arm, so a caller can hand it the bridge's bounded form (bridgeWithin), and
// parses the arm's records as the bash callers read the functions' output. The arm prints one record a
// line, its key, a tab, then its value. A run that fails, or an answer that does not cover every input,
// is an error, never an empty answer.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// The arm's kinds, its first argument, which are also the keys of their records but holds'.
const (
	leadReadsHoldsKind       = "holds"
	leadReadsDroppedWhatKind = "dropped-what"
	leadReadsReviewPassKind  = "review-pass"
	leadReadsConductorKind   = "conductor"
	leadReadsLabelRecordKind = "label-record"
	leadReadsRedChecksKind   = "red-checks"
	leadReadsCIDataKind      = "ci-data"
	leadReadsClearRedKind    = "clear-red"
	leadReadsClaudeKind      = "claude-agents"
	leadReadsProcessKind     = "process-info"
	leadReadsModelKind       = "builder-model"
	leadReadsBuildKind       = "build-exists"
	leadReadsUpgradeKind     = "upgrade"
	leadReadsManualKind      = "manual-slug"
	leadReadsPRHeldKind      = "pr-held"
)

// leadReadsNone is the manual-slug and pr-held answer for none: no story, no hold.
const leadReadsNone = "-"

// leadReadsManualFields is how many tab-separated fields a manual-slug answer has after its agent:
// manual_slug's slug and is_builder's exit.
const leadReadsManualFields = 2

// leadReadsHold is the holds kind's record key.
const leadReadsHold = "hold"

// leadReadsPairFields is how many tab-separated fields a review-pass record's value has: the slug, the
// head and review_pass's exit.
const leadReadsPairFields = 3

// The exits a dropped-what, review-pass or label-record record gives: the bash function's own, 0 when
// it holds.
const (
	leadReadsTrue  = "0"
	leadReadsFalse = "1"
)

// errLeadReadsCut is the error for a run the runner cut at its deadline (bridgeCutExit): what it printed
// is not read.
var errLeadReadsCut = errors.New("_lead-reads was cut at its deadline")

// leadReadsRunner starts `_lead-reads <args...>` with stdin as its stdin and its stdout to stdout, and
// returns its exit code.
type leadReadsRunner func(stdin io.Reader, stdout io.Writer, args ...string) int

// leadReadsHeld is one line protected_holds prints: a PR swarm.sh merge holds for the user, and what it
// holds it for (a protected path, `unreadable: <why>` or a dropped-lines entry).
type leadReadsHeld struct {
	URL, What string
}

// leadReadsPair is one review-pass question: did <Slug>'s review pass on <Head>.
type leadReadsPair struct {
	Slug, Head string
}

// leadReadsManual is one manual-slug answer: the ready story whose builder the agent is (manual_slug),
// empty for none, and whether the agent is a builder at all (is_builder).
type leadReadsManual struct {
	Slug    string
	Builder bool
}

// leadReadsRead runs the arm with stdin and args, and splits what it printed into records, each of
// whose key must be key. A run that exits other than 0 is an error, errLeadReadsCut for one cut at its
// deadline, and so is a line with no tab or another key.
func leadReadsRead(run leadReadsRunner, stdin io.Reader, key string, args ...string) ([]string, error) {
	var out bytes.Buffer
	switch code := run(stdin, &out, args...); code {
	case 0:
	case bridgeCutExit:
		return nil, errLeadReadsCut
	default:
		return nil, fmt.Errorf("_lead-reads %s exited %d", args[0], code)
	}
	var vals []string
	for _, line := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "\t")
		if !ok || k != key {
			return nil, fmt.Errorf("_lead-reads %s printed %q, not a %s record", args[0], line, key)
		}
		vals = append(vals, v)
	}
	return vals, nil
}

// leadReadsCount is the error for an answer of got records to want questions, or nil when they agree.
func leadReadsCount(kind string, got, want int) error {
	if got == want {
		return nil
	}
	return fmt.Errorf("_lead-reads %s answered %d of %d", kind, got, want)
}

// leadReadsExit is a record's exit as whether the function held, and an error for any exit but 0 or 1.
func leadReadsExit(kind, exit string) (bool, error) {
	switch exit {
	case leadReadsTrue:
		return true, nil
	case leadReadsFalse:
		return false, nil
	}
	return false, fmt.Errorf("_lead-reads %s gave exit %q, not 0 or 1", kind, exit)
}

// leadReadsHolds is the holds kind: protected_holds' lines, each split at its first space into the PR's
// URL and what holds it, as lead_merge_shown looks a URL up in them.
func leadReadsHolds(run leadReadsRunner) ([]leadReadsHeld, error) {
	vals, err := leadReadsRead(run, nil, leadReadsHold, leadReadsHoldsKind)
	if err != nil {
		return nil, err
	}
	holds := make([]leadReadsHeld, 0, len(vals))
	for _, v := range vals {
		u, w, ok := strings.Cut(v, " ")
		if !ok || u == "" {
			return nil, fmt.Errorf("_lead-reads holds printed %q, not <PR URL> <what>", v)
		}
		holds = append(holds, leadReadsHeld{URL: u, What: w})
	}
	return holds, nil
}

// leadReadsDroppedWhat is the dropped-what kind: for each protected: entry's <what>, whether it is the
// one swarm.sh merge records for dropped base lines (dropped_lines_what), in their order. No entries
// start no bash.
func leadReadsDroppedWhat(run leadReadsRunner, whats []string) ([]bool, error) {
	if len(whats) == 0 {
		return nil, nil
	}
	vals, err := leadReadsRead(run, nil, leadReadsDroppedWhatKind, append([]string{leadReadsDroppedWhatKind}, whats...)...)
	if err != nil {
		return nil, err
	}
	if err := leadReadsCount(leadReadsDroppedWhatKind, len(vals), len(whats)); err != nil {
		return nil, err
	}
	out := make([]bool, 0, len(vals))
	for _, v := range vals {
		b, err := leadReadsExit(leadReadsDroppedWhatKind, v)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// leadReadsReviewPass is the review-pass kind: for each pair, whether the slug's review is a pass on the
// head (review_pass), in their order. Each answer must name its own pair. No pairs start no bash.
func leadReadsReviewPass(run leadReadsRunner, pairs []leadReadsPair) ([]bool, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	args := []string{leadReadsReviewPassKind}
	for _, p := range pairs {
		args = append(args, p.Slug, p.Head)
	}
	vals, err := leadReadsRead(run, nil, leadReadsReviewPassKind, args...)
	if err != nil {
		return nil, err
	}
	if err := leadReadsCount(leadReadsReviewPassKind, len(vals), len(pairs)); err != nil {
		return nil, err
	}
	out := make([]bool, 0, len(vals))
	for i, v := range vals {
		f := strings.Split(v, "\t")
		if len(f) != leadReadsPairFields || f[0] != pairs[i].Slug || f[1] != pairs[i].Head {
			return nil, fmt.Errorf("_lead-reads review-pass answered %q for %s %s", v, pairs[i].Slug, pairs[i].Head)
		}
		b, err := leadReadsExit(leadReadsReviewPassKind, f[2])
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// leadReadsConductor is the conductor kind: for each slug, the conductor its review agent tells
// (story_conductor), in their order. No slugs start no bash.
func leadReadsConductor(run leadReadsRunner, slugs []string) ([]string, error) {
	return leadReadsNamed(run, leadReadsConductorKind, nil, slugs)
}

// leadReadsLabelRecord is the label-record kind: for each tab record's path, whether it is the label's
// own or its numbered overflow's (label_record), in their order. No files start no bash.
func leadReadsLabelRecord(run leadReadsRunner, label string, files []string) ([]bool, error) {
	vals, err := leadReadsNamed(run, leadReadsLabelRecordKind, []string{label}, files)
	if err != nil {
		return nil, err
	}
	out := make([]bool, 0, len(vals))
	for _, v := range vals {
		b, err := leadReadsExit(leadReadsLabelRecordKind, v)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// leadReadsNamed runs kind with lead and then names, whose records are each `<name>\t<answer>`, and
// gives the answers in the names' order. Each answer must name its own name. No names start no bash.
func leadReadsNamed(run leadReadsRunner, kind string, lead, names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	args := append(append([]string{kind}, lead...), names...)
	vals, err := leadReadsRead(run, nil, kind, args...)
	if err != nil {
		return nil, err
	}
	if err := leadReadsCount(kind, len(vals), len(names)); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(vals))
	for i, v := range vals {
		n, a, ok := strings.Cut(v, "\t")
		if !ok || n != names[i] {
			return nil, fmt.Errorf("_lead-reads %s answered %q for %s", kind, v, names[i])
		}
		out = append(out, a)
	}
	return out, nil
}

// leadReadsRedChecks is the red-checks kind: each line of red checks with its URLs taken off
// (red_names_only) and made fit to quote (ci_data), as the heads pass writes them, in their order.
func leadReadsRedChecks(run leadReadsRunner, lines []string) ([]string, error) {
	return leadReadsLines(run, leadReadsRedChecksKind, lines)
}

// leadReadsCIData is the ci-data kind: each line made fit to quote in a story (ci_data), in their order.
func leadReadsCIData(run leadReadsRunner, lines []string) ([]string, error) {
	return leadReadsLines(run, leadReadsCIDataKind, lines)
}

// leadReadsLines runs kind with the lines on its stdin, one answer a line. A line holding a newline
// would be two to the arm, so it is an error before any start. No lines start no bash.
func leadReadsLines(run leadReadsRunner, kind string, lines []string) ([]string, error) {
	if len(lines) == 0 {
		return nil, nil
	}
	for _, l := range lines {
		if strings.Contains(l, "\n") {
			return nil, fmt.Errorf("_lead-reads %s: a line holds a newline: %q", kind, l)
		}
	}
	vals, err := leadReadsRead(run, strings.NewReader(strings.Join(lines, "\n")+"\n"), kind, kind)
	if err != nil {
		return nil, err
	}
	if err := leadReadsCount(kind, len(vals), len(lines)); err != nil {
		return nil, err
	}
	return vals, nil
}

// leadReadsClearRed is the clear-red kind: clear_red_main for key (`<owner/repo> <base>`) at head, which
// logs main-green and retires the base's unstarted fixes itself when head shows the red fixed. It gives
// clear_red_main's exit, which the heads pass drops; a run that gives none is an error.
func leadReadsClearRed(run leadReadsRunner, key, head, why string) (int, error) {
	vals, err := leadReadsRead(run, nil, leadReadsClearRedKind, leadReadsClearRedKind, key, head, why)
	if err != nil {
		return 0, err
	}
	if err := leadReadsCount(leadReadsClearRedKind, len(vals), 1); err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(vals[0])
	if err != nil {
		return 0, fmt.Errorf("_lead-reads clear-red gave exit %q", vals[0])
	}
	return n, nil
}

// leadReadsClaudeAgents is the claude-agents kind: what `claude agents --json` prints, read within
// seconds (the stuck: lines' read, lead_stuck.go), its lines joined by LF. A read that fails or runs past seconds is an
// error, never an empty listing.
func leadReadsClaudeAgents(run leadReadsRunner, seconds int) (string, error) {
	return leadReadsText(run, leadReadsClaudeKind, strconv.Itoa(seconds))
}

// leadReadsProcessInfo is the process-info kind: what `herdr pane process-info` prints for pane, read
// within seconds (the stuck: lines' test-run read), its lines joined by LF. A read that fails or runs past
// seconds is an error, never an empty answer.
func leadReadsProcessInfo(run leadReadsRunner, pane string, seconds int) (string, error) {
	return leadReadsText(run, leadReadsProcessKind, pane, strconv.Itoa(seconds))
}

// leadReadsText runs kind with args, each of whose records is one line of a command's output, and gives
// the lines joined by LF, as bash's $( ) holds them.
func leadReadsText(run leadReadsRunner, kind string, args ...string) (string, error) {
	vals, err := leadReadsRead(run, nil, kind, append([]string{kind}, args...)...)
	if err != nil {
		return "", err
	}
	return strings.Join(vals, "\n"), nil
}

// leadReadsBuilderModel is the builder-model kind: for each slug, the model of its builder's newest
// agents.tsv line (builder_model), empty when none is on record, in their order. No slugs start no bash.
func leadReadsBuilderModel(run leadReadsRunner, slugs []string) ([]string, error) {
	return leadReadsNamed(run, leadReadsModelKind, nil, slugs)
}

// leadReadsBuildExists is the build-exists kind: for each slug, whether its build is in repoDir, its
// worktree, story/<slug> or origin/story/<slug> (build_exists), in their order. No slugs start no bash.
func leadReadsBuildExists(run leadReadsRunner, repoDir string, slugs []string) ([]bool, error) {
	vals, err := leadReadsNamed(run, leadReadsBuildKind, []string{repoDir}, slugs)
	if err != nil {
		return nil, err
	}
	out := make([]bool, 0, len(vals))
	for _, v := range vals {
		b, err := leadReadsExit(leadReadsBuildKind, v)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// leadReadsUpgrade is the upgrade kind: upgrade_holder's line, `<scope> pid <pid>, log <log>`, for the
// upgrade running in the project, and whether one runs. More than one line is an error.
func leadReadsUpgrade(run leadReadsRunner) (string, bool, error) {
	vals, err := leadReadsRead(run, nil, leadReadsUpgradeKind, leadReadsUpgradeKind)
	if err != nil {
		return "", false, err
	}
	switch len(vals) {
	case 0:
		return "", false, nil
	case 1:
		return vals[0], true, nil
	}
	return "", false, fmt.Errorf("_lead-reads upgrade answered %d lines, not one or none", len(vals))
}

// leadReadsManualSlug is the manual-slug kind: for each agent, the ready story it builds (manual_slug)
// and whether it is a builder (is_builder), in their order, as the Bedrock login exit needs both. No
// agents start no bash.
func leadReadsManualSlug(run leadReadsRunner, agents []string) ([]leadReadsManual, error) {
	vals, err := leadReadsNamed(run, leadReadsManualKind, nil, agents)
	if err != nil {
		return nil, err
	}
	out := make([]leadReadsManual, 0, len(vals))
	for i, v := range vals {
		f := strings.Split(v, "\t")
		if len(f) != leadReadsManualFields || f[0] == "" {
			return nil, fmt.Errorf("_lead-reads manual-slug answered %q for %s, not <slug> <exit>", v, agents[i])
		}
		b, err := leadReadsExit(leadReadsManualKind, f[1])
		if err != nil {
			return nil, err
		}
		m := leadReadsManual{Builder: b}
		if f[0] != leadReadsNone {
			m.Slug = f[0]
		}
		out = append(out, m)
	}
	return out, nil
}

// leadReadsPRHeld is the pr-held kind: for each PR URL, why it waits for the user's merge (pr_held),
// empty for none, in their order. A PR a story that cannot be read lists gets prs_held's fail-closed
// why, which starts with its URL. No URLs start no bash.
func leadReadsPRHeld(run leadReadsRunner, urls []string) ([]string, error) {
	vals, err := leadReadsNamed(run, leadReadsPRHeldKind, nil, urls)
	if err != nil {
		return nil, err
	}
	for i, v := range vals {
		switch v {
		case "":
			return nil, fmt.Errorf("_lead-reads pr-held answered nothing for %s, not a why or %s", urls[i], leadReadsNone)
		case leadReadsNone:
			vals[i] = ""
		}
	}
	return vals, nil
}
