package main

// The _story-note entry: what bash's story_note was, the note a merge sends the story's conductor once
// reconcile has run, through internal/conductornote's StoryNote. merge_pr and merge_landed
// (bin/lib/merge.sh) run it.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/conductornote"
)

// storyNoteArgs is how many arguments _story-note takes: <url> <slug> <epic> <why>.
const storyNoteArgs = 4

func init() {
	register("_story-note", entry{needsFrame: true, run: storyNoteCmd})
}

// storyNoteCmd is `_story-note <url> <slug> <epic> <why>`: story <slug>'s PR <url> merged, <epic> its
// epic or - for none. <why> is merge's reason that the stories it made ready are not to be started, or
// are not known, "" for none. It must be given even when empty: a call that lost it would tell the
// conductor to start them. It exits 0 once each note was sent, or a line on stdout says why not
// (conductornote.Note); 1 when the board or the temp folder stopped one; exitUsage for other arguments.
func storyNoteCmd(c *call) int {
	signalsKeepBackground()
	if len(c.args) != storyNoteArgs || slices.Contains(c.args[:storyNoteArgs-1], "") {
		return c.die(exitUsage, "_story-note takes <url> <slug> <epic> <why>, only <why> empty, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		return c.die(exitUsage, "_story-note: "+err.Error())
	}
	defer w.close(false)
	d, err := newStoryNote(c, w)
	if err != nil {
		return c.die(exitUsage, "_story-note: "+err.Error())
	}
	m := conductornote.StoryMerged{URL: c.args[0], Slug: c.args[1], Epic: c.args[2], Why: c.args[3]}
	if err := conductornote.StoryNote(d, m); err != nil {
		return c.die(1, "_story-note: "+err.Error())
	}
	return 0
}

// newStoryNote is StoryNote's Deps for the run c: w's board reads, as it is now, and Note in this
// process. It leaves Conductor, Agent and Say, which ReviewNote alone reads, unset.
func newStoryNote(c *call, w *nextWire) (conductornote.StoryNoteDeps, error) {
	note, err := newConductorNote(c)
	if err != nil {
		return conductornote.StoryNoteDeps{}, err
	}
	// A read's error shows at once, before the note that went on without it.
	warn := func(err error) { w.warn(err); w.flush() }
	return conductornote.StoryNoteDeps{
		Graph: w.graph, Store: note.Store, Tmp: note.Tmp,
		Note: func(r conductornote.StoryNoteRequest) { conductornote.Note(note, conductornote.Request(r)) },
		NoteGroup: func(slug, epic string) string {
			group, err := w.holds().NoteGroup(slug, epic)
			warn(err)
			return group
		},
		OneOffStarted: func(slug string) bool {
			yes, err := w.ready().OneOffStarted(slug)
			warn(err)
			return yes
		},
		AgentKind: func(kind string) bool {
			return kind == "" || slices.Contains(strings.Fields(c.frame.agentKinds), kind)
		},
		RepoDir: w.repoDir,
		Warn:    warn,
	}, nil
}
