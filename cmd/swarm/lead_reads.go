package main

// The reads the lead's PR, agent and plan lines make of rules another file holds, each run in this process:
// the entry bash's function of that name ran, called over the caller's own call (leadReadsSub), or the
// herdr adapter's bounded read. The rule for each is one: a read that fails, or runs past its bound, is an
// error that names it, never an empty answer. A rule that reads nothing, or that cannot fail
// (next.DroppedLinesWhat, panes.LabelRecord, fixmain.CIData), is called where it is needed.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// leadReadsRunner starts one bash arm with args and stdin as its stdin, its stdout to stdout, and returns
// its exit code. No read here takes one: lead_starts.go's sleep-exit start is what still does.
type leadReadsRunner func(stdin io.Reader, stdout io.Writer, args ...string) int

// leadReadsManual is leadReadsManualSlug's answer: the ready story whose builder the agent is (bash's
// manual_slug), empty for none, and whether the agent is a builder at all (is_builder).
type leadReadsManual struct {
	Slug    string
	Builder bool
}

// leadReadsSub is c for one read's entry: args its own, no stdin, its stdout to stdout, and no die or
// fields file, which are the caller's own, so a read that fails records no outcome for the run.
func leadReadsSub(c *call, stdout io.Writer, args ...string) *call {
	sub := *c
	sub.args, sub.stdin, sub.stdout = args, nil, stdout
	sub.frame.dieFile, sub.frame.fieldsFile = "", ""
	return &sub
}

// leadReadsHolds is protected_holds as $( ) takes it: `<PR URL> <what>` a line for each PR swarm.sh merge
// holds for the user. A state file it cannot read is an error, why on stderr.
func leadReadsHolds(c *call) (string, error) {
	var out bytes.Buffer
	if code := nextReadsRowsHolds(leadReadsSub(c, &out)); code != 0 {
		return "", fmt.Errorf("protected_holds exited %d", code)
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

// leadReadsReviewPass is review_pass <slug> <head>: whether the story's review is a pass on head. A
// findings file it cannot read is no pass, as in every other reader of it.
func leadReadsReviewPass(c *call, slug, head string) bool {
	return reviewPassCmd(leadReadsSub(c, io.Discard, slug, head)) == reviewPassYes
}

// leadReadsConductor is story_conductor for each slug, in their order: the conductor its review agent
// tells. The first read that fails is an error naming its slug, and no slug after it is read. The backlog
// conductor's name is worked out here for an entry binary_run hands none (BINARY_BACKLOG_ENTRIES).
func leadReadsConductor(c *call, slugs []string) ([]string, error) {
	var out bytes.Buffer
	sub := leadReadsSub(c, &out)
	if !sub.frame.backlogSet {
		sub.frame.backlog, sub.frame.backlogSet = drive.BacklogConductor(sub.frame.project), true
	}
	names := make([]string, 0, len(slugs))
	for _, s := range slugs {
		out.Reset()
		sub.args = []string{s}
		if code := storyConductorCmd(sub); code != 0 {
			return nil, fmt.Errorf("story_conductor %s exited %d", s, code)
		}
		names = append(names, strings.TrimRight(out.String(), "\n"))
	}
	return names, nil
}

// leadReadsBuilderModel is builder_model <slug>: the model of the builder's newest agents.tsv line, empty
// when none is on record.
func leadReadsBuilderModel(c *call, slug string) (string, error) {
	var out bytes.Buffer
	if code := builderModelCmd(leadReadsSub(c, &out, slug)); code != 0 {
		return "", fmt.Errorf("builder_model %s exited %d", slug, code)
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

// leadReadsManualSlug is manual_slug <agent> with is_builder: for a builder, the one full name this
// project's records hold for its cut agent name (cut_record, none when two share it), when that is a story
// on the board whose status is ready. Records or a status that cannot be read are an error.
func leadReadsManualSlug(c *call, agent string) (leadReadsManual, error) {
	if isBuilder(leadReadsSub(c, io.Discard, agent)) != 0 {
		return leadReadsManual{}, nil
	}
	m := leadReadsManual{Builder: true}
	rec, err := closeCutRecords(c)
	if err != nil {
		return m, fmt.Errorf("manual_slug %s: %w", agent, err)
	}
	slug := report.CutRecords(closeagent.Names(rec))[agent]
	story := c.frame.board + "/" + nextStories + "/" + slug + nextItemExt
	if slug == "" || !c.store.IsFile(story) {
		return m, nil
	}
	status, _, err := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}.FM(story, leadLinesStatusKey)
	if err != nil {
		return m, fmt.Errorf("manual_slug %s: %w", agent, err)
	}
	if nextTrim(status) == leadQueueReady {
		m.Slug = slug
	}
	return m, nil
}

// leadReadsClearRed is clear_red_main for key (`<owner/repo> <base>`) at head, its output dropped, as the
// heads pass dropped it: it logs main-green and retires the base's unstarted fixes when head shows the red
// fixed. It arms no signal catch, unlike the _clear-red-main entry, whose catch leaves TERM, HUP and INT
// ignored once one has come: wait --lead runs this in its own process, reads its signals itself and must
// still end on a later one. Each CI read has its own bound. An empty why is refused, as that entry
// refuses one.
func leadReadsClearRed(c *call, key, head, why string) error {
	if why == "" {
		return errors.New("clear_red_main takes a why that is not empty")
	}
	sub := leadReadsSub(c, io.Discard)
	sub.stderr = io.Discard
	f, err := newFixMain(sub, context.Background(), strings.Join([]string{fixMainClearName, key, head, why}, " "))
	if err != nil {
		return fmt.Errorf("clear_red_main %s: %w", key, err)
	}
	return f.ClearRed(key, head, why)
}

// leadReadsClaudeAgents is what `claude agents --json` prints, read within bound (the stuck: lines' read,
// lead_stuck.go).
func leadReadsClaudeAgents(c *call, bound time.Duration) (string, error) {
	return leadReadsText("claude agents --json", leadReadsHerdr(c).ClaudeAgentsWithin(bound))
}

// leadReadsProcessInfo is what `herdr pane process-info` prints for pane, read within bound (the stuck:
// lines' test-run read). An empty pane is refused before any start.
func leadReadsProcessInfo(c *call, pane string, bound time.Duration) (string, error) {
	if pane == "" {
		return "", errors.New("herdr pane process-info takes a pane, and was given none")
	}
	return leadReadsText("herdr pane process-info --pane "+pane, leadReadsHerdr(c).ProcessInfo(pane, bound))
}

// leadReadsHerdr is the runner of those two: under the call's own context, in a process group of its own
// that the bound's end, or the context's, kills whole, as bash's within killed one.
func leadReadsHerdr(c *call) herdr.Runner { return herdr.Runner{Ctx: c.ctx, Group: true} }

// leadReadsText is r's stdout as $( ) takes it, or for a call that failed or was cut an error naming what.
func leadReadsText(what string, r iface.HerdrCall) (string, error) {
	if r.Err != nil {
		return "", fmt.Errorf("%s: %w", what, r.Err)
	}
	return strings.TrimRight(r.Stdout, "\n"), nil
}
