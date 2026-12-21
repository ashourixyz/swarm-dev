package conductornote

// story.go is the notes merge and review send about one story: bash's story_note (bin/lib/merge.sh),
// after its PR has merged and reconcile has run, and review_note (bin/lib/board.sh), once it is in
// review. The _story-note entry (cmd/swarm/story_note.go) runs StoryNote, and the review entry
// (cmd/swarm/review.go) ReviewNote.
// Each writes the note to a temp file, hands it to Note's port of conductor_note and removes the file.
//
// A read bash prints an error for and takes as no value goes to StoryNoteDeps.Warn, and the rule goes on
// without it. One it makes with 2>/dev/null is dropped.

import (
	"fmt"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	storyNoEpic  = "-"          // the epic column for a story with no epic, the backlog's
	storyTemp    = "swarm-note" // the note is <Tmp>/swarm-note.<random>
	storySuffix  = ".md"
	storyEpic    = "epic"
	storyStatus  = "status"
	storyActive  = "active"
	storyBlocked = "blocked"
	storyReview  = "review"
)

// StoryNoteDeps is what StoryNote and ReviewNote read and do. Graph reads the board's front matter and
// folders.
type StoryNoteDeps struct {
	Graph graph.Graph
	Store iface.StampStore
	// Tmp is ${TMPDIR:-/tmp}.
	Tmp string
	// Note is conductor_note. It never fails: what goes wrong is a line it prints.
	Note func(StoryNoteRequest)
	// NoteGroup is note_group: the group a note about the story goes to, which for a fix-main story is
	// its owner's when one is known.
	NoteGroup func(slug, epic string) string
	// OneOffStarted is one_off_started: whether the story's build has begun.
	OneOffStarted func(slug string) bool
	// AgentKind is agent_kind: whether an agent builds stories of kind.
	AgentKind func(kind string) bool
	// RepoDir is repo_dir: where the repo called name is, "" being the project.
	RepoDir func(name string) (string, error)
	// Conductor is group_conductor: the name of a group's conductor.
	Conductor func(group string) string
	// Agent is SWARM_AGENT: the agent that runs this command, or "".
	Agent string
	// Say prints one line on stdout.
	Say func(line string)
	// Warn takes the error of a read that the rule went on without.
	Warn func(err error)
}

// StoryNoteRequest is one call of conductor_note. Its fields are, name for name, the Request of
// conductor_note's port, so Request(r) converts one.
type StoryNoteRequest struct {
	Group  string // an epic, or - for the backlog's
	File   string // the note
	Ready  string // the stories it says are ready, "" for none
	Finish bool   // NOTE_FINISH: end it with the finish: line once the group has no agent work left
	What   string // NOTE_WHAT: what a warning says the conductor was not told
}

// StoryMerged is story_note's arguments: story Slug's PR URL merged. Epic is the story's, or - for none.
// Why is merge's reason the stories it made ready are not to be started, or are not known, or "".
type StoryMerged struct{ URL, Slug, Epic, Why string }

// StoryNote is `story_note <url> <slug> <epic> [why]`: one note to the conductor of the epic, that the PR
// merged and which of its stories that made ready (storyFreed). With Why, or with the story still in
// review, the note says that in their place. Only with neither, and with every depends_on read, does it
// ask for the finish: line: otherwise a later note decides whether the epic is done. A fix-main
// story has no epic, so the conductor that started it (NoteGroup) gets a second note, with no ready list.
// The error, for a board or temp file it could not read or write, means that a note was not sent.
func StoryNote(d StoryNoteDeps, m StoryMerged) error {
	if m.Why == "" && storyQuietFM(d, d.Graph.Reader.Board+"/stories/"+m.Slug+storySuffix, storyStatus) == storyReview {
		m.Why = "reconcile has not finished " + m.Slug + " yet (it is still in review), so which stories it made ready is not known until swarm.sh reconcile finishes it"
	}
	why := ""
	if m.Why != "" {
		why = ", but " + strings.TrimSuffix(m.Why, ".")
	}
	text, f := why+".", storyFree{}
	if m.Why == "" {
		var err error
		if f, err = storyFreed(d, m); err != nil {
			return err
		}
		text = storyReadyText(m.Epic, f)
	}
	ready := append([]string{}, f.start...)
	for _, s := range f.held {
		ready = append(ready, s+" (held)")
	}
	finish := m.Why == "" && !f.unread
	err := storySend(d, "The PR "+m.URL+" of story "+m.Slug+" just merged"+text,
		StoryNoteRequest{Group: m.Epic, Ready: strings.Join(ready, " "), Finish: finish})
	if err != nil {
		return err
	}
	owner := d.NoteGroup(m.Slug, m.Epic)
	if owner == m.Epic {
		return nil
	}
	return storySend(d, "The PR "+m.URL+" of story "+m.Slug+", the fix-main story you started, just merged"+why+".",
		StoryNoteRequest{Group: owner, Finish: finish, What: "that " + m.Slug + " merged"})
}

// ReviewNote is `review_note <slug> <epic> <pr-urls>`: one note to the conductor of epic (the backlog's
// when it is empty; a fix-main story's owner, NoteGroup) that the story is in review and its PRs, joined
// by spaces, wait to be merged. The epic's conductor gets none when it ran the review itself, as it knows
// and a note would cost it a turn. A note that cannot be written is a warning: it never fails the review.
func ReviewNote(d StoryNoteDeps, slug, epic, prs string) {
	group := epic
	if group == "" {
		group = storyNoEpic
	}
	if d.Agent == d.Conductor(group) {
		return
	}
	wait := "its PR " + prs + " now waits"
	if strings.Contains(prs, " ") {
		wait = "its PRs " + prs + " now wait"
	}
	err := storySend(d, "Story "+slug+" is in review: "+wait+" to be merged.",
		StoryNoteRequest{Group: d.NoteGroup(slug, epic), Finish: true, What: "that " + slug + " is in review"})
	if err != nil {
		d.Say("warning: could not write a note, so no conductor was told that " + slug + " is in review")
	}
}

// storySend writes text and a newline to a temp file, sends it as r and removes it.
func storySend(d StoryNoteDeps, text string, r StoryNoteRequest) error {
	file, err := d.Store.CreateTemp(d.Tmp+"/"+storyTemp, []byte(text+"\n"))
	if err != nil {
		return fmt.Errorf("cannot write the note: %w", err)
	}
	r.File = file
	d.Note(r)
	_ = d.Store.Remove(file) // as rm -f: a note left in the temp folder fails nothing
	return nil
}

// storyFree is what a story's merge made ready: the stories to start, and the child reviews that were
// held on it. unread says the blocked stories' depends_on could not be read, so neither is known.
type storyFree struct {
	start, held []string
	unread      bool
}

// storyReadyText is what the note says after "just merged" when the merge has no why.
func storyReadyText(epic string, f storyFree) string {
	of := "of epic " + epic
	if epic == storyNoEpic {
		of = "with no epic"
	}
	var text string
	switch {
	case f.unread:
		text = ", but the depends_on of the blocked stories " + of + " could not be read, so the stories it made ready are not listed here."
	case len(f.start) > 0:
		text = ", and these stories " + of + " are ready now: " + strings.Join(f.start, " ") + ". Start them now, within your builder limits, rather than on your next pass."
	default:
		text = "; it made no story " + of + " ready to start."
	}
	if len(f.held) > 0 {
		text += " These held child reviews waited on it: " + strings.Join(f.held, " ") + ". Unblock readies each as held: merge its base in and review it again, and never run swarm.sh story for it."
	}
	return text
}

// storyFreed is which blocked stories of m.Epic the merge of m.Slug made ready: each whose depends_on
// names it, with no open slug left there nor in its epic's depends_on, which the conductor's unblock
// readies. One whose epic's depends_on cannot be read is left out. To start are those unblock --startable
// would print: of a kind an agent builds, in an active epic or none, their build not started. One
// unblock readies as held (a held_by:, and its build's worktree still there) is never to start.
// The error is a story whose epic: cannot be read, which ends story_note before it sends anything.
func storyFreed(d StoryNoteDeps, m StoryMerged) (storyFree, error) {
	var f storyFree
	blocked, err := storyBlockedOf(d, m.Epic)
	if err != nil {
		return f, err
	}
	deps := make([]string, len(blocked))
	for i, file := range blocked {
		if deps[i], err = graph.StoryDeps(d.Graph.Reader, file); err != nil {
			d.Warn(err)
			return storyFree{unread: true}, nil
		}
	}
	live := m.Epic == storyNoEpic ||
		storyQuietFM(d, d.Graph.Reader.Board+"/epics/"+m.Epic+storySuffix, storyStatus) == storyActive
	for i, file := range blocked {
		if !strings.Contains(" "+deps[i]+" ", " "+m.Slug+" ") || !storyDepsDone(d, file, deps[i]) {
			continue
		}
		slug := storySlug(file)
		switch {
		case storyHeld(d, file, slug):
			f.held = append(f.held, slug)
		case live && d.AgentKind(storyFM(d, file, "kind")) && !d.OneOffStarted(slug):
			f.start = append(f.start, slug)
		}
	}
	return f, nil
}

// storyBlockedOf is the files of the blocked stories of epic, - for those with none, in board order.
func storyBlockedOf(d StoryNoteDeps, epic string) ([]string, error) {
	r := d.Graph.Reader
	files, err := graph.BoardFiles(r.Store, r.Board, "stories")
	storyWarn(d, err)
	var blocked []string
	for _, file := range files {
		v, _, err := r.FM(file, storyEpic)
		if err != nil {
			return nil, fmt.Errorf("cannot read %s: %w", file, err)
		}
		e := strings.TrimRight(string(v), "\n")
		if e == "" {
			e = storyNoEpic
		}
		if e == epic && storyFM(d, file, storyStatus) == storyBlocked {
			blocked = append(blocked, file)
		}
	}
	return blocked, nil
}

// storyDepsDone says whether nothing in deps, the story's own depends_on, nor in its epic's is open.
// An epic's that cannot be read may name something open, so it is not done.
func storyDepsDone(d StoryNoteDeps, file, deps string) bool {
	edeps, err := d.Graph.EpicDeps(file)
	if err != nil {
		d.Warn(err)
		return false
	}
	open, err := d.Graph.OpenDeps(deps + " " + edeps)
	storyWarn(d, err)
	return open == ""
}

// storyHeld says whether unblock readies the story as held: it has a held_by:, and its worktree is there.
func storyHeld(d StoryNoteDeps, file, slug string) bool {
	by, _, err := d.Graph.Reader.GetFM(file, "held_by")
	storyWarn(d, err)
	if strings.TrimRight(string(by), "\n") == "" {
		return false
	}
	src, err := d.RepoDir(storyFM(d, file, "repo"))
	if err != nil {
		return false
	}
	info, err := d.Store.Stat(boardstate.WorktreeFor(src, slug))
	return err == nil && info.IsDir()
}

// storyFM is `$(fm <file> <key>)`, a read that fails being no value.
func storyFM(d StoryNoteDeps, file, key string) string {
	v, _, err := d.Graph.Reader.FM(file, key)
	storyWarn(d, err)
	return strings.TrimRight(string(v), "\n")
}

// storyQuietFM is `$(fm <file> <key> 2>/dev/null)`.
func storyQuietFM(d StoryNoteDeps, file, key string) string {
	v, _, _ := d.Graph.Reader.FM(file, key)
	return strings.TrimRight(string(v), "\n")
}

func storyWarn(d StoryNoteDeps, err error) {
	if err != nil {
		d.Warn(err)
	}
}

// storySlug is `basename <file> .md`.
func storySlug(file string) string {
	return strings.TrimSuffix(file[strings.LastIndexByte(file, '/')+1:], storySuffix)
}
