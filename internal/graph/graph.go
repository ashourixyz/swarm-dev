package graph

// graph.go holds the story and epic graph readers of bin/lib/board.sh: open_item, has_child_epics,
// epic_after_only, epic_planned, epic_deleted_here, open_deps, open_parents, blocked_why and
// lead_blocked, with the helpers they call (board, epic_stories, epic_has_after, after_story,
// waits_on_epic, epic_deps, by_hand_blocked and agent_kind). EpicStories, EpicHasAfter, WaitsOnEpic and
// FinishedEpics (stories_finished's epics) give four of those helpers to internal/boardstate, whose
// EpicBuilt reads them, and EpicDeps gives epic_deps to internal/conductornote. Front matter is read through
// frontmatter.Reader, the board's folders through iface.Store, and the board's git history through
// iface.Repo, each git run bounded. Finished stories come from internal/finished, as stories_finished
// reads them through the binary's _finished entry. The board listing, `board <dir>`, is BoardFiles,
// which cmd/swarm/release_reads.go also runs.
//
// A front-matter read that fails is what bash prints an error for and reads as no value: the readers
// go on with "" for it, and return every such error, joined, beside their answer. A git run that fails
// or passes its bound is a git that failed, as bash reads one with its stderr dropped.
//
// A slug list is split into words as bash's unquoted `for b in $list` splits it, on spaces, tabs and
// newlines. Bash would also expand a word holding *, ? or [ as a file pattern in its working folder;
// the Go never does.

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/finished"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stalls"
)

// graphGitBound bounds each git run. Bash ran these with no bound; a run cut at it reads as a git that
// failed.
const graphGitBound = 60 * time.Second

// The board's folders, files and words these readers read.
const (
	graphStories   = "stories"
	graphEpics     = "epics"
	graphReadme    = "README.md"
	graphEventsLog = "/.swarm/events.tsv" // EVENTS_LOG, under the project
	graphStatus    = "status"
	graphEpic      = "epic"
	graphKind      = "kind"
	graphAfter     = "after"
	graphParent    = "parent"
	graphDone      = "done"
	graphSplit     = "split"
	graphActive    = "active"
	graphBlocked   = "blocked"
	graphLead      = "lead"
	graphHead      = "HEAD"
	graphOriginRef = "origin/HEAD"
	graphRowTag    = "story" // the tag that starts each of _finished's rows
)

// Graph reads the board's story and epic graph. Reader names the board and project; Repo runs git in
// the board's folder.
type Graph struct {
	Reader frontmatter.Reader
	Repo   iface.Repo
}

// OpenItem is `open_item <file>`: true while the item's file is a regular file and its status is not
// done. A split epic is open while one of its child epics is (HasChildEpics), and an active epic is not
// while EpicAfterOnly holds for it.
func (g Graph) OpenItem(file string) (bool, error) {
	r := g.graphRun()
	return r.openItem(file, ""), r.joined()
}

// HasChildEpics is `has_child_epics <epic>`: true while an open epic on the board names <epic> as its
// parent: (FMList, compared whole). An epic is never its own child, and a parent: loop ends at an epic
// already walked, so epics that name each other count as having no child.
func (g Graph) HasChildEpics(epic string) (bool, error) {
	r := g.graphRun()
	return r.hasChildEpics(epic, ""), r.joined()
}

// EpicAfterOnly is `epic_after_only <epic-file>`: true for an active epic whose stories that count in
// it are all done, with an after: lead story of it on the board, and code stories planned for it
// (EpicPlanned).
func (g Graph) EpicAfterOnly(file string) (bool, error) {
	r := g.graphRun()
	return r.epicAfterOnly(file), r.joined()
}

// EpicPlanned is `epic_planned <epic>`: true when a story counts in <epic> on the board, the board has
// no history to read (not in git, or no commit yet), a story of it finished and left the board
// (internal/finished, after: lead stories left out), or one was deleted and not committed
// (EpicDeletedHere).
func (g Graph) EpicPlanned(epic string) (bool, error) {
	r := g.graphRun()
	return r.epicPlanned(epic), r.joined()
}

// EpicDeletedHere is `epic_deleted_here <epic>`: true when a story file under the board's stories/ is
// deleted from the working tree but not in a commit, and its front matter at HEAD names <epic> and is
// not an after: lead story of it.
func (g Graph) EpicDeletedHere(epic string) (bool, error) {
	r := g.graphRun()
	return r.epicDeletedHere(epic), r.joined()
}

// EpicStories is `epic_stories <epic>`: the board's story files that name <epic>, any status, in board
// order, but an after: lead story of it.
func (g Graph) EpicStories(epic string) ([]string, error) {
	r := g.graphRun()
	return r.epicStories(epic), r.joined()
}

// EpicHasAfter is `epic_has_after <epic>`: an after: lead story of <epic> is on the board, any status.
func (g Graph) EpicHasAfter(epic string) (bool, error) {
	r := g.graphRun()
	return r.epicHasAfter(epic), r.joined()
}

// FinishedEpics is stories_finished read for its epics: the epic of each story that finished and left
// the board, after: lead stories left out, one word for each story, so an epic with two is named
// twice. It is empty when the board is not in git.
func (g Graph) FinishedEpics() ([]string, error) {
	r := g.graphRun()
	return r.finished(), r.joined()
}

// WaitsOnEpic is `waits_on_epic <kind> <after> <epic>` on a story's front-matter values: kind lead,
// and the after: value's slugs name a non-empty <epic>.
func WaitsOnEpic(kind, after, epic string) bool { return graphWaitsOnEpic(kind, after, epic) }

// OpenDeps is `open_deps <slugs>`: the words of slugs still open, joined by one space: a story or epic
// on the board that OpenItem holds for, or a word that is not a plain slug ([a-z0-9-]+), such as the
// hand step operator:x, which only the lead clears.
func (g Graph) OpenDeps(slugs string) (string, error) {
	r := g.graphRun()
	return r.openDeps(slugs), r.joined()
}

// EpicDeps is `epic_deps <story>`: the depends_on slugs of the story's epic, less its parent:, joined by
// one space; none when the story has no epic or its epic's file is gone. An error means a list could not
// be read, where epic_deps fails: the epic may still wait on something.
func (g Graph) EpicDeps(story string) (string, error) {
	r := g.graphRun()
	return r.epicDeps(story), r.joined()
}

// OpenParents is `open_parents <story>`: the words of its StoryDeps that are plain slugs of a story
// OpenItem holds for, joined by one space.
func (g Graph) OpenParents(story string) (string, error) {
	r := g.graphRun()
	var out []string
	for _, p := range graphWords(r.storyDeps(story)) {
		if graphPlainSlug(p) && r.openItem(r.g.Reader.Board+"/"+graphStories+"/"+p+itemSuffix, "") {
			out = append(out, p)
		}
	}
	return strings.Join(out, " "), r.joined()
}

// BlockedWhy is `blocked_why <story>`: why a blocked story waits. "by <open>" for its open
// dependencies (OpenDeps), with ", which no agent builds" when LeadBlocked holds; else its epic's open
// depends_on (its parent: left out), when the story has dependencies; else that its dependencies are
// finished; else that it was blocked by hand.
func (g Graph) BlockedWhy(story string) (string, error) {
	r := g.graphRun()
	deps := r.storyDeps(story)
	open := r.openDeps(deps)
	hasDeps := strings.ReplaceAll(deps, " ", "") != ""
	eopen := ""
	if hasDeps {
		eopen = r.openDeps(r.epicDeps(story))
	}
	var why string
	switch {
	case open != "" && r.leadBlocked(story):
		why = "by " + open + ", which no agent builds"
	case open != "":
		why = "by " + open
	case eopen != "":
		why = "its depends_on is finished, but its epic " + r.fm(story, graphEpic) + " waits on " + eopen
	case hasDeps:
		why = "its depends_on is finished: swarm.sh unblock readies it"
	default:
		why = "by hand: no depends_on"
	}
	return why, r.joined()
}

// LeadBlocked is `lead_blocked <story>`: true for a blocked story whose open dependencies (OpenDeps)
// are all work no agent builds: a word that is not a plain slug, or a story on the board of a kind no
// agent builds, or one blocked by hand. An open epic, or a plain slug with no story file, is work an
// agent may do.
func (g Graph) LeadBlocked(story string) (bool, error) {
	r := g.graphRun()
	return r.leadBlocked(story), r.joined()
}

// graphRun is one reader call: the reads' errors, and the board's history, read at most once.
type graphRun struct {
	g    Graph
	errs []error

	historyRead, history bool
	finishedRead         bool
	finishedEpics        []string
	goneRead, goneOK     bool
	gone                 []graphGone
}

// graphGone is a story file deleted and not committed: its front matter at HEAD.
type graphGone struct{ epic, kind, after string }

func (g Graph) graphRun() *graphRun { return &graphRun{g: g} }

func (r *graphRun) note(err error) {
	if err != nil {
		r.errs = append(r.errs, err)
	}
}

func (r *graphRun) joined() error { return errors.Join(r.errs...) }

// fm is `$(fm <file> <key>)`: frontmatter's FM with its trailing newlines dropped.
func (r *graphRun) fm(file, key string) string {
	out, _, err := r.g.Reader.FM(file, key)
	r.note(err)
	return strings.TrimRight(string(out), "\n")
}

// getFM is `$(get_fm <file> <key>)`.
func (r *graphRun) getFM(file, key string) string {
	out, _, err := r.g.Reader.GetFM(file, key)
	r.note(err)
	return strings.TrimRight(string(out), "\n")
}

func (r *graphRun) fmList(file, key string) string {
	v, err := FMList(r.g.Reader, file, key)
	r.note(err)
	return v
}

func (r *graphRun) storyDeps(story string) string {
	v, err := StoryDeps(r.g.Reader, story)
	r.note(err)
	return v
}

// board is `board <dir>` on the run's board (BoardFiles), its error noted.
func (r *graphRun) board(dir string) []string {
	out, err := BoardFiles(r.g.Reader.Store, r.g.Reader.Board, dir)
	r.note(err)
	return out
}

// BoardFiles is `board <dir>` with BOARD set to board: the *.md paths in <board>/<dir> that are there
// (a dangling symlink is not), never README.md, in Glob's sorted order. The error is Glob's, with the
// paths it gave still listed.
func BoardFiles(st iface.Store, board, dir string) ([]string, error) {
	paths, err := st.Glob(board+"/"+dir, "*"+itemSuffix)
	var out []string
	for _, p := range paths {
		if p[strings.LastIndexByte(p, '/')+1:] == graphReadme {
			continue
		}
		if _, err := st.Stat(p); err == nil {
			out = append(out, p)
		}
	}
	return out, err
}

// isFile is bash's [[ -f <path> ]]: a regular file, its symlinks followed.
func (r *graphRun) isFile(path string) bool {
	info, err := r.g.Reader.Store.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func (r *graphRun) openItem(file, seen string) bool {
	if !r.isFile(file) {
		return false
	}
	switch r.fm(file, graphStatus) {
	case graphDone:
		return false
	case graphSplit:
		return r.hasChildEpics(graphBasename(file), seen)
	}
	return !strings.HasPrefix(file, r.g.Reader.Board+"/"+graphEpics+"/") || !r.epicAfterOnly(file)
}

func (r *graphRun) hasChildEpics(epic, seen string) bool {
	seen += " " + epic
	for _, f := range r.board(graphEpics) {
		slug := graphBasename(f)
		if !strings.Contains(" "+seen+" ", " "+slug+" ") && r.fmList(f, graphParent) == epic && r.openItem(f, seen) {
			return true
		}
	}
	return false
}

func (r *graphRun) epicAfterOnly(file string) bool {
	if r.fm(file, graphStatus) != graphActive {
		return false
	}
	slug := strings.TrimSuffix(file[strings.LastIndexByte(file, '/')+1:], itemSuffix)
	for _, s := range r.epicStories(slug) {
		if r.fm(s, graphStatus) != graphDone {
			return false
		}
	}
	return r.epicHasAfter(slug) && r.epicPlanned(slug)
}

// epicStories is `epic_stories <epic>`: the board's stories that name <epic>, but an after: lead story.
func (r *graphRun) epicStories(epic string) []string {
	var out []string
	for _, s := range r.board(graphStories) {
		if r.fm(s, graphEpic) == epic && !r.afterStory(s) {
			out = append(out, s)
		}
	}
	return out
}

// epicHasAfter is `epic_has_after <epic>`: an after: lead story of <epic> is on the board, any status.
func (r *graphRun) epicHasAfter(epic string) bool {
	for _, s := range r.board(graphStories) {
		if r.fm(s, graphEpic) == epic && r.afterStory(s) {
			return true
		}
	}
	return false
}

func (r *graphRun) afterStory(story string) bool {
	return graphWaitsOnEpic(r.getFM(story, graphKind), r.getFM(story, graphAfter), r.fm(story, graphEpic))
}

// graphWaitsOnEpic is `waits_on_epic <kind> <after> <epic>`: kind lead, and the after: value's slugs
// (SlugList) name a non-empty <epic>.
func graphWaitsOnEpic(kind, after, epic string) bool {
	return epic != "" && kind == graphLead && slices.Contains(graphWords(SlugList(after)), epic)
}

func (r *graphRun) epicPlanned(epic string) bool {
	if len(r.epicStories(epic)) > 0 || !r.hasHistory() {
		return true
	}
	return slices.Contains(r.finished(), epic) || r.epicDeletedHere(epic)
}

// hasHistory is `git -C <board> rev-parse -q --verify HEAD`: the board is in git, with a commit.
func (r *graphRun) hasHistory() bool {
	if !r.historyRead {
		_, r.history = r.git("rev-parse", "-q", "--verify", graphHead)
		r.historyRead = true
	}
	return r.history
}

// finished is the epics stories_finished counts a story in: finished.Rows over the board's repo, from
// its base branch (origin/HEAD when git has it, else HEAD), each row read as stories_finished's
// `IFS=$'\t' read` splits it and left out when waits_on_epic holds for it. Each epic is its first
// blank-separated word, the field awk prints. A git that fails gives the rows read before it, as bash
// drops _finished's exit.
func (r *graphRun) finished() []string {
	if r.finishedRead {
		return r.finishedEpics
	}
	r.finishedRead = true
	prefix, ok := r.git("rev-parse", "--show-prefix")
	if !ok {
		return nil
	}
	ref := graphHead
	if _, ok := r.git("rev-parse", "-q", "--verify", graphOriginRef); ok {
		ref = graphOriginRef
	}
	rows, _ := finished.Rows(r.g.Repo, r.g.Reader.Store, finished.Input{Board: r.g.Reader.Board,
		Prefix: strings.TrimRight(prefix, "\n"), Ref: ref, Events: r.g.Reader.ProjectDir + graphEventsLog})
	for _, row := range rows {
		tag, epic, kind, after := graphReadTabs(row.Line())
		if tag != graphRowTag || graphWaitsOnEpic(kind, after, epic) {
			continue
		}
		if w := strings.FieldsFunc(epic, func(c rune) bool { return c == ' ' || c == '\t' }); len(w) > 0 {
			r.finishedEpics = append(r.finishedEpics, w[0])
		}
	}
	return r.finishedEpics
}

// graphReadTabs is `IFS=$'\t' read -r tag epic kind after`: a tab is whitespace to read, so a run of
// tabs is one break and tabs at either end go; after takes the rest of the line, its own tabs kept.
func graphReadTabs(line string) (tag, epic, kind, after string) {
	var f [3]string
	rest := strings.Trim(line, "\t")
	for i := range f {
		f[i], rest, _ = strings.Cut(rest, "\t")
		rest = strings.TrimLeft(rest, "\t")
	}
	return f[0], f[1], f[2], rest
}

func (r *graphRun) epicDeletedHere(epic string) bool {
	if !r.goneRead {
		r.goneRead = true
		r.gone, r.goneOK = r.readGone()
	}
	if !r.goneOK {
		return false
	}
	for _, d := range r.gone {
		if d.epic == epic && !graphWaitsOnEpic(d.kind, d.after, epic) {
			return true
		}
	}
	return false
}

// readGone is epic_deleted_here's read: the *.md paths git diff names as deleted since HEAD under the
// board's stories/, each read from HEAD (a path git cannot show is skipped). ok is false when the diff
// fails.
func (r *graphRun) readGone() (gone []graphGone, ok bool) {
	names, ok := r.git("diff", "--name-only", "--diff-filter=D", graphHead, "--", graphStories+"/")
	if !ok {
		return nil, false
	}
	for _, p := range strings.Split(strings.TrimRight(names, "\n"), "\n") {
		if !strings.HasSuffix(p, itemSuffix) {
			continue
		}
		text, ok := r.git("show", graphHead+":"+p)
		if !ok {
			continue
		}
		b := []byte(strings.TrimRight(text, "\n") + "\n")
		gone = append(gone, graphGone{epic: graphText(r.g.Reader, b, graphEpic),
			kind: graphText(r.g.Reader, b, graphKind), after: graphText(r.g.Reader, b, graphAfter)})
	}
	return gone, true
}

// graphText is `$(get_fm - <key> <<< "$text")`, with b the here-string's bytes.
func graphText(fr frontmatter.Reader, b []byte, key string) string {
	out, _, _ := fr.GetFMText(b, key)
	return strings.TrimRight(string(out), "\n")
}

// git runs git in the board's folder and gives its stdout; ok is false for a git that could not start,
// exited non-zero or passed graphGitBound.
func (r *graphRun) git(args ...string) (string, bool) {
	res, err := r.g.Repo.Run(iface.GitCall{Dir: r.g.Reader.Board, Bound: graphGitBound, Args: args})
	if err != nil || res.TimedOut || res.Code != 0 {
		return "", false
	}
	return res.Stdout, true
}

func (r *graphRun) openDeps(slugs string) string {
	var open []string
	board := r.g.Reader.Board
	for _, b := range graphWords(slugs) {
		if r.openItem(board+"/"+graphStories+"/"+b+itemSuffix, "") ||
			r.openItem(board+"/"+graphEpics+"/"+b+itemSuffix, "") || !graphPlainSlug(b) {
			open = append(open, b)
		}
	}
	return strings.Join(open, " ")
}

// epicDeps is `epic_deps <story>`: the depends_on slugs of the story's epic, less its parent:, joined
// by one space; none when the story has no epic or the epic's file is not a regular file.
func (r *graphRun) epicDeps(story string) string {
	e := r.fm(story, graphEpic)
	f := r.g.Reader.Board + "/" + graphEpics + "/" + e + itemSuffix
	if e == "" || !r.isFile(f) {
		return ""
	}
	parent := " " + r.fmList(f, graphParent) + " "
	var out []string
	for _, b := range graphWords(r.fmList(f, dependsOn)) {
		if !strings.Contains(parent, " "+b+" ") {
			out = append(out, b)
		}
	}
	return strings.Join(out, " ")
}

func (r *graphRun) leadBlocked(story string) bool {
	if r.fm(story, graphStatus) != graphBlocked {
		return false
	}
	open := graphWords(r.openDeps(r.storyDeps(story)))
	if len(open) == 0 {
		return false
	}
	board := r.g.Reader.Board
	for _, p := range open {
		if !graphPlainSlug(p) {
			continue
		}
		if r.openItem(board+"/"+graphEpics+"/"+p+itemSuffix, "") {
			return false
		}
		f := board + "/" + graphStories + "/" + p + itemSuffix
		if !r.isFile(f) {
			return false
		}
		if slices.Contains(stalls.AgentKinds, r.fm(f, graphKind)) && !r.byHandBlocked(f) {
			return false
		}
	}
	return true
}

// byHandBlocked is `by_hand_blocked <story>`: blocked, with no depends_on or stacked_on slug.
func (r *graphRun) byHandBlocked(story string) bool {
	return r.fm(story, graphStatus) == graphBlocked && strings.ReplaceAll(r.storyDeps(story), " ", "") == ""
}

// graphWords splits s as bash's unquoted $s splits it with the default IFS: on spaces, tabs and
// newlines, empty words dropped.
func graphWords(s string) []string {
	return strings.FieldsFunc(s, func(c rune) bool { return c == ' ' || c == '\t' || c == '\n' })
}

// graphPlainSlug is bash's [[ <s> =~ ^[a-z0-9-]+$ ]] in the C locale.
func graphPlainSlug(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// graphBasename is `basename <path> .md`: the last part of path, its trailing slashes dropped, less
// .md when something is left before it.
func graphBasename(path string) string {
	path = strings.TrimRight(path, "/")
	name := path[strings.LastIndexByte(path, '/')+1:]
	if name != itemSuffix {
		name = strings.TrimSuffix(name, itemSuffix)
	}
	return name
}
