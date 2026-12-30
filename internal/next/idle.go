package next

// idle.go is next's idle: lines, the capacity no step uses: bin/lib/board.sh's idle_now, idle_epic_lines,
// idle_stage, plan_pr_open, idle_warned and idle_lines. Nothing runs it yet: next, wait --lead and status
// move onto it when next is switched to the binary.
//
// Front matter is read through the Graph's frontmatter.Reader and the open depends_on through the
// Graph itself. The out-of-scope findings come from findingsopen.Open, run in-process, where bash
// starts the binary's _out-of-scope-findings for them. The reads bash
// takes from across bin/lib (touches_rows.py --idle's rows, plannable_epics, epic_has_stories,
// epic_ready_story, staged_draft, buildable_story, worktree_for and has_records) come in as IdleDeps'
// funcs, so this file waits on no port of them.
//
// A read that fails is what bash prints an error for and reads as no value: the rules go on, and
// return every such error, joined, beside their answer. IdleWarned drops them, as idle_warned runs
// idle_now with 2>/dev/null.

import (
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/findingsopen"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// IdleCandidates is how many out-of-scope or deferred findings IdleLines offers at most, as bash's
// IDLE_CANDIDATES.
const IdleCandidates = 5

// The front matter the idle rules read, the values they compare against, and the text of their lines.
const (
	idleKeyStage       = "stage"
	idleDraft          = "draft"
	idleNoDeps         = "-"          // opened's value for an epic whose depends_on lists nothing
	idlePlanStep       = "plan-epic " // the step that names the epic it plans
	idleScopeRecord    = "scope-"     // the tab label of an epic's plan (has_records)
	idleScopeWorktree  = "_board-scope-"
	idlePrefix         = "idle: epic "
	idleCanStart       = " can start, exit: "
	idleNoPlan         = "has no plan running"
	idlePlanExit       = ", exit: /swarm-dev:plan-epic "
	idleLeadDone       = "has a plan whose lead is done with "
	idleLeadNext       = ", and its reviewers come next"
	idleSwarm          = "/.swarm/"
	idleLeadFile       = "lead.json"
	idleExitDraft      = "tell the user it can start (/swarm-dev:epic "
	idleExitDraftEnd   = ")"
	idleExitGo         = "the user's go, then set it active with agreed: <today> in a board PR"
	idleExitUnasked    = "swarm.sh plan-unasked "
	idleExitUnaskedEnd = ", then /swarm-dev:plan-epic "
	idleProjectStart   = `idle: "`
	idleProjectEnd     = `"`
	idleFindingIndent  = "  "
	idleFindingSep     = " finding: "
	idleWarning        = "warning: the idle check failed (touches_rows.py --idle)"
	idleWarningTail    = "; "
)

// idleOfferSteps are the steps, by first word, that leave the builders idle: no planning step and no
// conductor at work. IdleLines offers findings after them alone.
var idleOfferSteps = []string{"gate", "done", "escalated", "release", "retro"}

// idleReviewFiles are the outputs of a plan's reviewers, beside its lead's: codex, the critic and a
// skeptic per risk: high story, as commands/plan-epic.md names them.
var idleReviewFiles = []string{"codex.json", "critic.json", "skeptic-*.json"}

// IdleDeps is what the idle rules read. Graph reads the board's front matter and folders, and the
// open depends_on (Graph.OpenDeps). Repo is the git findingsopen.Open reads the board's history with.
// Project is PROJECT_DIR, whose name the findings' line quotes and whose worktrees PlanPROpen looks
// under, and whose .swarm/<epic>/ holds a plan's outputs (PlanLead). Findings is findings.tsv's path (PROJECT_DIR/.swarm/findings.tsv).
//
// The funcs are the reads bash calls across bin/lib:
//   - Idle is touches_rows.py --idle, now touchesrows.Idle: the blocked and ready stories' idle: lines
//     and the active epics' order-only lines; an error when the read fails;
//   - PlannableEpics is plannable_epics (ReadyDeps.PlannableEpics);
//   - EpicHasStories is epic_has_stories <epic>: a story counts in it;
//   - EpicReadyStory is epic_ready_story <epic> (ReadyDeps.EpicReadyStory);
//   - StagedDraft is staged_draft <epic file>...: a "<slug> <stage> <prev>" line for each staged draft;
//   - BuildableStory is buildable_story <story file> (ReadyDeps.BuildableStory);
//   - WorktreeFor is worktree_for <src> <slug>: the worktree a build of <slug> from <src> uses;
//   - HasRecords is has_records <label>: a tab record of that label is in .swarm/state.
type IdleDeps struct {
	Graph    graph.Graph
	Repo     iface.Repo
	Project  string
	Findings string

	Idle           func() ([]string, error)
	PlannableEpics func() ([]string, error)
	EpicHasStories func(epic string) (bool, error)
	EpicReadyStory func(epic string) (bool, error)
	StagedDraft    func(files []string) ([]string, error)
	BuildableStory func(file string) (bool, error)
	WorktreeFor    func(src, slug string) string
	HasRecords     func(label string) bool
}

// IdleNow is `idle_now [<step>]`: Idle's lines, then IdleEpicLines' given <step>. It fails, with no
// line, when Idle does; IdleEpicLines' read errors are returned beside the lines.
func (d IdleDeps) IdleNow(step string) ([]string, error) {
	rows, err := d.Idle()
	if err != nil {
		return nil, err
	}
	return d.idleThen(rows, step)
}

// idleThen is Idle's rows, then IdleEpicLines' given <step>.
func (d IdleDeps) idleThen(rows []string, step string) ([]string, error) {
	epics, err := d.IdleEpicLines(step)
	return append(rows, epics...), err
}

// IdleWarned is `idle_warned [<tail>] [<step>]`: IdleNow's lines, given <step>. When Idle fails there
// is no line, and the error is the one warning bash prints on stderr in place of Python's traceback:
// `warning: the idle check failed (touches_rows.py --idle)[; <tail>]`; its caller prints it and keeps
// what it last saw. IdleNow's other read errors are dropped, as bash runs it with 2>/dev/null.
func (d IdleDeps) IdleWarned(tail, step string) ([]string, error) {
	rows, err := d.Idle()
	if err != nil {
		return nil, idleWarn(tail)
	}
	lines, _ := d.idleThen(rows, step)
	return lines, nil
}

// idleWarn is IdleWarned's warning, its tail after a "; " when there is one.
func idleWarn(tail string) error {
	if tail == "" {
		return errors.New(idleWarning)
	}
	return errors.New(idleWarning + idleWarningTail + tail)
}

// IdleLines is `idle_lines <step line>`: what next prints after its step, given the step's first
// line. It is IdleWarned's lines, given the tail "next's step above stands" and <step>; a failed check
// is its warning, which never fails next. Then, when the step's first word is one of gate, done,
// escalated, release or retro (no planning step, no conductor at work), no story on the board is
// buildable (BuildableStory) and findingsopen.Open has an out-of-scope or deferred finding to offer:
// `idle: "<project>"`, the project's folder name in quotes, and up to IdleCandidates of the findings,
// each `  <reason> finding: <day> <kind> <pr>: <text>`. Later stories are the user's, never offered
// here.
//
// warning is IdleWarned's error, for stderr; err joins the reads that failed (a story's front matter,
// the board's folder), which bash prints on stderr too. The lines stand either way. bash reads the
// findings through the binary's _out-of-scope-findings, and warns that none is offered when that start
// fails; here Open runs in-process with no day, which it never fails on (an unreadable findings file
// lists nothing), so its error, were it to give one, joins err and no finding is offered.
func (d IdleDeps) IdleLines(step string) (lines []string, warning, err error) {
	lines, warning = d.IdleWarned("next's step above stands", step)
	first, _, _ := strings.Cut(step, " ")
	if !slices.Contains(idleOfferSteps, first) {
		return lines, warning, nil
	}
	var errs []error
	g := d.Graph.Reader
	stories, berr := graph.BoardFiles(g.Store, g.Board, readyStories)
	errs = append(errs, berr)
	for _, f := range stories {
		yes, ferr := d.BuildableStory(f)
		errs = append(errs, ferr)
		if yes {
			return lines, warning, errors.Join(errs...)
		}
	}
	found, oerr := findingsopen.Open(g.Store, d.Repo, d.Findings, g.Board, "")
	errs = append(errs, oerr)
	if len(found) > IdleCandidates {
		found = found[:IdleCandidates]
	}
	if len(found) == 0 {
		return lines, warning, errors.Join(errs...)
	}
	lines = append(lines, idleProjectStart+path.Base(d.Project)+idleProjectEnd)
	for _, f := range found {
		lines = append(lines, idleFindingIndent+strings.Replace(f, "\t", idleFindingSep, 1))
	}
	return lines, warning, errors.Join(errs...)
}

// IdleEpicLines is `idle_epic_lines [<step>]`: one line per epic, in board order, from the rules next's
// steps plan by, but none for the epic a `plan-epic <epic>` step names: that one is a step's, not idle
// capacity.
//
// A draft or later epic gets `idle: epic <epic> can start, exit: <exit>` when nothing is left to wait
// on: its depends_on lists something and Graph.OpenDeps leaves none of it, or EpicReadyStory holds.
// Its exit is `tell the user it can start (/swarm-dev:epic <epic>)` for a draft; `the user's go, then
// set it active with agreed: <today> in a board PR` for a later one with stories (EpicHasStories);
// and `swarm.sh plan-unasked <epic>, then /swarm-dev:plan-epic <epic>` for a later one with none. No
// line for one with an unasked_plan: or a parent:, one whose parent: or depends_on cannot be read, a
// staged draft (StagedDraft), or one outside the current stage (IdleStage): one with no stage: is in
// it, and one whose stage: is not v<x.y.z> is not. A read OpenDeps fails on is returned beside its
// answer, which stands, as the binary's _reader open-deps prints it and exits 0: bash's graph_failed,
// which counts every slug as open, is for a binary that does not start, which an in-process call
// cannot meet.
//
// An active epic among PlannableEpics gets `idle: epic <epic> has no plan running, exit:
// /swarm-dev:plan-epic <epic>` while no plan of it runs (planRunning). When that plan's lead has
// finished and no reviewer has, PlanLead's words stand in place of `has no plan running`.
func (d IdleDeps) IdleEpicLines(step string) ([]string, error) {
	r := d.idleRun()
	named := ""
	if rest, ok := strings.CutPrefix(step, idlePlanStep); ok {
		named, _, _ = strings.Cut(rest, " ")
	}
	plannable, err := d.PlannableEpics()
	r.note(err)
	current := r.stage()
	var files, sts, waits, asks []string
	var opened []string
	var at []int
	for _, f := range r.board(readyEpics) {
		slug := readySlug(f)
		st := r.fm(f, readyKeyStatus)
		if slug == named {
			continue
		}
		deps := ""
		switch st {
		case idleDraft, readyLater:
			if r.fm(f, readyKeyUnasked) != "" {
				continue
			}
			parent, list, ok := r.epicLists(f)
			if !ok || parent != "" {
				continue
			}
			deps = list
			waits = append(waits, f)
		case readyActive:
		default:
			continue
		}
		files, sts, opened = append(files, f), append(sts, st), append(opened, idleNoDeps)
		if st != readyActive && strings.ReplaceAll(deps, " ", "") != "" {
			asks, at = append(asks, deps), append(at, len(files)-1)
		}
	}
	staged := "\n"
	if len(waits) > 0 {
		lines, err := d.StagedDraft(waits)
		r.note(err)
		staged += strings.Join(lines, "\n") + "\n"
	}
	for j, ask := range asks {
		open, err := d.Graph.OpenDeps(ask)
		r.note(err)
		opened[at[j]] = open
	}
	var out []string
	for i, f := range files {
		slug := readySlug(f)
		if sts[i] == readyActive {
			if !slices.Contains(plannable, slug) || d.planRunning(slug) {
				continue
			}
			why := d.PlanLead(slug)
			if why == "" {
				why = idleNoPlan
			}
			out = append(out, idlePrefix+slug+" "+why+idlePlanExit+slug)
			continue
		}
		if strings.Contains(staged, "\n"+slug+" ") {
			continue
		}
		if v := release.StageOf(r.getFM(f, idleKeyStage)); v != release.StageNone && v != current {
			continue
		}
		if !(opened[i] != idleNoDeps && opened[i] == "") && !r.epicReady(slug) {
			continue
		}
		out = append(out, idlePrefix+slug+idleCanStart+r.startExit(sts[i], slug))
	}
	return out, r.joined()
}

// IdleStage is `idle_stage`: the current stage, x.y.z: the lowest stage: (release.StageOf) an epic on
// the board carries, whatever its status, by release.VersionGT; "" when none does.
func (d IdleDeps) IdleStage() (string, error) {
	r := d.idleRun()
	return r.stage(), r.joined()
}

// PlanPROpen is `plan_pr_open <epic>`: true while the epic's plan board PR's worktree
// (WorktreeFor(Project, "_board-scope-<epic>"), which board-pr start scope-<epic> makes) exists: its
// stories are in that PR, so its plan is running. [[ -e ]] follows a symlink, as Stat does.
func (d IdleDeps) PlanPROpen(epic string) bool {
	_, err := d.Graph.Reader.Store.Stat(d.WorktreeFor(d.Project, idleScopeWorktree+epic))
	return err == nil
}

// planRunning reports whether a plan of epic runs: a scope-<epic> tab record (HasRecords), which goes
// when the plan's panes close, or an open plan board PR (PlanPROpen).
func (d IdleDeps) planRunning(epic string) bool {
	return d.HasRecords(idleScopeRecord+epic) || d.PlanPROpen(epic)
}

// PlanLead is `has a plan whose lead is done with <n> stories, and its reviewers come next` for an epic
// whose plan stopped between the two, else "". It did when no plan of it runs (planRunning), its lead's
// .swarm/<epic>/lead.json holds a stories list, and no reviewer's file (idleReviewFiles) is there. Only
// a file newer than the epic's own counts: /plan-epic reuses no older one, as it is an old plan's.
func (d IdleDeps) PlanLead(epic string) string {
	r := d.Graph.Reader
	info, err := r.Store.Stat(r.Board + "/" + readyEpics + "/" + epic + readySuffix)
	if err != nil || d.planRunning(epic) {
		return ""
	}
	dir := d.Project + idleSwarm + epic
	lead := dir + "/" + idleLeadFile
	if !d.idleNewer(lead, info.ModTime()) {
		return ""
	}
	for _, pattern := range idleReviewFiles {
		files, _ := r.Store.Glob(dir, pattern) // its one error is a bad pattern, and these are constants
		if slices.ContainsFunc(files, func(f string) bool { return d.idleNewer(f, info.ModTime()) }) {
			return ""
		}
	}
	var plan struct {
		Stories []json.RawMessage `json:"stories"`
	}
	b, err := r.Store.ReadFile(lead)
	if err != nil || json.Unmarshal(b, &plan) != nil || plan.Stories == nil {
		return ""
	}
	return idleLeadDone + idleStories(len(plan.Stories)) + idleLeadNext
}

// idleNewer reports whether f is a regular file last changed after t.
func (d IdleDeps) idleNewer(f string, t time.Time) bool {
	info, err := d.Graph.Reader.Store.Stat(f)
	return err == nil && info.Mode().IsRegular() && info.ModTime().After(t)
}

// idleStories is n stories in words: a lead that found none says so.
func idleStories(n int) string {
	switch n {
	case 0:
		return "no stories"
	case 1:
		return "1 story"
	}
	return strconv.Itoa(n) + " stories"
}

// idleRun is one idle rule's call: the ready rules' readers over the same Graph, and their errors.
type idleRun struct {
	*readyRun
	deps IdleDeps
}

func (d IdleDeps) idleRun() *idleRun {
	return &idleRun{readyRun: ReadyDeps{Graph: d.Graph}.readyRun(), deps: d}
}

// getFM is `$(get_fm <file> <key>)`: the first front-matter block's value, its trailing newlines dropped.
func (r *idleRun) getFM(file, key string) string {
	out, _, err := r.deps.Graph.Reader.GetFM(file, key)
	r.note(err)
	return strings.TrimRight(string(out), "\n")
}

func (r *idleRun) stage() string {
	low := ""
	for _, f := range r.board(readyEpics) {
		v := release.StageOf(r.getFM(f, idleKeyStage))
		if v == release.StageNone || v == release.StageBad {
			continue
		}
		if low == "" || release.VersionGT(low, v) {
			low = v
		}
	}
	return low
}

func (r *idleRun) epicReady(slug string) bool {
	yes, err := r.deps.EpicReadyStory(slug)
	r.note(err)
	return yes
}

// startExit is a can-start line's exit: the draft's, or a later epic's with stories or without.
func (r *idleRun) startExit(st, slug string) string {
	if st == idleDraft {
		return idleExitDraft + slug + idleExitDraftEnd
	}
	has, err := r.deps.EpicHasStories(slug)
	r.note(err)
	if has {
		return idleExitGo
	}
	return idleExitUnasked + slug + idleExitUnaskedEnd + slug
}
