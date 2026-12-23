package leadblock

import (
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// Held's key, the cause whose why differs, and its event.
const (
	keyHeldFor        = "held_for"
	heldClearedCause  = "cleared-on-error"
	heldEvent         = "held"
	heldWhyPaused     = "it paused on its goal"
	heldWhyCleared    = "its goal was cleared on an error"
	heldTextFormat    = "**Held (%[2]s).** The builder stopped because %[3]s, and this build was not counted as an attempt. No agent builds this story until the lead decides, then tells the user what it chose and why:\n\n- Lift the hold: run `swarm.sh reset %[1]s <reason>`, which puts its kind back and leaves `attempts:` as it is, so it is built again. Lifting a hold is not the story's one reset, and a later pause or error holds it again.\n- Or drop it: run `swarm.sh drop %[1]s <reason>`, which takes this story off the board, and commit the change in a board PR."
	heldLineFormat    = "held: %s is kind: lead now (%s), for the lead to lift the hold with reset, or drop"
	heldOutcomeFormat = "ok (%s)"
)

// Held is the hold `close <slug> paused` or `close <slug> cleared-on-error` puts on a story once it
// ends a build: Block with no **You:** step and every PR in prs (gh's list), then held_for: <cause>, so
// no conductor or /swarm-dev:swarm run builds it again, then record's held line `ok (<cause>)`.
// attempts: stays as it was. Lifting the hold with reset is not the story's one reset (main logs it as
// reset:held, which reset_at does not read). It gives the line close prints. A Block or Set error is
// theirs, and nothing after it runs.
func Held(w frontmatter.Writer, slug, cause, prs string, record func(command, target, outcome string)) (string, error) {
	why := heldWhyPaused
	if cause == heldClearedCause {
		why = heldWhyCleared
	}
	if _, err := Block(w, Input{Slug: slug, Text: fmt.Sprintf(heldTextFormat, slug, cause, why), PRs: prs}); err != nil {
		return "", err
	}
	item := w.Board + storiesDir + slug + itemSuffix
	if err := w.Set(item, []frontmatter.Pair{{Key: keyHeldFor, Value: cause}}); err != nil {
		return "", err
	}
	record(heldEvent, slug, fmt.Sprintf(heldOutcomeFormat, cause))
	return fmt.Sprintf(heldLineFormat, slug, cause), nil
}
