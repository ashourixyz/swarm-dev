package boardstate

// story.go holds the reads of one story that next shares with bash: is_escalated, reset_at,
// impossible_block, last_event and costs_tag from bin/lib/board.sh, and story_prs from
// bin/lib/lifecycle.sh. Nothing calls them yet. The bash copies stay for their callers across bin/lib,
// and story_compare_test.go runs each one but story_prs beside its Go until its last bash caller is
// ported. story_prs splits its value with the binary's _pr-words, as StoryPRs does in process.
//
// The events.tsv reads split the file as awk -F'\t' does: one record a line, a last line with no
// newline included, and one field per tab. They compare a slug as a string, where awk compares two
// values that both look like numbers as numbers; no slug is a number.

import (
	"errors"
	"io/fs"
	"path"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The values the reads compare against.
const (
	storyStatusReady   = "ready"
	storyKindLead      = "lead"
	storyEventReset    = "reset"
	storyEventHold     = "hold"
	storyEventClosed   = "pane-closed"
	storyResetOK       = "ok"
	storyHoldReleased  = "released"
	storyHoldLeadOpen  = "lead ("
	storyHoldLeadClose = ")"
	storyImpossible    = "**Impossible.**"
	storyItemSuffix    = ".md"
	// storyEscalatedDir is escalated_file's folder under PROJECT_DIR.
	storyEscalatedDir = "/.swarm/escalated/"
	// CostsMoneyTag is costs_tag's tag for an item a PR of which waits for the user's merge.
	CostsMoneyTag = " (costs money)"
)

// The events.tsv columns the reads use, counted from 0: awk's $1, $2 and $3.
const (
	storyColTime    = 0
	storyColCommand = 1
	storyColTarget  = 2
)

// IsEscalated is `is_escalated <story-file>`: the story is ready, its kind is lead and it has an
// escalated_from: (lead_block handed it on), each read as fm and get_fm read it, state file first.
// It reads in bash's order and stops at the first that fails. A read that fails is one bash reads as
// no value, so the answer is false, and the error comes back beside it.
func IsEscalated(r frontmatter.Reader, item string) (bool, error) {
	status, err := storyValue(r.FM(item, "status"))
	if err != nil || status != storyStatusReady {
		return false, err
	}
	kind, err := storyValue(r.FM(item, "kind"))
	if err != nil || kind != storyKindLead {
		return false, err
	}
	from, err := storyValue(r.GetFM(item, "escalated_from"))
	return err == nil && from != "", err
}

// ResetAt is `reset_at <slug>` over the events log at eventsLog: the time of the first reset row for
// slug whose outcome (eventsoutcome's rule, the tail cut off) starts with ok, or "" for none. A log
// that is not there is none. Bash reads any failed read as none too; here a read that fails for any
// other reason also returns its error.
func ResetAt(s iface.Store, eventsLog, slug string) (string, error) {
	rows, err := storyRows(s, eventsLog)
	for _, row := range rows {
		if storyCol(row, storyColCommand) == storyEventReset && storyCol(row, storyColTarget) == slug &&
			strings.HasPrefix(eventsoutcome.Outcome(row), storyResetOK) {
			return storyCol(row, storyColTime), err
		}
	}
	return "", err
}

// LastEvent is `last_event <slug>` over the events log at eventsLog: the command and outcome of the
// last row for slug, joined by a tab, or "" for none. It passes over a pane-closed row, and a hold row
// whose outcome is released or `lead (<why>)`, a hold that is over. The outcome is eventsoutcome's,
// and "" for a row of four columns or fewer. A log that is not there gives "", as for ResetAt.
func LastEvent(s iface.Store, eventsLog, slug string) (string, error) {
	rows, err := storyRows(s, eventsLog)
	last := ""
	for _, row := range rows {
		cmd, outcome := storyCol(row, storyColCommand), eventsoutcome.Outcome(row)
		if storyCol(row, storyColTarget) != slug || cmd == storyEventClosed || (cmd == storyEventHold && storyHoldOver(outcome)) {
			continue
		}
		last = cmd + "\t" + outcome
	}
	return last, err
}

// storyHoldOver is last_event's test of a hold row's outcome: released, or a match of
// /^lead \(.*\)$/.
func storyHoldOver(outcome string) bool {
	return outcome == storyHoldReleased ||
		(strings.HasPrefix(outcome, storyHoldLeadOpen) && strings.HasSuffix(outcome, storyHoldLeadClose))
}

// ImpossibleBlock is `impossible_block <story-file>`: a line of the story's lead block
// (escalated_file: PROJECT_DIR/.swarm/escalated/<slug>, the slug being the file's name without .md)
// starts with **Impossible.**, as impossible_story writes it. A block that is not there is false; one
// that cannot be read is false too, as grep's is, with the error beside it.
func ImpossibleBlock(s iface.Store, projectDir, item string) (bool, error) {
	data, err := s.ReadFile(projectDir + storyEscalatedDir + storySlug(item))
	if err != nil {
		return false, storyMissingOK(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, storyImpossible) {
			return true, nil
		}
	}
	return false, nil
}

// StoryPRs is `story_prs <story-file>`: its prs: value as fm reads it, split by pr_words
// (frontmatter.PRWords), so a YAML list and a plain list give the same URLs, and `[]` gives none. A
// read that fails gives none, as in bash, with the error beside it.
func StoryPRs(r frontmatter.Reader, item string) ([]string, error) {
	v, err := storyValue(r.FM(item, "prs"))
	return frontmatter.PRWords(v), err
}

// PRsHeld is `prs_held - <url>...`, which CostsTag takes from its caller: for each URL, one line, why
// that PR waits for the user's merge, or "" when it does not. A line it does not give, an error among
// them, counts as a PR that waits.
type PRsHeld func(urls []string) ([]string, error)

// CostsTag is `costs_tag <item-file>`: CostsMoneyTag when held gives a line that is not empty, or no
// line, for a PR of the item's, and "" when it gives "" for each or the item lists none. The PRs are
// the words of fm's prs: value split at spaces, tabs and newlines, as bash's for loop splits them:
// a YAML list's brackets, quotes and commas stay on its words, and prs_held's own canon drops them. A
// prs: read that fails gives no PRs, as in bash; its error, or held's, comes back beside the tag.
func CostsTag(r frontmatter.Reader, item string, held PRsHeld) (string, error) {
	v, err := storyValue(r.FM(item, "prs"))
	urls := strings.FieldsFunc(v, func(c rune) bool { return c == ' ' || c == '\t' || c == '\n' })
	if len(urls) == 0 {
		return "", err
	}
	lines, heldErr := held(urls)
	err = errors.Join(err, heldErr)
	for i := range urls {
		if i >= len(lines) || lines[i] != "" {
			return CostsMoneyTag, err
		}
	}
	return "", err
}

// storyValue is a front-matter read as $( ) hands it to bash: its output with every trailing
// newline cut.
func storyValue(out []byte, _ bool, err error) (string, error) {
	return strings.TrimRight(string(out), "\n"), err
}

// storySlug is `basename <item> .md`: the file's name, its folder and trailing slashes cut, without
// .md unless .md is the whole name.
func storySlug(item string) string {
	name := path.Base(item)
	if name != storyItemSuffix {
		name = strings.TrimSuffix(name, storyItemSuffix)
	}
	return name
}

// storyRows is the events log at p as awk -F'\t' reads it: one row a line, a last line with no newline
// included, each split at every tab. A log that is not there has no rows and no error.
func storyRows(s iface.Store, p string) ([][]string, error) {
	data, err := s.ReadFile(p)
	if err != nil || len(data) == 0 {
		return nil, storyMissingOK(err)
	}
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows, nil
}

// storyCol is awk's $(i+1): the row's column i, or "" past its end.
func storyCol(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

// storyMissingOK is err, or nil when err says the file is not there.
func storyMissingOK(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
