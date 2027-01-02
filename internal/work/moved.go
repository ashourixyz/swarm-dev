// Package work holds the rules swarm.sh work lists the board's open work by.
//
// moved.go is when a story or epic last moved. Only the events named below count, and none of them is
// something an agent writes: no tell, note, report or hold moves anything. Each read gives a Movement, or
// a MovedSource that holds one for each item, and Last takes the newest. A source that could not be read
// leaves its reason in Unread, so an answer with one is "at least this recent", never silently older.
//
// A story's last movement is Last over its branch (MovedReads.Branches), its file's commits
// (MovedReads.Board), its log lines (MovedReads.Events), its PRs (MovedPR) and its builder (MovedBuilder).
// An epic's is Last over its own key in MovedReads.Board and its open stories' movements.
package work

import (
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// The events that count as a movement, by the name the answer gives.
const (
	MovedCommit   = "commit on its branch"
	MovedOpened   = "PR opened"
	MovedHead     = "PR's new head"
	MovedReview   = "review"
	MovedCheck    = "check's result"
	MovedMerge    = "merge"
	MovedBoard    = "board commit"
	MovedActivity = "builder's tool activity"
)

// MovedEvents is every event that counts.
var MovedEvents = []string{MovedCommit, MovedOpened, MovedHead, MovedReview, MovedCheck, MovedMerge, MovedBoard, MovedActivity}

// MovedStory and MovedEpic start an item's key in MovedReads.Board, before its slug: a story and an epic
// may share one. They are the board's folders.
const (
	MovedStory = "stories/"
	MovedEpic  = "epics/"
)

// The words the reads use.
const (
	movedHeads    = "refs/heads/story/"
	movedOrigin   = "refs/remotes/origin/story/"
	movedNoMerged = "--no-merged="
	movedRefs     = "--format=%(refname) %(committerdate:unix)"
	movedEpicKey  = "epic"
	movedFileExt  = ".md"
	movedCommitAt = "\x00" // starts each commit's line in the log, as no diff line does
	movedOldFile  = "--- "
	movedNewFile  = "+++ "
	movedNoFile   = "/dev/null" // the old file of a new one, and the new file of a deletion
	movedHunkHead = "@@ "
	movedOK       = "ok"
	movedEvMerge  = "merge"
	movedEvReview = "review-finished"
	movedColumns  = 5
)

// movedLogArgs is the one git log Board reads: each commit that changed a story or an epic, as its time
// and its diff. The diff has no context, since a file that was added or removed is whole without it. A
// move is a deletion and a new file, as waitageLogArgs (internal/next) reads it.
var movedLogArgs = []string{"-c", "core.quotePath=false", "log", "--format=%x00%ct", "-p", "-U0",
	"--no-renames", "--relative", "--no-prefix", "--no-color", "--no-ext-diff", "--no-textconv",
	"--no-show-signature", "--text", "--", MovedStory, MovedEpic}

// Movement is the newest counted event of one item, and why each source that could not be read was not.
// At is the zero time when no event was read.
type Movement struct {
	Event  string
	At     time.Time
	Unread []string
}

// String is the event's UTC time and name, or "not known", then what was not read.
func (m Movement) String() string {
	why := strings.Join(m.Unread, "; ")
	switch {
	case m.At.IsZero() && why == "":
		return "not known: no counted event was found"
	case m.At.IsZero():
		return "not known: " + why
	case why == "":
		return m.At.UTC().Format(time.RFC3339) + " " + m.Event
	}
	return m.At.UTC().Format(time.RFC3339) + " " + m.Event + ", at least; not read: " + why
}

// mark takes event at at when it is the newest yet. A zero at is no event, and one after now is a clock
// that is wrong: it is not counted, and says so.
func (m *Movement) mark(event string, at, now time.Time) {
	switch {
	case at.IsZero():
	case at.After(now):
		m.Unread = append(m.Unread, "a "+event+" is dated "+at.UTC().Format(time.RFC3339)+", after now")
	case at.After(m.At):
		m.Event, m.At = event, at
	}
}

// unread adds why a source was not read.
func (m *Movement) unread(why string) { m.Unread = append(m.Unread, why) }

// Last is the newest of ms, the first of two at one time, with every reason of theirs once.
func Last(ms ...Movement) Movement {
	var last Movement
	for _, m := range ms {
		if m.At.After(last.At) {
			last.Event, last.At = m.Event, m.At
		}
		for _, why := range m.Unread {
			if !slices.Contains(last.Unread, why) {
				last.unread(why)
			}
		}
	}
	return last
}

// MovedSource is what one read gave for every item it covers.
type MovedSource struct {
	items map[string]*Movement
	why   string // why the read failed, for every item alike
}

// Of is the movement the source gives key, with the reason when the read failed.
func (s MovedSource) Of(key string) Movement {
	var m Movement
	if got := s.items[key]; got != nil {
		m = Last(*got)
	}
	if s.why != "" {
		m.unread(s.why)
	}
	return m
}

// item is key's movement, made on its first use.
func (s MovedSource) item(key string) *Movement {
	if s.items[key] == nil {
		s.items[key] = &Movement{}
	}
	return s.items[key]
}

// MovedReads is what the git and log reads are made with. Now is asked once a read is done, so an event
// during the read is not after it. Bound is how long each git run may take.
type MovedReads struct {
	Repo  iface.Repo
	Store iface.Store
	Bound time.Duration
	Now   func() time.Time
}

// Branches is the newest commit of each story's branch in checkout, by slug, from one git for-each-ref
// over its local and origin branches. A new branch sits on the base's tip, whose commit is not the
// story's, so a branch origin's base holds gives none. origin's base is asked, since a local one may be behind it.
// stacked is the stacked_on: slugs of each story that has them: such a story's branch is read once more,
// without its parents' commits.
// ponytail: a parent that merged by a squash and whose branch is gone can no longer be left out, so its
// last commit counts for a child with none of its own; keep each parent's head in the board state if that matters.
func (r MovedReads) Branches(checkout, base string, stacked map[string][]string) MovedSource {
	s := MovedSource{items: map[string]*Movement{}}
	out, err := r.git(checkout, "for-each-ref", movedNoMerged+"origin/"+base, movedRefs, movedHeads, movedOrigin)
	if err != nil {
		s.why = "the story branches in " + checkout + ": " + err.Error()
		return s
	}
	now, refs := r.Now(), map[string][]string{} // each slug's refs that hold a commit the base does not
	for _, l := range strings.Split(out, "\n") {
		if ref, at, ok := strings.Cut(l, " "); ok {
			slug := movedSlug(ref)
			refs[slug] = append(refs[slug], ref)
			s.item(slug).mark(MovedCommit, movedUnix(at), now)
		}
	}
	for _, slug := range slices.Sorted(maps.Keys(stacked)) {
		var not []string
		for _, p := range stacked[slug] {
			for _, ref := range refs[p] { // a parent with no ref here has nothing the base lacks, or is gone
				not = append(not, movedNoMerged+ref)
			}
		}
		if len(not) > 0 && len(refs[slug]) > 0 {
			s.items[slug] = r.stacked(checkout, slug, append(not, refs[slug]...))
		}
	}
	return s
}

// stacked is the newest commit of slug's branch in checkout that its parents lack. args leave out each
// parent's refs, then name the branch's own, which the base is known to lack.
func (r MovedReads) stacked(checkout, slug string, args []string) *Movement {
	var m Movement
	out, err := r.git(checkout, append([]string{"for-each-ref", movedRefs}, args...)...)
	if err != nil {
		m.unread(slug + "'s branch without its parents' commits: " + err.Error())
		return &m
	}
	now := r.Now()
	for _, l := range strings.Split(out, "\n") {
		if _, at, ok := strings.Cut(l, " "); ok {
			m.mark(MovedCommit, movedUnix(at), now)
		}
	}
	return &m
}

// movedSlug is the story a branch's ref is of.
func movedSlug(ref string) string {
	return strings.TrimPrefix(strings.TrimPrefix(ref, movedHeads), movedOrigin)
}

// Board is the newest commit in board's history that changed each item's file, from one git log, by
// MovedStory or MovedEpic and the slug. An epic's is also each commit that added or removed a story file
// with its epic:, which is how a story that merged, and so left the board, counts.
func (r MovedReads) Board(board string) MovedSource {
	s := MovedSource{items: map[string]*Movement{}}
	log, err := r.git(board, movedLogArgs...)
	if err != nil {
		s.why = "the board's commits: " + err.Error()
		return s
	}
	now := r.Now()
	var at time.Time
	old, file, whole := "", "", false // whole: the file was added or removed, so its one hunk is all of it
	for log != "" {
		var line string
		line, log, _ = strings.Cut(log, "\n")
		switch {
		case strings.HasPrefix(line, movedCommitAt):
			at = movedUnix(line[len(movedCommitAt):])
		case strings.HasPrefix(line, movedOldFile):
			old = movedName(line)
		case strings.HasPrefix(line, movedNewFile):
			file = movedName(line)
			whole = old == movedNoFile || file == movedNoFile
			if file == movedNoFile {
				file = old
			}
			s.item(strings.TrimSuffix(file, movedFileExt)).mark(MovedBoard, at, now)
		case strings.HasPrefix(line, movedHunkHead):
			var text string
			text, log = movedHunk(log)
			if !whole || !strings.HasPrefix(file, MovedStory) {
				continue
			}
			if epic := strings.TrimSpace(touchesrows.FrontText(text)[movedEpicKey]); epic != "" {
				s.item(MovedEpic+epic).mark(MovedBoard, at, now)
			}
		}
	}
	return s
}

// movedName is the file a --- or +++ line names. git ends a name that holds a space with a tab.
func movedName(line string) string { return strings.TrimSuffix(line[len(movedNewFile):], "\t") }

// movedHunk is the text of the lines the hunk log starts with adds or removes, and the log past it. What
// follows a hunk starts with none of +, - and \, so a removed line "-- x" is never read as a file's name.
func movedHunk(log string) (text, rest string) {
	var b strings.Builder
	for log != "" && strings.IndexByte("+-\\", log[0]) >= 0 {
		var line string
		line, log, _ = strings.Cut(log, "\n")
		b.WriteString(line[1:] + "\n")
	}
	return b.String(), log
}

// Events is what the events.tsv at path says of each slug: its ok merge lines and its ok review-finished
// lines, and no other kind, since an agent can add a line of any other at will. swarm.sh review --head
// adds a review-finished line each time it runs, so only the first line of a round and head counts. A
// line an older version wrote has no head=, so there only the first of a round does; the new head itself
// still counts, by its commit. A project with no log yet has no such event.
func (r MovedReads) Events(path string) MovedSource {
	s := MovedSource{items: map[string]*Movement{}}
	b, err := r.Store.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.why = "events.tsv: " + err.Error()
		}
		return s
	}
	now, seen := r.Now(), map[[3]string]bool{} // slug, round and head
	for _, l := range strings.Split(string(b), "\n") {
		row := strings.Split(l, "\t")
		if len(row) != movedColumns || eventsoutcome.Outcome(row) != movedOK {
			continue
		}
		event, slug := MovedMerge, row[2]
		switch row[1] {
		case movedEvMerge:
		case movedEvReview:
			f := eventsoutcome.Fields(row)
			key := [3]string{slug, f["round"], f["head"]}
			if seen[key] {
				continue
			}
			seen[key], event = true, MovedReview
		default:
			continue
		}
		at, err := time.Parse(time.RFC3339, row[0])
		if err != nil {
			s.item(slug).unread("events.tsv: a " + event + " line's time is " + strconv.Quote(row[0]))
			continue
		}
		s.item(slug).mark(event, at, now)
	}
	return s
}

// MovedPR is one PR's times, each zero when it has none, and why they were not read, "" when they were.
// Head is when its head commit was made, Check when its newest check finished.
type MovedPR struct {
	Opened, Head, Review, Check, Merged time.Time
	Unread                              string
}

// Movement is the newest of the PR's times at now.
func (p MovedPR) Movement(now time.Time) Movement {
	var m Movement
	m.mark(MovedOpened, p.Opened, now)
	m.mark(MovedHead, p.Head, now)
	m.mark(MovedReview, p.Review, now)
	m.mark(MovedCheck, p.Check, now)
	m.mark(MovedMerge, p.Merged, now)
	if p.Unread != "" {
		m.unread(p.Unread)
	}
	return m
}

// MovedBuilder is the stall rule's own reads of the story's builder, and of no other agent. Each error is
// why that read failed.
type MovedBuilder struct {
	Edits      func() (time.Time, error) // its worktree's newest edit (stall.Held's Edits), zero with none
	Session    func() (time.Time, error) // its sessions' newest own work, zero with none
	Tests      func() (bool, error)      // its pane runs a test suite
	Background func() (bool, error)      // its session has a live background task
}

// Movement is when the builder was last active: now while it runs tests or a background task.
func (b MovedBuilder) Movement(now func() time.Time) Movement {
	var m Movement
	for _, r := range []struct {
		what string
		read func() (time.Time, error)
	}{{"its worktree's edits", b.Edits}, {"its session", b.Session}} {
		at, err := r.read()
		if err != nil {
			m.unread("the builder, " + r.what + ": " + err.Error())
		}
		m.mark(MovedActivity, at, now())
	}
	for _, r := range []struct {
		what string
		read func() (bool, error)
	}{{"its pane's tests", b.Tests}, {"its background tasks", b.Background}} {
		on, err := r.read()
		if err != nil {
			m.unread("the builder, " + r.what + ": " + err.Error())
		}
		if t := now(); on {
			m.mark(MovedActivity, t, t)
		}
	}
	return m
}

// git is the stdout of one git run in dir. A run that could not start, ran past Bound or failed is an
// error, and its output is not used.
func (r MovedReads) git(dir string, args ...string) (string, error) {
	got, err := r.Repo.Run(iface.GitCall{Dir: dir, Env: []string{"LC_ALL=C"}, Bound: r.Bound, Args: args})
	switch {
	case err != nil:
		return "", errors.New("git could not run: " + err.Error())
	case got.TimedOut:
		return "", errors.New("git did not end within " + r.Bound.String())
	case got.Code != 0:
		why, _, _ := strings.Cut(strings.TrimSpace(got.Stderr), "\n")
		return "", errors.New("git exited " + strconv.Itoa(got.Code) + ": " + why)
	}
	return got.Stdout, nil
}

// movedUnix is the time of a count of seconds, the zero time for one that is no positive number.
func movedUnix(s string) time.Time {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	return time.Unix(n, 0)
}
