// Package reset is bin/lib/board.sh's reset_story, which the binary's reset entry runs: the lead puts a
// story it re-scoped back in the build queue, or lifts a hold on one.
package reset

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// NoKindLine is bin/lib/lifecycle.sh's NO_KIND_LINE: escalated_from:'s value for a story that had no
// kind: line (built as code), so Reset takes the line out again. internal/leadblock's Block writes it,
// and escalate_story still reads it in bash; keep the two in step.
const NoKindLine = "code (default)"

// The story's keys Reset reads and writes, and the kind it puts back from.
const (
	keyAttempts      = "attempts"
	keyKind          = "kind"
	keyEscalatedFrom = "escalated_from"
	keyHeldFor       = "held_for"
	kindLead         = "lead"
	storiesDir       = "/stories/"
	itemSuffix       = ".md"
	// noKindShown is the output's kind for a story with no kind: line.
	noKindShown = "none, so code"
	// reasonSpace is bash's [[:space:]] in the C locale, which reset_story strips from <reason>.
	reasonSpace = " \t\n\v\f\r"
)

// slugRE is reset_story's check of <slug>.
var slugRE = regexp.MustCompile(`^[a-z0-9-]+$`)

// Deps is what Reset reads and writes through: Writer's Reader reads the story's front matter (its
// state file first), and Writer's Set writes its state file under the item's lock. EventsLog is the
// project's events.tsv, where boardstate.ResetAt finds an earlier reset.
type Deps struct {
	Writer    frontmatter.Writer
	EventsLog string
}

// Reset is reset_story <slug> <reason>. It refuses a missing <slug> or <reason>, a bad slug, no story
// file, a story with neither attempts: nor escalated_from:, and a second reset of a story not held
// (boardstate.ResetAt): a story is reset at most once. Then, while the story says kind: lead, it puts
// kind back from escalated_from: (no kind: line for NoKindLine), and clears escalated_from: and
// held_for:, and attempts: unless the story was held (held_for:), each in its own Set in set_fm's
// order, so the state file's lines keep their order. It removes the story's escalated block. It gives
// the line that says what it did. Each error is bash's die text, without "swarm: ".
func Reset(d Deps, slug, reason string) (string, error) {
	if slug == "" {
		return "", errors.New("reset: <slug> is missing: swarm.sh reset <slug> <reason>")
	}
	if strings.Trim(reason, reasonSpace) == "" {
		return "", fmt.Errorf("reset: <reason> is missing: swarm.sh reset %s <reason>", slug)
	}
	if !slugRE.MatchString(slug) {
		return "", fmt.Errorf("reset: bad slug '%s'", slug)
	}
	r := d.Writer.Reader
	f := r.Board + storiesDir + slug + itemSuffix
	if !r.Store.IsFile(f) {
		return "", fmt.Errorf("reset: no story %s", f)
	}
	v := values{r: r, item: f}
	from, attempts, held := v.get(keyEscalatedFrom), v.get(keyAttempts), v.get(keyHeldFor)
	if v.err != nil {
		return "", v.err
	}
	if from+attempts == "" {
		return "", fmt.Errorf("reset: %s has neither attempts: nor escalated_from:, so there is nothing to reset", slug)
	}
	when, err := boardstate.ResetAt(r.Store, d.EventsLog, slug)
	if err != nil {
		return "", err
	}
	if held == "" && when != "" {
		return "", fmt.Errorf("reset: %s was reset already, at %s (events.tsv); a story is reset at most once, so drop it: swarm.sh drop %s <reason>", slug, when, slug)
	}
	if err := write(d.Writer, f, from, held); err != nil {
		return "", err
	}
	if err := r.Store.Remove(r.EscalatedFile(slug)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	kind := v.get(keyKind)
	if v.err != nil {
		return "", v.err
	}
	if kind == "" {
		kind = noKindShown
	}
	if held != "" {
		return fmt.Sprintf("reset: %s (kind: %s; the %s hold is lifted, attempts: as it was)", slug, kind, held), nil
	}
	return fmt.Sprintf("reset: %s (kind: %s; no attempts:)", slug, kind), nil
}

// write is reset_story's four set_fm calls, in their order: kind put back from from while the story
// says kind: lead, then escalated_from: and held_for: cleared, then attempts: unless held.
func write(w frontmatter.Writer, f, from, held string) error {
	if from != "" {
		v := values{r: w.Reader, item: f}
		kind := v.get(keyKind)
		if v.err != nil {
			return v.err
		}
		if kind == kindLead {
			put := from
			if from == NoKindLine {
				put = ""
			}
			if err := set(w, f, keyKind, put); err != nil {
				return err
			}
		}
	}
	if err := set(w, f, keyEscalatedFrom, ""); err != nil {
		return err
	}
	if err := set(w, f, keyHeldFor, ""); err != nil {
		return err
	}
	if held != "" {
		return nil
	}
	return set(w, f, keyAttempts, "")
}

// set is one set_fm: key given value, an empty one clearing it.
func set(w frontmatter.Writer, f, key, value string) error {
	return w.Set(f, []frontmatter.Pair{{Key: key, Value: value}})
}

// values reads the item's keys as get_fm does, keeping the first error, after which each read gives "".
type values struct {
	r    frontmatter.Reader
	item string
	err  error
}

// get is `$(get_fm <item> <key>)`: the value with its trailing newlines cut.
func (v *values) get(key string) string {
	if v.err != nil {
		return ""
	}
	out, _, err := v.r.GetFM(v.item, key)
	v.err = err
	return strings.TrimRight(string(out), "\n")
}
