package tidy

// board.go is `tidy --board`: bin/lib/lifecycle.sh's tidy_board, tidy_board_decided and
// tidy_board_when. Front matter is read through frontmatter.Reader at each call, with no snapshot
// (bash's board_snapshot was a read cache), the board's git history through iface.Repo with each run
// bounded, the time through internal/clock, and epic_built is internal/boardstate's EpicBuilt, called
// in process.

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// boardDays is bash's TIDY_BOARD_DAYS: how long a later or blocked story's file goes unchanged in git
// before tidy --board lists it.
const boardDays = 30

// boardDecidedHead is bash's TIDY_DECIDED_HEAD: the line that opens an epic's list of calls the lead
// made alone, as the lead writes it: this text, then the day, "(YYYY-MM-DD)", and the rest of the line.
const boardDecidedHead = "**Decided by the lead ("

// boardGitBound bounds each git run. Bash ran these with no bound; a run cut at it reads as a git that
// failed.
const boardGitBound = 60 * time.Second

// The board's folders and words tidy --board reads.
const (
	boardStories = "stories"
	boardEpics   = "epics"
	boardSuffix  = ".md"
	boardStatus  = "status"
	boardEpic    = "epic"
	boardLater   = "later"
	boardBlocked = "blocked"
	boardHead    = "HEAD"
	boardDayFmt  = "2006-01-02"
	boardDaySecs = 86400
)

// boardSlug is the depends_on word that names a story or epic; any other (operator:<x>) is a hand step.
var boardSlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// boardCommitLine is a commit's own line in the log: "<time><TAB><day>".
var boardCommitLine = regexp.MustCompile(`^[0-9]+\t`)

// boardDecidedDay is what follows boardDecidedHead on a list's opening line: the day and ")".
var boardDecidedDay = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}\)$`)

// boardItemMore is a line that goes on with the item above it: indented, then text.
var boardItemMore = regexp.MustCompile(`^[ \t]+[^ \t]`)

// BoardDeps is what tidy --board reads: Reader names the board and project, and Repo runs git in the
// board's folder.
type BoardDeps struct {
	Reader frontmatter.Reader
	Repo   iface.Repo
}

// BoardReport is what tidy --board gave. Out is its stdout, up to the die when there is one. Warn joins
// the reads that failed and that bash puts on stderr and goes past (a front-matter read, epic_built's
// reads). Die is die's message, without the "swarm: " die puts before it; "" when it ran to its end.
type BoardReport struct {
	Out  string
	Warn error
	Die  string
}

// boardRun is one run of tidy --board: tidy_board's locals.
type boardRun struct {
	d     BoardDeps
	now   time.Time
	ingit bool
	hist  map[string]string // each path's newest change: "<commit time><TAB><day>"
	dirty map[string]bool   // the paths changed since the last commit, or untracked
	out   strings.Builder
	warns []error
}

// Board is tidy_board: the stories and epics on the board for the lead to go through with the user, one
// line each with every reason that names it and the day git last changed its file, then the count and
// tidy_board_decided's list. A story is listed when its status is later or blocked and no commit changed
// its file in boardDays, when its epic: names an epic not on the board, or when a depends_on slug is
// neither a story or epic on the board nor a file under stories/ or epics/ in the board's history (a
// hand step such as operator:<x> is no slug, so it is skipped). An epic is listed when EpicBuilt holds:
// a missed finish. One git log over stories/ and epics/ gives each path's newest change; a file changed
// since the last commit, or untracked, counts as changed today. A board outside git says so, judges no
// age and reads every depends_on not on the board as gone. A depends_on that cannot be read (StoryDeps
// fails for any story) is said once, and none is judged. It changes no file.
func Board(d BoardDeps) BoardReport {
	r := &boardRun{d: d}
	die := r.run()
	return BoardReport{Out: r.out.String(), Warn: errors.Join(r.warns...), Die: die}
}

// run is Board's body; it returns die's message, or "".
func (r *boardRun) run() string {
	now, err := clock.Now()
	if err != nil {
		return err.Error()
	}
	r.now = now
	if die := r.readGit(); die != "" {
		return die
	}
	stories, err := graph.BoardFiles(r.d.Reader.Store, r.d.Reader.Board, boardStories)
	r.note(err)
	deps := r.deps(stories)
	var lines []string
	total := 0
	for i, f := range stories {
		total++
		if line := r.storyLine(f, deps, i); line != "" {
			lines = append(lines, line)
		}
	}
	epics, err := graph.BoardFiles(r.d.Reader.Store, r.d.Reader.Board, boardEpics)
	r.note(err)
	built := &boardstate.Board{Graph: graph.Graph{Reader: r.d.Reader, Repo: r.d.Repo}}
	for _, f := range epics {
		total++
		slug := boardSlugOf(f)
		yes, err := built.EpicBuilt(slug)
		r.note(err)
		if yes {
			lines = append(lines, "  epic   "+slug+"  every story of it has left the board, but it is still here: finish it with swarm.sh finish "+
				slug+"  (last changed "+r.whenDay(boardEpics+"/"+slug+boardSuffix)+")")
		}
	}
	r.summary(lines, total)
	return r.decided(epics)
}

// readGit reads the board's history and its uncommitted changes, or says the board has none; it returns
// die's message when git fails on a board in git.
func (r *boardRun) readGit() string {
	board := r.d.Reader.Board
	if _, ok := r.git("rev-parse", "-q", "--verify", boardHead); !ok {
		r.say("board: " + board + " has no git history, so no age is judged and every depends_on not on the board reads as gone")
		return ""
	}
	r.ingit = true
	log, ok := r.git("log", "--relative", "--no-renames", "--format=%ct%x09%cs", "--name-only", "--", boardStories+"/", boardEpics+"/")
	if !ok {
		return "tidy --board: git could not read the history of " + board
	}
	r.hist = boardNewest(log)
	diff, ok := r.git("diff", "--relative", "--name-only", boardHead, "--", boardStories+"/", boardEpics+"/")
	if !ok {
		return "tidy --board: git could not read the uncommitted changes in " + board
	}
	untracked, ok := r.git("ls-files", "--others", "--exclude-standard", "--", boardStories+"/", boardEpics+"/")
	if !ok {
		return "tidy --board: git could not read the uncommitted changes in " + board
	}
	r.dirty = map[string]bool{}
	for p := range strings.SplitSeq(diff+untracked, "\n") {
		r.dirty[p] = true
	}
	return ""
}

// boardNewest is each path's newest change in the log, newest first: the first time a path shows is its
// last change, under the commit line above it.
func boardNewest(log string) map[string]string {
	hist := map[string]string{}
	commit := ""
	for l := range strings.SplitSeq(log, "\n") {
		if boardCommitLine.MatchString(l) {
			commit = l
			continue
		}
		if _, seen := hist[l]; l != "" && !seen {
			hist[l] = commit
		}
	}
	return hist
}

// deps is each story's depends_on (StoryDeps), in the stories' order; nil, said once, when any read
// fails, so none is judged.
func (r *boardRun) deps(stories []string) []string {
	if len(stories) == 0 {
		return nil
	}
	deps := make([]string, len(stories))
	var errs []error
	for i, f := range stories {
		v, err := graph.StoryDeps(r.d.Reader, f)
		if err != nil {
			errs = append(errs, err)
		}
		deps[i] = v
	}
	if len(errs) == 0 {
		return deps
	}
	r.warns = append(r.warns, errs...)
	r.say("board: the stories' depends_on could not be read, so none is judged")
	return nil
}

// storyLine is the story's line with every reason that names it, or "" with none.
func (r *boardRun) storyLine(f string, deps []string, i int) string {
	slug := boardSlugOf(f)
	path := boardStories + "/" + slug + boardSuffix
	t, day := r.when(path)
	var why []string
	if st := r.fm(f, boardStatus); r.ingit && (st == boardLater || st == boardBlocked) {
		if days := (r.now.Unix() - t) / boardDaySecs; days >= boardDays {
			why = append(why, st+", and unchanged for "+strconv.FormatInt(days, 10)+" days")
		}
	}
	if ep := r.fm(f, boardEpic); ep != "" && !r.isFile(boardEpics+"/"+ep+boardSuffix) {
		why = append(why, "its epic "+ep+" is not on the board")
	}
	if i < len(deps) {
		for dep := range strings.FieldsSeq(deps[i]) {
			if r.depGone(dep) {
				why = append(why, "its depends_on "+dep+" is neither on the board nor in its git history")
			}
		}
	}
	if len(why) == 0 {
		return ""
	}
	return "  story  " + slug + "  " + strings.Join(why, "; ") + "  (last changed " + day + ")"
}

// depGone says whether a depends_on slug is neither on the board nor in its history.
func (r *boardRun) depGone(dep string) bool {
	if !boardSlug.MatchString(dep) {
		return false
	}
	story, epic := boardStories+"/"+dep+boardSuffix, boardEpics+"/"+dep+boardSuffix
	if r.isFile(story) || r.isFile(epic) {
		return false
	}
	_, s := r.hist[story]
	_, e := r.hist[epic]
	return !s && !e
}

// when is tidy_board_when <path under the board>: the commit time and day of the file's last change.
// It is now and today, marked uncommitted, for a file changed since its last commit or never committed,
// and now and "unknown, no git history" on a board outside git.
func (r *boardRun) when(path string) (int64, string) {
	if !r.ingit {
		return r.now.Unix(), "unknown, no git history"
	}
	if !r.dirty[path] {
		if c, ok := r.hist[path]; ok {
			secs, day, _ := strings.Cut(c, "\t")
			t, _ := strconv.ParseInt(secs, 10, 64)
			return t, day
		}
	}
	return r.now.Unix(), r.now.In(time.Local).Format(boardDayFmt) + " (uncommitted)"
}

// whenDay is when's day alone.
func (r *boardRun) whenDay(path string) string {
	_, day := r.when(path)
	return day
}

// summary prints the count and the lines, or that there is nothing to go through.
func (r *boardRun) summary(lines []string, total int) {
	n := strconv.Itoa(total)
	if len(lines) == 0 {
		r.say("board: nothing to go through (" + n + " stories and epics looked at)")
		return
	}
	r.say("board: " + strconv.Itoa(len(lines)) + " of " + n + " stories and epics to go through with the user:")
	for _, l := range lines {
		r.say(l)
	}
	r.say("(tidy --board changes nothing. For each line the user drops, take it off the board in a board PR, " +
		"or with swarm.sh drop <slug> <reason> for an escalated story; a keep needs nothing.)")
}

// boardCall is one item of an epic's "Decided by the lead (<day>)" list.
type boardCall struct{ day, epic, text string }

// decided is tidy_board_decided: every call the lead made alone and wrote into an epic on the board,
// newest day first; calls of one day keep the epics' order and their own. It returns die's message when
// an epic cannot be read.
func (r *boardRun) decided(epics []string) string {
	var calls []boardCall
	for _, f := range epics {
		b, err := r.d.Reader.Store.ReadFile(f)
		if err != nil {
			return "tidy --board: could not read the epics in " + r.d.Reader.Board + "/" + boardEpics
		}
		calls = append(calls, boardCalls(boardSlugOf(f), string(b))...)
	}
	if len(calls) == 0 {
		r.say(`decided by the lead: none, as no epic on the board has a "Decided by the lead (<day>)" list`)
		return ""
	}
	slices.SortStableFunc(calls, func(a, b boardCall) int { return strings.Compare(b.day, a.day) })
	var named []string
	for _, c := range calls {
		if !slices.Contains(named, c.epic) {
			named = append(named, c.epic)
		}
	}
	r.say("decided by the lead: " + strconv.Itoa(len(calls)) + " calls in " + strconv.Itoa(len(named)) +
		" epics, newest first, for the user to read; each stands until the user overrules it in its epic:")
	for _, c := range calls {
		r.say("  " + c.day + "  " + c.epic + "  " + c.text)
	}
	return ""
}

// boardCalls is one epic's calls: the "- " items right under a line that starts with boardDecidedHead
// and a day. An indented line goes on with the item above it, and any other line ends the list. An item
// with no text is none.
func boardCalls(epic, text string) []boardCall {
	var calls []boardCall
	on, day, item := false, "", ""
	flush := func() {
		if item != "" {
			calls = append(calls, boardCall{day: day, epic: epic, text: item})
		}
		item = ""
	}
	for l := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		if rest, ok := strings.CutPrefix(l, boardDecidedHead); ok && len(rest) >= 11 && boardDecidedDay.MatchString(rest[:11]) {
			flush()
			on, day = true, rest[:10]
			continue
		}
		if !on {
			continue
		}
		switch {
		case strings.HasPrefix(l, "- "):
			flush()
			item = l[2:]
		case item != "" && boardItemMore.MatchString(l):
			item += " " + strings.TrimLeft(l, " \t")
		default:
			flush()
			on = false
		}
	}
	flush()
	return calls
}

// fm is `$(fm <file> <key>)`: a read that fails reads as no value, its error kept for stderr.
func (r *boardRun) fm(file, key string) string {
	out, _, err := r.d.Reader.FM(file, key)
	r.note(err)
	return strings.TrimRight(string(out), "\n")
}

// isFile is bash's [[ -f <board>/<path> ]]: a regular file, its symlinks followed.
func (r *boardRun) isFile(path string) bool {
	info, err := r.d.Reader.Store.Stat(r.d.Reader.Board + "/" + path)
	return err == nil && info.Mode().IsRegular()
}

// git runs git in the board's folder: its stdout, and ok when it exited 0 within its bound.
func (r *boardRun) git(args ...string) (string, bool) {
	res, err := r.d.Repo.Run(iface.GitCall{Dir: r.d.Reader.Board, Bound: boardGitBound, Args: args})
	if err != nil || res.TimedOut || res.Code != 0 {
		return "", false
	}
	return res.Stdout, true
}

// say prints one line.
func (r *boardRun) say(line string) { r.out.WriteString(line + "\n") }

// note keeps a read's error for stderr.
func (r *boardRun) note(err error) {
	if err != nil {
		r.warns = append(r.warns, err)
	}
}

// boardSlugOf is a board file's slug: its name less .md.
func boardSlugOf(f string) string {
	return strings.TrimSuffix(f[strings.LastIndexByte(f, '/')+1:], boardSuffix)
}
