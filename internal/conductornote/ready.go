package conductornote

// ready.go is what a board PR's merge tells: what bash's ready_tell was, with at_rev and live_at. The
// _ready-tell entry (cmd/swarm/ready_tell.go) runs it for merge --board.

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// readyGitWait bounds each git run, which bash gave no bound. One cut at it reads as a git that failed.
const readyGitWait = 120 * time.Second

const (
	readyNoEpic    = "-"          // board_ready's epic column for a story with no epic, the backlog's
	readyBacklog   = "backlog"    // conduct_epic's word for the backlog's conductor
	readyNoteTemp  = "swarm-note" // the note is <Tmp>/swarm-note.<random>
	readyDieTemp   = "swarm-die"  // reconcile's die file is <Tmp>/swarm-die.<random>
	readyStories   = "stories/"
	readyEpics     = "epics/"
	readySuffix    = ".md"
	readyStatus    = "status"
	readyActive    = "active"
	readyBuildable = "ready"
	readyShortOID  = 7
)

// ReadyTellDeps is what ReadyTell reads and does. FM reads the pulled board, and its ProjectDir is the
// main checkout. BoardRel is board_rel: the board's folder in the repo with a slash after it, or "" for a
// board at the repo's root.
//
// The funcs are bash functions other files own. One that bash went on from after a failed read gives
// what that read gave it, none or false, and says the error itself.
type ReadyTellDeps struct {
	FM       frontmatter.Reader
	Store    iface.StampStore
	Repo     iface.Repo
	BoardRel string
	// Tmp is ${TMPDIR:-/tmp}.
	Tmp string
	// AgentKind is agent_kind: whether an agent builds stories of kind, "" being code.
	AgentKind func(kind string) bool

	// HasUpstream is has_upstream: the main checkout has an upstream to pull the board from.
	HasUpstream func() bool
	// Reconcile runs reconcile and gives its exit code. Its die line goes to dieFile, or nowhere when
	// that is "", and never to the merge's own die file, as it must not become the merge's outcome.
	Reconcile func(dieFile string) int
	// Record is record_event <command> <target> <outcome>.
	Record func(command, target, outcome string)

	// Agents is herdr's agent list, cut at Bound (bound_herdr's).
	Agents func(bound time.Duration) ([]byte, error)
	Bound  time.Duration
	// RunningConductors is running_conductors over that list, and ConductEpic conduct_epic.
	RunningConductors func(list []byte) []string
	ConductEpic       func(conductor string) string
	// Note is conductor_note <group> <file> [ready]. It never fails: what goes wrong is a line it prints.
	Note func(group, file, ready string)

	// BoardReady is board_ready: a "<slug> <epic>" line for each story buildable now.
	BoardReady     func() []string
	EpicHasStories func(epic string) bool
	EpicBuilt      func(epic string) bool
	PlannableEpics func() []string
	// ConductReady is conduct_ready --say <groups>. A start that failed has printed its warning.
	ConductReady func(groups []string)

	// Say prints one line on stdout.
	Say func(line string)
}

// BoardMerged is ready_tell's arguments: the board PR URL landed at the merge commit OID, its own and not
// a queue batch's tip. Files is the paths the PR changes, Before board_ready --review's lines before the
// merge, and Prev the board it merged onto, as git names a commit.
type BoardMerged struct {
	URL, OID, Prev string
	Files, Before  []string
}

// readyFile is a board file the PR changes. live says the PR made it live: not at Prev, but at OID.
type readyFile struct {
	path string
	live bool
}

// AtRev is `at_rev <rev> <path> <key>`: key's first value anywhere in the board file at rev, or "" for
// none, or for a file or commit that is not there.
func (d ReadyTellDeps) AtRev(rev, file, key string) string {
	text, _ := d.git("show", rev+":"+file)
	for line := range strings.SplitSeq(text, "\n") {
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.TrimLeft(v, " ")
		}
	}
	return ""
}

// LiveAt is `live_at <rev> <path>`: the board file at rev is an active epic, or a story buildable_story
// would build there: ready, of a kind an agent builds, with no epic or an active one.
func (d ReadyTellDeps) LiveAt(rev, file string) bool {
	if strings.HasSuffix(path.Dir(file), strings.TrimSuffix(readyEpics, "/")) {
		return d.AtRev(rev, file, readyStatus) == readyActive
	}
	if d.AtRev(rev, file, readyStatus) != readyBuildable || !d.AgentKind(d.AtRev(rev, file, "kind")) {
		return false
	}
	epic := d.AtRev(rev, file, "epic")
	board := file[:max(0, strings.LastIndex(file, readyStories))]
	return epic == "" || d.AtRev(rev, board+readyEpics+epic+readySuffix, readyStatus) == readyActive
}

// ReadyTell is `ready_tell <url> <oid> <files> <before> <prev>`, run once merge --board has landed the PR.
// It reconciles, which pulls the main checkout, then notes each group's conductor of the stories the PR
// made ready (readyNew) and says what becomes of an epic it made active with no stories. ConductReady
// then starts the conductors ready work lacks.
//
// With no upstream nothing is pulled, so nothing is new and nothing starts. The same goes for a failed
// reconcile, where every running conductor still hears of the merge, and for a checkout still without
// the merge commit, as reconcile exits 0 without pulling when it cannot fetch or holds the pull.
//
// The error, for a note it could not write, ends it there: the merge has landed either way.
func ReadyTell(d ReadyTellDeps, m BoardMerged) error {
	if !d.HasUpstream() {
		d.Say("no conductor started for " + m.URL + ": the board's checkout has no upstream to pull it from; pull the board, then run swarm.sh next")
		return nil
	}
	if code, die := d.readyReconcile(); code != 0 {
		d.readyFailed(m.URL, code, die)
		return nil
	}
	if _, ok := d.git("merge-base", "--is-ancestor", m.OID, "HEAD"); !ok {
		d.Say("warning: reconcile did not pull " + m.OID[:min(readyShortOID, len(m.OID))] + " into " + d.FM.ProjectDir +
			", so no conductor was told what " + m.URL + " made ready; run swarm.sh reconcile")
		return nil
	}
	files := d.readyFiles(m)
	groups, stories := d.readyNew(m, files)
	for _, group := range groups {
		ready := strings.Join(stories[group], " ")
		file, err := d.readyNote("The board PR " + m.URL + " just merged, and these stories " + readyGroupOf(group) +
			" are ready now: " + ready + ". Start them now, within your builder limits, rather than on your next pass.")
		if err != nil {
			return fmt.Errorf("cannot write the note: %w", err)
		}
		d.Note(group, file, ready)
		_ = d.Store.Remove(file) // as rm -f: a note left in the temp folder fails nothing
	}
	if len(groups) == 0 {
		// Said of this PR alone: ConductReady may still start a conductor for ready work an older one made.
		d.Say(m.URL + " made no story ready")
	}
	d.readyEpicLines(files)
	d.ConductReady(groups)
	return nil
}

// readyReconcile runs reconcile with a die file of its own, and gives its exit code and its die line. With
// no temp file to be had it runs with none.
func (d ReadyTellDeps) readyReconcile() (code int, die string) {
	file, err := d.Store.CreateTemp(d.Tmp+"/"+readyDieTemp, nil)
	if err != nil {
		return d.Reconcile(""), ""
	}
	defer func() { _ = d.Store.Remove(file) }()
	if code = d.Reconcile(file); code != 0 {
		text, _ := d.Store.ReadFile(file)
		die, _, _ = strings.Cut(string(text), "\n")
	}
	return code, die
}

// readyFailed logs the failed reconcile as merge logs one, says it, and notes every running conductor
// that the PR merged and that what it made ready is not known.
func (d ReadyTellDeps) readyFailed(url string, code int, die string) {
	why, outcome := die, die
	if die == "" {
		why = fmt.Sprintf("exit %d", code)
		outcome = "failed (" + why + ")"
	}
	d.Record("reconcile", "-", outcome)
	d.Say("warning: reconcile failed after the merge (" + why + "), so no conductor was told what " + url + " made ready; run swarm.sh reconcile")
	file, err := d.readyNote("The board PR " + url + " just merged, but reconcile failed after it (" + why +
		"), so which stories it made ready is not known until swarm.sh reconcile succeeds.")
	if err != nil {
		return
	}
	defer func() { _ = d.Store.Remove(file) }()
	list, err := d.Agents(d.Bound)
	if err != nil || !readyListed(list) {
		d.Say("warning: herdr cannot list its agents, so no conductor was told that " + url + " merged")
		return
	}
	for _, conductor := range d.RunningConductors(list) {
		group := d.ConductEpic(conductor)
		if group == readyBacklog {
			group = readyNoEpic
		}
		d.Note(group, file, "")
	}
}

// readyFiles is the story and epic files among the PR's, and whether it made each live: read at its own
// merge commit, so a later PR pulled with it counts for nothing, as does one merged before it and never
// pulled here.
func (d ReadyTellDeps) readyFiles(m BoardMerged) []readyFile {
	var files []readyFile
	for _, f := range m.Files {
		if !strings.HasSuffix(f, readySuffix) ||
			!strings.HasPrefix(f, d.BoardRel+readyStories) && !strings.HasPrefix(f, d.BoardRel+readyEpics) {
			continue
		}
		files = append(files, readyFile{f, !d.LiveAt(m.Prev, f) && d.LiveAt(m.OID, f)})
	}
	return files
}

// readyNew is the stories the PR made ready, by group, both in byte order: each line BoardReady gives now
// that was not there before the merge, and whose story or epic file the PR made live. So it names no
// story reconcile sent back to ready, no fix-main story merge wrote, and none another board PR readied.
func (d ReadyTellDeps) readyNew(m BoardMerged, files []readyFile) (groups []string, stories map[string][]string) {
	live := map[string]bool{}
	for _, f := range files {
		live[strings.TrimSuffix(strings.TrimPrefix(f.path, d.BoardRel), readySuffix)] = f.live
	}
	now := slices.Clone(d.BoardReady())
	slices.Sort(now)
	stories = map[string][]string{}
	for _, line := range now {
		slug, group, _ := strings.Cut(line, " ")
		if slices.Contains(m.Before, line) || !live[readyStories+slug] && !live[readyEpics+group] {
			continue
		}
		if stories[group] == nil {
			groups = append(groups, group)
		}
		stories[group] = append(stories[group], slug)
	}
	slices.Sort(groups)
	return groups, stories
}

// readyEpicLines says what becomes of each epic the PR made active that has no stories, whose conductor
// would report at once with the epic unplanned: plan it, or, for a built one, which next never plans
// again, that none started. A later PR pulled with this one may have changed or deleted the epic, so it
// must still be active on the pulled board.
func (d ReadyTellDeps) readyEpicLines(files []readyFile) {
	for _, f := range files {
		if !f.live || !strings.HasPrefix(f.path, d.BoardRel+readyEpics) {
			continue
		}
		epic := strings.TrimSuffix(path.Base(f.path), readySuffix)
		status, _, _ := d.FM.FM(d.FM.Board+"/"+readyEpics+epic+readySuffix, readyStatus) // 2>/dev/null
		if strings.TrimRight(string(status), "\n") != readyActive || d.EpicHasStories(epic) {
			continue
		}
		switch {
		case d.EpicBuilt(epic):
			d.Say("epic " + epic + " is active with its stories all built: no conductor started for it")
		case slices.Contains(d.PlannableEpics(), epic):
			d.Say("epic " + epic + " is active with no stories: plan it (next offers plan-epic " + epic + ")")
		default:
			d.Say("epic " + epic + " is active with no stories: plan it once next offers plan-epic " + epic)
		}
	}
}

// readyNote writes text and a newline to a new temp file and gives its path.
func (d ReadyTellDeps) readyNote(text string) (string, error) {
	return d.Store.CreateTemp(d.Tmp+"/"+readyNoteTemp, []byte(text+"\n"))
}

// git runs git in the main checkout, its stderr dropped: what it printed, and whether it exited 0 in time.
func (d ReadyTellDeps) git(args ...string) (string, bool) {
	res, err := d.Repo.Run(iface.GitCall{Dir: d.FM.ProjectDir, Bound: readyGitWait, Args: args})
	return res.Stdout, err == nil && !res.TimedOut && res.Code == 0
}

// readyListed is note_agents' check of herdr's answer, JSON whose result.agents is a list: so a list cut
// short never reads as no agents running.
func readyListed(list []byte) bool {
	v, err := pyjson.Decode(list)
	if err != nil {
		return false
	}
	top, _ := v.(pyjson.Object)
	r, _ := top.Get("result")
	result, _ := r.(pyjson.Object)
	agents, _ := result.Get("agents")
	_, ok := agents.([]any)
	return ok
}

// readyGroupOf is group_of: how a note names the group.
func readyGroupOf(group string) string {
	if group == readyNoEpic {
		return "with no epic"
	}
	return "of epic " + group
}
