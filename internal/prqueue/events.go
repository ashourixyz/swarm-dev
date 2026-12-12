package prqueue

// The lead's merges file, rule for rule from bin/lib/lifecycle.sh's lead_events and lead_merged:
// the build starts and merges events.tsv gained since the last poll, folded into the merges file
// (Events), and which of a list of stories counts as merged by that file (Merged). Nothing runs
// them yet: bash's own copies stand until the lead's queue moves to Go.

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// Events' codes, as lead_events returns them.
const (
	EventsMerge  = 0 // the new lines hold a merge line, of any outcome
	EventsNone   = 1 // no merge line, no log, a log that could not be read, or one replaced mid-read
	EventsFailed = 2 // the merges file or the offset file could not be written
)

const (
	// eventsTimeCol, eventsKindCol and eventsTargetCol are events.tsv's columns Events reads: the
	// line's time, its kind and what it names (a slug, an agent, a PR URL).
	eventsTimeCol   = 0
	eventsKindCol   = 1
	eventsTargetCol = 2
	// eventsMinCols is the fewest columns a line needs to be read: through the outcome's.
	eventsMinCols = 5
	// The kinds Events folds: a merge line, and the build starts build_started reads.
	eventsMergeKind    = "merge"
	eventsStoryKind    = "story"
	eventsEscalateKind = "escalate"
	eventsAgentKind    = "agent"
	// The outcomes: a merge that landed, here or elsewhere, and the start of every ok outcome.
	eventsOK        = "ok"
	eventsElsewhere = "merged elsewhere"
	// The merges file's tags: a story's build start, an agent's build start and a merge. A heads pass
	// adds G lines (headsGTag), which Merged reads as a merge too.
	eventsStartTag = "S"
	eventsAgentTag = "A"
	eventsMergeTag = "M"
	// eventsTmpSuffix names the temp file the offset file is written through.
	eventsTmpSuffix = ".tmp"
	// The board's story files: <board>/stories/<slug>.md.
	eventsStoriesDir = "/stories/"
	eventsStoryExt   = ".md"
)

// errEventsNotFile is a merges file that is not a regular file, which perl's >> open fails.
var errEventsNotFile = errors.New("prqueue: the merges file is not a regular file")

// eventsAt is the offset file's first line: "<byte offset> <inode>", as perl's /^(\d+) (\d+)$/
// reads it, a newline after it allowed.
var eventsAt = regexp.MustCompile(`^([0-9]+) ([0-9]+)$`)

// EventsDeps is what Events reads and writes.
type EventsDeps struct {
	Store iface.Store
	// Log is events.tsv (EVENTS_LOG), At the offset file (LEAD_EVENTS_AT) and Merges the merges file
	// (LEAD_MERGES).
	Log, At, Merges string
}

// Events is lead_events: it folds the whole lines the log gained since the offset the offset file
// keeps into the merges file, and gives EventsMerge when one of them is a merge line. The offset file
// is "<offset> <inode>"; a log smaller than the offset, or of another inode, is folded again from its
// start and the merges file written afresh, else the merges file is added to. A line still being
// written (no newline yet) is left for the next call. In the log's order, an ok story or escalate line
// gives `S <time> <slug>`, an ok agent line `A <time> <agent>`, and a merge line that ends ok or merged
// elsewhere `M <time> <target>` (eventsoutcome cuts the outcome's tail first). The offset file is then
// written through a temp file beside it.
//
// perl reads the log through one open handle; a store reads by path, so Events takes the inode before
// and after its read: when the two differ the log was replaced mid-read, and Events folds nothing and
// writes nothing, so the next call folds the new log from its start. The error is the write's, beside
// EventsFailed.
func Events(d EventsDeps) (int, error) {
	at, ino := eventsSaved(d.Store, d.At)
	info, err := d.Store.Stat(d.Log)
	if err != nil {
		return EventsNone, nil
	}
	before, err := d.Store.Inode(d.Log)
	if err != nil {
		return EventsNone, nil
	}
	inode := strconv.FormatUint(before, 10)
	fresh := at < 0 || info.Size() < at || inode != ino
	if fresh {
		at = 0
	}
	data, err := d.Store.ReadFrom(d.Log, at)
	if err != nil {
		return EventsNone, nil
	}
	if after, err := d.Store.Inode(d.Log); err != nil || after != before {
		return EventsNone, nil
	}
	data = data[:bytes.LastIndexByte(data, '\n')+1]
	lines, merge := eventsFold(string(data))
	if err := eventsWrite(d.Store, d.Merges, lines, fresh); err != nil {
		return EventsFailed, err
	}
	tmp := d.At + eventsTmpSuffix
	if err := d.Store.WriteFile(tmp, []byte(strconv.FormatInt(at+int64(len(data)), 10)+" "+inode+"\n")); err != nil {
		return EventsFailed, err
	}
	if err := d.Store.Rename(tmp, d.At); err != nil {
		return EventsFailed, err
	}
	if merge {
		return EventsMerge, nil
	}
	return EventsNone, nil
}

// eventsSaved is the offset file's offset and inode, 0 and "" when it is missing, unreadable or its
// first line is not two numbers. An offset too big for an int64 is -1, which Events reads as past any
// log's size, as perl's numeric compare does.
func eventsSaved(s iface.Store, path string) (int64, string) {
	b, err := s.ReadFile(path)
	if err != nil {
		return 0, ""
	}
	line, _, _ := strings.Cut(string(b), "\n")
	m := eventsAt.FindStringSubmatch(line)
	if m == nil {
		return 0, ""
	}
	at, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		at = -1
	}
	return at, m[2]
}

// eventsFold is the merges file's lines for the log's whole lines, and whether one is a merge line.
func eventsFold(data string) ([]string, bool) {
	var out []string
	merge := false
	for _, line := range strings.Split(data, "\n") {
		f := strings.Split(line, "\t")
		if len(f) < eventsMinCols {
			continue
		}
		o := eventsoutcome.Outcome(f)
		at := "\t" + f[eventsTimeCol] + "\t" + f[eventsTargetCol]
		switch kind := f[eventsKindCol]; {
		case kind == eventsMergeKind:
			merge = true
			if o == eventsOK || o == eventsElsewhere {
				out = append(out, eventsMergeTag+at)
			}
		case !strings.HasPrefix(o, eventsOK):
		case kind == eventsStoryKind || kind == eventsEscalateKind:
			out = append(out, eventsStartTag+at)
		case kind == eventsAgentKind:
			out = append(out, eventsAgentTag+at)
		}
	}
	return out, merge
}

// eventsWrite writes lines to the merges file: afresh when fresh, as perl's > open does, else added
// to its end, as >> does. An add of no lines opens nothing, so it stands in for >>'s open: it makes
// a missing file, and fails a path it cannot stat or that is not a regular file, such as a folder,
// where >> fails. A regular file it may not write passes until the next add of a line fails it.
func eventsWrite(s iface.Store, path string, lines []string, fresh bool) error {
	if fresh {
		text := ""
		if len(lines) > 0 {
			text = strings.Join(lines, "\n") + "\n"
		}
		return s.WriteFile(path, []byte(text))
	}
	if len(lines) > 0 {
		return s.AppendLines(path, lines)
	}
	info, err := s.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return s.WriteFile(path, nil)
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return fmt.Errorf("%w: %s is a %s", errEventsNotFile, path, info.Mode().Type())
	}
	return nil
}

// eventsStory is one story Merged weighs: its PRs, and the merge lines read for it so far.
type eventsStory struct {
	prs   []string
	whole bool            // the slug itself has an M or G line since the last build start
	got   map[string]bool // its PRs with an M or G line since the last build start
}

// Merged is lead_merged: of slugs, those whose story on the board (r.Board/stories/<slug>.md, a
// regular file) counts as merged by the merges file. A story counts once, since its last build start
// (an S line naming its slug or an A line naming its agent, report.AgentName), every URL on its prs:
// has an M or G line, or, for a story with at most one PR, the slug itself has an M or G line: swarm.sh
// merge logs a PR's merge under its story's slug, which does not say which of two PRs merged. Matches
// are exact. An empty slug, one with a slash and a repeat are skipped; an empty or missing merges file
// gives none. They come back in slugs' order, where bash's awk prints them in its hash order. The error
// is a prs: read's that failed, beside what bash gives for it: that story with no PRs.
func Merged(r frontmatter.Reader, merges string, slugs []string) ([]string, error) {
	data, err := r.Store.ReadFile(merges)
	if err != nil || len(data) == 0 {
		return nil, nil
	}
	var (
		order []string
		errs  []error
		b     = eventsBoard{stories: map[string]*eventsStory{}, byAgent: map[string]string{}, owners: map[string][]string{}}
	)
	for _, s := range slugs {
		if s == "" || strings.Contains(s, "/") || b.stories[s] != nil {
			continue
		}
		f := r.Board + eventsStoriesDir + s + eventsStoryExt
		if !r.Store.IsFile(f) {
			continue
		}
		prs, err := boardstate.StoryPRs(r, f)
		if err != nil {
			errs = append(errs, err)
		}
		b.stories[s] = &eventsStory{prs: prs, got: map[string]bool{}}
		order = append(order, s)
		b.byAgent[report.AgentName(s)] = s
		for _, u := range prs {
			b.owners[u] = append(b.owners[u], s)
		}
	}
	for _, line := range strings.Split(string(data), "\n") {
		b.weigh(line)
	}
	var out []string
	for _, s := range order {
		if b.stories[s].merged() {
			out = append(out, s)
		}
	}
	return out, errors.Join(errs...)
}

// eventsBoard is the stories Merged weighs, by slug, with the slug of each one's agent name and the
// slugs of the stories that list each PR URL.
type eventsBoard struct {
	stories map[string]*eventsStory
	byAgent map[string]string
	owners  map[string][]string
}

// weigh reads one merges file line into the stories: a build start resets its story, and an M or G
// line marks the slug it names and each story that lists the PR it names.
func (b eventsBoard) weigh(line string) {
	f := strings.Split(line, "\t")
	if len(f) <= eventsTargetCol {
		return
	}
	tag, name := f[0], f[eventsTargetCol]
	switch tag {
	case eventsStartTag:
		if st := b.stories[name]; st != nil {
			st.reset()
		}
	case eventsAgentTag:
		if s, ok := b.byAgent[name]; ok {
			b.stories[s].reset()
		}
	case eventsMergeTag, headsGTag:
		if st := b.stories[name]; st != nil && len(st.prs) <= 1 {
			st.whole = true
		}
		for _, s := range b.owners[name] {
			b.stories[s].got[name] = true
		}
	}
}

// reset forgets the story's merges, at a build start.
func (st *eventsStory) reset() { st.whole, st.got = false, map[string]bool{} }

// merged is whether the story counts as merged: its slug's own merge, or a merge of each of its PRs,
// a story with none never merged that way.
func (st *eventsStory) merged() bool {
	if st.whole {
		return true
	}
	if len(st.prs) == 0 {
		return false
	}
	for _, u := range st.prs {
		if !st.got[u] {
			return false
		}
	}
	return true
}
