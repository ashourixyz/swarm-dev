package leadblock

import (
	"fmt"
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/paneagent"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/reset"
)

// The role Escalate acts for, and the event it logs.
const (
	escalateRole  = "escalate"
	escalateEvent = "escalated"
)

// Escalation is what Escalate reads and writes beside Block's writer: agents.tsv and events.tsv, the
// event append (record_event, which never fails), and where its line goes.
type Escalation struct {
	Writer               frontmatter.Writer
	AgentsLog, EventsLog string
	Record               func(command, target, outcome string)
	Out                  io.Writer
}

// Escalate is escalate_story <slug> <attempt> <prs>, after a counted close of an escalate build (the
// role on the newest agents.tsv line for the slug's agent name): the story is the lead's to decide, by
// Block, with a block naming the lead's choices, its escalated line logged and said on Out. A story
// reset once already (boardstate.ResetAt; a log that cannot be read is no reset, as reset_at's was) is
// offered only drop. The close of any other build changes nothing. An error is Block's, or the kind's
// read.
func Escalate(d Escalation, slug, attempt, prs string) error {
	st := d.Writer.Store
	if paneagent.Role(st, d.AgentsLog, agentnames.Cut(slug, report.AgentNameMax)) != escalateRole {
		return nil
	}
	out, _, err := d.Writer.GetFM(d.Writer.Board+storiesDir+slug+itemSuffix, keyKind)
	if err != nil {
		return err
	}
	from := strings.TrimRight(string(out), "\n")
	if from == "" {
		from = reset.NoKindLine
	}
	when, _ := boardstate.ResetAt(st, d.EventsLog, slug)
	k, err := Block(d.Writer, Input{Slug: slug, Text: escalateText(slug, attempt, from, when), PRs: prs})
	if err != nil {
		return err
	}
	d.Record(escalateEvent, slug, fmt.Sprintf("ok (attempts %s, %d PRs)", attempt, k))
	_, err = fmt.Fprintf(d.Out, "escalated: %s is kind: lead now, for the lead to reset or drop\n", slug)
	return err
}

// escalateText is escalate_story's block text: a reset or a drop, or only the drop once the story was
// reset at when.
func escalateText(slug, attempt, from, when string) string {
	text := "**Escalated.** Attempt " + attempt + ", built on Fable, failed, so no agent builds this story until the lead decides, then tells the user what it chose and why:\n\n"
	drop := "run `swarm.sh drop " + slug + " <reason>`, which takes this story off the board, and commit the change in a board PR."
	if when != "" {
		return text + "- It was reset once already (" + when + "), and `swarm.sh reset` refuses a second, so drop it: " + drop
	}
	put := "puts back `kind: " + from + "`"
	if from == reset.NoKindLine {
		put = "takes the `kind:` line out again (it had none, so it builds as code)"
	}
	return text + "- Re-scope the story, then run `swarm.sh reset " + slug + " <reason>`, which " + put +
		" while it still says `kind: lead` (a kind you set yourself stays), and clears `attempts:`. When the board is in the story's repo, a builder reads the story from the branch it starts from: merge the re-scope as a board PR first, then reset and pull the board in one go. At most one reset per story: after a second failed escalate build, drop it.\n" +
		"- Or drop it: " + drop
}
