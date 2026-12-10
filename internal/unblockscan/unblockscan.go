// Package unblockscan is the board read of bin/lib/board.sh's unblock in one pass: which blocked
// stories unblock still has to visit. It reads every story and epic file and its board-state overlay
// through internal/frontmatter's Reader, by the rules of story_deps, epic_deps, open_deps, open_item,
// has_child_epics and epic_after_only. It writes nothing. bash's unblock runs the rest for each story
// it names: the stacked_on check, the held_by step, the state write, the event and the ready: line.
// internal/unblock holds the rest of unblock in Go, on top of this package; nothing runs it yet.
//
// Where bash splits a list with an unquoted for, the Go splits it at spaces, tabs and newlines and
// reads each word literally: bash would also expand a word that holds *, ? or [ against its cwd. No
// slug holds one, and a word that is not a slug is open either way.
package unblockscan

import (
	"errors"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// The board's folders and the item files' suffix, as bin/lib/board.sh names them.
const (
	storiesDir = "/stories/"
	epicsDir   = "/epics/"
	itemSuffix = ".md"
	readme     = "README.md"
	// stateStories is the stories' board-state folder under the project (BOARD_STATE_DIR/stories).
	stateStories = "/.swarm/board-state/stories/"
	// stackedOnLine starts the state line story_deps looks for before it reads stacked_on.
	stackedOnLine = "stacked_on:"
)

// The statuses and kind the rules compare against.
const (
	statusBlocked = "blocked"
	statusDone    = "done"
	statusSplit   = "split"
	statusActive  = "active"
	statusReady   = "ready"
	statusReview  = "review"
	kindLead      = "lead"
)

// The front-matter keys the rules read.
const (
	keyStatus    = "status"
	keyDepends   = "depends_on"
	keyStackedOn = "stacked_on"
	keyEpic      = "epic"
	keyParent    = "parent"
	keyKind      = "kind"
	keyAfter     = "after"
	keyHeldBy    = "held_by"
)

// slugRe is open_deps' plain slug: a word that is not one is a hand step, open until cleared by hand.
var slugRe = regexp.MustCompile(`^[a-z0-9-]+$`)

// ErrNoPlanned is Scan's error when the rules need epic_planned's history read and Board.Planned is nil.
var ErrNoPlanned = errors.New("unblockscan: an epic's planned check needs the board's history, and no Planned was given")

// errBadName is Scan's error for a story file whose name holds a tab or a newline, which a row could
// not carry.
var errBadName = errors.New("unblockscan: a story file's name holds a tab or a newline")

// Board is what Scan reads: the board and project through Reader (Reader.Board is BOARD and
// Reader.ProjectDir is PROJECT_DIR, as bash holds them), and Planned, epic_planned's half that reads
// the board's history (stories_finished and epic_deleted_here). Scan calls Planned only for an epic
// that no story on the board counts in, at most once per epic.
type Board struct {
	Reader  frontmatter.Reader
	Planned func(epic string) (bool, error)
}

// Row is one story bash's unblock must visit. Open is open_deps of the story's deps, space-separated:
// empty when every dep is closed (unblock readies it), else the open slugs stacked_on is asked about.
type Row struct {
	Slug string
	Open string
}

// Scan returns a Row for each story on the board, in the order the store lists them, that unblock
// would not skip from the board alone: it is blocked, it has deps (story_deps: depends_on and a
// stacked_on overlay), its epic's deps (epic_deps) are all closed, and either its deps are all closed
// or stacked_on could take them. stacked_on refuses, before it reads any repo, a story with held_by:
// and an open dep that is not a story file or is neither ready nor in review; Scan leaves those out,
// but for a dep it names itself, which unblock may ready before it reaches the story.
// Its error is a read that failed, a story name a row cannot carry, or ErrNoPlanned.
func Scan(b Board) ([]Row, error) {
	s := &scan{b: b, fm: map[[2]string]string{}, get: map[[2]string]string{},
		afterOnly: map[string]bool{}, counted: map[string][]string{}, planned: map[string]bool{}}
	stories, err := s.items(storiesDir)
	if err != nil {
		return nil, err
	}
	s.stories = stories
	if s.epics, err = s.items(epicsDir); err != nil {
		return nil, err
	}
	var rows []Row
	visit := map[string]bool{}
	var wait []Row
	for _, story := range stories {
		row, ok, err := s.visit(story)
		if err != nil {
			return nil, err
		}
		switch {
		case ok && row.Open == "":
			visit[row.Slug] = true
		case ok:
			wait = append(wait, row)
		}
		if ok {
			rows = append(rows, row)
		}
	}
	// A dep unblock readies earlier in the same run is ready by the time a later story is visited, so
	// a story whose open deps are each ready, in review, or visited itself is visited too, until no
	// more are. bash's stacked_on then reads the board as the loop has left it.
	for grew := true; grew; {
		grew = false
		for _, row := range wait {
			if visit[row.Slug] {
				continue
			}
			ok, err := s.mayStack(row.Open, visit)
			if err != nil {
				return nil, err
			}
			if ok {
				visit[row.Slug], grew = true, true
			}
		}
	}
	var kept []Row
	for _, row := range rows {
		if visit[row.Slug] {
			kept = append(kept, row)
		}
	}
	return kept, nil
}

// scan holds one Scan's lists and what it has read: each read is the same for the whole scan, as
// bash's loop reads a board nothing changes under.
type scan struct {
	b         Board
	stories   []string
	epics     []string
	fm        map[[2]string]string
	get       map[[2]string]string
	afterOnly map[string]bool
	counted   map[string][]string
	planned   map[string]bool
}

// items is `board <dir>`: the .md files in BOARD<dir> that are there, symlinks followed, but the
// README, each as BOARD<dir><name>.
func (s *scan) items(dir string) ([]string, error) {
	st := s.b.Reader.Store
	paths, err := st.Glob(s.b.Reader.Board+strings.TrimSuffix(dir, "/"), "*"+itemSuffix)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range paths {
		name := p[strings.LastIndexByte(p, '/')+1:]
		if name == readme {
			continue
		}
		if strings.ContainsAny(name, "\t\n") {
			return nil, errBadName
		}
		f := s.b.Reader.Board + dir + name
		if _, err := st.Stat(f); err != nil {
			continue
		}
		out = append(out, f)
	}
	return out, nil
}

// visit is unblock's loop body up to its stacked_on and held_by steps, for one story.
func (s *scan) visit(story string) (Row, bool, error) {
	slug := slugOf(story)
	status, err := s.fmValue(story, keyStatus)
	if err != nil || status != statusBlocked {
		return Row{}, false, err
	}
	deps, err := s.storyDeps(story, slug)
	if err != nil || strings.ReplaceAll(deps, " ", "") == "" {
		return Row{}, false, err // blocked for a reason no merge clears
	}
	edeps, err := s.epicDeps(story)
	if err != nil {
		return Row{}, false, err
	}
	if eopen, err := s.openDeps(edeps); err != nil || eopen != "" {
		return Row{}, false, err // its epic still waits
	}
	open, err := s.openDeps(deps)
	if err != nil {
		return Row{}, false, err
	}
	if open != "" {
		// stacked_on refuses a child review held (held_by:) before it reads anything else.
		if held, err := s.getValue(story, keyHeldBy); err != nil || held != "" {
			return Row{}, false, err
		}
	}
	return Row{Slug: slug, Open: open}, true, nil
}

// mayStack is stacked_on's check of the open slugs that reads only the board: each is a story file
// that is ready, in review, or in visit (unblock may ready it earlier in the run). False means
// stacked_on fails with 1 whatever the repos say.
func (s *scan) mayStack(open string, visit map[string]bool) (bool, error) {
	for _, p := range words(open) {
		f := s.b.Reader.Board + storiesDir + p + itemSuffix
		if !s.b.Reader.Store.IsFile(f) {
			return false, nil
		}
		if visit[p] {
			continue
		}
		status, err := s.fmValue(f, keyStatus)
		if err != nil || (status != statusReview && status != statusReady) {
			return false, err
		}
	}
	return true, nil
}

// storyDeps is story_deps: depends_on's slugs, then, when the story's state file has a line that
// starts stacked_on: (IFS= read keeps a line's leading blanks), a space and stacked_on's slugs.
func (s *scan) storyDeps(story, slug string) (string, error) {
	deps, err := s.fmList(story, keyDepends)
	if err != nil {
		return "", err
	}
	data, err := s.b.Reader.Store.ReadFile(s.b.Reader.ProjectDir + stateStories + slug)
	if err != nil {
		return deps, nil // no state file, or one read cannot open: [[ -r ]] fails
	}
	for _, l := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(l, stackedOnLine) {
			on, err := s.fmList(story, keyStackedOn)
			return deps + " " + on, err
		}
	}
	return deps, nil
}

// epicDeps is epic_deps: the depends_on slugs of the story's epic, less its parent's, or none for a
// story with no epic or whose epic file is gone.
func (s *scan) epicDeps(story string) (string, error) {
	e, err := s.fmValue(story, keyEpic)
	if err != nil || e == "" {
		return "", err
	}
	f := s.b.Reader.Board + epicsDir + e + itemSuffix
	if !s.b.Reader.Store.IsFile(f) {
		return "", nil
	}
	parent, err := s.fmList(f, keyParent)
	if err != nil {
		return "", err
	}
	deps, err := s.fmList(f, keyDepends)
	if err != nil {
		return "", err
	}
	var out []string
	for _, d := range words(deps) {
		if !strings.Contains(" "+parent+" ", " "+d+" ") {
			out = append(out, d)
		}
	}
	return strings.Join(out, " "), nil
}

// openDeps is open_deps: the slugs still open, space-separated. A slug is open while its story or
// epic file is (openItem), and a word that is not a plain slug always is.
func (s *scan) openDeps(slugs string) (string, error) {
	var open []string
	for _, d := range words(slugs) {
		isOpen := !slugRe.MatchString(d)
		if !isOpen {
			var err error
			if isOpen, err = s.openItem(s.b.Reader.Board+storiesDir+d+itemSuffix, ""); err != nil {
				return "", err
			}
		}
		if !isOpen {
			var err error
			if isOpen, err = s.openItem(s.b.Reader.Board+epicsDir+d+itemSuffix, ""); err != nil {
				return "", err
			}
		}
		if isOpen {
			open = append(open, d)
		}
	}
	return strings.Join(open, " "), nil
}

// openItem is open_item <file> [seen]: true while the file is there and not done, a split epic has an
// open child (hasChildEpics), and an epic is not after-only (epicAfterOnly).
func (s *scan) openItem(f, seen string) (bool, error) {
	if !s.b.Reader.Store.IsFile(f) {
		return false, nil
	}
	status, err := s.fmValue(f, keyStatus)
	if err != nil {
		return false, err
	}
	switch status {
	case statusDone:
		return false, nil
	case statusSplit:
		return s.hasChildEpics(slugOf(f), seen)
	}
	if !strings.HasPrefix(f, s.b.Reader.Board+epicsDir) {
		return true, nil
	}
	after, err := s.epicAfterOnly(f)
	return !after, err
}

// hasChildEpics is has_child_epics <epic> [seen]: true while an open epic names <epic> as its parent:,
// skipping the epics in seen and <epic> itself, so a parent: cycle ends.
func (s *scan) hasChildEpics(epic, seen string) (bool, error) {
	seen += " " + epic
	for _, f := range s.epics {
		if strings.Contains(" "+seen+" ", " "+slugOf(f)+" ") {
			continue
		}
		parent, err := s.fmList(f, keyParent)
		if err != nil {
			return false, err
		}
		if parent != epic {
			continue
		}
		if open, err := s.openItem(f, seen); err != nil || open {
			return open, err
		}
	}
	return false, nil
}

// epicAfterOnly is epic_after_only: an active epic whose counted stories (epicStories) are all done,
// that has an after: story on the board (epicHasAfter), and that was planned (epicPlanned).
func (s *scan) epicAfterOnly(f string) (bool, error) {
	if v, ok := s.afterOnly[f]; ok {
		return v, nil
	}
	v, err := s.readAfterOnly(f)
	if err == nil {
		s.afterOnly[f] = v
	}
	return v, err
}

// readAfterOnly is epicAfterOnly's read, before it is kept.
func (s *scan) readAfterOnly(f string) (bool, error) {
	status, err := s.fmValue(f, keyStatus)
	if err != nil || status != statusActive {
		return false, err
	}
	slug := slugOf(f)
	counted, err := s.epicStories(slug)
	if err != nil {
		return false, err
	}
	for _, story := range counted {
		st, err := s.fmValue(story, keyStatus)
		if err != nil || st != statusDone {
			return false, err
		}
	}
	has, err := s.epicHasAfter(slug)
	if err != nil || !has {
		return false, err
	}
	return s.epicPlanned(slug, counted)
}

// epicStories is epic_stories <epic>: the stories whose epic is <epic>, but after: ones (afterStory).
func (s *scan) epicStories(epic string) ([]string, error) {
	if v, ok := s.counted[epic]; ok {
		return v, nil
	}
	var out []string
	for _, story := range s.stories {
		e, err := s.fmValue(story, keyEpic)
		if err != nil {
			return nil, err
		}
		if e != epic {
			continue
		}
		after, err := s.afterStory(story)
		if err != nil {
			return nil, err
		}
		if !after {
			out = append(out, story)
		}
	}
	s.counted[epic] = out
	return out, nil
}

// epicHasAfter is epic_has_after <epic>: a story of <epic> on the board is an after: one.
func (s *scan) epicHasAfter(epic string) (bool, error) {
	for _, story := range s.stories {
		e, err := s.fmValue(story, keyEpic)
		if err != nil {
			return false, err
		}
		if e != epic {
			continue
		}
		if after, err := s.afterStory(story); err != nil || after {
			return after, err
		}
	}
	return false, nil
}

// epicPlanned is epic_planned: true when a story counts in the epic; else the history's answer
// (Board.Planned), read once per epic.
func (s *scan) epicPlanned(epic string, counted []string) (bool, error) {
	if len(counted) > 0 {
		return true, nil
	}
	if v, ok := s.planned[epic]; ok {
		return v, nil
	}
	if s.b.Planned == nil {
		return false, ErrNoPlanned
	}
	v, err := s.b.Planned(epic)
	if err == nil {
		s.planned[epic] = v
	}
	return v, err
}

// afterStory is after_story: waits_on_epic over the story's kind and after: (get_fm) and epic (fm):
// a lead story whose after: names its own epic.
func (s *scan) afterStory(story string) (bool, error) {
	kind, err := s.getValue(story, keyKind)
	if err != nil {
		return false, err
	}
	after, err := s.getValue(story, keyAfter)
	if err != nil {
		return false, err
	}
	epic, err := s.fmValue(story, keyEpic)
	if err != nil || epic == "" || kind != kindLead {
		return false, err
	}
	for _, a := range words(SlugList(after)) {
		if a == epic {
			return true, nil
		}
	}
	return false, nil
}

// fmValue is "$(fm <file> <key>)": the value with its trailing newlines gone, as $( ) drops them.
func (s *scan) fmValue(f, key string) (string, error) {
	k := [2]string{f, key}
	if v, ok := s.fm[k]; ok {
		return v, nil
	}
	out, _, err := s.b.Reader.FM(f, key)
	if err != nil {
		return "", err
	}
	v := strings.TrimRight(string(out), "\n")
	s.fm[k] = v
	return v, nil
}

// getValue is "$(get_fm <file> <key>)", as fmValue is fm's.
func (s *scan) getValue(f, key string) (string, error) {
	k := [2]string{f, key}
	if v, ok := s.get[k]; ok {
		return v, nil
	}
	out, _, err := s.b.Reader.GetFM(f, key)
	if err != nil {
		return "", err
	}
	v := strings.TrimRight(string(out), "\n")
	s.get[k] = v
	return v, nil
}

// fmList is fm_list: the key's get_fm value as SlugList gives it.
func (s *scan) fmList(f, key string) (string, error) {
	v, err := s.getValue(f, key)
	return SlugList(v), err
}

// SlugList is slug_list <value>: the value cut at its first #, its trailing whitespace gone, one
// leading [ and one trailing ] dropped, each comma a space, and every quote gone.
func SlugList(v string) string {
	if i := strings.IndexByte(v, '#'); i >= 0 {
		v = v[:i]
	}
	v = strings.TrimRight(v, " \t\n\v\f\r")
	v = strings.TrimPrefix(v, "[")
	v = strings.TrimSuffix(v, "]")
	v = strings.ReplaceAll(v, ",", " ")
	v = strings.ReplaceAll(v, `"`, "")
	return strings.ReplaceAll(v, "'", "")
}

// words splits s as bash's default IFS does: at runs of spaces, tabs and newlines.
func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' })
}

// slugOf is `basename <file> .md` for a board item file.
func slugOf(f string) string {
	return strings.TrimSuffix(f[strings.LastIndexByte(f, '/')+1:], itemSuffix)
}
