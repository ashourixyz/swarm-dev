package next

// ready.go is which stories next can build and which epics it can plan: bin/lib/board.sh's
// buildable_story, one_off_started, plannable_epics, plannable_epic, unblocked_epic,
// epic_holding_deps, dep_holds and epic_ready_story, and bin/lib/merge.sh's board_ready. Nothing runs
// it yet: next's step and conduct_ready move onto it when next is switched to the binary.
//
// Front matter is read through the Graph's frontmatter.Reader, the board's folders through its store,
// and the open-item and after-only reads through the Graph itself. The board-state reads bash takes
// from across bin/lib (epic_built, epic_has_stories, epic_stories, repo_dir and worktree_for) come in
// as ReadyDeps' funcs, so this file waits on no port of them.
//
// A front-matter read that fails is what bash prints an error for and reads as no value: the rules go
// on with "" for it, and return every such error, joined, beside their answer. A read bash makes with
// 2>/dev/null (an epic's status) drops its error, as bash drops the message.

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/hold"
)

// The board's folders and the front matter the ready rules read, and the values they compare against.
const (
	readyStories     = "stories"
	readyEpics       = "epics"
	readySuffix      = ".md"
	readyKeyStatus   = "status"
	readyKeyKind     = "kind"
	readyKeyEpic     = "epic"
	readyKeyRepo     = "repo"
	readyKeyParent   = "parent"
	readyKeyDepends  = "depends_on"
	readyKeyUnasked  = "unasked_plan"
	readyActive      = "active"
	readyLater       = "later"
	readyReady       = "ready"
	readyReview      = "review"
	readyDone        = "done"
	readyNoEpic      = "-"                                    // board_ready's epic column for a story with no epic
	readyHeld        = "-"                                    // epic_holding_deps' line for an epic planning does not wait for
	readyPlannable   = "+"                                    // its line for one planning waits for
	readyUnreadDeps  = "+ (its depends_on could not be read)" // its line for one whose lists cannot be read
	readyAgentKindNo = ""                                     // agent_kind's empty kind, which means code
)

// ReadyMode is board_ready's argument.
type ReadyMode int

const (
	// ReadyPlain is board_ready with no argument: buildable stories whose build has not started.
	ReadyPlain ReadyMode = iota
	// ReadyReview is --review: ReadyPlain's stories, and every story in review.
	ReadyReview
	// ReadyStarted is --started: every buildable story, started or not.
	ReadyStarted
)

// ReadyDeps is what the ready rules read. Graph reads the board's front matter, its folders (through
// Graph.Reader.Store) and its open-item and after-only answers. InRepo is bash's BOARD_IN_REPO = 1: a
// board inside the project's repo, where no /plan-hld rerun can be resuming. AgentKinds is the frame's
// AGENT_KINDS, the kinds an agent builds, space-separated.
//
// The funcs are the board-state reads bash calls across bin/lib:
//   - EpicBuilt is epic_built <epic>: an active epic whose stories were all built and left the board;
//   - EpicHasStories is epic_has_stories <epic>: a story counts in it;
//   - EpicStories is epic_stories <epic>: the story files that count in it, in board order;
//   - RepoDir is repo_dir <name>: where a story's repo is, "" for the project; an error for no such repo;
//   - WorktreeFor is worktree_for <src> <slug>: the worktree a build of <slug> from <src> uses.
//
// Held is each story slug under the lead's hold (FrontLeadHolds), which BoardReady leaves out: no
// conductor starts one. Nil, as board_ready's bash form leaves it, holds none.
//
// EpicHolds reads each slug under the lead's hold, which PlannableEpics leaves out when it is an epic's
// (hold.NamesEpic). It is read only once an epic could be planned. Nil holds none.
type ReadyDeps struct {
	Graph      graph.Graph
	InRepo     bool
	AgentKinds string
	Held       map[string]bool
	EpicHolds  func() map[string]bool

	EpicBuilt      func(epic string) (bool, error)
	EpicHasStories func(epic string) (bool, error)
	EpicStories    func(epic string) ([]string, error)
	RepoDir        func(name string) (string, error)
	WorktreeFor    func(src, slug string) string
}

// BuildableStory is `buildable_story <story file>`: true for a story next builds: its status is ready,
// its kind is one an agent builds (agent_kind), and it has no epic: or its epic's file says active.
func (d ReadyDeps) BuildableStory(file string) (bool, error) {
	r := d.readyRun()
	return r.buildable(file), r.joined()
}

// OneOffStarted is `one_off_started <slug>`: true once a one-off's build has begun. A one-off keeps
// status: ready until its PR merges, so the worktree WorktreeFor names for it, under the folder RepoDir
// gives for its repo:, being a folder means it has started. No such repo is not started. A worktree
// that exists but cannot be read (any Stat error other than not exist) counts as started, its error returned.
func (d ReadyDeps) OneOffStarted(slug string) (bool, error) {
	r := d.readyRun()
	return r.started(slug), r.joined()
}

// BoardReady is `board_ready [--review|--started]`: a "<slug> <epic>" line, - for no epic, for each
// story on the board, in board order, that BuildableStory holds for and whose build has not started
// (OneOffStarted). ReadyStarted lists started ones too. ReadyReview lists every story in review too,
// worktree or not: reconcile may send one back to ready, which no board PR did. A story in Held is
// left out in every mode.
func (d ReadyDeps) BoardReady(mode ReadyMode) ([]string, error) {
	r := d.readyRun()
	var out []string
	for _, f := range r.board(readyStories) {
		slug := readySlug(f)
		if d.Held[slug] {
			continue
		}
		if !(mode == ReadyReview && r.fm(f, readyKeyStatus) == readyReview) &&
			!(r.buildable(f) && (mode == ReadyStarted || !r.started(slug))) {
			continue
		}
		epic := r.fm(f, readyKeyEpic)
		if epic == "" {
			epic = readyNoEpic
		}
		out = append(out, slug+" "+epic)
	}
	return out, r.joined()
}

// PlannableEpics is `plannable_epics`: every epic on the board, in board order, whose
// EpicHoldingDeps line is + alone (an active epic with no stories that nothing holds up), less two:
// one an interrupted /plan-hld's rerun will overwrite (hld.PlanBoard's Resuming, on a board outside
// the repo), and one EpicBuilt holds for, which next's conduct step has until it reports. One under
// the lead's hold is left out too (HeldEpics). A split epic is never planned: its status is not active,
// so its child epics are planned instead.
func (d ReadyDeps) PlannableEpics() ([]string, error) {
	r := d.readyRun()
	all, _ := r.plannable()
	return all, r.joined()
}

// HeldEpics is every epic PlannableEpics leaves out only for the lead's hold (EpicHolds), in board order.
func (d ReadyDeps) HeldEpics() ([]string, error) {
	r := d.readyRun()
	_, held := r.plannable()
	return held, r.joined()
}

// PlannableEpic is `plannable_epic`: the first of PlannableEpics, or "": next's plan-epic step.
func (d ReadyDeps) PlannableEpic() (string, error) {
	r := d.readyRun()
	all, _ := r.plannable()
	if len(all) == 0 {
		return "", r.joined()
	}
	return all[0], r.joined()
}

// UnblockedEpic is `unblocked_epic`: the first later epic, in board order, with no unasked_plan:, no
// parent:, a depends_on that lists something and is all done or gone (Graph.OpenDeps), and no stories
// (EpicHasStories); else "". Once planned unasked it is never offered again. A later epic with no
// depends_on waits on nothing but the user, and a split later epic's children wait for the user to
// start them, so both stay the user's. One whose parent: or depends_on cannot be read (as
// EpicHoldingDeps reads it) is left out.
func (d ReadyDeps) UnblockedEpic() (string, error) {
	r := d.readyRun()
	for _, f := range r.board(readyEpics) {
		if r.fm(f, readyKeyStatus) != readyLater || r.fm(f, readyKeyUnasked) != "" {
			continue
		}
		parent, deps, ok := r.epicLists(f)
		if !ok || parent != "" || strings.ReplaceAll(deps, " ", "") == "" {
			continue
		}
		open, err := d.Graph.OpenDeps(deps)
		r.note(err)
		if open != "" {
			continue
		}
		slug := readySlug(f)
		has, err := d.EpicHasStories(slug)
		r.note(err)
		if !has {
			return slug, r.joined()
		}
	}
	return "", r.joined()
}

// EpicHoldingDeps is `epic_holding_deps <epic file>...`: for each epic, one line. It is - unless the
// epic is active, has no stories (EpicHasStories; an after: story is none) and does not count as done
// (Graph.EpicAfterOnly): the epics planning waits for. Else it is +, then each depends_on slug
// (StoryDeps) that still holds its planning up (DepHolds), each after a space: + alone when it can be
// planned. A depends_on slug equal to the epic's whole parent: never holds it, since the split parent
// is open for as long as the child is. One whose parent: or depends_on cannot be read gets
// `+ (its depends_on could not be read)`, which holds it: it may name something still open. A list
// cannot be read when graph.FMList or graph.StoryDeps returns an error; bash's lists came from one
// start of the binary, which reads a failed file as no value, so only a failed start held there.
func (d ReadyDeps) EpicHoldingDeps(files []string) ([]string, error) {
	r := d.readyRun()
	return r.holding(files), r.joined()
}

// DepHolds is `dep_holds <slug> <story open> <epic open>`: true while an epic's depends_on slug holds
// up its planning. storyOpen and epicOpen are Graph.OpenItem's answers for <board>/stories/<slug>.md
// and <board>/epics/<slug>.md. An open story holds, and so does an open epic with no stories (EpicStories) or with one not yet
// in review or done. One whose stories are all done, with none in review, holds too. Stories are
// scoped against the code the dependency builds, and code in review is code that exists.
func (d ReadyDeps) DepHolds(slug string, storyOpen, epicOpen bool) (bool, error) {
	r := d.readyRun()
	return r.depHolds(slug, storyOpen, epicOpen), r.joined()
}

// EpicReadyStory is `epic_ready_story <epic>`: true when a story that counts in <epic> (EpicStories)
// is ready and of a kind an agent builds: BuildableStory's test, less its epic's status.
func (d ReadyDeps) EpicReadyStory(epic string) (bool, error) {
	r := d.readyRun()
	stories, err := d.EpicStories(epic)
	r.note(err)
	for _, s := range stories {
		if s != "" && r.fm(s, readyKeyStatus) == readyReady && r.agentKind(r.fm(s, readyKeyKind)) {
			return true, r.joined()
		}
	}
	return false, r.joined()
}

// readyRun is one rule's call: the reads' errors.
type readyRun struct {
	d    ReadyDeps
	errs []error
}

func (d ReadyDeps) readyRun() *readyRun { return &readyRun{d: d} }

func (r *readyRun) note(err error) {
	if err != nil {
		r.errs = append(r.errs, err)
	}
}

func (r *readyRun) joined() error { return errors.Join(r.errs...) }

// fm is `$(fm <file> <key>)`: frontmatter's FM with its trailing newlines dropped.
func (r *readyRun) fm(file, key string) string {
	out, _, err := r.d.Graph.Reader.FM(file, key)
	r.note(err)
	return strings.TrimRight(string(out), "\n")
}

// quietFM is `$(fm <file> <key> 2>/dev/null)`: fm with its error dropped.
func (r *readyRun) quietFM(file, key string) string {
	out, _, _ := r.d.Graph.Reader.FM(file, key)
	return strings.TrimRight(string(out), "\n")
}

// board is `board <dir>` on the Graph's board (graph.BoardFiles), its error noted.
func (r *readyRun) board(dir string) []string {
	g := r.d.Graph.Reader
	out, err := graph.BoardFiles(g.Store, g.Board, dir)
	r.note(err)
	return out
}

// item is <board>/<dir>/<slug>.md.
func (r *readyRun) item(dir, slug string) string {
	return r.d.Graph.Reader.Board + "/" + dir + "/" + slug + readySuffix
}

// readySlug is `basename <file> .md`.
func readySlug(file string) string {
	return strings.TrimSuffix(file[strings.LastIndexByte(file, '/')+1:], readySuffix)
}

// agentKind is `agent_kind <kind>`: true for an empty kind, which means code, or one of AgentKinds'
// words. Anything else, lead or a typo, stays with the lead.
func (r *readyRun) agentKind(kind string) bool {
	return kind == readyAgentKindNo || slices.Contains(strings.Fields(r.d.AgentKinds), kind)
}

func (r *readyRun) buildable(file string) bool {
	if r.fm(file, readyKeyStatus) != readyReady || !r.agentKind(r.fm(file, readyKeyKind)) {
		return false
	}
	epic := r.fm(file, readyKeyEpic)
	return epic == "" || r.quietFM(r.item(readyEpics, epic), readyKeyStatus) == readyActive
}

// started is one_off_started: [[ -d ]] follows a symlink, as Stat does. It fails closed: only a
// worktree that does not exist is not started. Any other Stat error (a permission or I/O error) counts
// as started, and is noted with the path, so a worktree it cannot read never gets a second build.
func (r *readyRun) started(slug string) bool {
	src, err := r.d.RepoDir(r.fm(r.item(readyStories, slug), readyKeyRepo))
	if err != nil {
		return false
	}
	wt := r.d.WorktreeFor(src, slug)
	info, err := r.d.Graph.Reader.Store.Stat(wt)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		r.note(fmt.Errorf("one_off_started %s: counted as started, as its worktree %s cannot be read: %w", slug, wt, err))
		return true
	}
	return info.IsDir()
}

// epicLists is `parent="$(epic_list <f> parent)" && deps="$(item_deps <f>)"`: the epic's parent: and
// its depends_on (graph.StoryDeps); ok is false when either read fails.
func (r *readyRun) epicLists(file string) (parent, deps string, ok bool) {
	parent, perr := graph.FMList(r.d.Graph.Reader, file, readyKeyParent)
	if perr != nil {
		r.note(perr)
		return "", "", false
	}
	deps, derr := graph.StoryDeps(r.d.Graph.Reader, file)
	r.note(derr)
	return parent, deps, derr == nil
}

// plannable is PlannableEpics' epics, and HeldEpics'.
func (r *readyRun) plannable() (free, held []string) {
	files := r.board(readyEpics)
	if len(files) == 0 {
		return nil, nil
	}
	resuming := make([]bool, len(files))
	if !r.d.InRepo {
		b := hld.PlanBoard{Reader: r.d.Graph.Reader, InRepo: r.d.InRepo}
		for i, f := range files {
			yes, err := b.Resuming(f)
			r.note(err)
			resuming[i] = yes
		}
	}
	helds := r.holding(files)
	var leads map[string]bool
	for i, f := range files {
		if helds[i] != readyPlannable || resuming[i] {
			continue
		}
		slug := readySlug(f)
		built, err := r.d.EpicBuilt(slug)
		r.note(err)
		if built {
			continue
		}
		if leads == nil && r.d.EpicHolds != nil {
			leads = r.d.EpicHolds()
		}
		if leads[slug] && hold.NamesEpic(r.d.Graph.Reader, slug) {
			held = append(held, slug)
			continue
		}
		free = append(free, slug)
	}
	return free, held
}

func (r *readyRun) holding(files []string) []string {
	held := make([]string, len(files))
	for i, f := range files {
		held[i] = readyHeld
		if r.fm(f, readyKeyStatus) != readyActive {
			continue
		}
		has, err := r.d.EpicHasStories(readySlug(f))
		r.note(err)
		if has {
			continue
		}
		afterOnly, err := r.d.Graph.EpicAfterOnly(f)
		r.note(err)
		if afterOnly {
			continue
		}
		parent, deps, ok := r.epicLists(f)
		if !ok {
			held[i] = readyUnreadDeps
			continue
		}
		held[i] = readyPlannable
		for _, b := range strings.Fields(deps) {
			if b == parent {
				continue
			}
			storyOpen, serr := r.d.Graph.OpenItem(r.item(readyStories, b))
			epicOpen, eerr := r.d.Graph.OpenItem(r.item(readyEpics, b))
			r.note(serr)
			r.note(eerr)
			if r.depHolds(b, storyOpen, epicOpen) {
				held[i] += " " + b
			}
		}
	}
	return held
}

func (r *readyRun) depHolds(slug string, storyOpen, epicOpen bool) bool {
	if storyOpen {
		return true
	}
	if !epicOpen {
		return false
	}
	stories, err := r.d.EpicStories(slug)
	r.note(err)
	inReview := false
	for _, f := range stories {
		if f == "" {
			continue
		}
		switch r.fm(f, readyKeyStatus) {
		case readyReview:
			inReview = true
		case readyDone:
		default:
			return true
		}
	}
	return !inReview
}
