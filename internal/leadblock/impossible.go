package leadblock

import (
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// impossibleHead opens the impossible block's text, and impossibleChoices and impossibleDropOnly are its
// choices before and after the story's one reset: each %[1]s is the slug, and impossibleDropOnly's
// %[2]s the reset's time.
const (
	impossibleHead     = "**Impossible.** The builder replied `IMPOSSIBLE:`, and this build was not counted as an attempt. No agent builds this story until the lead decides, then tells the user what it chose and why:\n\n"
	impossibleChoices  = "- Re-scope its **Done when** (the judge called it impossible from the builder's session), then run `swarm.sh reset %[1]s <reason>`, which puts its kind back so it is built again. When the board is in the story's repo, a builder reads the story from the branch it starts from: merge the re-scope as a board PR first, then reset and pull the board in one go.\n- Or drop it: run `swarm.sh drop %[1]s <reason>`, which takes this story off the board, and commit the change in a board PR."
	impossibleDropOnly = "- It was reset once already (%[2]s), and `swarm.sh reset` refuses a second, so drop it: run `swarm.sh drop %[1]s <reason>`, and put a re-scoped **Done when** in a new story if it is still wanted."
	// impossibleNone is the block's none line when the close listed no PRs, %[1]s the slug.
	impossibleNone = "swarm.sh did not list the PRs on story/%[1]s, so look at them before you reset it: `gh pr list --head story/%[1]s --state all` in its repo."
	// impossibleDone is the line Impossible gives once the block is written, %s the slug.
	impossibleDone = "impossible: %s is kind: lead now, for the lead to re-scope or drop"
)

// ImpossibleInput is impossible_story's arguments: the story's slug, gh's PR list as JSON, and whether
// the close listed the PRs (its <listed> was 1).
type ImpossibleInput struct {
	Slug, PRs string
	Listed    bool
}

// Impossible is impossible_story <slug> <prs> <listed>: after `close <slug> impossible`, the builder
// replied IMPOSSIBLE:, so, like a failed Fable build, the story is the lead's to decide. It writes a Block
// with no **You:** step naming the lead's choices: re-scope and reset, or drop, or only the drop once the
// story was reset (boardstate.ResetAt over eventsLog, a log it cannot read being no reset, as reset_at
// reads it). Unless in.Listed, the block's none line says the close listed no PRs. attempts: stays as it
// was. It gives the line impossible_story printed, and Block's error.
func Impossible(w frontmatter.Writer, eventsLog string, in ImpossibleInput) (string, error) {
	when, _ := boardstate.ResetAt(w.Store, eventsLog, in.Slug)
	choice := fmt.Sprintf(impossibleChoices, in.Slug)
	if when != "" {
		choice = fmt.Sprintf(impossibleDropOnly, in.Slug, when)
	}
	b := Input{Slug: in.Slug, Text: impossibleHead + choice, PRs: in.PRs}
	if !in.Listed {
		b.None = fmt.Sprintf(impossibleNone, in.Slug)
	}
	if _, err := Block(w, b); err != nil {
		return "", err
	}
	return fmt.Sprintf(impossibleDone, in.Slug), nil
}
